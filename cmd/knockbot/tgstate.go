package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// One bot per business. The group is the business's workspace, each topic is an
// agent in it, and a job is a message in that agent's thread.
//
// Businesses are few and long-lived, so the one manual step - making a bot at
// BotFather - is paid roughly never. Agents are many and created in
// conversation, which is why they are topics rather than bots.

type business struct {
	// Name is the project id every job carries. It never changes: it is on
	// disk, in every job and in every workspace path.
	Name string `json:"name"`
	// Label is what people call it. Free text, and only ever displayed.
	Label string `json:"label,omitempty"`
	// Bot is the @username of this business's bot, remembered when the token is
	// accepted so that showing it later does not mean asking Telegram.
	Bot    string `json:"bot,omitempty"`
	ChatID int64  `json:"chat_id"`
	Forum  bool   `json:"forum"`
	// Topics maps an agent to its thread in this business's group.
	Topics map[string]int64 `json:"topics,omitempty"`
	// Board is what the numbers on the last job list referred to, per business.
	Board []string `json:"board,omitempty"`
	// Pending is a conversation in progress in this group.
	Pending *pending `json:"pending,omitempty"`
	// AwaitingNote is a job expecting feedback rather than an answer.
	AwaitingNote string `json:"awaiting_note,omitempty"`
	// SpendReport is when the weekly cost goes to the group, in the same plain
	// English a routine takes. Empty means nobody asked for one.
	SpendReport string `json:"spend_report,omitempty"`
	SpendNext   string `json:"spend_next,omitempty"`
	// Check is the last live look at the group: what Telegram answered, and
	// when. Stored rather than asked on every read, so drawing the viewer
	// costs nothing and the answer is still the real one.
	Check *chatCheck `json:"check,omitempty"`
	// PairCode is an outstanding offer to claim this business's group.
	PairCode    string `json:"pair_code,omitempty"`
	PairExpires string `json:"pair_expires,omitempty"`

	// Profile is what the business is, in its owner's words. Every field is
	// optional; an empty one is simply not shown and not told to anyone.
	Profile *bizProfile `json:"profile,omitempty"`
	// Look is how it appears: a logo, a monogram, or - when nobody has chosen -
	// the mark derived from its name, the same way an agent starts.
	Look *bizLook `json:"look,omitempty"`
}

type bizProfile struct {
	// What a business is asked for. Owner-facing: read by a screen and by nothing
	// else, which is a kind of field and not an oversight. docs/00-STANDARDS.md §5.
	Website string `json:"website,omitempty"` // where it lives online
	Notes   string `json:"notes,omitempty"`   // what every agent here should know

	// Retired, and kept only so the text already in them survives being read
	// once. retireOldProfileFields moves it into Notes and empties these, so a
	// business saved since then has none of them on disk. They can go when no
	// stored business still carries one.
	About    string `json:"about,omitempty"`
	Offers   string `json:"offers,omitempty"`
	Audience string `json:"audience,omitempty"`
	Voice    string `json:"voice,omitempty"`
}

// bizLook: Kind is "logo", "monogram", or "" for the derived mark.
type bizLook struct {
	Kind    string `json:"kind,omitempty"`
	Colour  string `json:"colour,omitempty"`
	Letters string `json:"letters,omitempty"`
	Logo    string `json:"logo,omitempty"` // file name inside the business's .knockbot folder
}

type tgState struct {
	Businesses map[string]*business `json:"businesses"`
}

func (a *app) tgStatePath() string { return filepath.Join(a.layout.State, "telegram.json") }

func (a *app) loadTG() *tgState {
	st := &tgState{Businesses: map[string]*business{}}
	_ = store.ReadJSON(a.tgStatePath(), st)
	if st.Businesses == nil {
		st.Businesses = map[string]*business{}
	}
	// The four retired description fields keep their text, folded into notes. Here
	// because this is the one place a business is read, and it is a no-op once the
	// fields are empty. See bizretire.go.
	for _, b := range st.Businesses {
		b.retireOldProfileFields()
	}
	return st
}

func (a *app) saveTG(st *tgState) error {
	return store.WriteJSON(a.tgStatePath(), st)
}

// updateBusiness reads, changes and writes under the file lock, because the
// service and the CLI both hold this file.
func (a *app) updateBusiness(name string, fn func(*business)) error {
	return store.WithLock(a.tgStatePath(), func() error {
		st := a.loadTG()
		b, ok := st.Businesses[name]
		if !ok {
			b = &business{Name: name}
			st.Businesses[name] = b
		}
		fn(b)
		return a.saveTG(st)
	})
}

func (a *app) businessNamed(name string) *business {
	return a.loadTG().Businesses[name]
}

// businessForChat says which business a message belongs to. The group is the
// business, so there is never a question of which one was meant.
func (a *app) businessForChat(chat int64) *business {
	for _, b := range a.loadTG().Businesses {
		if b.ChatID == chat {
			return b
		}
	}
	return nil
}

func (a *app) businessNames() []string {
	st := a.loadTG()
	out := make([]string, 0, len(st.Businesses))
	for name := range st.Businesses {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------- tokens

// tokenPathFor keeps one token per business, each readable only by you. A token
// is the whole bot, so they do not share a file and none of them go in the
// vault or the repo.
func (a *app) tokenPathFor(name string) string {
	return filepath.Join(a.confDir(), "telegram", name+".token")
}

func (a *app) readToken(name string) (string, error) {
	raw, err := os.ReadFile(a.tokenPathFor(name))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func (a *app) writeToken(name, token string) error {
	dir := filepath.Dir(a.tokenPathFor(name))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(a.tokenPathFor(name), []byte(token+"\n"), 0o600)
}

// botFor returns a bot that can SEND to this business, or nil with a reason.
// Sending needs a chat; listening does not - see listenBot.
func (a *app) botFor(name string) (*telegram.Bot, string) {
	token, err := a.readToken(name)
	if err != nil {
		// Not an error. A business without Telegram is a supported way to run:
		// the viewer is the whole interface, and knocks arrive there.
		return nil, fmt.Sprintf("%s is not on Telegram", name)
	}
	b := a.businessNamed(name)
	if b == nil || b.ChatID == 0 {
		return nil, fmt.Sprintf("%s is not paired — run: knockbot business pair %s", name, name)
	}
	return a.followMigrations(name, telegram.New(token, b.ChatID)), ""
}

// followMigrations makes a bot write down where its group went.
//
// A group that is given Topics becomes a supergroup under a new id, and the
// client follows that move on its own - but only for as long as it is in memory.
// Without this the next process starts on the retired id again, and it looks like
// the move never happened. It is set here, where bots are made, rather than at
// each call site: the one place it was missing was the one place it mattered.
func (a *app) followMigrations(name string, b *telegram.Bot) *telegram.Bot {
	if b == nil {
		return nil
	}
	b.OnMigrate = func(to int64) {
		if biz := a.businessNamed(name); biz != nil && biz.ChatID == to {
			return
		}
		_ = a.updateBusiness(name, func(x *business) { x.ChatID = to })
		fmt.Printf("*** %s: its group became a supergroup, now %d\n", name, to)
	}
	return b
}

// listenBot needs only a token. An unpaired business still has to be listened
// to, because pairing happens by someone sending a code to the bot - requiring
// a chat before polling is a deadlock: nothing can pair because nothing is
// listening, and nothing listens because nothing is paired.
func (a *app) listenBot(name string) (*telegram.Bot, string) {
	token, err := a.readToken(name)
	if err != nil {
		return nil, fmt.Sprintf("%s is not on Telegram", name)
	}
	chat := int64(0)
	if b := a.businessNamed(name); b != nil {
		chat = b.ChatID
	}
	return a.followMigrations(name, telegram.New(token, chat)), ""
}

// botForJob is how a knock finds its way home: by the job's business.
func (a *app) botForJob(t store.Task) (*telegram.Bot, string) {
	if t.Project == "" {
		return nil, "the job has no business"
	}
	return a.botFor(t.Project)
}
