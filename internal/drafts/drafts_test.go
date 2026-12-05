package drafts

import (
	"strings"
	"testing"
)

// Dale, 2026-10-07: "when the bot drafts replies it should give us a link to the
// drafts and a list of what it decided and why (short links to the emails)".
func TestTheReportLinksTheDraftsAndEachDecision(t *testing.T) {
	got := Report("https://mail.google.com/mail/u/0/#drafts", []Draft{
		{To: "Marsha at Capt. Jack's", Decision: "drafted", Why: "renewal due 10-15, quoted the card rate",
			Link: "https://mail.google.com/mail/u/0/#drafts?compose=abc"},
		{To: "Shady Pines Supply", Decision: "skipped", Why: "a vendor selling to Vela",
			Link: "https://mail.google.com/mail/u/0/#inbox/def"},
	})
	for _, want := range []string{
		"[open the drafts](https://mail.google.com/mail/u/0/#drafts)",
		"**Marsha at Capt. Jack's**", "drafted", "renewal due 10-15",
		"[email](https://mail.google.com/mail/u/0/#drafts?compose=abc)",
		"**Shady Pines Supply**", "skipped", "a vendor selling to Vela",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report is missing %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "\n- ") != 2 {
		t.Errorf("want one line per email:\n%s", got)
	}
}

func TestNothingDraftedIsNoReport(t *testing.T) {
	if got := Report("", nil); got != "" {
		t.Errorf("an empty job grew a report: %q", got)
	}
}

func TestAnEmailWithNoLinkStillGetsItsLine(t *testing.T) {
	got := Report("", []Draft{{To: "a visitor", Decision: "escalated", Why: "fee not in Facts"}})
	if !strings.Contains(got, "**a visitor**") || strings.Contains(got, "[email]()") {
		t.Errorf("got %q", got)
	}
}
