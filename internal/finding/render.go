package finding

import (
	"fmt"
	"strings"
)

// Markdown is the finding as it goes into a Review document.
//
// The order is the point. What broke, who paid, what you are being asked, the
// answers. Then, folded away, the evidence and the fix.
//
// Deliberately not a table. The rounds before this were table cells holding three
// hundred words each, which is unreadable however good the content is, and the
// agent that wrote them followed the format it was given faithfully: the shape was
// the fault and not the writing.
//
// And deliberately a fold for the evidence. The file and the line are what somebody
// implementing needs, and putting them in front of the question is what made
// answering a finding mean opening the codebase first.
func (f Finding) Markdown() string {
	var b strings.Builder

	fmt.Fprintf(&b, "### %s\n\n", strings.TrimRight(f.Breaks, "."))
	fmt.Fprintf(&b, "%s\n\n", f.Costs)
	fmt.Fprintf(&b, "**%s**\n\n", f.Choice)

	for i, o := range f.Options {
		mark := " "
		if f.Answer == o {
			mark = "x"
		}
		fmt.Fprintf(&b, "- [%s] %d. %s\n", mark, i+1, o)
	}
	b.WriteString("\n")

	if f.Settled() {
		fmt.Fprintf(&b, "**Answered:** %s\n", f.Answer)
	} else {
		// In these words, because the document this replaces said a blank meant
		// the stated verdict was accepted. Nobody reading this one should be able
		// to mistake silence for a yes.
		b.WriteString("**Not answered.** Nothing happens until somebody picks one.\n")
	}
	fmt.Fprintf(&b, "**How sure:** %s", f.Confidence)
	if f.Ref != "" {
		fmt.Fprintf(&b, " · `%s`", f.Ref)
	}
	b.WriteString("\n\n")

	b.WriteString("> [!note]- Evidence\n")
	for _, line := range strings.Split(f.Evidence, "\n") {
		fmt.Fprintf(&b, "> %s\n", line)
	}
	if strings.TrimSpace(f.Fix) != "" {
		b.WriteString(">\n> **Fix:** ")
		b.WriteString(strings.ReplaceAll(strings.TrimSpace(f.Fix), "\n", "\n> "))
		b.WriteString("\n")
	}
	return b.String()
}
