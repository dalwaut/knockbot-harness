package server

import (
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// The sign-in, for the people who are not at this machine.
//
// The desk is still the desk: a request made on the machine KnockBot runs on is
// let in as the owner with no password, which is how it has always worked and is
// the oldest credential here. This is for Avery and Devon, on their own
// machines, who need to be somebody in particular so that a business can be a
// boundary.
//
// Session cookie, not a signed token. The token is random and the server holds
// what it means, so ending a session is deleting a row rather than hoping a
// clock runs out — which matters because ending one is exactly what somebody
// wants when they think a session is not theirs.
const sessionCookie = "kb_session"

// People is the book of who may sign in. nil means nobody can: sign-in is off and
// the only way in is the desk.
type PeopleBook interface {
	SignIn(email, password string) (string, people.Person, error)
	// Find and All are how a door that names somebody some other way - the portal
	// by their Tailscale login, Bridge by their display name - asks whether
	// that name has an account here, so the account decides what they are rather
	// than the door.
	Find(email string) (people.Person, bool)
	All() []people.Person
	Whose(token string) (people.Person, bool)
	SignOut(token string)
	Count() int
}

// signedIn resolves the cookie to a person, or says there is nobody.
func (s *Server) signedIn(r *http.Request) (Person, bool) {
	if s.People == nil {
		return Person{}, false
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return Person{}, false
	}
	who, ok := s.People.Whose(c.Value)
	if !ok {
		return Person{}, false
	}
	return personFrom(who), true
}

// personFrom is an account as a request's person. One function, because three
// doors build this and a field one of them forgot is a permission one of them
// gets wrong.
func personFrom(who people.Person) Person {
	return Person{
		Name: who.Name, Email: who.Email, Admin: who.Admin,
		Businesses: who.Businesses, SignedIn: true,
		Role: map[bool]string{true: "owner", false: "member"}[who.Admin],
	}
}

// asAccount is who the book says this is, when a door names somebody some other
// way.
//
// Every door has its own idea of a name and its own idea of how much that is
// worth: the portal list was written when everybody on it was Dale on a phone,
// and Bridge hands the owner's role to whoever holds the PIN. Neither is a
// statement about which businesses somebody may see, and an account is - so when
// there is an account, it wins, and the door only decides whether to open.
func (s *Server) asAccount(email, name string) (Person, bool) {
	if s.People == nil {
		return Person{}, false
	}
	if e := strings.TrimSpace(email); e != "" {
		if who, ok := s.People.Find(e); ok {
			return personFrom(who), true
		}
	}
	// A display name is not an email, so the book has to be asked by name too -
	// and only an unambiguous answer counts. Two people with one name resolving to
	// whichever was added first is how somebody ends up with somebody else's view.
	if n := strings.TrimSpace(name); n != "" {
		var hit people.Person
		found := 0
		for _, p := range s.People.All() {
			if strings.EqualFold(strings.TrimSpace(p.Name), n) {
				hit, found = p, found+1
			}
		}
		if found == 1 {
			return personFrom(hit), true
		}
	}
	return Person{}, false
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if s.People == nil {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		s.loginPage(w, "", "")
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	token, who, err := s.People.SignIn(email, r.FormValue("password"))
	if err != nil {
		// The address is kept so it does not have to be typed twice; the reason is
		// the same whichever half was wrong.
		s.Log(fmt.Sprintf("sign-in refused for %q", email))
		s.loginPage(w, email, err.Error())
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		// Secure whenever the request arrived over TLS. Not hard-coded, because
		// the desk reaches this over plain http on loopback and a Secure cookie
		// would silently never be stored.
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		MaxAge: people.SessionDays * 24 * 60 * 60,
	})
	s.Log(fmt.Sprintf("*** %s signed in", who.Email))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && s.People != nil {
		s.People.SignOut(c.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true, MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// loginPage is deliberately its own small page rather than the viewer with a form
// on it: nothing about the app should load for somebody who is not in yet.
func (s *Server) loginPage(w http.ResponseWriter, email, why string) {
	w.Header().Set("content-type", "text/html; charset=utf-8")
	// A refused sign-in is not cacheable, and neither is the form.
	w.Header().Set("cache-control", "no-store")
	var b strings.Builder
	data := struct {
		Email, Why string
		Empty      bool
	}{Email: email, Why: why, Empty: s.People.Count() == 0}
	_ = loginTmpl.Execute(&b, data)
	_, _ = w.Write([]byte(b.String()))
}

var loginTmpl = template.Must(template.New("login").Parse(`<!doctype html>
<html><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>KnockBot</title>
<style>
  :root { color-scheme: dark light; --bg:#15151a; --fg:#e9e9ee; --line:#2c2c34;
          --pri:#8b6fe8; --sub:#9a9aa6; }
  @media (prefers-color-scheme: light) {
    :root { --bg:#f6f6f8; --fg:#1a1a1f; --line:#dcdce2; --sub:#66666f; }
  }
  * { box-sizing: border-box; }
  body { margin:0; min-height:100dvh; display:grid; place-items:center;
         background:var(--bg); color:var(--fg);
         font:15px/1.5 ui-sans-serif,system-ui,-apple-system,sans-serif; padding:16px; }
  form, .note { width:100%; max-width:22rem; }
  h1 { font-size:1.15rem; margin:0 0 .25rem; }
  p.sub { color:var(--sub); margin:0 0 1.25rem; }
  label { display:block; margin:.75rem 0 .25rem; color:var(--sub); font-size:.85rem; }
  input { width:100%; padding:.6rem .7rem; border-radius:9px; font-size:1rem;
          border:1px solid var(--line); background:transparent; color:var(--fg); }
  button { width:100%; margin-top:1.1rem; padding:.65rem; border:0; border-radius:9px;
           background:var(--pri); color:#fff; font-size:1rem; cursor:pointer; }
  .why { margin:.9rem 0 0; padding:.6rem .7rem; border-radius:9px; font-size:.9rem;
         border:1px solid var(--line); color:var(--fg); }
</style></head><body>
{{if .Empty}}
<div class="note">
  <h1>Nobody can sign in yet</h1>
  <p class="sub">No accounts exist. Make the first one at the machine KnockBot runs
  on:</p>
  <pre>knockbot people add you@example.com "Your Name" --admin
knockbot people password you@example.com</pre>
</div>
{{else}}
<form method="post" action="/login">
  <h1>KnockBot</h1>
  <p class="sub">Sign in to see your businesses.</p>
  <label for="email">Email</label>
  <input id="email" name="email" type="email" autocomplete="username"
         value="{{.Email}}" autofocus required>
  <label for="password">Password</label>
  <input id="password" name="password" type="password"
         autocomplete="current-password" required>
  <button type="submit">Sign in</button>
  {{if .Why}}<p class="why">{{.Why}}</p>{{end}}
</form>
{{end}}
</body></html>`))
