package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Deleting something asks twice, and the second ask goes back through the chat.
//
// A knock is the harness's usual way of saying "are you sure", but a knock
// arrives in Telegram and MCP cannot push into a chat. ChatGPT would sit
// waiting on a channel it cannot see. So a destructive call does not act: it
// answers with a token and a plain sentence about what would happen, the
// client shows that to the person, and their yes comes back as a second call
// carrying the token.
//
// Single use and short lived, because the failure to design out is a token
// that sits in a transcript and fires a fortnight later against something that
// has since been rebuilt.
const confirmWindow = 5 * time.Minute

type pending struct {
	what string // the exact call this token unlocks
	born time.Time
}

type confirms struct {
	mu sync.Mutex
	m  map[string]pending
}

// issue mints a token for one exact call and returns the sentence to say back.
func (c *confirms) issue(what, consequence string) string {
	var b [3]byte
	_, _ = rand.Read(b[:])
	tok := hex.EncodeToString(b[:])

	c.mu.Lock()
	if c.m == nil {
		// Zero value usable: Handler is built as a struct literal in main, so
		// anything needing a constructor would be a nil map at the first delete.
		c.m = map[string]pending{}
	}
	for k, v := range c.m { // sweep, so a long-lived server does not accumulate
		if time.Since(v.born) > confirmWindow {
			delete(c.m, k)
		}
	}
	c.m[tok] = pending{what: what, born: time.Now()}
	c.mu.Unlock()

	return fmt.Sprintf("Not done yet - this one needs you to say yes.\n\n%s\n\n"+
		"Ask the person in this chat whether to go ahead. If they say yes, make the "+
		"same call again with confirm:%q. The token works once and expires in 5 minutes. "+
		"Do not call it again with the token unless they actually said yes.",
		consequence, tok)
}

// redeem spends a token, but only against the call it was minted for.
func (c *confirms) redeem(tok, what string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.m[tok]
	if !ok {
		return fmt.Errorf("that confirmation is not one I gave out, or it has already been used")
	}
	if time.Since(p.born) > confirmWindow {
		delete(c.m, tok)
		return fmt.Errorf("that confirmation has expired - ask again and you will get a new one")
	}
	// The token names the call. Without this, a yes to "delete the test agent"
	// could be replayed against "remove the business", which is the one mistake
	// a confirmation step exists to prevent.
	//
	// A miss does NOT spend the token: the person said yes to something, and
	// the client aiming it at the wrong target is a reason to say no to that
	// call, not a reason to throw away an answer that is still good.
	if p.what != what {
		return fmt.Errorf("that confirmation was for a different thing (%s), not this one", p.what)
	}
	delete(c.m, tok)
	return nil
}

// restore puts a spent token back.
//
// The person said yes and KnockBot then refused for a reason they can fix -
// an agent with a job still open, say. Throwing their answer away there means
// asking the same question twice for no reason, so the token goes back and the
// second attempt after clearing the blocker just works.
func (c *confirms) restore(tok, what string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]pending{}
	}
	if _, taken := c.m[tok]; !taken {
		c.m[tok] = pending{what: what, born: time.Now()}
	}
}

// gate is the whole pattern in one call: returns done=false and a sentence to
// send back when the caller still has to ask.
func (h *Handler) gate(confirm, what, consequence string) (string, bool) {
	if confirm == "" {
		return h.confirms.issue(what, consequence), false
	}
	if err := h.confirms.redeem(confirm, what); err != nil {
		return err.Error(), false
	}
	return "", true
}

// destroy is gate plus the action, so a refusal after the yes does not cost
// the yes. Every destructive branch goes through it.
func (h *Handler) destroy(confirm, what, consequence, action, id, arg string) (string, bool, bool) {
	if msg, ok := h.gate(confirm, what, consequence); !ok {
		return msg, false, false // asked, or a bad token: not an error either way
	}
	if err := h.do(action, id, arg); err != nil {
		h.confirms.restore(confirm, what)
		return err.Error() + "\n\nYour confirmation still stands: fix that and make the " +
			"same call again with the same token.", false, true
	}
	return "", true, false
}
