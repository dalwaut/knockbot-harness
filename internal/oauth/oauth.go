// Package oauth is the sign-in a client does before it may call a tool.
//
// It is deliberately real rather than stubbed. The parts that fail *silently*
// weeks later - dynamic client registration, PKCE, refresh tokens - are exactly
// the parts a stub would omit, and a silent failure here is indistinguishable
// from "the plan does not allow this connector".
package oauth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

const TokenTTL = time.Hour

var Scopes = []string{"knockbot", "offline_access"}

type Client struct {
	ClientID              string   `json:"client_id"`
	ClientSecret          string   `json:"client_secret,omitempty"`
	ClientName            string   `json:"client_name"`
	RedirectURIs          []string `json:"redirect_uris"`
	GrantTypes            []string `json:"grant_types"`
	TokenEndpointAuthMeth string   `json:"token_endpoint_auth_method"`
	IssuedAt              int64    `json:"client_id_issued_at"`
}

type code struct {
	ClientID      string `json:"client_id"`
	RedirectURI   string `json:"redirect_uri"`
	Challenge     string `json:"code_challenge"`
	ChallengeMeth string `json:"code_challenge_method"`
	Scope         string `json:"scope"`
	Expires       int64  `json:"expires"`
}

type token struct {
	ClientID string `json:"client_id"`
	Scope    string `json:"scope"`
	Expires  int64  `json:"expires"`
}

type state struct {
	Clients map[string]Client `json:"clients"`
	Codes   map[string]code   `json:"codes"`
	Tokens  map[string]token  `json:"tokens"`
	Refresh map[string]token  `json:"refresh"`
}

// Server holds the client registrations and tokens. They are persisted:
// losing this file makes an already-connected client fail with no error
// anywhere, which is a bad afternoon.
type Server struct {
	mu     sync.Mutex
	path   string
	st     state
	secret string // the approval passphrase; empty means the Allow page is open to anyone
	Log    func(string)
}

func Open(path, approveSecret string, log func(string)) (*Server, error) {
	s := &Server{path: path, secret: approveSecret, Log: log}
	if s.Log == nil {
		s.Log = func(string) {}
	}
	if err := store.ReadJSON(path, &s.st); err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
	}
	if s.st.Clients == nil {
		s.st = state{map[string]Client{}, map[string]code{}, map[string]token{}, map[string]token{}}
	}
	return s, s.save()
}

func (s *Server) save() error { return store.WriteJSON(s.path, s.st) }

// HasApprovalSecret reports whether the Allow page is gated at all.
func (s *Server) HasApprovalSecret() bool { return s.secret != "" }

// Valid reports whether an Authorization header carries a live token.
func (s *Server) Valid(header string) bool {
	if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return false
	}
	t := strings.TrimSpace(header[7:])
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.st.Tokens[t]
	return ok && rec.Expires >= time.Now().Unix()
}

// Mint registers a client directly - used by `knockbot mint-client` for a
// connector form that insists on a client id before it will talk to us.
func (s *Server) Mint(name string, redirects []string, authMethod string) Client {
	c := Client{
		ClientID:              newToken("kb-client"),
		ClientName:            name,
		RedirectURIs:          redirects,
		GrantTypes:            []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMeth: authMethod,
		IssuedAt:              time.Now().Unix(),
	}
	if authMethod != "none" {
		c.ClientSecret = newToken("kb-cs")
	}
	s.mu.Lock()
	s.st.Clients[c.ClientID] = c
	_ = s.save()
	s.mu.Unlock()
	return c
}

// RevokeAll invalidates every token and registration. The client will have to
// be re-added wherever it lives - which is the point of a kill switch.
func (s *Server) RevokeAll() (clients, tokens int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	clients, tokens = len(s.st.Clients), len(s.st.Tokens)
	s.st = state{map[string]Client{}, map[string]code{}, map[string]token{}, map[string]token{}}
	_ = s.save()
	return clients, tokens
}

func (s *Server) Counts() (clients, tokens int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.st.Clients), len(s.st.Tokens)
}

// ------------------------------------------------------------------ handlers

func (s *Server) ProtectedResourceMetadata(base string) any {
	return map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"scopes_supported":         Scopes,
		"bearer_methods_supported": []string{"header"},
	}
}

func (s *Server) AuthorizationServerMetadata(base string) any {
	return map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/authorize",
		"token_endpoint":                        base + "/token",
		"registration_endpoint":                 base + "/register",
		"scopes_supported":                      Scopes,
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256", "plain"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
	}
}

// Register is dynamic client registration: the client signs itself up.
func (s *Server) Register(body []byte) (Client, int) {
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return Client{}, http.StatusBadRequest
	}
	if req.ClientName == "" {
		req.ClientName = "unknown client"
	}
	if req.AuthMethod == "" {
		req.AuthMethod = "none"
	}
	c := s.Mint(req.ClientName, req.RedirectURIs, req.AuthMethod)
	s.Log(fmt.Sprintf("*** DCR: %q registered as %s redirects=%v",
		c.ClientName, c.ClientID, c.RedirectURIs))
	return c, http.StatusCreated
}

func (s *Server) ClientName(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.st.Clients[id]; ok {
		return c.ClientName
	}
	return ""
}

// Approve checks the passphrase and issues an authorization code.
func (s *Server) Approve(form url.Values) (redirect string, err error) {
	if s.secret != "" {
		given := form.Get("passphrase")
		if subtle.ConstantTimeCompare([]byte(given), []byte(s.secret)) != 1 {
			s.Log("!!! APPROVAL REFUSED: wrong or missing passphrase")
			return "", fmt.Errorf("wrong passphrase")
		}
	}
	c := newToken("kb-code")
	scope := form.Get("scope")
	if scope == "" {
		scope = strings.Join(Scopes, " ")
	}
	s.mu.Lock()
	s.st.Codes[c] = code{
		ClientID: form.Get("client_id"), RedirectURI: form.Get("redirect_uri"),
		Challenge: form.Get("code_challenge"), ChallengeMeth: form.Get("code_challenge_method"),
		Scope: scope, Expires: time.Now().Add(10 * time.Minute).Unix(),
	}
	_ = s.save()
	s.mu.Unlock()

	target := form.Get("redirect_uri")
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	target += sep + "code=" + url.QueryEscape(c)
	if st := form.Get("state"); st != "" {
		target += "&state=" + url.QueryEscape(st)
	}
	s.Log(fmt.Sprintf("*** AUTHORIZED: code issued to %s -> %s",
		form.Get("client_id"), form.Get("redirect_uri")))
	return target, nil
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// Token exchanges a code (or a refresh token) for an access token.
func (s *Server) Token(form url.Values) (TokenResponse, string) {
	var scope, clientID string

	switch form.Get("grant_type") {
	case "authorization_code":
		s.mu.Lock()
		rec, ok := s.st.Codes[form.Get("code")]
		s.mu.Unlock()
		if !ok || rec.Expires < time.Now().Unix() {
			s.Log("!!! token: bad or expired code")
			return TokenResponse{}, "invalid_grant"
		}
		if !pkceOK(form.Get("code_verifier"), rec.Challenge, rec.ChallengeMeth) {
			s.Log("!!! token: PKCE mismatch")
			return TokenResponse{}, "invalid_grant"
		}
		scope, clientID = rec.Scope, rec.ClientID
		s.mu.Lock()
		delete(s.st.Codes, form.Get("code"))
		s.mu.Unlock()

	case "refresh_token":
		s.mu.Lock()
		rec, ok := s.st.Refresh[form.Get("refresh_token")]
		s.mu.Unlock()
		if !ok {
			s.Log("!!! token: bad refresh token")
			return TokenResponse{}, "invalid_grant"
		}
		scope, clientID = rec.Scope, rec.ClientID
		s.Log("*** REFRESH: access token renewed")

	default:
		return TokenResponse{}, "unsupported_grant_type"
	}

	access, refresh := newToken("kb-at"), newToken("kb-rt")
	exp := time.Now().Add(TokenTTL).Unix()
	s.mu.Lock()
	s.st.Tokens[access] = token{clientID, scope, exp}
	s.st.Refresh[refresh] = token{clientID, scope, 0}
	_ = s.save()
	s.mu.Unlock()

	if form.Get("grant_type") == "authorization_code" {
		s.Log(fmt.Sprintf("*** TOKEN ISSUED to %s scope=%q", clientID, scope))
	}
	return TokenResponse{access, "Bearer", int(TokenTTL.Seconds()), refresh, scope}, ""
}

func pkceOK(verifier, challenge, method string) bool {
	if challenge == "" {
		return true
	}
	if method == "S256" {
		sum := sha256.Sum256([]byte(verifier))
		return base64.RawURLEncoding.EncodeToString(sum[:]) == challenge
	}
	return verifier == challenge
}
