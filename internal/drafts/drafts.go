// Package drafts is how a bot that drafts email says what it did.
//
// Dale, 2026-10-07: "when the bot drafts replies it should give us a link to the
// drafts and a list of what it decided and why (short links to the emails)", for
// every bot that drafts email, in Telegram and in KnockBot both. A bot lists each
// email in its step file; the harness keeps them across steps and puts this one
// rendering on the message that says the job finished - and that message is the
// one both surfaces carry. One shape, so no bot gets its own way of reporting.
package drafts

import (
	"fmt"
	"strings"
)

// Draft is one email a bot dealt with: who it was to or from, what it decided -
// drafted, skipped, escalated, closed - and why, with a link to the draft or to
// the message it decided about.
type Draft struct {
	To       string `json:"to"`
	Decision string `json:"decision"`
	Why      string `json:"why,omitempty"`
	Link     string `json:"link,omitempty"`
}

// Report renders the drafts as markdown: a link to the drafts folder, then one
// line per email. Empty when the job touched no email.
func Report(folder string, ds []Draft) string {
	if len(ds) == 0 && folder == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("**Drafts**")
	if folder != "" {
		fmt.Fprintf(&b, " · [open the drafts](%s)", folder)
	}
	for _, d := range ds {
		fmt.Fprintf(&b, "\n- **%s** - %s", strings.TrimSpace(d.To), strings.TrimSpace(d.Decision))
		if why := strings.TrimSpace(d.Why); why != "" {
			fmt.Fprintf(&b, ": %s", why)
		}
		if d.Link != "" {
			fmt.Fprintf(&b, " · [email](%s)", d.Link)
		}
	}
	return b.String()
}
