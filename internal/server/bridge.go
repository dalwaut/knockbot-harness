package server

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// The second door.
//
// On the desktop the viewer answers only requests made on this machine
// (direct). On homeserver that rule would refuse the one shape the viewer has
// to accept: a request forwarded by Bridge, which is what a tile is. So a
// second door exists, and it is the only other one: Bridge says who is
// holding the cookie, and nothing here keeps its own list of people.
//
// The rules, in order:
//
//   - A public request (through the Funnel) is refused whatever it carries.
//   - A direct request on this machine is the desk, as before.
//   - Otherwise the cookie goes to Bridge. It must answer, this app's own
//     tile URL must be in the tools it lists for that person, and the person
//     must be one of ours. Anything else - including Bridge being down - is
//     a refusal.
//
// Disabled unless configured, so the desktop is untouched.

// Person is who Bridge says is asking.
type Person struct {
	Name  string `json:"user"`
	Role  string `json:"role"`
	Admin bool   `json:"admin"`
	// Email is who this is, when they signed in with a password. Empty for the
	// desk and for a person Bridge named.
	Email string `json:"email,omitempty"`
	// Businesses they may see. Empty and not Admin means they see none, which is
	// what a brand new account should see until somebody gives it one.
	Businesses []string `json:"businesses,omitempty"`
	// Owner is what the door decided for this request: may they type a key, work
	// the controls, manage people. Not serialised - it is this server's answer
	// about this request, never something a gateway gets to tell us.
	Owner bool `json:"-"`
	// SignedIn distinguishes "a person with no businesses" from "nobody", which
	// otherwise look identical and must not: the desk is nobody and sees
	// everything, an account with nothing granted is somebody and sees nothing.
	SignedIn bool `json:"signed_in,omitempty"`
}

// Sees is whether this person may see that business.
//
// It delegates rather than reimplementing, because two copies of a permission
// rule is how the copies drift apart, and the one that was not consulted is
// always the one that was right.
func (p Person) Sees(business string) bool {
	return people.Person{Admin: p.Admin, Businesses: p.Businesses}.Sees(business)
}

type bridgeTool struct {
	// Bridge's id is its sqlite row number, so it arrives as a JSON number -
	// and a tile's row carries fields we do not model. Decoding is strict about
	// types and not about extra fields, so the id is read as whatever it is:
	// nothing here uses it, and typing it `string` refused every signed-in
	// person while an unauthenticated probe still passed.
	ID   any    `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

type bridgeReply struct {
	Person
	Tools []bridgeTool `json:"tools"`
}

// Bridge asks Bridge who is holding a cookie.
type Bridge struct {
	// API is Bridge's tools endpoint, e.g. http://127.0.0.1:8447/api/tools.
	// Empty means the whole door is shut.
	API string
	// URL is this app's own tile URL. It has to appear in the tools Bridge
	// lists for that person, or they were never granted this app.
	URL string
	// People who may use the viewer, lowercased. Empty means nobody - a list
	// nobody is on is safer than a list everybody is on.
	People []string
	// Keys are the people who may type a key or work the controls. Empty means
	// admins only.
	Keys   []string
	Client *http.Client

	mu   sync.Mutex
	seen map[string]remembered
}

type remembered struct {
	who  Person
	why  string
	till time.Time
}

// BridgeFromEnv builds the gate from the environment, or nil when it is not
// configured. The desktop sets none of these.
func BridgeFromEnv() *Bridge {
	api := strings.TrimSpace(os.Getenv("KNOCKBOT_BRIDGE_API"))
	if api == "" {
		return nil
	}
	return &Bridge{
		API:    api,
		URL:    strings.TrimSpace(os.Getenv("KNOCKBOT_BRIDGE_URL")),
		People: names(os.Getenv("KNOCKBOT_BRIDGE_PEOPLE")),
		Keys:   names(os.Getenv("KNOCKBOT_BRIDGE_KEYS")),
	}
}

func names(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func has(list []string, name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range list {
		if p == name {
			return true
		}
	}
	return false
}

// Who returns the person behind a request, or the reason it is refused.
func (b *Bridge) Who(r *http.Request) (Person, string) {
	if b == nil || b.API == "" {
		return Person{}, "Bridge is not configured"
	}
	cookie := r.Header.Get("Cookie")
	if strings.TrimSpace(cookie) == "" {
		return Person{}, "no sign-in"
	}
	if who, why, ok := b.recall(cookie); ok {
		return who, why
	}
	who, why := b.ask(cookie)
	b.remember(cookie, who, why)
	return who, why
}

// MaySetKeys reports whether this person may type a key or work the controls.
func (b *Bridge) MaySetKeys(who Person) bool {
	if len(b.Keys) > 0 {
		return has(b.Keys, who.Name)
	}
	return who.Admin || strings.EqualFold(who.Role, "owner")
}

func (b *Bridge) ask(cookie string) (Person, string) {
	req, err := http.NewRequest("GET", b.API, nil)
	if err != nil {
		return Person{}, "could not ask Bridge"
	}
	req.Header.Set("Cookie", cookie)
	cl := b.Client
	if cl == nil {
		cl = &http.Client{Timeout: 4 * time.Second}
	}
	res, err := cl.Do(req)
	if err != nil {
		// Fail closed. A gateway that cannot be reached is not a gateway that
		// said yes.
		return Person{}, "Bridge did not answer"
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Person{}, "Bridge did not recognise the sign-in"
	}
	var reply bridgeReply
	if err := json.NewDecoder(res.Body).Decode(&reply); err != nil {
		return Person{}, "Bridge answered in a way that could not be read"
	}
	if strings.TrimSpace(reply.Name) == "" {
		return Person{}, "Bridge named nobody"
	}
	if !has(b.People, reply.Name) {
		return Person{}, "this app is not for " + reply.Name
	}
	// The grant is per person and per app: the tile has to be one of theirs.
	if b.URL != "" && !listed(reply.Tools, b.URL) {
		return Person{}, reply.Name + " has not been given this app"
	}
	return reply.Person, ""
}

func listed(tools []bridgeTool, url string) bool {
	want := strings.TrimRight(strings.ToLower(strings.TrimSpace(url)), "/")
	for _, t := range tools {
		if strings.TrimRight(strings.ToLower(strings.TrimSpace(t.URL)), "/") == want {
			return true
		}
	}
	return false
}

// The viewer asks often - state, events, every action - and Bridge is one
// process on this box. An answer is held briefly: long enough to keep a page
// from hammering it, short enough that taking somebody's access away takes
// effect while they are still looking at the page.
const (
	rememberYes = 15 * time.Second
	rememberNo  = 5 * time.Second
)

func (b *Bridge) recall(cookie string) (Person, string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	got, ok := b.seen[cookie]
	if !ok || time.Now().After(got.till) {
		return Person{}, "", false
	}
	return got.who, got.why, true
}

func (b *Bridge) remember(cookie string, who Person, why string) {
	for_ := rememberYes
	if why != "" {
		for_ = rememberNo
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seen == nil {
		b.seen = map[string]remembered{}
	}
	// Bounded: a cookie per device, not per request, but never let it grow
	// without limit.
	if len(b.seen) > 64 {
		now := time.Now()
		for k, v := range b.seen {
			if now.After(v.till) {
				delete(b.seen, k)
			}
		}
		if len(b.seen) > 64 {
			b.seen = map[string]remembered{}
		}
	}
	b.seen[cookie] = remembered{who: who, why: why, till: time.Now().Add(for_)}
}
