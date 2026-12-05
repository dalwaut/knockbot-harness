package registry

import "testing"

// The helper will describe a service it has met elsewhere rather than name the
// one this app already runs. Every one of these came out of a real draft or is
// the obvious next version of it, and each must end up as the built-in.
func TestAServiceDescribedAnyWayIsRecognised(t *testing.T) {
	cases := map[string]string{
		"telegram-bot":                  "telegram",
		"Telegram Bot API":              "telegram",
		"a bot token from BotFather":    "telegram",
		"Posts messages to the chat id": "telegram",
		"web-search-api":                "web-search",
		"Brave Search":                  "web-search",
		"Tavily":                        "web-search",
		"lets the agent search the web": "web-search",
		"fetch a web page and read it":  "web-search",
		"needs a search API key":        "web-search",
	}
	for text, want := range cases {
		sv := MatchService(text)
		if sv == nil {
			t.Errorf("%q was not recognised as %s", text, want)
			continue
		}
		if sv.ID != want {
			t.Errorf("%q read as %s, want %s", text, sv.ID, want)
		}
	}

	// And something genuinely outside stays outside - it is a real connection
	// somebody has to describe.
	for _, text := range []string{"the client's Xero account", "a folder of invoices", "QuickBooks"} {
		if sv := MatchService(text); sv != nil {
			t.Errorf("%q was folded onto %s, but nothing here handles it", text, sv.ID)
		}
	}
}

// Every service must name a capability that exists, or granting it does nothing.
func TestEveryServiceGrantsSomethingReal(t *testing.T) {
	built := map[string]bool{}
	for _, c := range BuiltIns() {
		built[c.ID] = true
	}
	for _, sv := range Services() {
		// Two shapes, and a service must be exactly one of them: something the
		// app provides (granted), or a real connection it knows how to build
		// (a recipe). Neither means granting it does nothing.
		switch {
		case sv.Grants == "" && sv.Recipe == nil:
			t.Errorf("%s neither grants a built-in nor carries a recipe, so it does nothing", sv.ID)
		case sv.Grants != "" && !built[sv.Grants]:
			t.Errorf("%s grants %q, which is not a built-in capability", sv.ID, sv.Grants)
		}
		if sv.Needs == "" || sv.Where == "" {
			t.Errorf("%s does not say what it needs or where that happens", sv.ID)
		}
	}
}

// A URL server takes its key in a header; a program takes it in the environment.
// Pairing an http recipe with a secret and no header is the bug this whole
// catalogue exists to stop: somebody is asked for an address, told underneath
// that a token is needed, and the address never accepts one. ClickUp's own
// hosted MCP server is OAuth-only, which is how that combination arose.
func TestARecipeCanActuallyCarryItsCredential(t *testing.T) {
	for _, sv := range Services() {
		r := sv.Recipe
		if r == nil {
			continue
		}
		var secrets int
		for _, f := range r.Fields {
			if f.Secret {
				secrets++
			}
			if f.Key == "" || f.Label == "" {
				t.Errorf("%s has a field with no key or no label", sv.ID)
			}
			if f.Where == "" {
				t.Errorf("%s field %q does not say where to get it", sv.ID, f.Key)
			}
		}
		if secrets > 1 {
			t.Errorf("%s declares %d secrets; only one credential is collected", sv.ID, secrets)
		}
		switch r.How {
		case "command":
			if r.Command == "" {
				t.Errorf("%s is reached by a program but names no command", sv.ID)
			}
			if secrets == 1 && r.EnvKey == "" {
				t.Errorf("%s needs a key but says no env var to put it in, so it never reaches the program", sv.ID)
			}
		case "http":
			if r.URL == "" {
				t.Errorf("%s is reached at an address but names none", sv.ID)
			}
			if secrets == 1 && r.Header == "" {
				t.Errorf("%s asks for a key but sends no header, so the address can never accept it", sv.ID)
			}
		case "folder":
		default:
			t.Errorf("%s has an unknown delivery %q", sv.ID, r.How)
		}
	}
}
