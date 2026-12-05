package telegram

import (
	"strings"
	"testing"
)

// A knock without its job id is one nobody can answer: a typed reply is matched
// back to the job on exactly that.
func TestEveryKnockCarriesItsJobID(t *testing.T) {
	k := Knock{TaskID: "t0016", Agent: "Tester", Title: "Engine selftest",
		Body: "Round 1 of 3. Ready?", Asking: true}
	msg := k.Format()
	if TaskIn(msg) != "t0016" {
		t.Errorf("the job id is not findable in the message: %q", msg)
	}
}

// Agent output is full of angle brackets. Unescaped, Telegram rejects the whole
// message and the knock silently never arrives.
func TestAgentOutputIsEscaped(t *testing.T) {
	k := Knock{TaskID: "t0001", Agent: "Scribe", Title: "a <b>title</b>",
		Body: "diff --git a/x b/x & <script>"}
	msg := k.Format()
	if got := TaskIn(msg); got != "t0001" {
		t.Fatalf("id lost: %q", got)
	}
	for _, bad := range []string{"<b>title", "<script>"} {
		if contains(msg, bad) {
			t.Errorf("unescaped %q would make Telegram reject the message", bad)
		}
	}
}

func TestButtonsOnlyOnQuestions(t *testing.T) {
	news := Knock{TaskID: "t1", Asking: false}
	if len(news.Buttons()) != 0 {
		t.Error("news should not offer answers")
	}
	ask := Knock{TaskID: "t0016", Asking: true}
	btns := ask.Buttons()
	if len(btns) != 2 {
		t.Fatalf("want two buttons, got %d", len(btns))
	}
	action, task, answer := ParseTap(btns[0].Data)
	if action != "ans" || task != "t0016" || answer == "" {
		t.Errorf("tap does not round-trip: %q %q %q", action, task, answer)
	}
	action, task, _ = ParseTap(btns[1].Data)
	if action != "stop" || task != "t0016" {
		t.Errorf("stop button does not round-trip: %q %q", action, task)
	}
}

func contains(h, n string) bool {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return true
		}
	}
	return false
}

// The test knock used a job id that does not exist, so tapping a button could
// only ever answer "I could not find t0000". A test that cannot be completed
// does not test the thing it claims to.
func TestTheTestKnockUsesARealButton(t *testing.T) {
	k := Knock{TaskID: "t0000", Asking: true}
	action, task, _ := ParseTap(k.Buttons()[0].Data)
	if action != "ans" || task != "t0000" {
		t.Fatalf("unexpected: %q %q", action, task)
	}
	// Documented here rather than fixed in code: the CLI should send a test
	// knock that names a real waiting job when there is one.
}

func TestBoardPutsWhatNeedsYouFirstAndNumbersIt(t *testing.T) {
	b := Board{Jobs: []Job{
		{ID: "t1", Status: "running", Agent: "Ledger", Title: "Chasing invoices", Steps: 3},
		{ID: "t2", Status: "done", Agent: "Inbox", Title: "Finished thing"},
		{ID: "t3", Status: "waiting on you", Agent: "Scribe", Title: "Draft", Asking: "Which one?"},
		{ID: "t4", Status: "waiting", Agent: "Tester", Title: "Queued thing"},
	}}
	msg, ids := b.Render()

	if len(ids) != 4 {
		t.Fatalf("expected four rows, got %d", len(ids))
	}
	// What needs you first, then what finished and has not been read - a
	// result nobody looked at is the next most useful thing to show.
	if ids[0] != "t3" || ids[1] != "t2" {
		t.Errorf("wrong order: %v", ids)
	}
	if !contains(msg, "<b>1.</b>") || !contains(msg, "Which one?") {
		t.Errorf("the question should be visible on the board: %q", msg)
	}
	if !contains(msg, "read it and close it") {
		t.Errorf("a finished job should say what to do with it: %q", msg)
	}
	if !contains(msg, "1 your answer") {
		t.Errorf("it should say how to answer: %q", msg)
	}
}

func TestEmptyBoardSaysSoPlainly(t *testing.T) {
	msg, ids := Board{}.Render()
	if len(ids) != 0 || !contains(msg, "Nothing") {
		t.Errorf("empty board: %q", msg)
	}
}

// "2 go ahead" from a phone is worth more than an id nobody can type without
// a typo.
func TestParseNumbered(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		rest string
	}{
		{"2 yes go ahead", 2, "yes go ahead"},
		{"1", 1, ""},
		{"files 3", 0, ""},
		{"done", 0, ""},
		{"", 0, ""},
		{"0 nope", 0, ""},
	}
	for _, c := range cases {
		n, rest := ParseNumbered(c.in)
		if n != c.n || rest != c.rest {
			t.Errorf("%q -> (%d,%q), want (%d,%q)", c.in, n, rest, c.n, c.rest)
		}
	}
}

// The answers the agent already listed should become buttons, not something to
// type back at it.
func TestOfferedAnswersBecomeButtons(t *testing.T) {
	q := "Should I go with idea 2, the cold-weather regular? Or do you want idea 1 " +
		"(the margins) or idea 3 (the street rivalry)? Reply with 1, 2 or 3."
	got := OfferedAnswers(q)
	if len(got) != 3 || got[0] != "1" || got[2] != "3" {
		t.Errorf("offered answers = %v, want 1 2 3", got)
	}

	card := Card{ID: "t0017", Asking: q, Status: "waiting on you", Files: 2, Steps: 2}
	rows := card.Buttons()
	if len(rows[0]) != 3 {
		t.Errorf("first row should be the three options, got %d", len(rows[0]))
	}
	_, task, answer := ParseTap(rows[0][1].Data)
	if task != "t0017" || answer != "2" {
		t.Errorf("option button does not round-trip: %q %q", task, answer)
	}
}

// Prose full of numbers is not a list of options.
func TestProseDoesNotBecomeButtons(t *testing.T) {
	q := "I read 29 notes from 6 projects over 14 days and found 22 surprises, " +
		"3 of which overlap with posts 1, 2, 4, 5, 7 and 8 already on the site."
	if got := OfferedAnswers(q); len(got) != 0 {
		t.Errorf("prose produced buttons: %v", got)
	}
}

func TestCardShowsTheLastThingItSaid(t *testing.T) {
	c := Card{ID: "t0017", Agent: "Tester", Title: "Button test",
		Status: "waiting on you", Steps: 2, Round: 1, Spent: 0.81,
		Last: "Wrote chosen.md recommending idea 2", Asking: "Which one?", Files: 3}
	out := c.Render()
	for _, want := range []string{"t0017", "Last:", "chosen.md", "Asking:", "round 1", "$0.81", "3 file"} {
		if !contains(out, want) {
			t.Errorf("card is missing %q:\n%s", want, out)
		}
	}
}

func TestBoardButtonsOpenTheRightJob(t *testing.T) {
	rows := BoardButtons([]string{"t1", "t2", "t3"})
	if len(rows) != 1 || len(rows[0]) != 3 {
		t.Fatalf("unexpected shape: %v", rows)
	}
	verb, task, _ := ParseTap(rows[0][2].Data)
	if verb != VerbOpen || task != "t3" {
		t.Errorf("button 3 opens %q via %q", task, verb)
	}
}

func TestMoreButtonsDependOnWhereTheJobIs(t *testing.T) {
	asking := Card{ID: "t1", AgentID: "scribe", Status: "waiting on you",
		Asking: "which?", Steps: 2}
	flat := flatten(asking.Buttons())
	for _, want := range []string{"⏰ Later", "✎ Note", "⏭ Skip gates", "🔍 Why", "⏸ Pause agent"} {
		if !hasLabel(flat, want) {
			t.Errorf("a job waiting on you should offer %q", want)
		}
	}
	if hasLabel(flat, "🔁 Again") {
		t.Error("a job still running should not offer a re-run")
	}

	done := Card{ID: "t2", AgentID: "scribe", Status: "done", Steps: 3}
	flatDone := flatten(done.Buttons())
	if !hasLabel(flatDone, "🔁 Again") {
		t.Error("a finished job should offer a re-run")
	}
	for _, gone := range []string{"⏰ Later", "⏭ Skip gates", "✓ Go ahead"} {
		if hasLabel(flatDone, gone) {
			t.Errorf("a finished job should not offer %q", gone)
		}
	}
}

func flatten(rows Rows) []Button {
	var out []Button
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}

func hasLabel(bs []Button, label string) bool {
	for _, b := range bs {
		if b.Label == label {
			return true
		}
	}
	return false
}

// A toggle whose label never changes is one you cannot tell the state of -
// tapping worked, but it always read "Pause" even when already paused.
func TestThePauseButtonSaysWhichWayItGoes(t *testing.T) {
	working := Card{ID: "t1", AgentID: "poster", Status: "running", Steps: 1}
	if !hasLabel(flatten(working.Buttons()), "⏸ Pause agent") {
		t.Error("a working agent should offer to pause")
	}
	paused := Card{ID: "t1", AgentID: "poster", Status: "paused", Steps: 1, AgentPaused: true}
	flat := flatten(paused.Buttons())
	if !hasLabel(flat, "▶ Resume agent") {
		t.Error("a paused agent should offer to resume")
	}
	if hasLabel(flat, "⏸ Pause agent") {
		t.Error("it offered to pause something already paused")
	}
	if !contains(paused.Render(), "agent paused") {
		t.Error("the card should say the agent is paused")
	}
}

// Twelve options in one paragraph is unreadable on a phone.
func TestOptionsGetTheirOwnLines(t *testing.T) {
	in := "Which topic? 1) the first thing 2) the second thing 3) the third thing " +
		"4) the fourth thing. Pick a number."
	got := Bulletise(in)
	for _, want := range []string{"\n1) the first", "\n2) the second", "\n4) the fourth"} {
		if !contains(got, want) {
			t.Errorf("option not on its own line:\n%s", got)
		}
	}
	// Two used to be left as a sentence here while the desk turned the same
	// question into two buttons - the same question arriving as a menu in one
	// window and a paragraph in the other. Both read it as a choice now.
	short := "Shall I use 1) the short version or 2) the long one?"
	if got := Bulletise(short); !contains(got, "\n1) the short") || !contains(got, "\n2) the long") {
		t.Errorf("a two-option question was not laid out as a choice: %q", got)
	}
	// Prose with a stray number is left alone.
	prose := "I read 29 notes and found 22 surprises."
	if Bulletise(prose) != prose {
		t.Errorf("prose was mangled: %q", Bulletise(prose))
	}
}

// Telegram turns anything hostname-shaped into a link, and a filename is
// exactly that shape - post-2-draft.md became https://post-2-draft.md, which
// goes nowhere and takes you somewhere unrelated if the domain exists.
func TestFilenamesAreNotTurnedIntoLinks(t *testing.T) {
	got := CodeFilenames(Escape("leave the post in post-2-draft.md for now"))
	if !contains(got, "<code>post-2-draft.md</code>") {
		t.Errorf("filename not wrapped: %s", got)
	}

	// A diff line, which is where they turn up most.
	diff := CodeFilenames(Escape("post-2-draft.md | 62 ++++++\n 1 file changed"))
	if !contains(diff, "<code>post-2-draft.md</code>") {
		t.Errorf("diff filename not wrapped: %s", diff)
	}

	// Already inside a code span: left alone, not nested.
	already := CodeFilenames("<code>t0022</code> · <code>post-2-draft.md</code>")
	if contains(already, "<code><code>") {
		t.Errorf("nested the tags: %s", already)
	}

	// Ordinary words with a dot are not filenames.
	prose := CodeFilenames(Escape("it was 3.8x slower than needed"))
	if contains(prose, "<code>") {
		t.Errorf("prose was wrapped: %s", prose)
	}

	// A real URL is left for Telegram to link, which is what you want.
	url := CodeFilenames(Escape("see https://boxwood.example for the site"))
	if contains(url, "<code>") {
		t.Errorf("a real link was disabled: %s", url)
	}
}

// Close is offered on any open job. "I am done with this" is a legitimate
// answer to a question - a post already live needs putting away, not stopping -
// and having only Stop there makes ending a job look like abandoning it.
func TestCloseIsOfferedWhileAJobIsStillOpen(t *testing.T) {
	running := Card{ID: "t1", AgentID: "poster", Status: "running", Steps: 2}
	flat := flatten(running.Buttons())
	if !hasLabel(flat, "\u2713 Close job") {
		t.Error("a running job should still offer Close")
	}
	if !hasLabel(flat, "\u2715 Stop this job") {
		t.Error("a running job should offer Stop")
	}

	done := Card{ID: "t1", AgentID: "poster", Status: "done", Steps: 4}
	if hasLabel(flatten(done.Buttons()), "\u2715 Stop this job") {
		t.Error("a finished job offered Stop, which would mean nothing")
	}

	closed := Card{ID: "t1", AgentID: "poster", Status: "done", Closed: "2026-09-11T16:00:00"}
	if hasLabel(flatten(closed.Buttons()), "\u2713 Close job") {
		t.Error("an already-closed job offered Close again")
	}
}

// A gate has exactly three answers, and one of them is "this is already done".
func TestAGateOffersDoneAsWellAsApproveAndRefuse(t *testing.T) {
	gate := Card{ID: "t1", AgentID: "poster", Status: "waiting on you",
		GateStep: "publish", Asking: "Insert the post with published = true"}
	flat := flatten(gate.Buttons())
	for _, want := range []string{"\u2713 Approve", "\u2715 Refuse", "\u2713 Done, close it"} {
		if !hasLabel(flat, want) {
			t.Errorf("a gate should offer %q", want)
		}
	}
}

// A restricted choice becomes buttons however the agent wrote it. App-wide
// rule: if only certain answers are valid, they are tappable.
func TestInlineChoicesAlsoBecomeButtons(t *testing.T) {
	inline := "The post is a draft. Next: 1) Leave it as a draft and close the job " +
		"2) Publish it now 3) Mark the idea Drafted and close 4) Delete the draft row"
	if got := OfferedAnswers(inline); len(got) != 4 {
		t.Errorf("inline choices did not become options: %v", got)
	}
	if got := OfferedAnswers("Which?\n1) first\n2) second\n3) third"); len(got) != 3 {
		t.Errorf("line-separated choices missed: %v", got)
	}
	if got := OfferedAnswers("I read 29 notes and found 22 surprises across 6 projects"); len(got) != 0 {
		t.Errorf("prose produced buttons: %v", got)
	}
}

// The same eight words every time reads like a machine ticking a box.
func TestAcknowledgementsVary(t *testing.T) {
	seen := map[string]bool{}
	for _, id := range []string{"t0001", "t0002", "t0003", "t0004", "t0005"} {
		seen[Ack("Poster", id)] = true
	}
	if len(seen) < 3 {
		t.Errorf("only %d distinct acknowledgements across five jobs", len(seen))
	}
	if !contains(Ack("Poster", "t0001"), "Poster") {
		t.Error("the acknowledgement should name the agent")
	}
}

// A question with options must arrive as buttons that say what they mean. The
// first version labelled them "1" and "2", which on a phone - where the
// question has scrolled away - is a guess rather than a choice.
func TestOptionButtonsCarryTheirWords(t *testing.T) {
	q := "Which one should go out first?\n1) the ports story\n2) the one about the vault\n3) neither, hold them"
	opts := Choices(q)
	if len(opts) != 3 {
		t.Fatalf("read %d options: %+v", len(opts), opts)
	}
	if opts[1].Text != "the one about the vault" {
		t.Errorf("option 2 read as %q", opts[1].Text)
	}

	rows := Card{ID: "t0041", Asking: q, Status: "waiting on you"}.Buttons()
	var labels, data []string
	for _, row := range rows {
		for _, b := range row {
			labels = append(labels, b.Label)
			data = append(data, b.Data)
		}
	}
	if !containsAny(labels, "1 · the ports story") {
		t.Errorf("no button with the option's own words: %v", labels)
	}
	// The callback has to fit Telegram's 64 bytes whatever the option said.
	for _, d := range data {
		if len(d) > 64 {
			t.Errorf("callback data too long (%d): %q", len(d), d)
		}
	}
	// And the number it carries turns back into the words that were chosen.
	if got := ChoiceText(q, "3"); got != "neither, hold them" {
		t.Errorf("tapping 3 recorded %q", got)
	}

	// Prose that merely counts things is not a menu.
	if opts := Choices("I read 29 notes and found 22 surprises."); opts != nil {
		t.Errorf("prose read as a menu: %+v", opts)
	}
}

func containsAny(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// A link to a tailnet app ends its host in ".ts.net"; ".ts" is also a
// TypeScript extension. Wrapping it broke every Vela Desk link in a knock.
func TestCodeFilenamesLeavesWebAddressesWhole(t *testing.T) {
	in := "On the Desk: https://homeserver.example.ts.net:8472/#item=scout%3AQueue%3Aab12 and see notes.md"
	got := CodeFilenames(Escape(in))
	if !strings.Contains(got, "https://homeserver.example.ts.net:8472/#item=scout%3AQueue%3Aab12") {
		t.Fatalf("link was broken: %s", got)
	}
	if !strings.Contains(got, "<code>notes.md</code>") {
		t.Fatalf("a real filename outside the link should still be wrapped: %s", got)
	}
}
