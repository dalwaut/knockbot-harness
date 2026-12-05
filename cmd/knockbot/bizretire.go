package main

import "strings"

// retired are the description fields that no longer exist as questions, with the
// heading each one's text gets when it is folded into notes.
//
// Four of a business's six description fields reached no bot's prompt and no
// mechanism: `grep Profile internal/runner/` returned nothing. Dale settled on
// 2026-10-05 that notes and website stay, as owner-facing boxes nothing needs, and
// that these four go. See docs/00-STANDARDS.md section 5 for the rule that came out
// of it: a field is either for a bot, wired into a prompt in the same change, or
// for the owner and read by a screen and nothing else, and it says which it is.
var retired = []struct {
	Label string
	Get   func(*bizProfile) *string
}{
	{"What it is", func(p *bizProfile) *string { return &p.About }},
	{"What it offers", func(p *bizProfile) *string { return &p.Offers }},
	{"Who it is for", func(p *bizProfile) *string { return &p.Audience }},
	{"How it sounds", func(p *bizProfile) *string { return &p.Voice }},
}

// retireOldProfileFields moves anything typed into a retired field into notes, and
// empties it.
//
// Deleting the fields outright would have dropped whatever was in them on the next
// save of that business, which is somebody's writing thrown away to tidy a screen.
// Boxwood's "about" had text in it. So the text is kept, under the heading the
// field used to carry, in the one description field that stays.
//
// Called from loadTG, which is every read, so it has to be safe to run constantly:
// after the first pass the retired fields are empty and it does nothing.
func (b *business) retireOldProfileFields() {
	if b == nil || b.Profile == nil {
		return
	}
	var folded []string
	for _, r := range retired {
		at := r.Get(b.Profile)
		if text := strings.TrimSpace(*at); text != "" {
			folded = append(folded, r.Label+": "+text)
			*at = ""
		}
	}
	if len(folded) == 0 {
		return
	}
	// Appended rather than prepended: what the owner wrote in notes is what they
	// meant the bots to know, and it stays at the top.
	notes := strings.TrimSpace(b.Profile.Notes)
	if notes != "" {
		notes += "\n\n"
	}
	b.Profile.Notes = notes + strings.Join(folded, "\n")
}
