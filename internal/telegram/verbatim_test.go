package telegram

import (
	"encoding/json"
	"html"
	"strings"
	"testing"
)

// The payload the spec says the first command routine will carry: an inline
// numbered run, and a URL ending .jpg. Both are things the prose pipeline
// changes - Bulletise puts each "N)" on its own line, CodeFilenames wraps the
// .jpg in a code span and so splits the URL and kills its auto-link.
const scoutPayload = "Vela events: 3 posted, 1 held back.\n\n" +
	"Held back: Vela Seafood Festival — 1) the date moved and 2) the " +
	"flyer is last year's.\n" +
	"Image: https://vela.example/wp-content/uploads/2025/10/harbor-photo.jpg\n" +
	"Posted: Harbor Lights Celebration 2026 & the Boat Parade"

// bodyOf is what arrived under the header, which is the part that has to be
// what the command printed.
func bodyOf(t *testing.T, formatted string) string {
	t.Helper()
	_, body, ok := strings.Cut(formatted, "\n\n")
	if !ok {
		t.Fatalf("no body in the formatted knock: %q", formatted)
	}
	return body
}

// This is the defect the whole feature exists to prevent. A model once
// silently dropped a URL from a message; the formatter was silently breaking
// one, on the exact payload the spec says the knock will carry.
func TestACommandsOutputReachesTelegramByteForByte(t *testing.T) {
	k := Knock{TaskID: "t0091", Agent: "Scout", Title: "Event decisions",
		Body: scoutPayload, Verbatim: true}

	got := html.UnescapeString(bodyOf(t, k.Format()))

	if got != scoutPayload {
		t.Errorf("the body was rewritten on the way out.\nwant: %q\ngot:  %q",
			scoutPayload, got)
	}
	if !strings.Contains(k.Format(), "harbor-photo.jpg\n") {
		t.Error("the image URL was wrapped in a tag — Telegram will not link it")
	}
	if strings.Contains(k.Format(), "&amp;amp;") {
		t.Error("the body was escaped twice")
	}
	// The ampersand still has to be escaped, or Telegram rejects the message.
	if !strings.Contains(k.Format(), "Celebration 2026 &amp; the Boat") {
		t.Error("& was not escaped — Telegram will reject the whole message")
	}
}

// And the same body through the real send path, so the assertion is about what
// leaves the process rather than about a string in the middle of it.
func TestACommandsOutputSurvivesTheSend(t *testing.T) {
	b, asked := fakeTelegram(t, map[string]string{
		"sendMessage": `{"ok":true,"result":{"message_id":1}}`})
	k := Knock{TaskID: "t0091", Agent: "Scout", Title: "Event decisions",
		Body: scoutPayload, Verbatim: true}

	if err := b.Send(k.Format(), nil); err != nil {
		t.Fatal(err)
	}

	if got := html.UnescapeString(bodyOf(t, sentText(t, *asked))); got != scoutPayload {
		t.Errorf("the body was rewritten on the way out.\nwant: %q\ngot:  %q",
			scoutPayload, got)
	}
}

// Every other agent on this fleet knocks in prose, and that must not change:
// a numbered list still arrives as a list, and a filename still arrives as
// something Telegram will not turn into a dead link.
func TestABriefedKnockIsStillTidiedUp(t *testing.T) {
	body := "  Which draft? 1) post-2-draft.md 2) post-3-draft.md"
	k := Knock{TaskID: "t0044", Agent: "Scribe", Title: "Weekly post", Body: body}

	got := k.Format()

	if !strings.Contains(got, "\n1) ") || !strings.Contains(got, "\n2) ") {
		t.Errorf("the numbered options were not put on their own lines: %q", got)
	}
	if !strings.Contains(got, "<code>post-2-draft.md</code>") {
		t.Errorf("the filename was not put in a code span: %q", got)
	}
	if strings.Contains(got, "\n\n  Which") {
		t.Errorf("leading whitespace was not trimmed: %q", got)
	}
}

func sentText(t *testing.T, asked []string) string {
	t.Helper()
	for _, a := range asked {
		method, body, _ := strings.Cut(a, " ")
		if method != "sendMessage" {
			continue
		}
		var msg struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(body), &msg); err != nil {
			t.Fatal(err)
		}
		return msg.Text
	}
	t.Fatal("nothing was sent")
	return ""
}

// Escape expands & to five bytes, so a body that fits the runner's 3500-byte
// cap can format to well over Telegram's limit. The outer layer used to slice
// the formatted message blind, which cut off the notice declaring the first
// cut - the message then arrived silently short, which is exactly what a
// declared cap is for - and could land the cut inside an &amp; or a <code>
// tag, which Telegram answers with a 400 and no knock arrives at all.
func TestAnAmpersandDenseKnockArrivesCutAndSaysSo(t *testing.T) {
	b, asked := fakeTelegram(t, map[string]string{
		"sendMessage": `{"ok":true,"result":{"message_id":1}}`})
	// 3500 bytes of ampersand-dense event text, already cut once by the runner
	// and carrying the runner's own notice at the end of the body.
	raw := strings.Repeat("Seabrooke & Copperton & Pelican Harbor. ", 90)[:3500]
	k := Knock{TaskID: "t0091", Agent: "Scout", Title: "Event decisions",
		Body: raw + "\n\n(1200 more bytes, in the job's log)", Verbatim: true}

	formatted := k.Format()
	if err := b.Send(formatted, nil); err != nil {
		t.Fatal(err)
	}
	sent := sentText(t, *asked)

	if sent != formatted {
		t.Error("the send path cut the message again after Format had already fitted it")
	}
	if len(sent) > SendLimit {
		t.Errorf("the message is %d bytes, over the %d limit", len(sent), SendLimit)
	}
	// The notice is the whole point: a cut nobody is told about is the defect.
	if !strings.Contains(sent, "more bytes, in the job's log)") {
		t.Errorf("the cut is not declared: %q", sent[max(0, len(sent)-160):])
	}
	// And it counts what is really missing, not just what this layer removed.
	_, total := splitCutNotice(html.UnescapeString(bodyOf(t, sent)))
	if total <= 1200 {
		t.Errorf("the notice says %d bytes are missing, which is no more than the "+
			"1200 the runner had already declared", total)
	}
	// Nothing may be left half-written: an entity or a tag cut in the middle
	// is a 400 from Telegram and a knock that never arrives.
	if i := strings.LastIndexAny(sent, "&<"); i >= 0 && !strings.ContainsAny(sent[i:], ";>") {
		t.Errorf("the message ends inside a tag or an entity: %q", sent[i:])
	}
}

// The cut lands on a rune boundary, whatever the body is made of.
func TestACutKnockIsStillValidUTF8(t *testing.T) {
	body := strings.Repeat("é", 4000)
	k := Knock{TaskID: "t0091", Agent: "Scout", Title: "Event decisions",
		Body: body, Verbatim: true}

	got := k.Format()

	if len(got) > SendLimit {
		t.Errorf("the message is %d bytes, over the %d limit", len(got), SendLimit)
	}
	if strings.ContainsRune(got, '�') {
		t.Error("the cut split a rune")
	}
	if !strings.Contains(got, "more bytes, in the job's log)") {
		t.Errorf("the cut is not declared: %q", got[max(0, len(got)-160):])
	}
}

// The ordinary path's behaviour changed too, and it is the path every other
// agent on this fleet uses. Before, SendRows sliced the formatted message at
// 3900 bytes with nothing said about it - and could cut inside an &amp; or a
// <code> tag, which Telegram answers with a 400 and no knock arrives at all.
// Now the cut is made on the raw body and declared. That is an improvement, and
// every test of it so far passed Verbatim: true, which is not the path.
func TestAnOverlongOrdinaryKnockArrivesCutAndSaysSo(t *testing.T) {
	b, asked := fakeTelegram(t, map[string]string{
		"sendMessage": `{"ok":true,"result":{"message_id":1}}`})
	// What an agent actually writes at length: prose with filenames in it, so
	// CodeFilenames is adding tags of its own, and ampersands, so Escape is
	// expanding bytes. 6000 bytes of body against a 3900-byte limit.
	body := strings.Repeat(
		"Matched 9 of 11 rows in bank-export.csv & wrote the rest to unmatched.md. ", 82)
	k := Knock{TaskID: "t0044", Agent: "Ledger", Title: "Chase invoices", Body: body}

	formatted := k.Format()
	if err := b.Send(formatted, nil); err != nil {
		t.Fatal(err)
	}
	sent := sentText(t, *asked)

	if sent != formatted {
		t.Error("the send path cut the message again after Format had already fitted it")
	}
	if len(sent) > SendLimit {
		t.Errorf("the message is %d bytes, over the %d limit", len(sent), SendLimit)
	}
	if len(sent) >= len(body) {
		t.Fatalf("nothing was cut from a %d-byte body — the test is not exercising "+
			"the cap", len(body))
	}
	// A cut nobody is told about is the defect, ordinary knock or not.
	if !strings.Contains(sent, "more bytes, in the job's log)") {
		t.Errorf("the cut is not declared: %q", sent[max(0, len(sent)-160):])
	}
	// Nothing half-written: an entity or a tag cut in the middle is a 400 from
	// Telegram and a knock that never arrives.
	if i := strings.LastIndexAny(sent, "&<"); i >= 0 && !strings.ContainsAny(sent[i:], ";>") {
		t.Errorf("the message ends inside a tag or an entity: %q", sent[i:])
	}
	if strings.Count(sent, "<code>") != strings.Count(sent, "</code>") {
		t.Errorf("a <code> span was left unclosed — Telegram rejects the message:\n%q",
			sent[max(0, len(sent)-200):])
	}
	// And it is still the prose pipeline, not the verbatim one: the filenames
	// in what survived are still in code spans.
	if !strings.Contains(sent, "<code>bank-export.csv</code>") {
		t.Error("an ordinary knock stopped being tidied up once it was long enough to cut")
	}
}

// The same, with the cut landing inside a multi-byte rune.
func TestAnOverlongOrdinaryKnockIsStillValidUTF8(t *testing.T) {
	k := Knock{TaskID: "t0044", Agent: "Ledger", Title: "Chase invoices",
		Body: strings.Repeat("café & crème ", 400)}

	got := k.Format()

	if len(got) > SendLimit {
		t.Errorf("the message is %d bytes, over the %d limit", len(got), SendLimit)
	}
	if strings.ContainsRune(got, '�') {
		t.Error("the cut split a rune")
	}
	if !strings.Contains(got, "more bytes, in the job's log)") {
		t.Errorf("the cut is not declared: %q", got[max(0, len(got)-160):])
	}
}
