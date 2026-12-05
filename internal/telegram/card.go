package telegram

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Callback data is capped at 64 bytes by Telegram, so the verbs are short:
//
//	j:ID        open the job card
//	f:ID        list its files
//	fs:ID:n     send file n
//	a:ID:text   answer with text
//	d:ID        show what changed
//	x:ID        stop the job
//	b           back to the board
const (
	VerbOpen   = "j"
	VerbFiles  = "f"
	VerbSend   = "fs"
	VerbAnswer = "a"
	VerbDiff   = "d"
	VerbStop   = "x"
	VerbBoard  = "b"
	// VerbStart accepts work the agent offered in conversation. The data is
	// the line that offered it, because a callback carries 64 bytes and a
	// brief does not fit in one.
	VerbStart = "go"
)

// Rows is an inline keyboard: a list of rows, each a list of buttons.
type Rows [][]Button

// BoardButtons gives one button per job, so the list is tappable rather than
// something to type a number at.
func BoardButtons(ids []string) Rows {
	var rows Rows
	var row []Button
	for i, id := range ids {
		row = append(row, Button{Label: strconv.Itoa(i + 1), Data: VerbOpen + ":" + id})
		if len(row) == 5 { // five across fits a phone without wrapping oddly
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return rows
}

// Card is one job, opened.
type Card struct {
	ID      string
	Agent   string
	AgentID string
	Title   string
	Status  string
	Asking  string
	Brief   string // what the job was told to do
	Last    string // the last thing the agent said
	LastBy  string // the code of whatever wrote Last, when it was a failure note
	Steps   int
	Files   int
	Round   int
	Spent   float64
	// Closed is when somebody finished with it, if they have.
	Closed string
	// AgentPaused so the button says what tapping it will do. A toggle whose
	// label never changes is one you cannot tell the state of.
	AgentPaused bool
	// GateStep is the step waiting for approval, if one is. A gate is not a
	// question: answering it with words must not be mistaken for a yes.
	GateStep string
	// Options are the answers the agent actually listed, and PickMany says
	// several of them can be chosen together.
	//
	// Fields on the card, not something read back out of Asking. The card had
	// neither, so it scraped the question and found nothing whenever an agent
	// followed its own instructions: the prompt says put the choices in
	// "options", never number them yourself, and never write them into the
	// question as prose. A bot that obeyed got no answer buttons on a phone.
	Options  []string
	PickMany bool
}

func (c Card) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s <b>%s</b> — %s\n<code>%s</code>  <i>%s</i>",
		icon[c.Status], Escape(c.Agent), Escape(c.Title), c.ID, Escape(c.Status))
	if c.AgentPaused {
		b.WriteString("  <i>· agent paused</i>")
	}
	if c.Closed != "" {
		fmt.Fprintf(&b, "  <i>· closed %s</i>", Escape(c.Closed))
	}
	if c.Steps > 0 {
		fmt.Fprintf(&b, " · %d step(s)", c.Steps)
	}
	if c.Round > 0 {
		fmt.Fprintf(&b, " · round %d", c.Round)
	}
	if c.Spent > 0 {
		fmt.Fprintf(&b, " · $%.2f", c.Spent)
	}
	b.WriteString("\n")

	// The brief first: on a job that has not started, it is the only thing
	// worth showing, and "Last: <commit hash>" told nobody anything.
	if c.Brief != "" {
		fmt.Fprintf(&b, "\n<b>Brief:</b> %s\n", CodeFilenames(Escape(trim(c.Brief, 400))))
	}
	if c.Last != "" {
		fmt.Fprintf(&b, "\n<b>Last:</b> %s\n", CodeFilenames(Escape(trim(noteWith(c.Last, c.LastBy, c.Status), 400))))
	}
	if c.GateStep != "" {
		fmt.Fprintf(&b, "\n<b>⚠ Waiting on your approval — step %s</b>\n%s\n",
			Escape(c.GateStep), CodeFilenames(Escape(trim(c.Asking, 900))))
	} else if c.Asking != "" {
		fmt.Fprintf(&b, "\n<b>Asking:</b>\n%s\n", CodeFilenames(Escape(Bulletise(trim(c.Asking, 900)))))
		if c.PickMany {
			fmt.Fprintf(&b, "\n%s\n", PickManyText(c.Options))
		}
	}
	if c.Files > 0 {
		fmt.Fprintf(&b, "\n<i>%d file(s)</i>\n", c.Files)
	}
	return strings.TrimRight(b.String(), "\n")
}

// A stated choice looks like "1, 2 or 3" or "1 or 2" or "1/2/3". Requiring the
// "or" matters: prose is full of numbers joined by "and" - "posts 1, 2, 4, 5, 7
// and 8" is a sentence, not a menu, and turning it into buttons would offer
// answers nobody meant.
var choiceList = regexp.MustCompile(`\b[1-9](?:\s*[,/]\s*[1-9])*\s*(?:or|/)\s*[1-9]\b`)

// A line that begins "1." or "2)" is an option whichever way it is worded.
var optionLine = regexp.MustCompile(`(?m)^\s*([1-9])[.)]\s`)

var digit = regexp.MustCompile(`[1-9]`)

// OfferedAnswers pulls out the answers an agent already listed, so they become
// buttons rather than something to type back at it.
func OfferedAnswers(question string) []string {
	// Break an inline list onto lines first. An agent that writes
	// "1) leave it 2) publish 3) delete" in one sentence is offering a choice
	// just as much as one that uses separate lines, and a restricted choice
	// should always arrive as buttons.
	question = Bulletise(question)
	seen := map[string]bool{}
	if span := choiceList.FindString(question); span != "" {
		for _, d := range digit.FindAllString(span, -1) {
			seen[d] = true
		}
	}
	for _, m := range optionLine.FindAllStringSubmatch(question, -1) {
		seen[m[1]] = true
	}
	var out []string
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	if len(out) > 6 {
		return nil // that many is prose, not a menu
	}
	return out
}

// Buttons for a card: the answers it offered, then the things you always want.
func (c Card) Buttons() Rows {
	var rows Rows
	// A gate takes precedence over anything else on the card: there is exactly
	// one decision to make, and it is not a free-text one.
	if c.GateStep != "" {
		return Rows{
			{{Label: "✓ Approve", Data: VerbApprove + ":" + c.ID + ":" + c.GateStep},
				{Label: "✕ Refuse", Data: VerbReject + ":" + c.ID},
				{Label: "✓ Done, close it", Data: VerbClose + ":" + c.ID}},
			{{Label: "📄 Files", Data: VerbFiles + ":" + c.ID},
				{Label: "± Changes", Data: VerbDiff + ":" + c.ID},
				{Label: "← Jobs", Data: VerbBoard}},
		}
	}
	if c.Asking != "" {
		// The options in their own words, one per row: a phone is narrow, and
		// three long labels side by side truncate to nothing. The callback
		// still carries the number - Telegram allows 64 bytes of data, and an
		// option can be a sentence - and the number is turned back into the
		// words when it is tapped.
		//
		// The agent's own list first, the same precedence the viewer's job
		// payload already uses. A question must not have different answers
		// depending on which surface somebody opens it in.
		//
		// A pick-several question gets no buttons at all: one tap would decide
		// and the rest be thrown away, so Render numbers them for a typed reply.
		switch {
		case len(c.Options) > 0 && c.PickMany:
			// Nothing here. The numbered list is in the message.
		case len(c.Options) > 0:
			rows = append(rows, AnswerButtons(c.ID, c.Options)...)
		default:
			rows = append(rows, c.scrapedAnswers()...)
		}
		rows = append(rows, []Button{
			{Label: "✓ Go ahead", Data: VerbAnswer + ":" + c.ID + ":yes, go ahead"},
			{Label: "✕ Stop", Data: VerbStop + ":" + c.ID},
		})
	}
	return c.afterAnswering(rows)
}

// scrapedAnswers is the shim for an agent that wrote its choices as prose despite
// being told not to. It is a fallback, never the path to extend: the structured
// list is the supported way and the only one both surfaces agree on.
func (c Card) scrapedAnswers() Rows {
	var rows Rows
	{
		if opts := Choices(c.Asking); len(opts) > 0 {
			for _, o := range opts {
				rows = append(rows, []Button{{Label: o.Label(), Data: VerbAnswer + ":" + c.ID + ":" + o.N}})
			}
		} else if opts := OfferedAnswers(c.Asking); len(opts) > 0 {
			var row []Button
			for _, o := range opts {
				row = append(row, Button{Label: o, Data: VerbAnswer + ":" + c.ID + ":" + o})
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// afterAnswering is everything on a card that is not answering it.
func (c Card) afterAnswering(rows Rows) Rows {
	// A running job must be stoppable. Offering Stop only when it happens to be
	// asking means a job that is working has no way out short of the CLI.
	if c.Asking == "" && c.GateStep == "" && live(c.Status) {
		rows = append(rows, []Button{
			{Label: "✕ Stop this job", Data: VerbStop + ":" + c.ID}})
	}
	// Close is offered on any open job, not only a finished one. "I am done
	// with this" is a legitimate answer to a question - a post that is already
	// live does not need Stop, it needs putting away - and having only Stop
	// there makes ending a job look like abandoning it.
	if c.Closed == "" {
		rows = append(rows, []Button{
			{Label: "✓ Close job", Data: VerbClose + ":" + c.ID}})
	}
	var tools []Button
	if c.Files > 0 {
		tools = append(tools, Button{Label: "📄 Files", Data: VerbFiles + ":" + c.ID})
	}
	if c.Steps > 0 {
		tools = append(tools, Button{Label: "± Changes", Data: VerbDiff + ":" + c.ID})
	}
	tools = append(tools, Button{Label: "$ Spend", Data: VerbSpend})
	tools = append(tools, Button{Label: "← Jobs", Data: VerbBoard})
	rows = append(rows, tools)
	return append(rows, c.MoreButtons()...)
}

// FileButtons makes each file tappable.
func FileButtons(id string, files []string) Rows {
	var rows Rows
	var row []Button
	for i, f := range files {
		label := trim(f, 18)
		row = append(row, Button{Label: label, Data: fmt.Sprintf("%s:%s:%d", VerbSend, id, i+1)})
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	rows = append(rows, []Button{{Label: "← Job", Data: VerbOpen + ":" + id}})
	return rows
}

// Extra verbs for the things you would otherwise get up and do at a desk.
const (
	VerbWhy   = "w"  // the story so far, not just the last line
	VerbLater = "l"  // snooze
	VerbEdit  = "e"  // notes without approving
	VerbSkip  = "sk" // stop asking, finish it
	VerbAgain = "r"  // run it again
	VerbPause = "p"  // pause this agent
	VerbSpend = "$"  // the usage bar
)

// Finished mirrors the store: a job that has stopped running, however it ended.
func Finished(status string) bool {
	switch status {
	case "done", "failed", "cancelled":
		return true
	}
	return false
}

// live says the job is still going, so stopping it means something.
func live(status string) bool {
	switch status {
	case "running", "waiting", "waiting on you", "paused":
		return true
	}
	return false
}

// MoreButtons are the second row of a card: everything that is not answering.
func (c Card) MoreButtons() Rows {
	var rows Rows
	if c.Asking != "" {
		rows = append(rows, []Button{
			{Label: "⏰ Later", Data: VerbLater + ":" + c.ID},
			{Label: "✎ Note", Data: VerbEdit + ":" + c.ID},
			{Label: "⏭ Skip gates", Data: VerbSkip + ":" + c.ID},
		})
	}
	row := []Button{{Label: "🔍 Why", Data: VerbWhy + ":" + c.ID}}
	if c.Status == "done" || c.Status == "failed" || c.Status == "cancelled" {
		row = append(row, Button{Label: "🔁 Again", Data: VerbAgain + ":" + c.ID})
	}
	if c.AgentPaused {
		row = append(row, Button{Label: "▶ Resume agent", Data: VerbPause + ":" + c.AgentID})
	} else {
		row = append(row, Button{Label: "⏸ Pause agent", Data: VerbPause + ":" + c.AgentID})
	}
	rows = append(rows, row)
	return rows
}
