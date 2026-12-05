package routine

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

const stamp = "2006-01-02T15:04:05"

// Routine is a standing instruction attached to an agent.
type Routine struct {
	ID       string `json:"id"`
	Agent    string `json:"agent"`
	Project  string `json:"project"`
	Title    string `json:"title"`
	Details  string `json:"details"`
	Schedule string `json:"schedule"` // the words, kept verbatim
	// Workflow is the recipe this routine runs. Without one the job falls back
	// to its free-text brief, which is how a routine quietly stops following
	// the steps you wrote for it.
	Workflow string `json:"workflow,omitempty"`
	// Command makes this a command routine: the schedule, the gate and the
	// on/off switch are unchanged, but the work is run rather than briefed.
	// A routine with a Command still belongs to an agent, always.
	Command string `json:"command,omitempty"`
	Place   string `json:"place,omitempty"`
	Enabled bool   `json:"enabled"`
	Created string `json:"created"`
	LastRun string `json:"last_run,omitempty"`
	NextRun string `json:"next_run,omitempty"`
	// Runs counts firings, so a routine that has never fired is obvious.
	Runs int `json:"runs"`
	// Check is asked before the routine is allowed to start a job. No check
	// means it always starts one, which is right for "every Monday, write the
	// report" and wasteful for "every hour, see if anything arrived".
	Check *Check `json:"check,omitempty"`
	// What the check said last time, and what it saw - the fingerprint is how a
	// "changed since last time" check knows what last time was.
	LastCheck   string `json:"last_check,omitempty"`
	LastVerdict string `json:"last_verdict,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Skipped     int    `json:"skipped,omitempty"`
	// Dev marks a trial routine, hidden unless developer items are shown.
	Dev bool `json:"dev,omitempty"`
}

// Check is a cheap question answered without a model before a routine spends
// anything. Every kind reads a place - a folder or a file, on this machine or
// another - and says whether there is work to do.
type Check struct {
	// Kind is one of:
	//   not-empty  - the folder has something in it (Folders: count folders only)
	//   changed    - what is there differs from the last time it was checked
	//   contains   - some file holds Match (Include narrows which files; Invert
	//                means a file that does NOT hold it, e.g. "not closed yet")
	//   new-lines  - a file has more lines than last time
	//   command    - Command exits 0, run where the place is
	Kind    string `json:"kind"`
	Place   string `json:"place"`
	Folders bool   `json:"folders,omitempty"`
	Include string `json:"include,omitempty"`
	Match   string `json:"match,omitempty"`
	Invert  bool   `json:"invert,omitempty"`
	Command string `json:"command,omitempty"`
	// Say is the check in plain words, written when it was set up, so a person
	// reading the routine list knows what it is waiting for.
	Say string `json:"say,omitempty"`
}

// Verdict is what a check found.
type Verdict struct {
	Work        bool
	Why         string
	Fingerprint string
}

// Checked records what a check found, whether or not a job came of it.
func (b *Book) Checked(id string, v Verdict, ran bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error {
		for i := range b.Routines {
			if b.Routines[i].ID != id {
				continue
			}
			r := &b.Routines[i]
			r.LastCheck = time.Now().Format(stamp)
			r.LastVerdict = v.Why
			if v.Fingerprint != "" {
				r.Fingerprint = v.Fingerprint
			}
			if !ran {
				r.Skipped++
				// A skip is not a run: undo the count Due added when the slot came.
				if r.Runs > 0 {
					r.Runs--
				}
			}
			return nil
		}
		return fmt.Errorf("no routine %q", id)
	})
}

// SetDev marks or unmarks a routine as test material, without moving its slot.
func (b *Book) SetDev(id string, on bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error {
		for i := range b.Routines {
			if b.Routines[i].ID == id {
				b.Routines[i].Dev = on
				return nil
			}
		}
		return fmt.Errorf("no routine %q", id)
	})
}

// oneKindOfWork enforces what internal/server's Routine comment has always
// claimed: a routine has a Workflow or a Command, never both. Nothing enforced
// it, so the comment was a wish - and a routine carrying both is ambiguous at
// the one place it matters, startRoutine, which would hand the task a command
// AND a workflow and let the dispatch loop decide which mattered.
func oneKindOfWork(r Routine) error {
	if strings.TrimSpace(r.Workflow) != "" && strings.TrimSpace(r.Command) != "" {
		return errors.New("a routine follows a workflow or runs a command, not both")
	}
	return nil
}

// Update replaces a routine's editable parts and works out its next slot again.
func (b *Book) Update(id string, fn func(*Routine)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error {
		for i := range b.Routines {
			if b.Routines[i].ID != id {
				continue
			}
			r := &b.Routines[i]
			fn(r)
			if strings.TrimSpace(r.Agent) == "" {
				return errors.New("a routine belongs to an agent: name one")
			}
			if err := oneKindOfWork(*r); err != nil {
				return err
			}
			sched, err := Parse(r.Schedule)
			if err != nil {
				return err
			}
			r.NextRun = sched.Next(time.Now()).Format(stamp)
			return nil
		}
		return fmt.Errorf("no routine %q", id)
	})
}

// Paused is a state, shown as one - not a setting hidden somewhere else.
func (r Routine) State() string {
	if !r.Enabled {
		return "paused"
	}
	return "on"
}

type Book struct {
	mu       sync.Mutex
	path     string
	Routines []Routine `json:"routines"`
	// Issued is the highest routine number ever handed out, kept so a number is
	// never handed out twice.
	//
	// The next id used to be one past the highest LIVE routine, so removing the
	// newest gave its number straight to the next one added. It happened: r007
	// was Scout's "Daily event report" and r009 is the Overseer's "Watch the
	// harness", and jobs t0053 and t0055 - Scout's, from before - still say they
	// came from r009. Job history then attributes one agent's work to another
	// agent's routine, and the routine that actually ran it cannot be found at
	// all, which is how "Scout's Daily event report is not under Routines"
	// started. An id in old records has to keep meaning what it meant.
	Issued int `json:"issued,omitempty"`
	// Log is how the book says a routine was refused. Unexported so it is not
	// written to the file, and nil-safe so every existing caller stays as it
	// is; the service sets it so a dropped routine is not silent.
	log func(string)
	// said is what has already been complained about, by routine id. Due runs
	// off the dispatch loop every few seconds, so a refusal that logged every
	// time would be roughly 17,000 lines a day per bad routine on a live box -
	// which buries the log the line was written to be found in. Once per
	// process is enough: the condition is a hand-edited file, and it does not
	// heal on its own between restarts.
	said map[string]bool
}

// SetLog says where the book's refusals go. Nil means nowhere.
func (b *Book) SetLog(fn func(string)) { b.log = fn }

// sayOnce complains about one routine, the first time only. Keyed by routine
// id, so a second bad routine is still heard about.
func (b *Book) sayOnce(id, line string) {
	if b.said == nil {
		b.said = map[string]bool{}
	}
	if b.said[id] {
		return
	}
	b.said[id] = true
	if b.log != nil {
		b.log(line)
	}
}

func Open(path string) (*Book, error) {
	b := &Book{path: path}
	if err := store.ReadJSON(path, b); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	b.path = path
	return b, nil
}

func (b *Book) save() error { return store.WriteJSON(b.path, b) }

// reload picks up changes made by another process. The service holds this book
// in memory while the CLI writes to the same file; without re-reading, a
// routine added from the command line would never fire, and `routine list`
// would happily show it as scheduled.
func (b *Book) reload() {
	var fresh Book
	if err := store.ReadJSON(b.path, &fresh); err == nil {
		b.Routines = fresh.Routines
	}
}

// withFile reloads, applies fn, and saves, all under the file lock.
func (b *Book) withFile(fn func() error) error {
	return store.WithLock(b.path, func() error {
		b.reload()
		if err := fn(); err != nil {
			return err
		}
		return b.save()
	})
}

func (b *Book) All() []Routine {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reload()
	return append([]Routine(nil), b.Routines...)
}

func (b *Book) Add(r Routine) (Routine, error) {
	if strings.TrimSpace(r.Agent) == "" {
		return Routine{}, errors.New("a routine belongs to an agent: name one")
	}
	if err := oneKindOfWork(r); err != nil {
		return Routine{}, err
	}
	sched, err := Parse(r.Schedule)
	if err != nil {
		return Routine{}, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	err = b.withFile(func() error {
		// The high-water mark, never the live maximum. Books written before
		// Issued existed have none, so seed it from the routines still present -
		// which is the old behaviour exactly once, and monotonic from then on.
		max := b.Issued
		for _, x := range b.Routines {
			var n int
			if _, err := fmt.Sscanf(x.ID, "r%d", &n); err == nil && n > max {
				max = n
			}
		}
		b.Issued = max + 1
		r.ID = fmt.Sprintf("r%03d", b.Issued)
		r.Enabled = true
		r.Created = now.Format(stamp)
		r.NextRun = sched.Next(now).Format(stamp)
		b.Routines = append(b.Routines, r)
		return nil
	})
	return r, err
}

func (b *Book) SetEnabled(id string, on bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error {
		return b.setEnabledLocked(id, on)
	})
}

func (b *Book) setEnabledLocked(id string, on bool) error {
	for i := range b.Routines {
		if b.Routines[i].ID == id {
			b.Routines[i].Enabled = on
			if on {
				if s, err := Parse(b.Routines[i].Schedule); err == nil {
					b.Routines[i].NextRun = s.Next(time.Now()).Format(stamp)
				}
			}
			return nil
		}
	}
	return fmt.Errorf("no routine %q", id)
}

func (b *Book) Remove(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error { return b.removeLocked(id) })
}

func (b *Book) removeLocked(id string) error {
	out := b.Routines[:0]
	found := false
	for _, r := range b.Routines {
		if r.ID == id {
			found = true
			continue
		}
		out = append(out, r)
	}
	if !found {
		return fmt.Errorf("no routine %q", id)
	}
	b.Routines = out
	return nil
}

// Due returns routines whose time has come, and marks them fired in the same
// breath. Marking and returning happen under one lock, which is what stops a
// slow tick firing the same routine twice.
//
// A routine missed while the machine was off fires once, late - not once for
// every slot that passed. Ten copies of Monday's briefing on Thursday helps
// nobody.
func (b *Book) Due(now time.Time) []Routine {
	b.mu.Lock()
	defer b.mu.Unlock()
	var due []Routine
	changed := false
	b.reload()
	for i := range b.Routines {
		r := &b.Routines[i]
		if !r.Enabled || r.NextRun == "" {
			continue
		}
		// A routine belongs to an agent, and that is checked on the way in -
		// but an entry hand-edited into routines.json, or written before that
		// check existed, comes in this way instead. Such a routine used to
		// fire, run its command, and then be unable to knock, because there is
		// no agent to route the message on: the side effect happens and the
		// report does not, which is the worst shape available. It never fires.
		if strings.TrimSpace(r.Agent) == "" {
			// The refusal is every tick; the complaint is once. This check sits
			// before the due check on purpose - a routine that may never fire
			// must not have its slot advanced either, or "it has not run" and
			// "it is not due yet" become the same unreadable state.
			b.sayOnce(r.ID, "!!! routine "+r.ID+" ("+r.Title+") belongs to no agent — "+
				"not fired, now or ever; it could run but never report. Give it an "+
				"agent: knockbot routine remove "+r.ID+", then add it again")
			continue
		}
		next, err := time.ParseInLocation(stamp, r.NextRun, now.Location())
		if err != nil || next.After(now) {
			continue
		}
		sched, err := Parse(r.Schedule)
		if err != nil {
			continue
		}
		r.LastRun = now.Format(stamp)
		r.NextRun = sched.Next(now).Format(stamp)
		r.Runs++
		changed = true
		due = append(due, *r)
	}
	if changed {
		_ = store.WithLock(b.path, b.save)
	}
	return due
}

// RunNow brings a routine's next firing forward to right now. Useful for
// trying one without waiting for its slot, and for tests.
func (b *Book) RunNow(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.withFile(func() error {
		for i := range b.Routines {
			if b.Routines[i].ID == id {
				b.Routines[i].NextRun = time.Now().Add(-time.Second).Format(stamp)
				b.Routines[i].Enabled = true
				return nil
			}
		}
		return fmt.Errorf("no routine %q", id)
	})
}
