package telegram

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// taskID finds a job id in a message, which is how a typed reply is matched
// back to the job that asked. It is in every knock for exactly this reason.
var taskID = regexp.MustCompile(`\bt\d{4,}\b`)

func TaskIn(text string) string { return taskID.FindString(text) }

// Knock is one message to a person about one job.
type Knock struct {
	TaskID string
	Agent  string
	Title  string
	Body   string
	Asking bool // a question, rather than news
	// Verbatim says the body is already exactly what has to arrive, and the
	// only change allowed to it is HTML escaping. Set for a command task,
	// whose body is a command's stdout byte for byte.
	//
	// This whole feature exists because a model asked to reproduce a fixed
	// string paraphrased it three times running, once silently dropping a
	// URL. The prose pipeline below would do the same thing by hand:
	// Bulletise reflows two inline "N)" runs onto their own lines,
	// CodeFilenames wraps anything ending .jpg/.png/.gif/.pdf in a <code>
	// span - which splits a URL like .../2025/10/harbor-photo.jpg and kills
	// its auto-link - and TrimSpace eats leading whitespace. All three are
	// right for something an agent wrote in prose and wrong for a payload.
	Verbatim bool
}

// optionRun finds a numbered option written inline - " 3) " or " 3. " - so a
// list an agent wrote as a paragraph can be broken onto separate lines. Reading
// twelve options in one block on a phone is the difference between choosing and
// giving up.
var optionRun = regexp.MustCompile(`\s+(\d{1,2})\)\s+`)

// Bulletise puts each numbered option on its own line. Two is enough - the same
// number the desk treats as a choice, so a question does not arrive as buttons
// in one window and a paragraph in the other.
func Bulletise(text string) string {
	if len(optionRun.FindAllString(text, -1)) < 2 {
		return text
	}
	out := optionRun.ReplaceAllString(text, "\n$1) ")
	return strings.TrimSpace(out)
}

// Telegram turns anything shaped like a hostname into a link, and a filename
// is exactly that shape: post-2-draft.md becomes https://post-2-draft.md, which
// goes nowhere. Wrapping them in a code span keeps them identifiable and stops
// the link - Telegram does not linkify inside <code>.
//
// Applied AFTER escaping, because it adds tags of its own.
var filenameish = regexp.MustCompile(
	`\b[\w][\w.-]*\.(?:md|json|txt|csv|ya?ml|sql|sh|go|py|js|ts|tsx|html|css|toml|ini|log|png|jpe?g|gif|pdf|zip|env)\b`)

// webAddress is a link already written out. Its host can end in something
// that looks like a file extension (homeserver.example.ts.net), and
// wrapping that piece in <code> breaks the link in two.
var webAddress = regexp.MustCompile(`https?://[^\s<>"']+`)

// wrapNames wraps filenames in a code span everywhere except inside a web address.
func wrapNames(s string) string {
	var out strings.Builder
	last := 0
	for _, m := range webAddress.FindAllStringIndex(s, -1) {
		out.WriteString(filenameish.ReplaceAllString(s[last:m[0]], "<code>$0</code>"))
		out.WriteString(s[m[0]:m[1]])
		last = m[1]
	}
	out.WriteString(filenameish.ReplaceAllString(s[last:], "<code>$0</code>"))
	return out.String()
}

// CodeFilenames wraps filenames in a code span. Text already inside <code> or
// <pre> is left alone - it is not linkified there anyway, and nesting the tags
// would break the message.
func CodeFilenames(escaped string) string {
	var out strings.Builder
	rest := escaped
	for {
		open := indexAny(rest, "<code>", "<pre>")
		if open < 0 {
			out.WriteString(wrapNames(rest))
			return out.String()
		}
		out.WriteString(wrapNames(rest[:open]))
		closeTag := "</code>"
		if strings.HasPrefix(rest[open:], "<pre>") {
			closeTag = "</pre>"
		}
		end := strings.Index(rest[open:], closeTag)
		if end < 0 {
			out.WriteString(rest[open:])
			return out.String()
		}
		end += open + len(closeTag)
		out.WriteString(rest[open:end])
		rest = rest[end:]
	}
}

func indexAny(s string, needles ...string) int {
	best := -1
	for _, n := range needles {
		if i := strings.Index(s, n); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

// Format builds the message. The job id is always present and always visible:
// it is what a typed reply is matched on, and a knock without it is one nobody
// can answer.
//
// Format is also the authority on how long a knock may be. It used to compose
// freely and leave SendRows to slice the result at 3900 bytes, which was wrong
// twice over: Escape expands & to five bytes and </> to four, so a 3500-byte
// body of ampersand-dense event text formats to 4428 and loses 528 of them -
// including the notice declaring the earlier cut, which sits at the end of the
// body. The message then arrived silently truncated, which is the one thing a
// declared cap is supposed to stop. And a raw byte slice can land inside an
// &amp; or inside a <code> tag, which Telegram answers with a 400: the knock
// then never arrives at all.
//
// So the cut is made here, on the body, before any of it is escaped or tagged,
// and the notice is re-appended after it so it always survives.
func (k Knock) Format() string {
	msg := k.compose(k.Body)
	if len(msg) <= SendLimit {
		return msg
	}
	// Whatever cut the sender already declared is absorbed rather than
	// repeated: the count in the notice is always bytes missing from the
	// original, not bytes this layer happened to remove.
	body, already := splitCutNotice(k.Body)
	fits := func(n int) bool {
		kept := trimToRune(body, n)
		return len(k.compose(kept+CutNotice(already+len(body)-len(kept)))) <= SendLimit
	}
	lo, hi := 0, len(body)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	kept := trimToRune(body, lo)
	// If even an empty body does not fit, the header alone is over the limit
	// and SendRows' backstop deals with it. Nothing sensible can be cut here.
	return k.compose(kept + CutNotice(already+len(body)-len(kept)))
}

// compose is Format without the length decision, so the cut can be measured
// against the real formatted bytes rather than against a guess at them.
func (k Knock) compose(body string) string {
	head := "🚪 <b>" + Escape(k.Agent) + "</b>"
	if k.Asking {
		head += " needs you"
	}
	return fmt.Sprintf("%s\n<code>%s</code> — %s\n\n%s",
		head, k.TaskID, CodeFilenames(Escape(k.Title)), k.bodyHTML(body))
}

// bodyHTML is the one place that decides how much a body may be changed.
func (k Knock) bodyHTML(body string) string {
	if k.Verbatim {
		// Escaping and nothing else. See Knock.Verbatim.
		return Escape(body)
	}
	// Links and bold as well: the drafts report puts a short link on every email,
	// and escaping alone delivered "[email](https://...)" as those characters.
	// After escaping, with the same patterns RichText uses.
	out := CodeFilenames(Escape(Bulletise(strings.TrimSpace(body))))
	out = mdLink.ReplaceAllString(out, `<a href="$2">$1</a>`)
	return bold.ReplaceAllString(out, "<b>$1</b>")
}

// CutNotice is how a cut is declared: bytes, counted from the original, and
// named as bytes rather than characters because that is what was counted.
//
// The runner writes one of these when a command's output is over its own cap,
// and Format writes one when the formatted message is still too long. One
// shape, so the outer layer can recognise the inner layer's notice and absorb
// its count instead of leaving two notices that each understate the loss.
func CutNotice(dropped int) string {
	return fmt.Sprintf("\n\n(%d more bytes, in the job's log)", dropped)
}

var cutNoticeAtEnd = regexp.MustCompile(`\n*\((\d+) more bytes[^)\n]*\)\s*$`)

// splitCutNotice takes a trailing cut notice off a body and returns what it
// declared, so a second cut can add to that count rather than replace it.
func splitCutNotice(body string) (string, int) {
	m := cutNoticeAtEnd.FindStringSubmatchIndex(body)
	if m == nil {
		return body, 0
	}
	n, err := strconv.Atoi(body[m[2]:m[3]])
	if err != nil {
		return body, 0
	}
	return body[:m[0]], n
}

// trimToRune cuts s to at most n bytes without splitting a rune. A byte-index
// slice that lands mid-rune leaves a dangling byte that json.Marshal turns
// into U+FFFD on the wire - invisible here, wrong in the message.
func trimToRune(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.ValidString(s[:n]) {
		n--
	}
	return s[:n]
}

// Buttons for a question: the two answers worth one tap. Anything else is a
// typed reply, because a job that can be finished by tapping a guess is a job
// nobody read.
func (k Knock) Buttons() []Button {
	if !k.Asking {
		return nil
	}
	return []Button{
		{Label: "✓ Go ahead", Data: "ans:" + k.TaskID + ":yes, go ahead"},
		{Label: "✕ Stop this job", Data: "stop:" + k.TaskID},
	}
}

// Acks are the short confirmations after an answer. Varied on purpose: the
// same eight words every time reads like a machine ticking a box, and a tool
// you talk to all day should not sound like one.
var acks = []string{
	"Got it — passing that to %s.",
	"Right, %s is back on it.",
	"Noted. %s is picking it up.",
	"Passed along — %s has it.",
	"Understood, %s is on it now.",
	"That's gone through to %s.",
	"Okay — %s takes it from here.",
	"Sent. %s is working again.",
}

// Ack picks one. Not random-for-the-sake-of-it: it varies by job so the same
// job does not repeat itself twice in a row.
func Ack(agent, taskID string) string {
	var sum int
	for _, c := range taskID {
		sum += int(c)
	}
	sum += int(time.Now().Unix() / 7)
	return fmt.Sprintf(acks[sum%len(acks)], agent)
}

// ParseTap reads what a tapped button means.
func ParseTap(data string) (action, task, answer string) {
	parts := strings.SplitN(data, ":", 3)
	if len(parts) < 2 {
		return "", "", ""
	}
	if len(parts) == 3 {
		return parts[0], parts[1], parts[2]
	}
	return parts[0], parts[1], ""
}
