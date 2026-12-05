package finding

import (
	"path/filepath"
	"testing"
)

func book(t *testing.T) *Book {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "findings.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A finding outlives the step that wrote it, because the point of it is that it is
// still unanswered next week.
func TestAFindingSurvivesTheStepThatWroteIt(t *testing.T) {
	b := book(t)
	got, err := b.Add("overwatch", "Boxwood", good())
	if err != nil {
		t.Fatal(err)
	}
	if got.Ref == "" {
		t.Fatal("a stored finding has no reference, so nothing can be decided about it")
	}

	again, err := Open(b.Path())
	if err != nil {
		t.Fatal(err)
	}
	all := again.All()
	if len(all) != 1 || all[0].Ref != got.Ref {
		t.Fatalf("reopening lost it: %+v", all)
	}
	if all[0].Agent != "overwatch" || all[0].Business != "Boxwood" {
		t.Errorf("who found it and where was not kept: %+v", all[0])
	}
}

// References are unique and readable, so one can be typed at `knockbot decide`.
func TestReferencesDoNotCollide(t *testing.T) {
	b := book(t)
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		f, err := b.Add("overwatch", "Boxwood", good())
		if err != nil {
			t.Fatal(err)
		}
		if seen[f.Ref] {
			t.Fatalf("reference %q handed out twice", f.Ref)
		}
		seen[f.Ref] = true
	}
}

// A finding that cannot be decided on never reaches the book. Letting one in and
// rendering it half-drawn is how the old format survived: nothing refused it.
func TestTheBookRefusesAnUndecidableFinding(t *testing.T) {
	b := book(t)
	bad := good()
	bad.Choice = ""
	if _, err := b.Add("overwatch", "Boxwood", bad); err == nil {
		t.Error("a finding with no question was stored")
	}
	if len(b.All()) != 0 {
		t.Error("the refused finding was stored anyway")
	}
}

// Open means nobody has answered it. This is the list a person is shown, and the
// one an agent is told about so it does not report the same fault twice.
func TestOpenIsTheUnansweredOnes(t *testing.T) {
	b := book(t)
	one, _ := b.Add("overwatch", "Boxwood", good())
	two, _ := b.Add("overwatch", "Boxwood", good())

	if n := len(b.Open("")); n != 2 {
		t.Fatalf("%d open, want 2", n)
	}
	if err := b.Answer(one.Ref, "No, chat stays read-only"); err != nil {
		t.Fatal(err)
	}
	open := b.Open("")
	if len(open) != 1 || open[0].Ref != two.Ref {
		t.Errorf("answering one did not take it off the open list: %+v", open)
	}
	if got, ok := b.Find(one.Ref); !ok || got.Answer != "No, chat stays read-only" {
		t.Errorf("the answer was not kept: %+v", got)
	}
}

// An answer has to be one of the options offered.
//
// A finding answered with something nobody was offered is the prose Call column
// again: free text that reads like a decision and gates nothing.
func TestAnAnswerMustBeOneOfTheOptions(t *testing.T) {
	b := book(t)
	f, _ := b.Add("overwatch", "Boxwood", good())
	if err := b.Answer(f.Ref, "do whatever you think"); err == nil {
		t.Error("a finding was answered with something nobody offered")
	}
	if got, _ := b.Find(f.Ref); got.Settled() {
		t.Error("the refused answer was recorded anyway")
	}
}

// Open findings can be narrowed to one business, because a person looking at
// Boxwood should not be shown Vela's.
func TestOpenCanBeNarrowedToOneBusiness(t *testing.T) {
	b := book(t)
	if _, err := b.Add("overwatch", "Boxwood", good()); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Add("scout", "vela", good()); err != nil {
		t.Fatal(err)
	}
	if n := len(b.Open("vela")); n != 1 {
		t.Errorf("%d open for vela, want 1", n)
	}
	if n := len(b.Open("")); n != 2 {
		t.Errorf("%d open overall, want 2", n)
	}
}
