package finding

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

const stamp = "2006-01-02"

// Record is a finding once it is in the book: who found it, where, and when.
//
// Separate from Finding because Finding is what an agent writes and Record is what
// the harness knows. An agent naming its own business or dating its own finding is
// an agent that can be wrong about both.
type Record struct {
	Finding
	Agent    string `json:"agent"`
	Business string `json:"business"`
	Found    string `json:"found"`
}

// Book is every finding, answered and not.
//
// Its own file rather than rows in the main state, the same as routines: findings
// are a secondary record with their own life, and a job's state file is read and
// written on every step.
type Book struct {
	mu    sync.Mutex
	path  string
	Items []Record `json:"findings"`
}

func Open(path string) (*Book, error) {
	b := &Book{path: path}
	// A book that does not exist yet is the normal case on a fresh install, not
	// an error. The same as routines.
	if err := store.ReadJSON(path, b); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	b.path = path
	return b, nil
}

// Path is where it lives, so a caller can reopen it.
func (b *Book) Path() string { return b.path }

func (b *Book) save() error { return store.WriteJSON(b.path, b) }

// Add puts a finding in the book, with a reference to decide against.
//
// It refuses one that cannot be decided on. Letting a half-written finding in and
// rendering it half-drawn is how the old format survived for four rounds: nothing
// refused anything, so the shape was advice.
func (b *Book) Add(agent, business string, f Finding) (Record, error) {
	if err := f.Check(); err != nil {
		return Record{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	day := time.Now().Format(stamp)
	// The reference is readable because somebody types it at `knockbot decide`.
	// Numbered within the agent and the day, which is how the Review rounds were
	// numbered and is already how Dale refers to one out loud ("4.2").
	n := 1
	prefix := fmt.Sprintf("%s/%s/", agent, day)
	for _, r := range b.Items {
		if strings.HasPrefix(r.Ref, prefix) {
			n++
		}
	}
	rec := Record{
		Finding: f, Agent: agent, Business: business,
		Found: time.Now().Format("2006-01-02T15:04:05"),
	}
	rec.Ref = fmt.Sprintf("%s%d", prefix, n)
	b.Items = append(b.Items, rec)
	return rec, b.save()
}

// All is every finding the book holds.
func (b *Book) All() []Record {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Record(nil), b.Items...)
}

// Open is the ones nobody has answered.
//
// Not answering is not agreeing, so this list is the whole point of the book: it is
// what a person is shown, and what an agent is told so it does not report the same
// fault again next time it looks.
//
// business narrows it, because somebody looking at Boxwood should not be handed
// Vela's findings.
func (b *Book) Open(business string) []Record {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []Record
	for _, r := range b.Items {
		if r.Settled() {
			continue
		}
		if business != "" && r.Business != business {
			continue
		}
		out = append(out, r)
	}
	return out
}

// Find is one finding by its reference.
func (b *Book) Find(ref string) (Record, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range b.Items {
		if r.Ref == ref {
			return r, true
		}
	}
	return Record{}, false
}

// Answer records what somebody chose.
//
// The answer has to be one of the options offered. A finding answered with
// something nobody was offered is the prose Call column again: free text that reads
// like a decision and gates nothing. On 2026-09-25 that column held three different
// phrasings of "approved", every one written by the agent whose work was being
// approved.
func (b *Book) Answer(ref, answer string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, r := range b.Items {
		if r.Ref != ref {
			continue
		}
		if !has(r.Options, answer) {
			return fmt.Errorf("%q is not one of the answers offered for %s: %s",
				answer, ref, strings.Join(r.Options, " · "))
		}
		b.Items[i].Answer = answer
		return b.save()
	}
	return fmt.Errorf("no finding called %s", ref)
}
