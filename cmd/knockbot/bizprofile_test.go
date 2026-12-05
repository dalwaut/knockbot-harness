package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

// Only what was filled in is included, under plain headings - and nothing at
// all when nothing was. (Not given to agents today; this is the text they would
// get if it ever is.)
//
// It used to describe a business with "about" and assert that it came back. There
// were six description fields then; four reached no bot's prompt and were retired
// on 2026-10-05, and this is now about the two that stay.
func TestTheDescriptionHoldsOnlyWhatWasFilledIn(t *testing.T) {
	a := folderApp(t)
	if got := a.aboutBusiness("bb"); got != "" {
		t.Errorf("an undescribed business told agents something: %q", got)
	}
	raw, _ := json.Marshal(map[string]string{
		"notes": "Invoices go out on the first.", "website": "boxwood.example"})
	if why := a.setBusinessProfile("bb", string(raw), func(string) {}); why != "" {
		t.Fatal(why)
	}
	got := a.aboutBusiness("bb")
	if !strings.Contains(got, "What every agent here should know: Invoices go out on the first.") {
		t.Errorf("the notes were not told: %q", got)
	}
	if !strings.Contains(got, "Website: https://boxwood.example") {
		t.Errorf("the website was not made a link: %q", got)
	}

	// And an empty one is in neither the text nor the viewer's payload.
	blank, _ := json.Marshal(map[string]string{"notes": "  ", "website": "boxwood.example"})
	if why := a.setBusinessProfile("bb", string(blank), func(string) {}); why != "" {
		t.Fatal(why)
	}
	if got := a.aboutBusiness("bb"); strings.Contains(got, "What every agent here should know") {
		t.Errorf("an empty field was told anyway: %q", got)
	}
	if _, ok := a.businessNamed("bb").profileMap()["notes"]; ok {
		t.Error("an empty field is in the viewer's payload")
	}
}

func tinyPNG(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// A logo is an image and nothing else. An SVG is a document that can carry
// script, and it would run on the viewer's own address.
func TestALogoIsAnImageAndOnlyAnImage(t *testing.T) {
	a := folderApp(t)
	up := func(data string) string {
		raw, _ := json.Marshal(map[string]string{"data": data})
		return a.setBusinessLogo("bb", string(raw), func(string) {})
	}
	svg := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	if why := up(svg); !strings.Contains(why, "PNG, JPEG") {
		t.Errorf("an SVG was accepted as a logo: %q", why)
	}
	if why := up(tinyPNG(t)); why != "" {
		t.Fatal(why)
	}
	body, ct, ok := a.serveLogo("bb")
	if !ok || ct != "image/png" || len(body) == 0 {
		t.Errorf("the logo is not served: ok=%v ct=%q", ok, ct)
	}
	look := a.businessNamed("bb").lookMap()
	if look["kind"] != "logo" || !strings.HasPrefix(look["logo"], "/api/logo/bb?v=") {
		t.Errorf("the look does not point at the logo: %v", look)
	}
	// Switching to a monogram keeps the logo on record, so switching back works.
	if why := a.setBusinessLook("bb", `{"kind":"monogram","letters":"bb","colour":"#35c48f"}`, func(string) {}); why != "" {
		t.Fatal(why)
	}
	if got := a.businessNamed("bb").lookMap(); got["letters"] != "BB" {
		t.Errorf("monogram not recorded: %v", got)
	}
	if why := a.setBusinessLook("bb", `{"kind":"logo"}`, func(string) {}); why != "" {
		t.Errorf("could not switch back to the logo: %q", why)
	}
	if why := a.setBusinessLook("bb", `{"kind":"monogram","letters":"TOOLONG","colour":"#35c48f"}`, func(string) {}); why == "" {
		t.Error("a seven-letter monogram was accepted")
	}
	if _, _, ok := a.serveLogo("nobody"); ok {
		t.Error("a logo was served for a business that does not exist")
	}
}
