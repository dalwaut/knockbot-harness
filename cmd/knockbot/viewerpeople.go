package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/people"
	"github.com/dalwaut/knockbot-harness/internal/server"
)

// Managing people from the app. Owner-only, enforced in the server's ownerOnly
// list, because a member who could grant themselves a business would make the
// whole boundary decorative.

// peopleRows is the list as a screen needs it: no hash, no salt, no session.
func (a *app) peopleRows() []server.PersonRow {
	// Empty, not nil: nil serialises to null, which the viewer reads as "not for
	// you" and hides the card - including when there is nobody yet and the card is
	// the only way to add the first person.
	out := []server.PersonRow{}
	for _, p := range a.people.All() {
		out = append(out, server.PersonRow{
			Email: p.Email, Name: p.Name, Admin: p.Admin,
			Businesses: p.Businesses, CanSignIn: p.CanSignIn(),
			LastSeen: p.LastSeen, Added: p.Added,
		})
	}
	return out
}

func (a *app) viewerPersonAdd(payload string, log func(string)) string {
	var in struct {
		Email      string   `json:"email"`
		Name       string   `json:"name"`
		Admin      bool     `json:"admin"`
		Businesses []string `json:"businesses"`
	}
	if err := json.Unmarshal([]byte(payload), &in); err != nil {
		return "could not read that"
	}
	if err := a.people.Add(people.Person{
		Email: in.Email, Name: in.Name, Admin: in.Admin, Businesses: in.Businesses,
	}); err != nil {
		return err.Error()
	}
	log("*** " + strings.ToLower(in.Email) + " added, with no password yet")
	return ""
}

// viewerPersonPassword sets one. The value is never logged and never comes back;
// the only thing said out loud is whose it was.
func (a *app) viewerPersonPassword(email, password string, log func(string)) string {
	if err := a.people.SetPassword(email, password); err != nil {
		return err.Error()
	}
	log("*** password set for " + strings.ToLower(email) + "; their sessions are ended")
	return ""
}

func (a *app) viewerPersonBusinesses(email, payload string, log func(string)) string {
	var list []string
	if err := json.Unmarshal([]byte(payload), &list); err != nil {
		return "could not read that list"
	}
	var keep []string
	for _, b := range list {
		if b = strings.TrimSpace(b); b == "" {
			continue
		}
		if a.businessNamed(b) == nil {
			return "there is no business called " + b
		}
		keep = append(keep, b)
	}
	if err := a.people.Update(email, func(p *people.Person) { p.Businesses = keep }); err != nil {
		return err.Error()
	}
	log(fmt.Sprintf("*** %s now sees: %s", strings.ToLower(email),
		orBlank(strings.Join(keep, ", "))))
	return ""
}

func (a *app) viewerPersonAdmin(email, arg string, log func(string)) string {
	on := arg == "on" || arg == "true"
	// The last admin cannot stop being one. Nobody left who can add people, set a
	// password or take an admin back is a locked door with the key inside.
	if !on {
		left := 0
		for _, p := range a.people.All() {
			if p.Admin && !strings.EqualFold(p.Email, email) {
				left++
			}
		}
		if left == 0 {
			return "that is the only owner — make somebody else an owner first, or " +
				"there is nobody left who can add people or set a password"
		}
	}
	if err := a.people.Update(email, func(p *people.Person) { p.Admin = on }); err != nil {
		return err.Error()
	}
	log(fmt.Sprintf("*** %s owner: %v", strings.ToLower(email), on))
	return ""
}

func (a *app) viewerPersonRemove(email string, log func(string)) string {
	left := 0
	for _, p := range a.people.All() {
		if p.Admin && !strings.EqualFold(p.Email, email) {
			left++
		}
	}
	if me, ok := a.people.Find(email); ok && me.Admin && left == 0 {
		return "that is the only owner — removing them leaves nobody who can add " +
			"people or set a password"
	}
	if err := a.people.Remove(email); err != nil {
		return err.Error()
	}
	log("*** " + strings.ToLower(email) + " removed, and their sessions ended")
	return ""
}
