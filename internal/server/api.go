package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The viewer's API. Local only - see localOnly in server.go for why that is not
// optional.

// State is everything the viewer draws, in one request. One shape rather than
// six endpoints: the viewer redraws from a whole picture, so a half-updated one
// is the thing to avoid.
type State struct {
	// Local is whether the page asking is on this machine. Set per request.
	Local        bool         `json:"local"`
	Businesses   []Business   `json:"businesses"`
	Capabilities []Capability `json:"capabilities"`
	Workflows    []Workflow   `json:"workflows"`
	Spend        Spend        `json:"spend"`
	Settings     Settings     `json:"settings"`
	Now          string       `json:"now"`
	// People is who may sign in, for the screen that manages them. Trimmed away
	// entirely for anybody who is not an admin: who else uses this, and which
	// businesses they have, is not a member's business.
	// No omitempty, deliberately. An empty list is the case where this matters
	// most: with nobody added there is nobody to manage, the card is the only way
	// to add the first person, and omitempty made the field vanish so the card was
	// never drawn. An owner gets [] and sees the card; a member gets null from
	// ForPerson and does not.
	People []PersonRow `json:"people"`
	// You is who is reading this, and whether they own the install. The viewer
	// cannot work it out for itself: a member's state and a fresh install's state
	// look alike, and the screens that are the owner's - the budget, the front
	// door, who may sign in, the switch that stops everything - have to be absent
	// rather than present and refused.
	You You `json:"you"`
	// VaultViewer is where a vault note can be read, if anything serves one.
	// Agents quote note titles as wikilinks because that is how the vault writes
	// them; with this the title is a link, and without it the brackets simply
	// come off. Empty is the normal case on a machine with no viewer.
	VaultViewer string `json:"vault_viewer,omitempty"`
	// Build changes whenever the service does. The viewer reloads itself when
	// it sees a new one: an app window can sit open for days, and "did you
	// reload?" is not a reasonable thing to ask somebody about their own app.
	Build string `json:"build"`
}

// Settings is how the harness behaves, as the runner reads it. Sent whole so
// the viewer shows what is true rather than what it last set.
type Settings struct {
	WaitAtGate    bool `json:"wait_at_gate"`
	MaxConcurrent int  `json:"max_concurrent"`
	MaxSteps      int  `json:"max_steps"`
	MaxRounds     int  `json:"max_rounds"`
	ShowDev       bool `json:"show_dev"`
	ShowWorkings  bool `json:"show_workings"`
}

// Capability is one thing an agent could be granted. Reach is the honest
// column: a connection that reaches nothing is a note on a form, and the
// viewer should say so before anybody grants it.
type Capability struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	Enabled  bool   `json:"enabled"`
	Approval string `json:"approval"`
	Reach    string `json:"reach"`
	Project  string `json:"project"`
	// What a person needs to manage one: how it is reached, the non-secret part
	// of where (a path, an address, a command), whether it has a key and whether
	// it wants one, which businesses may use it, and which agents hold it.
	How      string   `json:"how"`
	Where    string   `json:"where"`
	HasKey   bool     `json:"has_key"`
	NeedsKey bool     `json:"needs_key"`
	Projects []string `json:"projects"`
	HeldBy   []string `json:"held_by"`
	Dev      bool     `json:"dev,omitempty"`
	// BuiltIn is a capability KnockBot provides itself - nothing to set up, no
	// key, and it cannot be removed. Granting it is the whole of using it.
	BuiltIn bool `json:"built_in,omitempty"`
}

type Business struct {
	Name   string  `json:"name"`
	Label  string  `json:"label,omitempty"`
	Agents []Agent `json:"agents"`
	// Bot, group and pairing. A business with no chat is half set up, and the
	// viewer has to be able to say which half.
	Bot         string `json:"bot,omitempty"`
	ChatID      int64  `json:"chat_id,omitempty"`
	Forum       bool   `json:"forum"`
	Topics      int    `json:"topics"`
	PairCode    string `json:"pair_code,omitempty"`
	PairExpires string `json:"pair_expires,omitempty"`
	// Invite is the one tap that puts the bot in a group with the rights it
	// needs. Present as soon as there is a bot, because it is step one of
	// setup and step one of moving to a different group.
	Invite string `json:"invite,omitempty"`
	// Check is the last live look at the group. Setup is not finished because
	// a code was typed - it is finished when Telegram says the bot is an admin
	// in a forum where every agent has a topic.
	Check      *ChatCheck `json:"check,omitempty"`
	Report     string     `json:"report,omitempty"`
	ReportNext string     `json:"report_next,omitempty"`
	// Profile and Look: optional, owner-written, shown only where filled in.
	Profile map[string]string `json:"profile,omitempty"`
	Look    map[string]string `json:"look,omitempty"`
	// Routines is how many standing instructions its agents have, for the card.
	Routines int `json:"routines"`
}

// ChatCheck is what Telegram said about the group, and when. Each field is
// something that fails silently on its own: a bot that is not an admin cannot
// see messages, one without Manage Topics cannot make a thread, and a group
// with Topics off gives every agent the same one.
type ChatCheck struct {
	At      string   `json:"at"`
	Title   string   `json:"title,omitempty"`
	Forum   bool     `json:"forum"`
	Admin   bool     `json:"admin"`
	Topics  bool     `json:"manage_topics"`
	Missing []string `json:"missing,omitempty"`
	Err     string   `json:"error,omitempty"`
}

type Agent struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Job      string    `json:"job"`
	Operates string    `json:"operates"`
	Paused   bool      `json:"paused"`
	Skills   []string  `json:"skills"`
	Conns    []string  `json:"connections"`
	SpentWk  float64   `json:"spent_week"`
	Voice    string    `json:"voice"`
	Colour   string    `json:"colour,omitempty"`
	Shape    int       `json:"shape"`
	Eyes     int       `json:"eyes"`
	Grants   []string  `json:"grants"`
	Project  string    `json:"project"`
	Jobs     []Job     `json:"jobs"`
	Chat     []Line    `json:"chat"`
	Routines []Routine `json:"routines"`
	Dev      bool      `json:"dev,omitempty"`
	// ChatStart says work asked for in conversation goes straight on its list
	// rather than arriving as an offer to press.
	ChatStart bool `json:"chat_start,omitempty"`
	// Handoff is who this agent may give work to, and whether that work starts
	// on its own. Only meaningful when it holds the hand-off skill.
	Handoff *Handoff `json:"handoff,omitempty"`
}

// Handoff as the viewer shows it.
type Handoff struct {
	To    []string `json:"to"`
	Start bool     `json:"start"`
	Max   int      `json:"max"`
}

// Routine is a standing instruction as the viewer shows it: when, what, and
// what it checks before it spends anything.
type Routine struct {
	Dev        bool   `json:"dev,omitempty"`
	ID         string `json:"id"`
	Title      string `json:"title"`
	Details    string `json:"details"`
	Schedule   string `json:"schedule"`
	Understood string `json:"understood"`
	Workflow   string `json:"workflow,omitempty"`
	// Command makes this a command routine: the work is a shell command run
	// deterministically rather than a briefed job. A routine has a Workflow or
	// a Command, never both - the viewer shows whichever one is set.
	Command     string         `json:"command,omitempty"`
	Place       string         `json:"place,omitempty"`
	Enabled     bool           `json:"enabled"`
	NextRun     string         `json:"next_run,omitempty"`
	LastRun     string         `json:"last_run,omitempty"`
	Runs        int            `json:"runs"`
	Skipped     int            `json:"skipped"`
	LastCheck   string         `json:"last_check,omitempty"`
	LastVerdict string         `json:"last_verdict,omitempty"`
	Check       map[string]any `json:"check,omitempty"`
}

// Line is one thing said, by the agent, by you, or by the harness.
type Line struct {
	ID    string   `json:"id"`
	Job   string   `json:"job,omitempty"`
	Who   string   `json:"who"`
	Text  string   `json:"text"`
	Files []string `json:"files,omitempty"`
	Kind  string   `json:"kind,omitempty"`
	When  string   `json:"when"`
	// Options are the answers worth a tap, and PickMany says several of them can
	// be chosen together. They are carried here because the viewer draws a button
	// per option and a yes/no only when there are none - so a field missing from
	// this struct is a question that arrives with nothing to press, however
	// carefully the agent listed its choices.
	Options  []string `json:"options,omitempty"`
	PickMany bool     `json:"pick_many,omitempty"`
	// WantsWords says the answer is prose, so the viewer draws a field and no
	// yes-or-no pair. Carried for the same reason Options are: a field missing
	// from this struct is a question that arrives with nothing to answer it
	// with, however clearly the agent said what it wanted.
	WantsWords bool `json:"wants_words,omitempty"`
	// Answer is which of Options was taken. The viewer marks that one and dims
	// the rest, and once the job is closed it shows only the question and this.
	//
	// Carried here because the store having it is not the browser having it: this
	// struct is copied field by field from the chat line, and Options itself was
	// once missing from it - the whole store had the choices and the viewer drew a
	// bare yes/no.
	Answer string `json:"answer,omitempty"`
	// Propose is work offered but not started: a title, a brief, and a button.
	Propose *Proposal `json:"propose,omitempty"`
	// Progress is the job's plan and where it has got to, on one line that is
	// updated rather than replaced.
	Progress []Stage `json:"progress,omitempty"`
}

type Stage struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	State string `json:"state"`
}

type Proposal struct {
	Title string `json:"title"`
	Brief string `json:"brief"`
	// Repo is the codebase this work would be done in, and About what it was
	// approved under. Shown, because pressing Start on work that will edit
	// software should not be indistinguishable from pressing it on a blog post.
	Repo  string `json:"repo,omitempty"`
	About string `json:"about,omitempty"`
	// What was decided about the offer, and the job it became. Without these the
	// card keeps both buttons for ever: the work starts, and the sentence that
	// offered it still reads as a question nobody has answered.
	Started  string `json:"started,omitempty"`
	Declined string `json:"declined,omitempty"`
	Job      string `json:"job,omitempty"`
}

type Job struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	Brief    string   `json:"brief"`
	Asking   string   `json:"asking"`
	Options  []string `json:"options"`
	PickMany bool     `json:"pick_many,omitempty"`
	// WantsWords: the answer is prose. See the chat line's own field.
	WantsWords bool `json:"wants_words,omitempty"`
	// Held says the question is real and parked but has not been put in the
	// conversation yet, because this agent is already waiting on an answer.
	// Shown rather than hidden: a job listed as waiting on you with no question
	// anywhere in the thread is the more confusing of the two.
	Held      bool     `json:"held,omitempty"`
	GateStep  string   `json:"gate_step"`
	Step      string   `json:"step"`
	StepNo    int      `json:"step_no"`
	Round     int      `json:"round"`
	Workflow  string   `json:"workflow"`
	Note      string   `json:"note"`
	Spent     float64  `json:"spent"`
	Created   string   `json:"created"`
	Closed    string   `json:"closed"`
	Files     []string `json:"files"`
	Diff      string   `json:"diff"`
	Workspace string   `json:"workspace"`
	Updated   string   `json:"updated"`
	Dev       bool     `json:"dev,omitempty"`
	// NoteBy is the short code of whatever wrote Note, shown beside it so a
	// failure says which part of the harness ended the job rather than only
	// how it read. TimedOut and Retried separate one overrun from a job that
	// spent an hour overrunning again and again.
	NoteBy   string `json:"note_by,omitempty"`
	TimedOut int    `json:"timed_out,omitempty"`
	Retried  int    `json:"retried,omitempty"`
}

// Workflow is a recipe an agent can be given instead of a free-text brief.
type Workflow struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Summary string     `json:"summary"`
	Steps   int        `json:"steps"`
	Project string     `json:"project,omitempty"`
	Tool    bool       `json:"tool,omitempty"`
	Gates   int        `json:"gates"`
	Plan    []PlanStep `json:"plan"`
}

// PlanStep is one step of a workflow as a diagram needs it.
type PlanStep struct {
	ID   string `json:"id"`
	Do   string `json:"do"`
	Gate bool   `json:"gate"`
	// Kind is what sort of stop the step is, for colouring it the same way
	// everywhere: "gate" waits for your approval, "asks" asks you, "loop"
	// repeats until it is right, "report" reports back, "" just does the work.
	Kind string `json:"kind,omitempty"`
}

type Spend struct {
	Day       float64   `json:"day"`
	Week      float64   `json:"week"`
	BudgetDay float64   `json:"budget_day"`
	BudgetWk  float64   `json:"budget_week"`
	WarnAt    []float64 `json:"warn_at"`
}

// QueryFunc answers a question with a body.
type QueryFunc func(action, id, arg string) (body, why string)

// PreviewFunc fetches a link and reports what is there, as JSON.
type PreviewFunc func(url string) (body, why string)

// StateFunc is supplied by the command layer, which is where the stores live.
// PersonRow is somebody who may sign in, as a screen needs them. No hash, no
// salt, no session - none of that is drawn and none of it should travel.
type PersonRow struct {
	Email      string   `json:"email"`
	Name       string   `json:"name"`
	Admin      bool     `json:"admin"`
	Businesses []string `json:"businesses,omitempty"`
	// CanSignIn is false until a password is set. A screen has to show which,
	// because an unclaimed account otherwise looks like a working one.
	CanSignIn bool   `json:"can_sign_in"`
	LastSeen  string `json:"last_seen,omitempty"`
	Added     string `json:"added,omitempty"`
}

// You is the person a request was let in as, as a screen needs them.
//
// Admin here means what gated() decided for this request, not only what an
// account says: the desk is the owner with no account at all, and somebody a door
// vouched for who has no account is the owner as they always were. It is the same
// answer the server will give when the action arrives, which is the point - a
// button that is offered and then refused is worse than one that was never there.
type You struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
	Admin bool   `json:"admin"`
}

type StateFunc func() State

// DoFunc performs one action from the viewer and returns an error message, or
// "" when it worked.
type DoFunc func(action, id, arg string) string

// DoAsFunc is DoFunc that also names the person acting, for the record a
// question's answer and an approval leave behind. Optional: without it every
// viewer answer is filed under the owner.
type DoAsFunc func(action, id, arg, by string) string

// MayFunc answers whether a signed-in person may do this action to this thing, and
// says why not when they may not.
//
// Filtering what somebody reads is only half of it: an action names its subject,
// and a member who knows an id could otherwise act on a business they cannot see
// even though nothing ever showed it to them. The command layer answers because
// only it can turn an id into the business it belongs to.
//
// It is supplied by the command layer and consulted only for somebody signed in -
// the desk and Bridge keep the rules they already had.
type MayFunc func(who Person, action, id, arg string) string

// ReadFunc returns one file from a job's working copy, or a reason it cannot.
type ReadFunc func(id, name string) (string, string)

func (s *Server) apiState(w http.ResponseWriter, r *http.Request) {
	if s.State == nil {
		http.Error(w, "no state", http.StatusInternalServerError)
		return
	}
	st := s.State()
	// Whether the page is on the machine KnockBot runs on. It decides one thing
	// the page offers: opening a folder in the file manager, which opens on
	// *this* machine's screen - a phone on the portal would open a window
	// nobody can see, on a desk nobody is at.
	st.Local = direct(r)
	// Trimmed to what this person may see, here, because this is the only place
	// state leaves the building. Somebody signed in with a password gets their own
	// businesses and nothing else; the desk and Bridge are unchanged, which is
	// deliberate - this machine is Dale's, and being at it is the oldest
	// credential in the app.
	if who := WhoIs(r); who.SignedIn {
		st = st.ForPerson(who.Sees, who.Admin)
	}
	st.You = youFor(r)
	b, _ := json.Marshal(st)
	w.Header().Set("content-type", "application/json")
	_, _ = w.Write(b)
}

func (s *Server) apiDo(w http.ResponseWriter, r *http.Request) {
	if s.Do == nil {
		http.Error(w, "no actions", http.StatusInternalServerError)
		return
	}
	var req struct {
		Action string `json:"action"`
		ID     string `json:"id"`
		Arg    string `json:"arg"`
		// By names the person a trusted local client is acting for (the Vela
		// Desk resolves Dale or Devon through Bridge before it calls).
		// Honoured only for a direct loopback request; anyone else is named by
		// who they signed in as, never by what they say they are.
		By string `json:"by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	// Whether this is theirs to touch. Refused before anything reads the action,
	// so an action nobody thought about is refused rather than attempted: for a
	// member the safe default is no, and the guard says so by name.
	if who := WhoIs(r); who.SignedIn && s.May != nil {
		if why := s.May(who, req.Action, req.ID, req.Arg); why != "" {
			s.Log(fmt.Sprintf("refused %q on %q for %s: %s", req.Action, req.ID, who.Email, why))
			http.Error(w, why, http.StatusForbidden)
			return
		}
	}
	// Questions answered with a body rather than a status: the setup wizard's
	// thinking, a capability's test report, a job's step log. Which ones those
	// are comes from whoever registered them, never from a list kept here.
	//
	// file-open is deliberately not among them: it answers as plain text rather
	// than JSON, and is handled further down.
	if s.Questions[req.Action] && req.Action != "file-open" {
		if s.Query == nil {
			http.Error(w, "no query", http.StatusInternalServerError)
			return
		}
		body, why := s.Query(req.Action, req.ID, req.Arg)
		if why != "" {
			w.Header().Set("content-type", "application/json")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": why})
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(body))
		return
	}
	// A link preview is a fetch, not an action: it answers with what is at the
	// other end rather than changing anything here.
	if req.Action == "preview" {
		if s.Preview == nil {
			http.Error(w, "no preview", http.StatusInternalServerError)
			return
		}
		body, why := s.Preview(req.Arg)
		if why != "" {
			http.Error(w, why, http.StatusBadGateway)
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(body))
		return
	}
	// Opening a folder in the file manager happens on the machine KnockBot runs
	// on, so it is only for a request made on that machine.
	if req.Action == "folder-reveal" && !direct(r) {
		http.Error(w, "that opens on the machine KnockBot runs on, so it only works there", http.StatusForbidden)
		return
	}
	// A file from a business's or an agent's own folder, as text for the
	// pop-up window - the same shape as a job's file, from a different place.
	if req.Action == "file-open" {
		if s.Query == nil {
			http.Error(w, "no query", http.StatusInternalServerError)
			return
		}
		body, why := s.Query(req.Action, req.ID, req.Arg)
		if why != "" {
			http.Error(w, why, http.StatusNotFound)
			return
		}
		w.Header().Set("content-type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(body))
		return
	}
	// Reading a file wants the file, not a status.
	if req.Action == "read" {
		if s.Read == nil {
			http.Error(w, "no reader", http.StatusInternalServerError)
			return
		}
		body, why := s.Read(req.ID, req.Arg)
		if why != "" {
			http.Error(w, why, http.StatusNotFound)
			return
		}
		w.Header().Set("content-type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(body))
		return
	}
	by := ""
	if who := WhoIs(r); who.SignedIn && who.Name != "" {
		by = who.Name
	} else if direct(r) {
		by = cleanBy(req.By)
	}
	do := s.Do
	if s.DoAs != nil && by != "" {
		do = func(action, id, arg string) string { return s.DoAs(action, id, arg, by) }
	}
	if msg := do(req.Action, req.ID, req.Arg); msg != "" {
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
		return
	}
	s.Changed()
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- live feed

// watchers are the open viewers. A change wakes them rather than each of them
// asking every second: the interesting moments are rare and the waiting is
// long, which is the wrong shape for polling.
type watchers struct {
	mu sync.Mutex
	ch map[chan struct{}]bool
}

func (ws *watchers) add() chan struct{} {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.ch == nil {
		ws.ch = map[chan struct{}]bool{}
	}
	c := make(chan struct{}, 1)
	ws.ch[c] = true
	return c
}

func (ws *watchers) drop(c chan struct{}) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	delete(ws.ch, c)
	close(c)
}

func (ws *watchers) wake() {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	for c := range ws.ch {
		select {
		case c <- struct{}{}:
		default: // already pending; one nudge is enough
		}
	}
}

// Changed tells every open viewer that something moved.
func (s *Server) Changed() { s.watch.wake() }

func (s *Server) apiEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("content-type", "text/event-stream")
	w.Header().Set("cache-control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "event: hello\ndata: {}\n\n")
	flusher.Flush()

	c := s.watch.add()
	defer s.watch.drop(c)

	// A heartbeat as well as the wake-ups, so a proxy or an idle connection
	// does not quietly drop a viewer that is watching a three-minute step.
	// It is a comment, not an event: telling a viewer that something changed
	// every three seconds made the page rebuild itself that often, which looks
	// like reloading and throws away whatever is being typed.
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			fmt.Fprint(w, ": still here\n\n")
		case <-c:
			fmt.Fprint(w, "event: change\ndata: {}\n\n")
		}
		flusher.Flush()
	}
}

// cleanBy keeps a claimed name to something that can only be a name: letters,
// spaces, dots, hyphens and apostrophes, at most 40 characters.
func cleanBy(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsLetter(r) || r == ' ' || r == '.' || r == '-' || r == '\'' {
			b.WriteRune(r)
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
