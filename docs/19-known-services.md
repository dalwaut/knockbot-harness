# Known services — when a service needs its own shape

The wizard asks four questions about a new connection: is it a folder, an
address, a program, or a person? That is the right question for something
nobody here has met before. It is the wrong question for a service KnockBot
already runs end to end, and asking it produces a confident, wrong answer —
"Telegram Bot API, reached over http, fields: bot token, chat id" — followed by
somebody filling in a form for a second, private Telegram nobody wanted.

So services the app understands are described **once**, in
`internal/registry/services.go`, in the shape they actually have.

## What a service is

| Field | What it says |
|---|---|
| `ID` | what the helper names, e.g. `telegram` |
| `Name`, `Summary` | what a person reads |
| `Scope` | `business` when one setup serves every agent in it, `agent` when each needs its own |
| `Grants` | the built-in capability an agent is given when it uses this |
| `Needs` | the one thing a person supplies, in their words — or that nothing is needed |
| `Where` | where that happens, so nobody hunts for it |
| `Says` | the words that mean the helper was describing this, whatever shape it used |

Today: **telegram** (one bot token per business, then pairing) and
**web-search** (nothing at all — it comes with the Claude subscription).

## Three places it takes effect

1. **The prompt** lists every service with its `Needs` and `Where`, and says to
   name one in `services` rather than describe it.
2. **The answer is folded** (`foldServices`): any connection whose words match a
   service is removed and the service's capability is granted instead. Steps
   that pointed at the connection point at the capability. The helper's
   judgement about *whether* it is needed is kept; only the shape is corrected.
3. **The draft is folded again at create time**, so a draft saved before this
   existed, or edited by hand, still cannot write a junk connection.

> The matcher is deliberately generous. A wrong match costs the right capability
> being granted; a miss costs somebody filling in a form for something the app
> already runs. Check both directions when adding words — there is a test that
> "the client's Xero account" is still a real connection.

## Adding one

1. Add the `Service` to `Services()`, and the capability it grants to
   `BuiltIns()` if it does not exist yet.
2. Add its words to `WIZ_SERVICES` in `web/wizard.js` — the app decides what
   exists, that decides how it reads.
3. Add a row to the matcher test, including one phrasing that came out of a real
   draft and one thing that must **not** match.
4. If the service needs a setup step of its own (Telegram's pairing), put it on
   the wizard's last stage next to `wizTelegram`, not in the middle of "what it
   needs".

Anything outside this list is still described the ordinary way. That is the
point: the list is short, and everything not on it is somebody else's service.
