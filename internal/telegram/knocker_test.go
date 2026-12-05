package telegram

import (
	"strings"
	"testing"
)

// The drafts report puts a short link on every email. A knock body was escaped
// and nothing else, so "[email](https://...)" arrived as those characters.
func TestAKnockTurnsMarkdownLinksIntoLinks(t *testing.T) {
	k := Knock{TaskID: "t1", Agent: "Adman", Title: "Chases",
		Body: "finished: done\n\n- **Marsha** - drafted: renewal · [email](https://mail.example/a?x=1&y=2)"}
	got := k.Format()
	if !strings.Contains(got, `<a href="https://mail.example/a?x=1&amp;y=2">email</a>`) {
		t.Errorf("link not converted:\n%s", got)
	}
	if !strings.Contains(got, "<b>Marsha</b>") {
		t.Errorf("bold not converted:\n%s", got)
	}
}
