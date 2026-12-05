package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A business, described.
//
// Until now a business was an id, a label and a Telegram bot. It can now be
// described - every part optional - and what is filled in is shown where it
// helps: the business page and each of its agents' pages. What is left empty is
// shown nowhere.
//
// Display only, and deliberately (Dale, 2026-09-16: "agents are working good as
// is and there is no need to crowd context if not called for or needed", and again
// 2026-10-05: they are meant to do nothing, nothing needs them). aboutBusiness
// still builds the text, so telling agents is one line in serve if it is ever
// wanted - but it is owner-facing until somebody asks for that, which is a kind of
// field rather than an oversight. docs/00-STANDARDS.md section 5.

// The two description fields a business is asked for.
//
// There were six. Four of them reached no bot's prompt and no mechanism, and are
// retired: see bizretire.go, which keeps what was typed in them. These two stay as
// owner-facing boxes that nothing needs, settled 2026-10-05. docs/00-STANDARDS.md
// section 5 has the rule about which kind a field is.
var profileFields = []struct{ Key, Label string }{
	{"website", "Website"},
	{"notes", "What every agent here should know"},
}

func (b *business) profileMap() map[string]string {
	if b.Profile == nil {
		return nil
	}
	m := map[string]string{
		"website": b.Profile.Website, "notes": b.Profile.Notes,
	}
	for k, v := range m {
		if strings.TrimSpace(v) == "" {
			delete(m, k)
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func (b *business) lookMap() map[string]string {
	if b.Look == nil || (b.Look.Kind == "" && b.Look.Logo == "") {
		return nil
	}
	m := map[string]string{"kind": b.Look.Kind, "colour": b.Look.Colour, "letters": b.Look.Letters}
	if b.Look.Logo != "" {
		// Said even when a monogram is showing, so choosing "a logo" again uses
		// the one already uploaded instead of asking for it twice.
		m["has_logo"] = "1"
	}
	if b.Look.Kind == "logo" && b.Look.Logo != "" {
		// A version on the end, so a new logo is fetched rather than the old one
		// coming back out of the browser's cache.
		m["logo"] = "/api/logo/" + b.Name + "?v=" + b.Look.Logo
	}
	return m
}

// About is what an agent is told about the business it works for. Only what
// was filled in, under plain headings.
func (a *app) aboutBusiness(name string) string {
	biz := a.businessNamed(name)
	if biz == nil {
		return ""
	}
	m := biz.profileMap()
	if len(m) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\nThe business you work for: %s\n", firstNonEmpty(biz.Label, biz.Name))
	for _, f := range profileFields {
		if v := m[f.Key]; v != "" {
			fmt.Fprintf(&b, "%s: %s\n", f.Label, v)
		}
	}
	return b.String()
}

func (a *app) setBusinessProfile(name, raw string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	var in bizProfile
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	// A retired field posted by anything still sending one is dropped, not stored
	// and not folded into notes.
	//
	// retireOldProfileFields rescues text that was already on disk, which is a
	// one-off for writing somebody did before the fields went away. Letting a new
	// write through it would launder the old form back in under a heading, which is
	// the opposite of retiring it. Trimming the questions and the payload while
	// leaving this accepting them is the two-places trap with the halves facing
	// opposite ways.
	for _, v := range []*string{&in.About, &in.Offers, &in.Audience, &in.Voice} {
		*v = ""
	}
	for _, v := range []*string{&in.Website, &in.Notes} {
		*v = strings.TrimSpace(*v)
		if utf8.RuneCountInString(*v) > 4000 {
			return "keep each part under 4,000 characters - it is told to every agent on every step"
		}
	}
	if in.Website != "" && !strings.Contains(in.Website, "://") {
		in.Website = "https://" + in.Website
	}
	if err := a.updateBusiness(name, func(b *business) { b.Profile = &in }); err != nil {
		return err.Error()
	}
	log("*** " + name + " described from the viewer")
	return ""
}

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (a *app) setBusinessLook(name, raw string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	var in bizLook
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	switch in.Kind {
	case "":
	case "monogram":
		in.Letters = strings.ToUpper(strings.TrimSpace(in.Letters))
		if n := utf8.RuneCountInString(in.Letters); n == 0 || n > 3 {
			return "a monogram is one to three letters"
		}
		if !hexColour.MatchString(in.Colour) {
			return "pick a colour for it"
		}
	case "logo":
		if in.Logo == "" {
			// Switching back to a logo already uploaded keeps it.
			if biz := a.businessNamed(name); biz.Look != nil {
				in.Logo = biz.Look.Logo
			}
		}
		if in.Logo == "" {
			return "upload a logo first"
		}
	default:
		return "that is not a kind of look"
	}
	if err := a.updateBusiness(name, func(b *business) {
		keep := ""
		if b.Look != nil {
			keep = b.Look.Logo
		}
		if in.Logo == "" {
			in.Logo = keep // a logo stays on disk and on record when you switch away from it
		}
		b.Look = &in
	}); err != nil {
		return err.Error()
	}
	log("*** " + name + " look set to " + firstNonEmpty(in.Kind, "its own mark"))
	return ""
}

// Only raster images. An SVG is a document that can carry script, and a logo
// served from the viewer's own address would run it there.
var logoTypes = map[string]string{
	"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp",
}

const logoLimit = 2 << 20

func (a *app) logoPath(name string) string {
	root, err := a.ws.ProjectRoot(name)
	if err != nil {
		return ""
	}
	return filepath.Join(root, ".knockbot")
}

func (a *app) setBusinessLogo(name, raw string, log func(string)) string {
	if a.businessNamed(name) == nil {
		return "no business " + name
	}
	var in struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	body, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(body) == 0 {
		return "that image could not be read"
	}
	if len(body) > logoLimit {
		return "keep a logo under 2 MB"
	}
	ext, ok := logoTypes[http.DetectContentType(body)]
	if !ok {
		return "a logo has to be a PNG, JPEG, GIF or WebP image"
	}
	dir := a.logoPath(name)
	if dir == "" {
		return "could not find the business's folder"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err.Error()
	}
	// Named by what is in it, so the page is never shown yesterday's logo and
	// the same image uploaded twice is the same file.
	sum := sha256.Sum256(body)
	file := fmt.Sprintf("logo-%x.%s", sum[:6], ext)
	if err := os.WriteFile(filepath.Join(dir, file), body, 0o644); err != nil {
		return err.Error()
	}
	if err := a.updateBusiness(name, func(b *business) {
		if b.Look != nil && b.Look.Logo != "" && b.Look.Logo != file {
			_ = os.Remove(filepath.Join(dir, b.Look.Logo))
		}
		colour, letters := "", ""
		if b.Look != nil {
			colour, letters = b.Look.Colour, b.Look.Letters
		}
		b.Look = &bizLook{Kind: "logo", Logo: file, Colour: colour, Letters: letters}
	}); err != nil {
		return err.Error()
	}
	log("*** " + name + " has a new logo")
	return ""
}

// serveLogo answers /api/logo/<business>. The name is looked up rather than
// used as a path, so nothing but a business's own recorded logo is ever served.
func (a *app) serveLogo(name string) ([]byte, string, bool) {
	biz := a.businessNamed(name)
	if biz == nil || biz.Look == nil || biz.Look.Logo == "" {
		return nil, "", false
	}
	body, err := os.ReadFile(filepath.Join(a.logoPath(name), filepath.Base(biz.Look.Logo)))
	if err != nil {
		return nil, "", false
	}
	ct := http.DetectContentType(body)
	if _, ok := logoTypes[ct]; !ok {
		return nil, "", false
	}
	return body, ct, true
}
