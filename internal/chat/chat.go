// Package chat is what an agent and its owner said to each other.
//
// It exists because a job board is not a colleague. The same facts - started,
// asked, finished - read completely differently as a list of state changes than
// as somebody telling you what they are doing, and the difference is most of
// what makes an agent feel like it is working for you rather than at you.
//
// One file for the whole fleet, appended to by the service and read by every
// surface. Like everything else here it reloads before it writes: two processes
// share this file and the last one to save must not erase the other.
package chat

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Who said it. Three voices, and the difference matters on screen: the agent
// speaks, you speak, and the harness occasionally has to say something neither
// of you would ("out of credit", "stopped by hand").
const (
	Agent  = "agent"
	You    = "you"
	System = "system"
)

type Line struct {
	ID    string   `json:"id"`
	Agent string   `json:"agent"`
	Job   string   `json:"job,omitempty"`
	Who   string   `json:"who"`
	Text  string   `json:"text"`
	Files []string `json:"files,omitempty"`
	// Propose is work the agent understood but has not started. Kept on the
	// line so the button that starts it is next to the sentence that offered
	// it - and so nothing is ever started by a message being misread.
	Propose *Proposal `json:"propose,omitempty"`
	// Progress turns this line into the job's running card: one message that
	// updates as the work moves, instead of a new message for every step
	// saying much the same thing as the last.
	Progress []Stage `json:"progress,omitempty"`
	// PickMany means several Options can be chosen at once: boxes to tick and one
	// button to send, rather than a button per answer where the first tap decides.
	PickMany bool `json:"pick_many,omitempty"`
	// Options are the answers to a question, each one a button. Given as a list
	// rather than numbered into the question text, because parsing them back out
	// of prose meant an agent's choices were lost whenever it phrased them its own
	// way - and it phrased them its own way most of the time.
	Options []string `json:"options,omitempty"`
	// Answer is what was chosen, written onto the question it answers.
	//
	// It used to be a message of its own - picking an option posted the option's
	// text back into the conversation as though it had been typed. That reads as
	// the same thing said twice, and when the job closed the question stopped
	// offering its buttons and the echo was all that was left: the record said
	// what was picked and no longer said what had been asked.
	//
	// Kept here instead, so the question carries its own answer. The choice can be
	// marked on the option it was, the question survives the job closing, and
	// nothing has to work out afterwards which of several replies went with which
	// question - which was guesswork, and got it wrong whenever a question was
	// asked more than once.
	Answer string `json:"answer,omitempty"`
	// Kind marks a line the viewer draws differently - a question waiting for
	// an answer, a gate, a job that has landed.
	Kind string `json:"kind,omitempty"`
	When string `json:"when"`
}

// Stage is one step of a job, as it appears on the progress card. Three
// states, and the card is the same shape whatever the job: what is done, what
// is being done, what is still to come.
type Stage struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	State string `json:"state"` // waiting | doing | done
}

const (
	StageWaiting = "waiting"
	StageDoing   = "doing"
	StageDone    = "done"
)

type Proposal struct {
	Title string `json:"title"`
	Brief string `json:"brief"`
	// Repo is the registered codebase this work would be done in, and About the
	// thing it was approved under. An agent that has found a fault in software
	// can offer to fix it rather than only describe it for somebody else - and
	// it is still an offer: the press is the consent, exactly as it is at a
	// gate, and the approval has to be on the record before the offer is made.
	Repo  string `json:"repo,omitempty"`
	About string `json:"about,omitempty"`
	// What you decided. An offer still showing two buttons reads as an open
	// question however long ago it was settled, and the record of having said
	// no is worth as much as the record of having said yes.
	Started  string `json:"started,omitempty"`  // when it was started
	Job      string `json:"job,omitempty"`      // and what it became
	Declined string `json:"declined,omitempty"` // or when it was left
}

type Log struct {
	mu    sync.Mutex
	path  string
	Lines []Line `json:"lines"`
}

const stamp = "2006-01-02T15:04:05"

// Keep is how much of a conversation is worth carrying. Old lines are dropped
// rather than kept for ever: the record of what was done lives in the job, not
// in the talking about it.
const Keep = 400

// Open reads the log, or starts one. A conversation that has not happened yet
// is not an error.
func Open(path string) (*Log, error) {
	l := &Log{path: path}
	if err := store.ReadJSON(path, l); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return l, nil
}

// Say appends one line and returns it.
func (l *Log) Say(line Line) Line {
	l.mu.Lock()
	defer l.mu.Unlock()
	if line.When == "" {
		line.When = time.Now().Format(stamp)
	}
	_ = store.WithLock(l.path, func() error {
		var fresh Log
		if err := store.ReadJSON(l.path, &fresh); err == nil {
			l.Lines = fresh.Lines
		}
		next := renumber(l.Lines)
		line.ID = fmt.Sprintf("m%04d", next)
		l.Lines = append(l.Lines, line)
		if len(l.Lines) > Keep {
			l.Lines = l.Lines[len(l.Lines)-Keep:]
		}
		return store.WriteJSON(l.path, l)
	})
	return line
}

// renumber gives a fresh id to any line whose id is already taken, and returns
// the number the next line should have.
//
// The id was len+1, and once the log reached Keep the trim held len at 400: every
// line from then on was m0401. Everything that finds a line by id found the first
// of them - an answer written onto the wrong line, one bubble drawn for several,
// and the rail's read-up-to mark matching the oldest copy, so a conversation read
// on screen still counted as unread. The next number is past the highest ever
// handed out instead, and a log already written with repeats is put right the
// next time anything is said.
func renumber(lines []Line) int {
	high := 0
	for _, x := range lines {
		var n int
		if _, err := fmt.Sscanf(x.ID, "m%d", &n); err == nil && n > high {
			high = n
		}
	}
	seen := map[string]bool{}
	for i := range lines {
		if seen[lines[i].ID] {
			high++
			lines[i].ID = fmt.Sprintf("m%04d", high)
		}
		seen[lines[i].ID] = true
	}
	return high + 1
}

// All is every line, for a caller that needs to find one by id.
func (l *Log) All() []Line {
	l.mu.Lock()
	defer l.mu.Unlock()
	var fresh Log
	if err := store.ReadJSON(l.path, &fresh); err == nil {
		l.Lines = fresh.Lines
	}
	return append([]Line(nil), l.Lines...)
}

// Amend records an outcome on a line without moving it. Where Update carries
// live news, this settles something in place: an offer that has been taken or
// left belongs next to the sentence that offered it, not jumped to the bottom
// of the conversation as though it were the latest thing said.
func (l *Log) Amend(id string, fn func(*Line)) bool {
	return l.change(id, fn, false)
}

// Update changes a line that has already been said. Used for the progress card
// and nothing else: a conversation is a record, and rewriting what somebody
// said is not something to make easy.
func (l *Log) Update(id string, fn func(*Line)) bool {
	return l.change(id, fn, true)
}

func (l *Log) change(id string, fn func(*Line), bump bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found bool
	_ = store.WithLock(l.path, func() error {
		var fresh Log
		if err := store.ReadJSON(l.path, &fresh); err == nil {
			l.Lines = fresh.Lines
		}
		for i := range l.Lines {
			if l.Lines[i].ID != id {
				continue
			}
			fn(&l.Lines[i])
			found = true
			// A card that changes moves to the end. It is the newest thing
			// said about that job, and leaving it where it was first written
			// means the news lands ten messages up the page, where nobody is
			// looking - which reads as nothing having happened at all.
			if !bump {
				break
			}
			line := l.Lines[i]
			l.Lines = append(l.Lines[:i], l.Lines[i+1:]...)
			l.Lines = append(l.Lines, line)
			break
		}
		if !found {
			return nil
		}
		return store.WriteJSON(l.path, l)
	})
	return found
}

// Latest is the newest line for one job matching a kind, or nothing.
// CardKinds are the shapes a job's one living line can be wearing. A job used
// to announce itself three times over - "Picked up X", then a summary, then its
// question - and each one arrived as a separate message about the same piece of
// work. They are one line now, found by the job rather than by what it happens
// to say at the moment, so the next thing said about that job updates it instead
// of stacking under it.
var CardKinds = map[string]bool{
	"start": true, "queued": true, "progress": true,
	"progress-done": true, "ask": true,
}

// Card is the line a job is currently living on, whatever it is wearing.
//
// Except a question that has been answered. That is a record of what was asked
// and what was chosen, and treating it as the living line meant the job's next
// words overwrote it - text, options and kind - so the question vanished the
// moment it was answered. Answered means an answer written onto it, or a reply
// from you about the same job after it.
func (l *Log) Card(agent, job string) (Line, bool) {
	lines := l.For(agent, 0)
	replied := false
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i].Job != job {
			continue
		}
		if lines[i].Who == You {
			replied = true
			continue
		}
		if CardKinds[lines[i].Kind] {
			if lines[i].Kind == "ask" && (lines[i].Answer != "" || replied) {
				return Line{}, false
			}
			return lines[i], true
		}
	}
	return Line{}, false
}

func (l *Log) Latest(agent, job, kind string) (Line, bool) {
	lines := l.For(agent, 0)
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i].Job == job && lines[i].Kind == kind {
			return lines[i], true
		}
	}
	return Line{}, false
}

// For returns one agent's conversation, oldest first, at most n lines.
func (l *Log) For(agent string, n int) []Line {
	l.mu.Lock()
	defer l.mu.Unlock()
	var fresh Log
	if err := store.ReadJSON(l.path, &fresh); err == nil {
		l.Lines = fresh.Lines
	}
	var out []Line
	for _, line := range l.Lines {
		if line.Agent == agent {
			out = append(out, line)
		}
	}
	if n > 0 && len(out) > n {
		out = out[len(out)-n:]
	}
	return out
}
