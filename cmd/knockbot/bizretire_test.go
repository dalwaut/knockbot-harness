package main

import (
	"strings"
	"testing"
)

// The four retired description fields keep their text, folded into the one field
// that stays.
//
// They reached no bot's prompt, and Dale settled on 2026-10-05 that notes and
// website stay as owner-facing boxes and the rest go. Deleting them from the struct
// alone would drop whatever was typed in them on the next save of that business,
// which is somebody's writing thrown away to tidy a screen.
func TestRetiredProfileFieldsKeepTheirText(t *testing.T) {
	b := &business{Name: "bb", Profile: &bizProfile{
		About:    "A tech blog about real work.",
		Offers:   "Websites and the IT behind them.",
		Audience: "Small businesses in Florida.",
		Voice:    "Dry, and never salesy.",
		Website:  "boxwood.example",
		Notes:    "Invoices go out on the first.",
	}}

	b.retireOldProfileFields()

	if b.Profile.About != "" || b.Profile.Offers != "" ||
		b.Profile.Audience != "" || b.Profile.Voice != "" {
		t.Errorf("a retired field still holds text: %+v", b.Profile)
	}
	for _, kept := range []string{
		"Invoices go out on the first.",
		"A tech blog about real work.",
		"Websites and the IT behind them.",
		"Small businesses in Florida.",
		"Dry, and never salesy.",
	} {
		if !strings.Contains(b.Profile.Notes, kept) {
			t.Errorf("%q was thrown away rather than folded into notes:\n%s", kept, b.Profile.Notes)
		}
	}
	if b.Profile.Website != "boxwood.example" {
		t.Errorf("website was touched: %q", b.Profile.Website)
	}
}

// Running twice does not duplicate anything. loadTG is called on every read, so
// this runs constantly and must be safe to.
func TestRetiringTwiceChangesNothingTheSecondTime(t *testing.T) {
	b := &business{Name: "bb", Profile: &bizProfile{
		About: "A tech blog.", Notes: "Invoices on the first.",
	}}
	b.retireOldProfileFields()
	once := b.Profile.Notes
	b.retireOldProfileFields()
	if b.Profile.Notes != once {
		t.Errorf("a second pass changed it:\n%q\nbecame\n%q", once, b.Profile.Notes)
	}
	if strings.Count(b.Profile.Notes, "A tech blog.") != 1 {
		t.Errorf("the text was folded in twice:\n%s", b.Profile.Notes)
	}
}

// A business that only ever used the fields that stay is left exactly as it was.
func TestABusinessWithNothingRetiredIsUntouched(t *testing.T) {
	b := &business{Name: "bb", Profile: &bizProfile{
		Website: "boxwood.example", Notes: "Invoices on the first.",
	}}
	b.retireOldProfileFields()
	if b.Profile.Notes != "Invoices on the first." {
		t.Errorf("notes were rewritten for nothing: %q", b.Profile.Notes)
	}
}

// And one with no profile at all does not grow one.
func TestNoProfileStaysNoProfile(t *testing.T) {
	b := &business{Name: "bb"}
	b.retireOldProfileFields()
	if b.Profile != nil {
		t.Errorf("an empty business grew a profile: %+v", b.Profile)
	}
}

// Only the two fields that stay are asked for.
func TestOnlyTheKeptFieldsAreAskedFor(t *testing.T) {
	var keys []string
	for _, f := range profileFields {
		keys = append(keys, f.Key)
	}
	if len(keys) != 2 || keys[0] != "website" || keys[1] != "notes" {
		t.Errorf("the profile asks for %v; only website and notes stay", keys)
	}
}

// The write path refuses a retired field too.
//
// Trimming the list of questions and the payload while leaving the setter accepting
// them is the "two places that must agree" trap with the halves facing opposite
// ways: the screen stops asking, and anything still posting the old field keeps
// writing it, so the data comes back after being folded away. The old profile test
// kept passing for exactly this reason.
func TestTheSetterIgnoresRetiredFields(t *testing.T) {
	a := folderApp(t)
	raw := `{"about":"should not land","offers":"nor this","audience":"nor this",
	         "voice":"nor this","website":"boxwood.example","notes":"this should"}`
	if why := a.setBusinessProfile("bb", raw, func(string) {}); why != "" {
		t.Fatal(why)
	}
	biz := a.businessNamed("bb")
	if biz.Profile == nil {
		t.Fatal("nothing was stored")
	}
	for name, got := range map[string]string{
		"about": biz.Profile.About, "offers": biz.Profile.Offers,
		"audience": biz.Profile.Audience, "voice": biz.Profile.Voice,
	} {
		if got != "" {
			t.Errorf("a retired field was written from the viewer: %s = %q", name, got)
		}
	}
	if biz.Profile.Notes != "this should" {
		t.Errorf("notes = %q", biz.Profile.Notes)
	}
	if biz.Profile.Website != "https://boxwood.example" {
		t.Errorf("website = %q", biz.Profile.Website)
	}
}

// And what an agent is told holds only the fields that stay.
func TestWhatAnAgentIsToldHoldsOnlyTheKeptFields(t *testing.T) {
	a := folderApp(t)
	if err := a.updateBusiness("bb", func(b *business) {
		b.Profile = &bizProfile{Notes: "Invoices on the first.", Website: "https://boxwood.example"}
	}); err != nil {
		t.Fatal(err)
	}
	got := a.aboutBusiness("bb")
	if !strings.Contains(got, "Invoices on the first.") {
		t.Errorf("notes are not told: %q", got)
	}
	for _, gone := range []string{"What it is", "What it offers", "Who it is for", "How it sounds"} {
		if strings.Contains(got, gone) {
			t.Errorf("a retired heading is still told: %q in %q", gone, got)
		}
	}
}
