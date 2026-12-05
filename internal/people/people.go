// Package people is who may use KnockBot, and which businesses each of them sees.
//
// It exists because the app had one user. Everything is keyed on a business, and
// "who is asking" was answered at the door — by being on this machine, or by
// Bridge naming you — and then thrown away. With Avery and Devon building
// their own agents that is no longer enough: the business has to be a boundary
// somebody is on one side of.
//
// A person is a row here, a password they set, and the businesses they may see.
// Admin means Dale: every business, and the things only an owner may do.
//
// No dependencies. Passwords are PBKDF2-SHA256 from crypto/pbkdf2, which is in
// the standard library as of Go 1.24 — this package is the first thing in KnockBot
// that needed password hashing and it was not worth the project's first
// dependency.
package people

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Iterations for a new password. High enough to cost real time on a stolen file,
// low enough that a sign-in is not noticeable. Stored per hash, so raising it
// later does not invalidate anybody.
const Iterations = 210_000

// SessionDays is how long a sign-in lasts. Long, because this is a tool somebody
// keeps open all day and a working session that expires mid-job is its own bug.
const SessionDays = 30

type Person struct {
	// Email is the id: it is what somebody types to sign in, and it never changes
	// once it exists. Lower-cased on the way in.
	Email string `json:"email"`
	Name  string `json:"name"`
	// Admin is Dale. Every business, and the owner-only actions.
	Admin bool `json:"admin"`
	// Businesses this person may see. Ignored when Admin.
	Businesses []string `json:"businesses"`
	// Hash and Salt are the password. Empty Hash means the account exists and has
	// no password yet — it cannot sign in, and it is not a way in either.
	Hash  string `json:"hash,omitempty"`
	Salt  string `json:"salt,omitempty"`
	Iter  int    `json:"iter,omitempty"`
	Added string `json:"added,omitempty"`
	// LastSeen is only ever for a person to read: who is actually using this.
	LastSeen string `json:"last_seen,omitempty"`
}

// CanSignIn is whether a password has been set. An account is made by an admin
// and claimed by its owner, so a row without one exists and is not a way in — and
// a list of people has to say which is which, or an unclaimed account looks like a
// working one.
func (p Person) CanSignIn() bool { return p.Hash != "" }

// Sees is whether this person may see that business at all. Every read of
// anything belonging to a business goes through here.
func (p Person) Sees(business string) bool {
	// The empty business is checked before Admin on purpose. This answers "may
	// this person see that named business", and an unnamed one is not a business:
	// something shared by every business is visible because its own list of
	// businesses is empty, never because Sees("") said yes. Admin first made the
	// answer depend on who was asking about nothing.
	if business == "" {
		return false
	}
	if p.Admin {
		return true
	}
	for _, b := range p.Businesses {
		if strings.EqualFold(b, business) {
			return true
		}
	}
	return false
}

type session struct {
	Email   string `json:"email"`
	Expires string `json:"expires"`
}

type Book struct {
	mu       sync.Mutex
	path     string
	People   []Person           `json:"people"`
	Sessions map[string]session `json:"sessions"`
}

// Open reads the book, or starts one. No people is not an error: it is a fresh
// install, and the first thing it needs is somebody to make the rest.
func Open(path string) (*Book, error) {
	b := &Book{path: path, Sessions: map[string]session{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return b, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, b); err != nil {
		return nil, fmt.Errorf("%s is not readable as a people file: %w", path, err)
	}
	if b.Sessions == nil {
		b.Sessions = map[string]session{}
	}
	b.path = path
	return b, nil
}

func (b *Book) save() error {
	if err := os.MkdirAll(filepath.Dir(b.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	// 0600: this file holds password hashes and live session tokens.
	return os.WriteFile(b.path, raw, 0o600)
}

func norm(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// All is everyone, for a screen that lists them. Never carries a hash out.
func (b *Book) All() []Person {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]Person, 0, len(b.People))
	for _, p := range b.People {
		p.Hash, p.Salt = "", ""
		out = append(out, p)
	}
	return out
}

// Find one by email, without the password.
func (b *Book) Find(email string) (Person, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range b.People {
		if p.Email == norm(email) {
			p.Hash, p.Salt = "", ""
			return p, true
		}
	}
	return Person{}, false
}

// Count is how many people exist. Zero means nobody can sign in yet.
func (b *Book) Count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.People)
}

// Add makes a person with no password. They cannot sign in until one is set,
// which is deliberate: an account is created by an admin and claimed by its
// owner, so an unclaimed row is never a way in.
func (b *Book) Add(p Person) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	p.Email = norm(p.Email)
	if p.Email == "" || !strings.Contains(p.Email, "@") {
		return fmt.Errorf("that is not an email address")
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("a person needs a name")
	}
	for _, other := range b.People {
		if other.Email == p.Email {
			return fmt.Errorf("%s is already here", p.Email)
		}
	}
	p.Hash, p.Salt, p.Iter = "", "", 0
	p.Added = time.Now().Format("2006-01-02")
	b.People = append(b.People, p)
	return b.save()
}

// Update changes a person. The password is not reachable from here.
func (b *Book) Update(email string, fn func(*Person)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.People {
		if b.People[i].Email != norm(email) {
			continue
		}
		keepHash, keepSalt, keepIter := b.People[i].Hash, b.People[i].Salt, b.People[i].Iter
		fn(&b.People[i])
		b.People[i].Email = norm(email) // the id never changes
		b.People[i].Hash, b.People[i].Salt, b.People[i].Iter = keepHash, keepSalt, keepIter
		return b.save()
	}
	return fmt.Errorf("nobody here with the address %s", email)
}

// Remove takes a person out and ends their sessions. Without the second half a
// removed person keeps working until their cookie happens to expire.
func (b *Book) Remove(email string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	email = norm(email)
	out := b.People[:0]
	found := false
	for _, p := range b.People {
		if p.Email == email {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return fmt.Errorf("nobody here with the address %s", email)
	}
	b.People = out
	for token, s := range b.Sessions {
		if s.Email == email {
			delete(b.Sessions, token)
		}
	}
	return b.save()
}

// MinPassword is the shortest one allowed. Nine, at Dale's call: the number is
// a trade and this is the one he wants. Length is still the part that helps, so
// what the app says when it refuses one asks for a phrase rather than for
// punctuation - and it reads the number from here, because a rule written twice
// is a rule that will disagree with itself.
const MinPassword = 9

// SetPassword sets or replaces one, and ends every existing session for that
// person: a password change is what somebody does when they think a session is
// not theirs any more.
func (b *Book) SetPassword(email, password string) error {
	if len(password) < MinPassword {
		return fmt.Errorf("a password needs at least %d characters — length is the "+
			"only part of this that reliably helps, so pick a phrase rather than %d "+
			"clever characters", MinPassword, len(password))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	email = norm(email)
	for i := range b.People {
		if b.People[i].Email != email {
			continue
		}
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return err
		}
		key, err := pbkdf2.Key(sha256.New, password, salt, Iterations, 32)
		if err != nil {
			return err
		}
		b.People[i].Salt = base64.RawStdEncoding.EncodeToString(salt)
		b.People[i].Hash = base64.RawStdEncoding.EncodeToString(key)
		b.People[i].Iter = Iterations
		for token, s := range b.Sessions {
			if s.Email == email {
				delete(b.Sessions, token)
			}
		}
		return b.save()
	}
	return fmt.Errorf("nobody here with the address %s", email)
}

// SignIn checks a password and returns a session token.
//
// The comparison is constant time, and a wrong address costs the same as a wrong
// password — an error that distinguishes them tells a stranger which addresses
// exist here.
func (b *Book) SignIn(email, password string) (string, Person, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	email = norm(email)
	var found *Person
	for i := range b.People {
		if b.People[i].Email == email {
			found = &b.People[i]
			break
		}
	}
	wrong := fmt.Errorf("that address and password do not go together")
	if found == nil || found.Hash == "" {
		// Spend the time anyway. Answering an unknown address instantly is how a
		// stranger learns which addresses are real without ever signing in.
		salt := make([]byte, 16)
		_, _ = pbkdf2.Key(sha256.New, password, salt, Iterations, 32)
		return "", Person{}, wrong
	}
	salt, err := base64.RawStdEncoding.DecodeString(found.Salt)
	if err != nil {
		return "", Person{}, wrong
	}
	iter := found.Iter
	if iter <= 0 {
		iter = Iterations
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iter, 32)
	if err != nil {
		return "", Person{}, wrong
	}
	want, err := base64.RawStdEncoding.DecodeString(found.Hash)
	if err != nil {
		return "", Person{}, wrong
	}
	if subtle.ConstantTimeCompare(key, want) != 1 {
		return "", Person{}, wrong
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", Person{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	b.Sessions[token] = session{
		Email:   email,
		Expires: time.Now().AddDate(0, 0, SessionDays).Format(time.RFC3339),
	}
	found.LastSeen = time.Now().Format("2006-01-02 15:04")
	who := *found
	who.Hash, who.Salt = "", ""
	return token, who, b.save()
}

// Whose says which person a session token belongs to, and forgets it if it has
// expired. A token for somebody who has since been removed resolves to nobody.
func (b *Book) Whose(token string) (Person, bool) {
	if token == "" {
		return Person{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	s, ok := b.Sessions[token]
	if !ok {
		return Person{}, false
	}
	if when, err := time.Parse(time.RFC3339, s.Expires); err != nil || time.Now().After(when) {
		delete(b.Sessions, token)
		_ = b.save()
		return Person{}, false
	}
	for _, p := range b.People {
		if p.Email == s.Email {
			p.Hash, p.Salt = "", ""
			return p, true
		}
	}
	delete(b.Sessions, token)
	_ = b.save()
	return Person{}, false
}

// SignOut ends one session.
func (b *Book) SignOut(token string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.Sessions[token]; ok {
		delete(b.Sessions, token)
		_ = b.save()
	}
}
