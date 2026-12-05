package telegram

import (
	"fmt"
	"sort"
	"strings"
)

// Job is one line on the board, in the terms a person cares about.
type Job struct {
	ID     string
	Status string
	Agent  string
	Title  string
	Asking string
	Steps  int
	Note   string
	// NoteBy is the code of whatever wrote Note, shown after it so a stopped
	// job on the board says which part of the harness stopped it.
	NoteBy string
	// AgentPaused explains a job that is queued and going nowhere. "Queued"
	// with no reason reads as "any moment now", which is how a paused agent
	// goes unnoticed for an hour.
	AgentPaused bool
}

// Board is the numbered list. The numbers are the point: "2" is answerable on
// a phone, "t0017" is four characters of typo risk and no easier to read.
type Board struct {
	Jobs []Job
}

// order puts what needs you first, then what is moving, then what is idle.
// Everything finished is left off - a board you have to scroll is a board
// nobody reads on a phone.
var order = map[string]int{
	"waiting on you": 0,
	"done":           1,
	"failed":         2,
	"running":        3,
	"waiting":        4,
	"paused":         5,
	"cancelled":      6,
}

var icon = map[string]string{
	"waiting on you": "🚪",
	"done":           "✓",
	"failed":         "✕",
	"cancelled":      "–",
	"running":        "⚙️",
	"waiting":        "•",
	"paused":         "⏸",
}

// Render returns the message, and the id each number refers to.
func (b Board) Render() (string, []string) {
	live := make([]Job, 0, len(b.Jobs))
	for _, j := range b.Jobs {
		if _, ok := order[j.Status]; ok {
			live = append(live, j)
		}
	}
	if len(live) == 0 {
		return "Nothing running, nothing waiting, nothing to read.", nil
	}
	sort.SliceStable(live, func(i, j int) bool {
		return order[live[i].Status] < order[live[j].Status]
	})

	var out strings.Builder
	ids := make([]string, 0, len(live))
	needsYou := 0
	for i, j := range live {
		n := i + 1
		ids = append(ids, j.ID)
		fmt.Fprintf(&out, "<b>%d.</b> %s %s — %s\n", n, icon[j.Status],
			Escape(j.Agent), Escape(trim(j.Title, 48)))
		switch j.Status {
		case "waiting on you":
			needsYou++
			fmt.Fprintf(&out, "     <i>%s</i>\n", Escape(trim(j.Asking, 110)))
		case "running":
			fmt.Fprintf(&out, "     <i>working, step %d</i>\n", j.Steps)
		case "done":
			fmt.Fprintf(&out, "     <i>finished — read it and close it</i>\n")
		case "failed":
			fmt.Fprintf(&out, "     <i>stopped: %s</i>\n", Escape(trim(noteWith(j.Note, j.NoteBy, j.Status), 90)))
		case "cancelled":
			fmt.Fprintf(&out, "     <i>cancelled</i>\n")
		case "paused":
			fmt.Fprintf(&out, "     <i>paused</i>\n")
		default:
			if j.AgentPaused {
				fmt.Fprintf(&out, "     <i>queued — %s is paused</i>\n", Escape(j.Agent))
			} else {
				fmt.Fprintf(&out, "     <i>queued</i>\n")
			}
		}
	}

	if needsYou == 1 {
		out.WriteString("\n<i>Answer with</i> <code>1 your answer</code>")
	} else if needsYou > 1 {
		fmt.Fprintf(&out, "\n<i>%d need you. Answer with</i> <code>2 your answer</code>", needsYou)
	}
	out.WriteString("\n<i>Files:</i> <code>files 1</code>")
	return strings.TrimRight(out.String(), "\n"), ids
}

// noteWith puts the writer's code after the note it wrote, so a note read on
// its own says where it came from. An empty code leaves the note untouched
// rather than trailing an empty bracket: older jobs stored before the codes
// existed have a note and no writer, and they still have to read cleanly.
// noteWith appends the code that wrote a note, when the code is worth reading.
//
// Only when the job did not succeed. The code exists so a failure names the thing that
// wrote it, which is what "stamp the writer" bought; on a job that finished it is noise
// shaped like a fault.
//
// Sentry's nightly watch ended `done` twenty-two times running and every one of them read
// "<summary> (max-steps-done)", because the code set on a normal successful finish was
// called max-steps-done. A working routine reported a failure-shaped line every night, and
// from the outside that is what it was. LastBy's own documentation always said it was the
// code "when it was a failure note"; the display did not honour it.
func noteWith(note, by, status string) string {
	if note == "" || by == "" || !worthACode(status) {
		return note
	}
	return note + " (" + by + ")"
}

// worthACode says whether a note's writer is worth naming: a job that stopped badly. A job
// that finished, is running or is waiting is not reporting a fault.
func worthACode(status string) bool {
	switch status {
	case "failed", "cancelled", "blocked":
		return true
	}
	return false
}

func trim(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// ParseNumbered reads "2 yes go ahead" or "files 3" - a number first, the rest
// after. Returns 0 when the message does not start with one.
func ParseNumbered(text string) (n int, rest string) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return 0, ""
	}
	if _, err := fmt.Sscanf(fields[0], "%d", &n); err != nil || n < 1 {
		return 0, ""
	}
	return n, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), fields[0]))
}
