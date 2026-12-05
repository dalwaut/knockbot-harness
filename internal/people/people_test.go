package people

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func book(t *testing.T) *Book {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "people.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A business is the boundary somebody is on one side of. This is the whole of the
// permission model, so it is the thing most worth being sure about.
func TestSeesOnlyItsOwnBusinesses(t *testing.T) {
	avery := Person{Email: "a@x.test", Name: "Avery", Businesses: []string{"vela"}}
	if !avery.Sees("vela") {
		t.Error("should see the business it was given")
	}
	if avery.Sees("boxwood") {
		t.Error("should not see a business it was not given")
	}
	if !avery.Sees("Vela") {
		t.Error("business names are not case sensitive")
	}
	if avery.Sees("") {
		t.Error("an empty business is not a business anybody sees")
	}

	dale := Person{Email: "d@x.test", Name: "Dale", Admin: true}
	for _, b := range []string{"vela", "boxwood", "anything at all"} {
		if !dale.Sees(b) {
			t.Errorf("admin should see %q", b)
		}
	}
	if dale.Sees("") {
		t.Error("even an admin does not 'see' the empty business")
	}
}

// An account is made by an admin and claimed by its owner, so a row with no
// password is not a way in.
func TestANewAccountCannotSignIn(t *testing.T) {
	b := book(t)
	if err := b.Add(Person{Email: "A@X.test", Name: "Avery"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Find("a@x.test"); !ok {
		t.Error("the address should be stored lower-cased")
	}
	if _, _, err := b.SignIn("a@x.test", ""); err == nil {
		t.Fatal("an account with no password let somebody in")
	}
	if _, _, err := b.SignIn("a@x.test", "anything at all"); err == nil {
		t.Fatal("an account with no password let somebody in with a guess")
	}
}

func TestSignInAndSession(t *testing.T) {
	b := book(t)
	if err := b.Add(Person{Email: "a@x.test", Name: "Avery", Businesses: []string{"vela"}}); err != nil {
		t.Fatal(err)
	}
	if err := b.SetPassword("a@x.test", "short"); err == nil {
		t.Error("a five character password was accepted")
	}
	// The boundary itself, both sides of it: off by one here is either a rule
	// nobody asked for or a rule that is not there.
	if err := b.SetPassword("a@x.test", strings.Repeat("x", MinPassword-1)); err == nil {
		t.Errorf("%d characters was accepted; the minimum is %d", MinPassword-1, MinPassword)
	}
	if err := b.SetPassword("a@x.test", strings.Repeat("x", MinPassword)); err != nil {
		t.Errorf("%d characters was refused: %v", MinPassword, err)
	}
	if err := b.SetPassword("a@x.test", "a long enough phrase"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.SignIn("a@x.test", "a long enough phrasE"); err == nil {
		t.Error("a wrong password was accepted")
	}
	token, who, err := b.SignIn("a@x.test", "a long enough phrase")
	if err != nil {
		t.Fatal(err)
	}
	if who.Hash != "" || who.Salt != "" {
		t.Error("the password came back out with the person")
	}
	got, ok := b.Whose(token)
	if !ok || got.Email != "a@x.test" {
		t.Fatalf("the session did not resolve: %+v %v", got, ok)
	}
	b.SignOut(token)
	if _, ok := b.Whose(token); ok {
		t.Error("the session survived a sign out")
	}
}

// A password change is what somebody does when they think a session is not
// theirs. It has to end the sessions, or it changes nothing that matters.
func TestChangingAPasswordEndsSessions(t *testing.T) {
	b := book(t)
	_ = b.Add(Person{Email: "a@x.test", Name: "Avery"})
	_ = b.SetPassword("a@x.test", "the first long phrase")
	token, _, err := b.SignIn("a@x.test", "the first long phrase")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.SetPassword("a@x.test", "a different long phrase"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Whose(token); ok {
		t.Error("the old session still worked after the password changed")
	}
}

// And removing somebody has to end theirs too, or they keep working until a
// cookie happens to expire.
func TestRemovingSomebodyEndsTheirSession(t *testing.T) {
	b := book(t)
	_ = b.Add(Person{Email: "a@x.test", Name: "Avery"})
	_ = b.SetPassword("a@x.test", "a long enough phrase")
	token, _, _ := b.SignIn("a@x.test", "a long enough phrase")
	if err := b.Remove("a@x.test"); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.Whose(token); ok {
		t.Error("a removed person kept their session")
	}
}

// The id never changes, and neither does the password, through Update. Both have
// their own way in, so a screen that edits a name cannot quietly do either.
func TestUpdateCannotChangeTheIDOrThePassword(t *testing.T) {
	b := book(t)
	_ = b.Add(Person{Email: "a@x.test", Name: "Avery"})
	_ = b.SetPassword("a@x.test", "a long enough phrase")
	err := b.Update("a@x.test", func(p *Person) {
		p.Email = "someone-else@x.test"
		p.Hash = ""
		p.Salt = ""
		p.Name = "Avery W"
		p.Businesses = []string{"vela", "boxwood"}
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := b.Find("a@x.test")
	if !ok {
		t.Fatal("the address was changed by an update")
	}
	if got.Name != "Avery W" || len(got.Businesses) != 2 {
		t.Errorf("the parts that should change did not: %+v", got)
	}
	if _, _, err := b.SignIn("a@x.test", "a long enough phrase"); err != nil {
		t.Error("the password was wiped by an unrelated update")
	}
}

// An unknown address must not answer faster than a wrong password, or a stranger
// learns which addresses are real without ever signing in.
func TestAnUnknownAddressSaysTheSameThing(t *testing.T) {
	b := book(t)
	_ = b.Add(Person{Email: "a@x.test", Name: "Avery"})
	_ = b.SetPassword("a@x.test", "a long enough phrase")
	_, _, wrongPw := b.SignIn("a@x.test", "not the phrase")
	_, _, noSuch := b.SignIn("nobody@x.test", "not the phrase")
	if wrongPw == nil || noSuch == nil {
		t.Fatal("one of those should have failed")
	}
	if wrongPw.Error() != noSuch.Error() {
		t.Errorf("the two failures read differently:\n  %v\n  %v", wrongPw, noSuch)
	}
}

// The file holds password hashes and live session tokens.
func TestTheFileIsNotReadableByAnyoneElse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "people.json")
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = b.Add(Person{Email: "a@x.test", Name: "Avery"})
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := fi.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode is %o, want 600", mode)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "\"hash\": \"\"") {
		t.Error("an empty hash is being written out; omitempty is not doing its job")
	}
}
