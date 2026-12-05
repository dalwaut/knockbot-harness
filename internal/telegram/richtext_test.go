package telegram

import "strings"
import "testing"

// Agents write markdown; Telegram HTML has no idea what an asterisk means, so it
// used to arrive with its stars showing on every knock. These hold the mapping
// down, and in particular hold down the two ways it can go badly: a tag that
// gets escaped after it is made, and text that merely looks like a tag becoming
// one.
func TestRichText(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"bold", "all **done** now", "all <b>done</b> now"},
		{"italic", "it is *probably* fine", "it is <i>probably</i> fine"},
		{"inline code", "run `kb-watch` first", "run <code>kb-watch</code> first"},
		{"a heading becomes a bold line", "## Today", "<b>Today</b>"},
		{"a dash list becomes bullets", "- one\n- two", "\u2022 one\n\u2022 two"},
		{"a link keeps its text", "see [the note](https://x.test/a)",
			`see <a href="https://x.test/a">the note</a>`},
		{"a quote", "> careful", "<blockquote>careful</blockquote>"},
	} {
		if got := RichText(c.in); got != c.want {
			t.Errorf("%s:\n  in   %q\n  got  %q\n  want %q", c.name, c.in, got, c.want)
		}
	}
}

// Angle brackets in agent output used to get the whole message rejected, which is
// why Escape exists. Escaping has to happen before tags are made, or the tags are
// escaped too and arrive as text.
func TestRichTextEscapesFirst(t *testing.T) {
	got := RichText("compare <b>hand-written</b> with **real** bold & co")
	if strings.Contains(got, "<b>hand-written</b>") {
		t.Error("text that looked like a tag became one")
	}
	if !strings.Contains(got, "&lt;b&gt;hand-written&lt;/b&gt;") {
		t.Errorf("the literal tag was not escaped: %q", got)
	}
	if !strings.Contains(got, "<b>real</b>") {
		t.Errorf("real emphasis did not convert: %q", got)
	}
	if !strings.Contains(got, "&amp; co") {
		t.Errorf("ampersand not escaped: %q", got)
	}
}

// Nothing inside a code fence is markup, and the fence must survive as <pre> -
// Telegram shows it, and an agent pasting a diff or a log is the main use.
func TestRichTextLeavesCodeAlone(t *testing.T) {
	got := RichText("before\n```\nnot **bold** and <not a tag>\n```\nafter")
	if !strings.Contains(got, "<pre>") {
		t.Fatalf("no pre block: %q", got)
	}
	if strings.Contains(got, "<b>bold</b>") {
		t.Errorf("markup inside a code fence was converted: %q", got)
	}
	if !strings.Contains(got, "&lt;not a tag&gt;") {
		t.Errorf("code contents not escaped: %q", got)
	}
}

// Agents reading the vault quote note titles the way the vault writes them, so
// "[[Some note]]" arrived in Telegram with its brackets on. The viewer resolves a
// note by name, which is exactly what a wikilink means.
func TestRichTextWikiLinks(t *testing.T) {
	t.Setenv("KNOCKBOT_VAULT_VIEWER", "https://host.test:8457")
	got := RichText("see [[Boxwood and Boutacare mail app passwords are dead]] for that")
	want := `see <a href="https://host.test:8457/wiki/vault/` +
		`Boxwood%20and%20Boutacare%20mail%20app%20passwords%20are%20dead">` +
		`Boxwood and Boutacare mail app passwords are dead</a> for that`
	if got != want {
		t.Errorf("\n got  %q\n want %q", got, want)
	}

	// A piped wikilink shows the label and links the note.
	got = RichText("[[Note Standard|the standard]]")
	if !strings.Contains(got, ">the standard</a>") ||
		!strings.Contains(got, "/wiki/vault/Note%20Standard") {
		t.Errorf("piped wikilink: %q", got)
	}
}

// With no viewer to link to, the brackets come off and the title stays. Showing
// "[[x]]" is the one thing that is no use to anybody.
func TestRichTextWikiLinksWithNoViewer(t *testing.T) {
	t.Setenv("KNOCKBOT_VAULT_VIEWER", "")
	if got := RichText("see [[Some Note]] there"); got != "see Some Note there" {
		t.Errorf("got %q", got)
	}
}
