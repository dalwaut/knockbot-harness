# Setting up an agent

**Businesses → a business → New agent** opens the setup wizard: an overlay of
its own, five stages across the top, and a helper model that drafts each one
while you decide.

| Stage | You give it | The helper |
|---|---|---|
| **Who it is** | a name, its main job, which business | writes its standing rules — including what it must never do — and a line on how it talks |
| **How it works** | corrections | sets out its general steps, marks the ones that must stop for your approval, and changes exactly what you ask |
| **What it needs** | yes or no to each suggestion | maps the steps to skills and connections: existing ones where they fit, new ones where they do not, and how each connection is reached |
| **Check it** | a last look | — |
| **Connect it** | keys and passwords, in their own boxes | nothing — it never sees them |

## It does not close by accident

Clicking outside the wizard does nothing, and neither does Escape. The only way
out is **✕**, and if anything has been typed it asks what to do with it: **keep
the draft for later**, **throw it away**, or **keep going**. A kept draft is
offered back the next time you press New agent — carry on with it, start a new
one and keep that one, or throw it away. Two agents were lost to a stray click
before this.

## Skills are a shared toolkit

A skill is a kind of work — write an article, check facts, summarise, draft an
email — not one of this agent's steps. The helper is told so, and told to
propose at most three new ones, merge any two that would always be used
together, name them for the work rather than the business, and prefer anything
that already exists. How *this* agent does its job lives in its rules and its
steps, which already say it.

Each new skill has **Who can use it**: **Any agent** (the default — the same
know-how, granted wherever it is wanted, instead of a copy per business) or
**Only this business**, for the rare skill that makes no sense anywhere else.

Rest the pointer on any skill or connection for two seconds and its description
comes up — in the wizard's chips, on an agent's profile, anywhere a capability
is listed.

## The steps become its workflow

What you agree in *How it works* is what the agent actually does. The steps are
written out as `<agent>-work.json`, bound to that business, with the steps you
marked as waiting for you set to `approval: required` and sending changes back
to the step before. The agent's Profile shows them as a diagram under **How it
works**.

Each step is a box; a line joins them; the ones that wait for you are marked in
amber. In the wizard the boxes are editable — rename a step, reword it, move it
up or down, mark or unmark the gate, remove it, add one — or tell the helper
what to change in plain words.

## Change an earlier page and the later ones say so

Each later page remembers what it was worked out from. Change the agent's name,
job or rules after its steps exist and **How it works** says it may be out of
date, with **Update the steps** (the helper keeps what still applies) or **Keep
it as it is**. Change the steps after its needs were worked out and **What it
needs** says so too — naming any step with nothing mapped to it and anything
still mapped to a step that has gone. Working it out again keeps paths and
addresses you had already typed for a connection it proposes again. The stage
tabs mark a stale page in amber, and **Check it** will not let one slip past
without saying.

## Answers that always parse

Each stage's answer has a schema, and the model is held to it by the CLI's
`--json-schema` rather than asked for "only JSON" in the prompt. That request held
most of the time; the rest was "the answer could not be read" on the needs stage,
fixed by pressing it again. If an answer still does not parse, the wizard asks
once more by itself before telling you.

## Credentials never go near the helper

The helper is shown names, jobs, rules, steps and the list of capabilities that
exist. It is never shown a key, and it cannot be: keys are asked for **after**
the agent and its connections have been created, in password boxes that post
only to the service.

- The value is written to `~/.config/knockbot/secrets/<connection>`, readable by
  you alone. The registry records **where** it is, never what it is.
- The box empties the moment the key is saved.
- A connection's server config holds `{credential}` where the key goes, and it
  is filled in from the file only at the moment an agent uses it.
- **Test it** checks the key can be read, the folder exists, or the program is
  installed — and says so without showing the key.

A throwaway instance with its own `KNOCKBOT_HOME` keeps its own `secrets/`
folder. The first test of this wrote a test key into the real one, which is how
that rule came about.

## Finding the right place

When a connection needs a location, the wizard says so in words — *I need to know
where two things are* — and the box stays **red** until it is filled and turns
**green** once it is. A location can be:

- **typed** — `/home/you/folder`, or `user@host:/path` for another machine;
- **browsed to** — **Browse…** lists folders through the service, here or on a
  host, because a web page's own file picker never tells it a real path;
- **found** — **Help me find it**: point at a machine or a folder it is probably
  under, add anything that helps, and the service outlines what is there (folders
  a few levels down, and the READMEs and manifests that say what a folder is)
  while the helper proposes up to three places with a reason and a confidence.
  You **use** one or **look inside** it. It reads names only and writes nothing.

Hosts that have answered once are offered as starting points next time, with the
user name that worked — `ops@homeserver`, not `homeserver`, which the tailnet
refuses.

> [!warning] A folder on another machine is a place, not access
> A connection pointing at `user@host:/path` is stored as `remote:` and tested by
> reaching it. **Checks can read it. An agent running on this machine cannot work
> inside it yet** — agents here get local folders only. The test says so, rather
> than letting a grant look like access it is not.

Creating an agent either happens completely or not at all. The first version
added the skills, then refused a connection with no path, and left three skills
behind with no agent.

## Kinds of connection

| Reached by | You fill in | Stored as |
|---|---|---|
| **A folder** | its path | `dir:<path>` |
| **A server address** | the MCP server's URL | an http MCP server, key sent as a bearer token |
| **A program** | the command that starts it | a local MCP server, key passed in its environment |
| **A person does it** | nothing | approval `never` — no agent may, whatever it is granted |
