// Package server wires the front door together: routing, the request log,
// and the sign-in pages.
//
// The request log is not incidental - it is the deliverable. The failure this
// project has already hit twice is silent: a client connects, says hello, and
// then never asks for the tool list. Only a log of every inbound request tells
// that apart from a working connector.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/mcp"
	"github.com/dalwaut/knockbot-harness/internal/oauth"
)

type Server struct {
	Handler  *mcp.Handler
	OAuth    *oauth.Server
	NoAuth   bool
	JSONOnly bool
	// State and Do are the viewer's read and write. Supplied by the command
	// layer, which owns the stores.
	// Portal is asked, per request, whether this machine's owner has opened the
	// viewer to the tailnet, and which logins may come through. It is read
	// afresh rather than held, so turning the portal off takes effect at once.
	Portal func() (on bool, who []string)

	// Bridge is the second way in, for the version that lives on the server:
	// a request forwarded by Bridge whose identity checks out. nil on the
	// desktop, where the only way in is the machine itself.
	Bridge *Bridge

	// People is who may sign in with a password, for anybody not at this machine.
	// nil means sign-in is off and the desk is the only way in - which is how the
	// desktop install runs, where being at the machine is the whole of the answer.
	People PeopleBook

	// Logo returns a business's logo image, by business name.
	Logo func(name string) (body []byte, contentType string, ok bool)

	State StateFunc
	Do    DoFunc
	DoAs  DoAsFunc
	// May guards an action for a signed-in person. nil means nothing is guarded,
	// which is correct only while nobody can sign in.
	May     MayFunc
	Read    ReadFunc
	Preview PreviewFunc
	Query   QueryFunc
	// Questions are the actions Query answers, and so the ones /api/do must
	// hand to it instead of to Do. Set by whoever registers the handlers, in
	// the same breath, because a second list kept here by hand is a list that
	// goes out of date silently: the handler exists, it is correct, and the
	// app is told "unknown action".
	Questions map[string]bool

	watch watchers

	logMu sync.Mutex
	logFH *os.File
}

func New(h *mcp.Handler, o *oauth.Server, logPath string) (*Server, error) {
	fh, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Server{Handler: h, OAuth: o, logFH: fh}, nil
}

func (s *Server) Log(line string) {
	stamp := time.Now().Format("2006-01-02T15:04:05")
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(os.Stdout, "%s  %s\n", stamp, line)
	if s.logFH != nil {
		fmt.Fprintf(s.logFH, "%s  %s\n", stamp, line)
	}
}

func (s *Server) logIndent(line string) { s.Log("    " + line) }

// public reports whether a request came through the tunnel rather than from
// this machine or the tailnet.
func public(r *http.Request) bool {
	return r.Header.Get("Tailscale-Funnel-Request") != ""
}

// proxied says whether a request came through something rather than straight
// to this machine. Tailscale's proxy connects from 127.0.0.1 too, so the address
// cannot tell - but it adds these headers to every request it forwards, public
// or tailnet, and the app window talking to 127.0.0.1 sends none of them.
var proxyHeaders = []string{"Tailscale-Funnel-Request", "Tailscale-User-Login",
	"Tailscale-Headers-Info", "X-Forwarded-For", "X-Forwarded-Host", "Forwarded"}

func proxied(r *http.Request) bool {
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return true
		}
	}
	return false
}

// direct is a request made on this machine to this machine: a loopback address,
// a loopback Host, and nothing forwarding it.
func direct(r *http.Request) bool {
	if proxied(r) {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return false
	}
	name := r.Host
	if h, _, err := net.SplitHostPort(r.Host); err == nil {
		name = h
	}
	return name == "127.0.0.1" || name == "localhost" || name == "::1" || name == "[::1]"
}

// localOnly keeps a handler for the person at this machine.
//
// The first version refused only requests from the public internet, on the
// grounds that the tunnel proxies the whole port. But Tailscale serves the same
// port to the tailnet, without the public header - so the viewer and its whole
// API, saving keys and shutting down included, answered any device on the
// tailnet. It now answers only requests made directly on this machine. A
// connector gets /mcp and the sign-in endpoints and nothing else.
func (s *Server) localOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if direct(r) {
			h(w, r)
			return
		}
		// The portal: this machine's own viewer, reached from a phone or a
		// laptop over Tailscale. The login header can be trusted only because
		// the listener is on loopback - the one thing that can add it is the
		// tailscaled proxy on this machine, and it overwrites whatever a client
		// sent. A public request never gets here at all.
		if !public(r) {
			if who, ok := s.throughPortal(r); ok {
				// who.Admin, not a hardcoded true: a portal login with no account is
				// still the owner, but one that matches a member account arrives as
				// that member, and the owner-only actions have to hold for them.
				s.gated(who, who.Admin, h)(w, r)
				return
			}
		}
		// Somebody who signed in with a password. Checked before Bridge so that
		// a person who has an account is themselves rather than whoever the bridge
		// thinks is holding the cookie - the account is the more specific answer,
		// and it is the one that carries which businesses they may see.
		if !public(r) {
			if who, ok := s.signedIn(r); ok {
				s.gated(who, who.Admin, h)(w, r)
				return
			}
		}
		// The server version is reached through Bridge, which is a forwarded
		// request - the exact shape the rule above refuses. It gets in only by
		// name: Bridge has to say who is holding the cookie, and it has to be
		// one of ours. Everything else, the public door included, is a 404: the
		// viewer does not exist for anyone it does not know.
		if s.Bridge != nil && !public(r) {
			if who, why := s.Bridge.Who(r); why == "" {
				owner := s.Bridge.MaySetKeys(who)
				// And an account out-ranks Bridge too. It hands the owner's role to
				// whoever holds the PIN, so without this Avery arriving through the
				// launcher would be an owner here: he could add people, grant himself a
				// business, and see the ones he was not given. With an account he is
				// himself, and the bridge only decides whether the door opens.
				if acct, ok := s.asAccount(who.Email, who.Name); ok {
					who, owner = acct, acct.Admin
				}
				s.gated(who, owner, h)(w, r)
				return
			} else if r.Header.Get("Cookie") != "" {
				s.Log(fmt.Sprintf("bridge refused %s %s: %s", r.Method, r.URL.Path, why))
			}
		}
		// Nothing recognised this request. If sign-in is switched on, say so by
		// offering it rather than answering 404 - a person with an account and no
		// cookie is not a stranger, they are signed out, and a blank 404 is no way
		// to tell them.
		if s.People != nil && !public(r) && s.People.Count() > 0 {
			if r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}
}

// gated runs a handler as a named person, and keeps the things only an owner
// may do - typing a key, opening the door, shutting it all down - away from
// everybody else.
func (s *Server) gated(who Person, owner bool, h http.HandlerFunc) http.HandlerFunc {
	who.Owner = owner
	return func(w http.ResponseWriter, r *http.Request) {
		if !owner {
			if action := peekAction(r); ownerOnly[action] {
				http.Error(w, "that one is for the owner, at the desk", http.StatusForbidden)
				s.Log(fmt.Sprintf("bridge refused action %q for %s", action, who.Name))
				return
			}
		}
		h(w, r.WithContext(withPerson(r.Context(), who)))
	}
}

// OwnerOnly reports whether an action is one only the owner may take. Exported
// for the contract test in cmd/knockbot, which reads the viewer's own dispatch
// and fails on a people action that was added without being gated here.
func OwnerOnly(action string) bool { return ownerOnly[action] }

// ownerOnly names the actions that must never come from a member's browser.
// Keys and tokens are the rule Dale set - they are typed at the desk, by him
// or by Devon - and the controls can stop the whole service.
var ownerOnly = map[string]bool{
	// Who may use this app at all, and what they may reach, is the owner's alone -
	// a member who could grant themselves a business would make the boundary
	// decorative.
	"people-add":        true,
	"people-password":   true,
	"people-businesses": true,
	"people-admin":      true,
	"people-remove":     true,
	// The Settings screen is the owner's, all of it: the budget it measures
	// everybody against, the front door, the portal, and the switch that stops
	// every agent. The viewer does not offer it to a member, and these are why it
	// would not matter if it did.
	"setting":             true,
	"budget":              true,
	"warn-at":             true,
	"settings":            true,
	"usage-budget":        true,
	"cap-secret":          true,
	"business-telegram":   true,
	"control":             true,
	"door-open":           true,
	"door-close":          true,
	"shutdown":            true,
	"revoke-all":          true,
	"pause-all":           true,
	"resume-all":          true,
	"business-disconnect": true,
	"portal-on":           true,
	"portal-off":          true,
	"portal-who":          true,
}

// peekAction reads the action out of an /api/do body without consuming it.
func peekAction(r *http.Request) string {
	if r.Body == nil || !strings.HasSuffix(r.URL.Path, "/api/do") {
		return ""
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(body))
	var req struct {
		Action string `json:"action"`
		ID     string `json:"id"`
	}
	_ = json.Unmarshal(body, &req)
	// "control" carries the real verb in its id, sometimes with a value after a
	// colon ("portal-who:me").
	if req.Action == "control" && req.ID != "" {
		return strings.SplitN(req.ID, ":", 2)[0]
	}
	return req.Action
}

// throughPortal answers whether a forwarded request is this machine's owner
// arriving over Tailscale, and as whom.
func (s *Server) throughPortal(r *http.Request) (Person, bool) {
	if s.Portal == nil {
		return Person{}, false
	}
	login := strings.TrimSpace(r.Header.Get("Tailscale-User-Login"))
	if login == "" || !loopback(r) {
		return Person{}, false
	}
	on, who := s.Portal()
	if !on || !has(who, login) {
		return Person{}, false
	}
	// An account out-ranks the portal list. The list was written when the desk was
	// the only other way in and everybody on it was Dale on a phone; now that
	// Avery and Devon have accounts, a login that matches one has to arrive as
	// that person - otherwise being on the portal list would be a way around the
	// boundary the accounts exist to draw, and managing people is exactly what it
	// would be a way around.
	if who, ok := s.asAccount(login, login); ok {
		return who, true
	}
	// Nobody with an account: the list is written by the person at the desk, one
	// login at a time, and someone on it is the owner, keys included - that is the
	// whole point of being able to work from the road.
	return Person{Name: login, Role: "owner", Admin: true}, true
}

// loopback is where the tailscaled proxy connects from. A tailnet device that
// somehow reached the port directly would not.
func loopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type personKey struct{}

func withPerson(ctx context.Context, who Person) context.Context {
	return context.WithValue(ctx, personKey{}, who)
}

// youFor is what the viewer needs to know about itself.
//
// No person in the context at all is the desk: a request made on the machine
// KnockBot runs on skips the gate entirely, and being there is the oldest
// credential in the app. Everybody else gets the answer the gate already gave.
func youFor(r *http.Request) You {
	who, named := r.Context().Value(personKey{}).(Person)
	if !named {
		return You{Admin: true}
	}
	return You{Name: who.Name, Email: who.Email, Admin: who.Owner}
}

// WhoIs returns the person a request was let in as. The desk has no name, and
// that is what an empty one means.
func WhoIs(r *http.Request) Person {
	who, _ := r.Context().Value(personKey{}).(Person)
	return who
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/oauth-protected-resource", s.wellKnownResource)
	mux.HandleFunc("/.well-known/oauth-protected-resource/", s.wellKnownResource)
	mux.HandleFunc("/.well-known/oauth-authorization-server", s.wellKnownAuthServer)
	mux.HandleFunc("/.well-known/oauth-authorization-server/", s.wellKnownAuthServer)
	mux.HandleFunc("/.well-known/openid-configuration", s.wellKnownAuthServer)
	mux.HandleFunc("/register", s.register)
	mux.HandleFunc("/authorize", s.authorize)
	mux.HandleFunc("/token", s.token)
	mux.HandleFunc("/mcp", s.mcp)
	mux.HandleFunc("/healthz", s.health)
	// Sign-in is reachable without being signed in, obviously, and from anywhere
	// the viewer itself would be reachable from.
	mux.HandleFunc("/login", s.login)
	mux.HandleFunc("/logout", s.logout)
	mux.HandleFunc("/status.json", s.localOnly(s.status))

	// Everything below is for the person at the machine.
	mux.HandleFunc("/api/state", s.localOnly(s.apiState))
	mux.HandleFunc("/api/do", s.localOnly(s.apiDo))
	mux.HandleFunc("/api/events", s.localOnly(s.apiEvents))
	mux.HandleFunc("/api/logo/", s.localOnly(s.apiLogo))
	mux.HandleFunc("/", s.localOnly(s.viewer))
	return s.logging(mux)
}

// logging records every inbound request in full, and marks which door it came
// through - a Tailscale-Funnel-Request header means the public internet, its
// absence means the tailnet or loopback.
func (s *Server) logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := "direct/tailnet"
		if r.Header.Get("Tailscale-Funnel-Request") != "" {
			route = "public"
		}
		s.Log(fmt.Sprintf("%s %s  [%s] ua=%q", r.Method, r.URL.Path, route, r.UserAgent()))
		for k, vs := range r.Header {
			v := strings.Join(vs, ", ")
			if strings.EqualFold(k, "authorization") {
				v = strings.SplitN(v, " ", 2)[0] + " <redacted>"
			}
			// A cookie is a login. Behind a gateway it is somebody's session, and
			// a log is the last place it should be readable.
			if strings.EqualFold(k, "cookie") || strings.EqualFold(k, "set-cookie") {
				v = "<redacted>"
			}
			s.logIndent(fmt.Sprintf("header %s: %s", k, v))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) base(r *http.Request) string {
	proto := firstNonEmpty(r.Header.Get("X-Forwarded-Proto"), "http")
	host := firstNonEmpty(r.Header.Get("X-Forwarded-Host"), r.Host, "localhost")
	return proto + "://" + host
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, v any, hdrs map[string]string) {
	b, _ := json.Marshal(v)
	for k, val := range hdrs {
		w.Header().Set(k, val)
	}
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
	s.logIndent(fmt.Sprintf("<- %d json", status))
}

func (s *Server) writeSSE(w http.ResponseWriter, v any, hdrs map[string]string) {
	b, _ := json.Marshal(v)
	for k, val := range hdrs {
		w.Header().Set(k, val)
	}
	w.Header().Set("content-type", "text/event-stream")
	w.Header().Set("cache-control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	s.logIndent("<- 200 sse")
}

// ---------------------------------------------------------------- endpoints

func (s *Server) wellKnownResource(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, 200, s.OAuth.ProtectedResourceMetadata(s.base(r)), nil)
}

func (s *Server) wellKnownAuthServer(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, 200, s.OAuth.AuthorizationServerMetadata(s.base(r)), nil)
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	s.logBody(body)
	c, status := s.OAuth.Register(body)
	if status != http.StatusCreated {
		s.writeJSON(w, status, map[string]string{"error": "invalid_client_metadata"}, nil)
		return
	}
	s.writeJSON(w, status, c, nil)
}

func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.approvePage(w, r)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	form, _ := url.ParseQuery(string(body))
	target, err := s.OAuth.Approve(form)
	if err != nil {
		w.Header().Set("content-type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `<!doctype html><meta charset=utf-8><title>No</title>`+
			`<p style="font:16px system-ui;margin:12vh auto;max-width:24rem">`+
			`Wrong passphrase. Nothing was granted.</p>`)
		s.logIndent("<- 403")
		return
	}
	w.Header().Set("location", target)
	w.WriteHeader(http.StatusFound)
	s.logIndent("<- 302")
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	form, _ := url.ParseQuery(string(body))
	resp, errCode := s.OAuth.Token(form)
	if errCode != "" {
		s.writeJSON(w, http.StatusBadRequest, map[string]string{"error": errCode}, nil)
		return
	}
	s.writeJSON(w, 200, resp, nil)
}

func (s *Server) mcp(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// We never push. Saying so plainly beats a hanging stream.
		w.Header().Set("allow", "POST, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
		s.logIndent("<- 405")
		return
	case http.MethodDelete:
		s.logIndent("session ended by client")
		w.WriteHeader(http.StatusOK)
		return
	}

	if !s.NoAuth && !s.OAuth.Valid(r.Header.Get("Authorization")) {
		s.logIndent("!!! 401 - no valid bearer token")
		w.Header().Set("www-authenticate",
			fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, s.base(r)))
		w.WriteHeader(http.StatusUnauthorized)
		s.logIndent("<- 401")
		return
	}

	body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	s.logBody(body)

	var single mcp.Request
	var batch []mcp.Request
	isBatch := false
	if err := json.Unmarshal(body, &single); err != nil {
		if err2 := json.Unmarshal(body, &batch); err2 != nil {
			s.writeJSON(w, http.StatusBadRequest, mcp.Response{JSONRPC: "2.0",
				Error: &mcp.RPCError{Code: -32700, Message: "Parse error"}}, nil)
			return
		}
		isBatch = true
	} else {
		batch = []mcp.Request{single}
	}

	var replies []*mcp.Response
	hdrs := map[string]string{}
	for _, req := range batch {
		s.logIndent(fmt.Sprintf(">>> JSONRPC %s  id=%s", req.Method, string(req.ID)))
		resp, h := s.Handler.Dispatch(req)
		for k, v := range h {
			hdrs[k] = v
		}
		if resp != nil {
			replies = append(replies, resp)
		}
	}

	if len(replies) == 0 {
		for k, v := range hdrs {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusAccepted)
		s.logIndent("<- 202")
		return
	}
	if req0 := batch[0]; req0.Method == "initialize" {
		hdrs["mcp-session-id"] = sessionID()
	}

	var payload any = replies[0]
	if isBatch {
		payload = replies
	}
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") && !s.JSONOnly {
		s.writeSSE(w, payload, hdrs)
		return
	}
	s.writeJSON(w, 200, payload, hdrs)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	s.writeJSON(w, 200, map[string]any{"ok": true, "server": mcp.ServerName,
		"version": mcp.ServerVersion}, nil)
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/status" {
		s.writeJSON(w, 404, map[string]string{"error": "not found", "path": r.URL.Path}, nil)
		return
	}
	st := s.Handler.Store.Snapshot()
	waiting := 0
	for _, t := range st.Tasks {
		if t.Status == "waiting" {
			waiting++
		}
	}
	auth := "oauth"
	if s.NoAuth {
		auth = "off"
	}
	s.writeJSON(w, 200, map[string]any{
		"knockbot": mcp.ServerVersion, "auth": auth,
		"agents": len(st.Agents), "tasks": len(st.Tasks), "waiting": waiting,
		"mcp": s.base(r) + "/mcp",
	}, nil)
}

func (s *Server) logBody(b []byte) {
	if len(b) == 0 {
		return
	}
	body := string(b)
	if len(body) > 1200 {
		body = body[:1200] + "…"
	}
	s.logIndent("body " + body)
}

func (s *Server) approvePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name := s.OAuth.ClientName(q.Get("client_id"))
	if name == "" {
		name = firstNonEmpty(q.Get("client_id"), "A client")
		s.logIndent(fmt.Sprintf("!!! authorize for unknown client_id=%q", q.Get("client_id")))
	}
	var fields strings.Builder
	for k, vs := range q {
		fields.WriteString(fmt.Sprintf(`<input type=hidden name="%s" value="%s">`,
			html.EscapeString(k), html.EscapeString(vs[0])))
	}
	passphrase, warning := "", ""
	if s.OAuth.HasApprovalSecret() {
		passphrase = `<p><input type=password name=passphrase placeholder="Passphrase" ` +
			`style="font:inherit;padding:.6rem;border-radius:.4rem;border:1px solid #3a322c;` +
			`background:#1c1815;color:#efe7dd;width:100%"></p>`
	} else {
		warning = `<p class=muted style="color:#e0705a">No passphrase is set. Anyone who ` +
			`reaches this page can grant themselves access. Set KNOCKBOT_APPROVE_SECRET.</p>`
	}
	scope := firstNonEmpty(q.Get("scope"), strings.Join(oauth.Scopes, " "))

	w.Header().Set("content-type", "text/html; charset=utf-8")
	fmt.Fprintf(w, approvePage, html.EscapeString(name), html.EscapeString(scope),
		html.EscapeString(q.Get("redirect_uri")), fields.String(), passphrase, warning)
	s.logIndent("<- 200 html")
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func sessionID() string {
	return fmt.Sprintf("kb-sess_%d", time.Now().UnixNano())
}

// Serve blocks. Loopback only - the tunnel is what makes it public, so there
// is never a moment where binding to 0.0.0.0 was the reason something leaked.
func (s *Server) Serve(addr string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Routes(),
		ReadHeaderTimeout: 15 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	return srv.ListenAndServe()
}

// apiLogo serves a business's logo. Behind the same door as the rest of the
// viewer, typed from its own bytes, and told never to be read as anything else.
func (s *Server) apiLogo(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/logo/")
	if s.Logo == nil || name == "" || strings.ContainsAny(name, "/\\") {
		http.NotFound(w, r)
		return
	}
	body, ct, ok := s.Logo(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("content-type", ct)
	w.Header().Set("x-content-type-options", "nosniff")
	w.Header().Set("content-security-policy", "default-src 'none'")
	w.Header().Set("cache-control", "private, max-age=86400")
	_, _ = w.Write(body)
}
