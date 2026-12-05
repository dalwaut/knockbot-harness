// Command knockbot is the harness: the service, and the controls for it.
//
//	knockbot serve                 run the front door (what the systemd unit does)
//	knockbot status                service, door, agents, tasks
//	knockbot start|stop|restart    the systemd user service
//	knockbot panic                 SHUT EVERYTHING: door closed, service stopped
//	knockbot door open|close       the public door, without touching the service
//	knockbot agents                who exists and what they may use
//	knockbot cap ...               the capability registry (grant, scope, approval, where)
//	knockbot findings [BUSINESS]   what a watching agent found, and what is unanswered
//	knockbot skill ...             the know-how behind a granted skill
//	knockbot mint-client NAME      credentials for a connector form that demands them
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/finding"
	"github.com/dalwaut/knockbot-harness/internal/gate"
	"github.com/dalwaut/knockbot-harness/internal/mcp"
	"github.com/dalwaut/knockbot-harness/internal/oauth"
	"github.com/dalwaut/knockbot-harness/internal/paths"
	"github.com/dalwaut/knockbot-harness/internal/people"
	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/repo"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/runner"
	"github.com/dalwaut/knockbot-harness/internal/server"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/tunnel"
	"github.com/dalwaut/knockbot-harness/internal/usage"
	"github.com/dalwaut/knockbot-harness/internal/workflow"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

const helpText = `KnockBot - a harness for agents that do business work.

  knockbot serve [--port N] [--no-auth] [--json-only]
  knockbot open                           the viewer, as a window
  knockbot status
  knockbot start | stop | restart
  knockbot panic [--revoke]        shut the door AND stop the service
  knockbot door open | close | status      the public door, for a connector
  knockbot portal on | off | status | who  the viewer on your own devices, over Tailscale
  knockbot vault setup HUB | status        write the vault from a machine that has no vault
  knockbot relocate [--from D] --to DIR [--account /home/NAME] [--this-host NAME] [--apply]
                                          after moving KnockBot to another machine
  knockbot people | people add EMAIL "Name" [--admin] [--businesses a,b]
  knockbot people password EMAIL | people businesses EMAIL a,b | people remove EMAIL
  knockbot agents | agent add ID "job" --operates "..." --project NAME
  knockbot agent edit ID [--name "..."] [--job "..."] [--operates "..."] [--business NAME]
  knockbot agent pause ID | agent resume ID
  knockbot assign AGENT "title" [--details "..."] [--workflow ID]
  knockbot workflows
  knockbot routine list | add AGENT "title" --every "..." [--workflow ID]
  knockbot routine run ID | on ID | off ID | remove ID
  knockbot business list | add NAME | telegram NAME | pair NAME | remove NAME
  knockbot telegram status | check BUSINESS | test BUSINESS | off BUSINESS
  knockbot reset agents|capabilities|all --yes
  knockbot settings [NAME VALUE]
  knockbot usage | usage budget --day 5 --week 25
  knockbot jobs [status|closed] [--all] | inbox | answer ID "reply"
  knockbot decisions [about]      what was decided, and which way
  knockbot decide REF yes|no      record a call you made yourself
  knockbot repo list | add NAME PATH | remove NAME
  knockbot approve ID                     let a gated step run
  knockbot close ID | close --finished     read it, and put it away
  knockbot cancel ID | cancel --status waiting
  knockbot pause [why] | resume
  knockbot cap add            (guided: what it is, how an agent reaches it, where the secret lives)
  knockbot cap test ID        does it actually work?
  knockbot cap secret ID      set or rotate the secret behind it
  knockbot cap list [skill|connection]
  knockbot cap on ID | off ID              the kill switch, every agent at once
  knockbot cap approval ID none|required|never
  knockbot cap where ID dir:/path | file:/path | remote:user@host:/path
  knockbot cap grant AGENT ID | revoke AGENT ID
  knockbot cap effective AGENT
  knockbot cap credentials AGENT [--check]
  knockbot mint-client NAME [--url URL]
`

type app struct {
	layout paths.Layout
	store  *store.Store
	reg    *registry.Registry
	ws     *workspace.Manager
	book   *routine.Book
	led    *usage.Ledger
	chat   *chat.Log
	// people is who may sign in from somewhere other than this machine. The desk
	// needs no account, so on a desktop install this is simply never used.
	people *people.Book
	// repos is the short list of codebases an agent may be given a job in. An
	// agent names one of these or gets nothing - it cannot name a path.
	repos *repo.Book
	// found is what a watching agent has reported about the harness, answered
	// and not. Its own file because a finding outlives the step that wrote it:
	// the point of one is that it is still unanswered next week.
	found *finding.Book

	// wake tells the open viewers something moved. Set by the service; nil on
	// the command line, where there is nobody watching.
	wake func()
	// outbound carries Telegram sends, in order, off the path that answers the
	// person at the desk. See sendLater.
	outbound chan func()

	// runner is set by open() for every command, so every route a reply can
	// take - CLI, chat, viewer, Telegram - shares Runner.ReplyTo rather than
	// each writing its own copy of "is this a finished command task". serve()
	// replaces this with the real, dispatching runner. Nil is handled anyway
	// (falling back to store.Answer directly) as defence in depth, never
	// expected in practice.
	runner *runner.Runner
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(helpText)
		os.Exit(2)
	}
	cmd, rest := args[0], args[1:]

	switch cmd {
	case "-h", "--help", "help":
		fmt.Print(helpText)
		return
	case "start", "stop", "restart":
		runService(cmd)
		return
	case "panic":
		doPanic(has(rest, "--revoke"))
		return
	case "door":
		doDoor(rest)
		return
	}

	a, err := open()
	if err != nil {
		die(err)
	}

	switch cmd {
	case "serve":
		a.serve(rest)
	case "probe":
		a.probeCmd(rest)
	case "open", "view":
		a.open(rest)
	case "status":
		a.status()
	case "people", "person":
		a.peopleCmd(rest)
	case "agents":
		a.agents()
	case "agent":
		switch {
		case len(rest) > 0 && rest[0] == "add":
			a.agentAdd(rest[1:])
		case len(rest) > 1 && rest[0] == "edit":
			a.agentEdit(rest[1:])
		case len(rest) > 1 && rest[0] == "pause":
			a.agentPause(rest[1], true)
		case len(rest) > 1 && (rest[0] == "resume" || rest[0] == "unpause"):
			a.agentPause(rest[1], false)
		default:
			a.agents()
		}
	case "cap":
		a.cap(rest)
	case "assign":
		a.assign(rest)
	case "routine", "routines":
		a.routines(rest)
	case "business", "businesses":
		a.business(rest)
	case "telegram", "tg":
		a.telegram(rest)
	case "reset":
		a.reset(rest)
	case "relocate":
		a.doRelocate(rest)
		return
	case "vault":
		a.doVault(rest)
		return
	case "portal":
		a.doPortal(rest)
		return
	case "settings":
		a.settings(rest)
	case "workflows":
		a.listWorkflows()
	case "usage":
		a.usage(rest)
	case "approve":
		a.approve(rest)
	case "close":
		a.closeJob(rest)
	case "cancel":
		a.cancel(rest)
	case "jobs":
		a.jobs(rest)
	case "inbox":
		a.inbox()
	case "answer":
		a.answer(rest)
	case "decisions":
		a.decisions(rest)
	case "findings":
		a.findings(rest)
	case "skill":
		a.skillCmd(rest)
	case "decide":
		a.decide(rest)
	case "repo":
		a.repoCmd(rest)
	case "resume":
		a.resume()
	case "pause":
		a.pause(rest)
	case "mint-client":
		a.mintClient(rest)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, helpText)
		os.Exit(2)
	}
}

func open() (*app, error) {
	l := paths.Resolve()
	if err := l.Ensure(); err != nil {
		return nil, err
	}
	st, err := store.Open(l.StateFile())
	if err != nil {
		return nil, err
	}
	reg, err := registry.Open(l.RegistryFile())
	if err != nil {
		return nil, err
	}
	book, err := routine.Open(filepath.Join(l.State, "routines.json"))
	if err != nil {
		return nil, err
	}
	led, err := usage.Open(filepath.Join(l.State, "usage.json"))
	if err != nil {
		return nil, err
	}
	talk, err := chat.Open(filepath.Join(l.State, "chat.json"))
	if err != nil {
		return nil, err
	}
	who, err := people.Open(filepath.Join(l.State, "people.json"))
	if err != nil {
		return nil, err
	}
	repos, err := repo.Open(filepath.Join(l.State, "repos.json"))
	if err != nil {
		return nil, err
	}
	found, err := finding.Open(filepath.Join(l.State, "findings.json"))
	if err != nil {
		return nil, err
	}
	ws := workspace.New(l.Workspaces)
	// A reply to a finished command task's knock needs somewhere to start a
	// job, and Runner.ReplyTo is the one place that decides that for every
	// entry point - CLI, chat, viewer and Telegram alike - so none of them
	// can drift back into settling a question a finished command task never
	// asked. This minimal runner never dispatches anything; serve() replaces
	// it with the real one, which does.
	//
	// Every command gets one, including --no-runner, which is why a.runner is
	// never nil and why there is no "no runner" fallback anywhere. There used
	// to be four of them, all dead, and all claiming in a comment that a reply
	// with no runner falls back to answering directly - which for a finished
	// command task is the one thing that must not happen.
	rn := runner.New(runner.Config{Store: st, Workspace: ws, Log: func(string) {}})
	return &app{layout: l, store: st, reg: reg, ws: ws,
		book: book, led: led, chat: talk, people: who, repos: repos,
		found: found, runner: rn}, nil
}

// ------------------------------------------------------------------- serve

func (a *app) serve(args []string) {
	port := 8787
	if p := flagValue(args, "--port"); p != "" {
		port, _ = strconv.Atoi(p)
	} else if p := os.Getenv("KNOCKBOT_PORT"); p != "" {
		port, _ = strconv.Atoi(p)
	}

	secret := os.Getenv("KNOCKBOT_APPROVE_SECRET")
	oa, err := oauth.Open(a.layout.OAuthFile(), secret, nil)
	if err != nil {
		die(err)
	}

	h := &mcp.Handler{Store: a.store, Registry: a.reg, Workspace: a.ws}
	srv, err := server.New(h, oa, a.layout.LogPath)
	if err != nil {
		die(err)
	}
	// The desk hears first.
	//
	// Everything an agent says used to reach the viewer only after the same
	// line had been handed to Telegram - a round trip to another continent on
	// the path between an agent speaking and the window in front of you. The
	// window is the thing being looked at, so it is told the moment the line is
	// written, and Telegram is sent to afterwards, in order, by somebody else.
	a.wake = srv.Changed
	a.startOutbound(srv.Log)
	// The second door, for the version that lives on homeserver: requests
	// forwarded by Bridge, allowed by name. Nothing is set on the desktop,
	// so nothing changes there.
	if b := server.BridgeFromEnv(); b != nil {
		srv.Bridge = b
		srv.Log(fmt.Sprintf("viewer also answers Bridge at %s for %s", b.API, strings.Join(b.People, ", ")))
	}
	// The portal: the viewer answering this machine's owner over Tailscale,
	// from a phone or a laptop on the road. Read per request so turning it off
	// is immediate.
	srv.Portal = a.portalWho
	// Sign-in, for anyone not at this machine. Handed over only when somebody has
	// actually been added: with nobody in the book the app behaves exactly as it
	// did, and the desk stays the only way in.
	if a.people.Count() > 0 {
		srv.People = a.people
		srv.May = a.may
		srv.Log(fmt.Sprintf("%d person(s) may sign in at /login", a.people.Count()))
	}
	srv.Logo = a.serveLogo
	srv.State = a.viewerState
	srv.Read = a.readJobFile
	srv.NoAuth = has(args, "--no-auth")
	srv.JSONOnly = has(args, "--json-only")
	h.Log = srv.Log
	// The MCP tools reach the same three hooks the viewer does, so a button in
	// the app and a sentence typed at ChatGPT run the same code. Closures rather
	// than a straight assignment: srv.Query is set further down this function,
	// and assigning it across here would capture nil.
	h.Do = func(action, id, arg string) string { return srv.Do(action, id, arg) }
	h.Read = func(action, id, arg string) (string, string) { return srv.Query(action, id, arg) }
	h.View = func() []byte { b, _ := json.Marshal(a.viewerState()); return b }
	oa.Log = srv.Log
	srv.Do = a.viewerDo(srv.Log)
	srv.DoAs = a.viewerDoAs(srv.Log)
	srv.Preview = a.viewerPreview
	// Questions answered with a body rather than a status.
	//
	// A map and not a switch, and handed to the server rather than listed there
	// as well. The server used to carry its own hardcoded list of which actions
	// these were, so adding one here and forgetting there produced "unknown
	// action" from a handler that existed and was correct - which is how the
	// step log shipped broken, and the second time in one day that a feature
	// was finished at both ends and dropped in the middle.
	questions := map[string]func(id, arg string) (string, string){
		"wizard-think":  a.wizardThink,
		"wizard-locate": func(_, arg string) (string, string) { return a.wizardLocate(arg) },
		"wizard-check":  func(_, arg string) (string, string) { return a.wizardCheck(arg) },
		"cap-test":      func(id, _ string) (string, string) { return a.capReport(id) },
		"probe":         a.probeReport,
		"browse":        func(id, _ string) (string, string) { return a.browseReport(id) },
		"places": func(_, _ string) (string, string) {
			b, _ := json.Marshal(a.knownPlaces())
			return string(b), ""
		},
		"check-test":     func(_, arg string) (string, string) { return a.checkTest(arg) },
		"routine-parse":  func(_, arg string) (string, string) { return a.routineParse(arg) },
		"routine-draft":  a.routineDraft,
		"workflow-get":   func(id, _ string) (string, string) { return a.workflowGet(id) },
		"control-status": func(_, _ string) (string, string) { return a.controlStatus() },
		"files-in":       a.folderList,
		"file-open":      a.folderRead,
		"job-steps":      func(id, _ string) (string, string) { return a.jobSteps(id) },
		"whats-new":      func(_, _ string) (string, string) { return a.whatsNew() },
		"build-diff":     func(_, _ string) (string, string) { return a.buildDiff() },
	}
	srv.Questions = make(map[string]bool, len(questions))
	for name := range questions {
		srv.Questions[name] = true
	}
	srv.Query = func(action, id, arg string) (string, string) {
		if fn, ok := questions[action]; ok {
			return fn(id, arg)
		}
		return "", "unknown question " + action
	}

	if prev := a.noteBuild(); prev != "" {
		srv.Log(fmt.Sprintf("--- build %s, previously %s ---", buildID(), prev))
	}
	// A reply the restart interrupted. Off the startup path, because it makes a
	// model call per conversation and the viewer should be up before any of that.
	go a.answerAnythingLeftHanging(srv.Log)
	snap := a.store.Snapshot()
	srv.Log(fmt.Sprintf("--- %s %s on 127.0.0.1:%d auth=%s responses=%s agents=%d tasks=%d ---",
		mcp.ServerName, mcp.ServerVersion, port,
		pick(srv.NoAuth, "OFF", "oauth"),
		pick(srv.JSONOnly, "json-only", "sse-when-accepted"),
		len(snap.Agents), len(snap.Tasks)))
	if srv.NoAuth {
		srv.Log("!!! auth is OFF. A client failure now tells you nothing about why.")
	}
	if !srv.NoAuth && secret == "" {
		srv.Log("!!! NO APPROVE PASSPHRASE. The Allow page grants a token to anyone who " +
			"reaches it. Fine on loopback; NOT fine behind an open door. Set KNOCKBOT_APPROVE_SECRET.")
	}
	// The runner is part of the service: agents work whether or not anyone is
	// watching, which is the whole reason this is a service and not an app.
	if !has(args, "--no-runner") {
		if bin, err := runner.FindClaude(); err != nil {
			srv.Log("!!! " + err.Error() + " — jobs will fail until this is fixed")
		} else {
			srv.Log("    brain: " + bin)
		}
		// So a routine the book refuses to fire says so where it will be read,
		// rather than quietly never running.
		a.book.SetLog(srv.Log)
		run := runner.New(runner.Config{
			Store: a.store, Registry: a.reg, Workspace: a.ws,
			Routines: a.book, Usage: a.led,
			// Where each skill's know-how lives, one file per capability id. The
			// registry holds the grant; this holds how to use the thing.
			Skills: a.skillDir(),
			// Where a watching agent's findings are kept. Without it a reported
			// finding is dropped, and the agent is told so rather than left to
			// assume it landed.
			Findings: a.found,
			// One bot asking another a question. The runner decides who may be
			// asked and what it costs; this is only how a colleague thinks.
			Answerer: func(to store.Agent, question string) (string, error) {
				answer, spent, err := a.answerAsColleague(to, "A colleague", question, srv.Log)
				if spent.CostUSD > 0 {
					// Charged to the agent that did the thinking, which is why its
					// own thread carries the exchange: a cost with no reason beside
					// it is one nobody can audit.
					spent.Agent, spent.Task = to.ID, "asked"
					_ = a.led.Record(spent)
				}
				return answer, err
			},
			// Counted from the conversation rather than a ledger of its own: the
			// exchange is written there anyway, so the record is the counter. Same
			// trick as the handoff cap, which counts the jobs it made.
			AskedToday: func(agent string) int {
				today := time.Now().Format("2006-01-02")
				n := 0
				for _, l := range a.chat.For(agent, 0) {
					if l.Kind == "asked" && strings.HasPrefix(l.When, today) &&
						strings.HasPrefix(l.Text, "I asked ") {
						n++
					}
				}
				return n
			},
			// Every step, knock and state change wakes the viewer, so watching
			// a job work does not mean watching a page poll.
			OnChange: srv.Changed,
			// The agent narrating itself. Everything it says is kept, whether
			// or not it was worth a knock at the time.
			Say: func(t store.Task, text string, files []string, kind string) {
				a.tell(chat.Line{
					Agent: t.Agent, Job: t.ID, Who: chat.Agent,
					Text: text, Files: files, Kind: kind,
				}, srv.Log)
			},
			// What has been said to this agent since a brief was written. The
			// talking carries on around a running job, and a job that cannot
			// read it asks what was answered a minute ago.
			SaidSince: func(agentID, after string) []string {
				var out []string
				for _, l := range a.chat.For(agentID, 0) {
					if l.When <= after || strings.TrimSpace(l.Text) == "" {
						continue
					}
					// Dale by name: "them" left the agent guessing who had
					// spoken, beside a brief that called answers "you".
					who := "Dale"
					if l.Who == chat.Agent {
						who = "you"
					} else if l.Who == chat.System {
						continue // the harness talking is not part of the brief
					}
					out = append(out, who+": "+truncate(l.Text, 400))
				}
				return out
			},
			// A question and its answers, each one a button. Same channel as Say;
			// the options ride on the line instead of being numbered into the text.
			SayWithOptions: func(t store.Task, text string, options []string,
				many bool, kind string) {
				// The files the question carries ride on its line as chips,
				// the same as Say's - read off the task, which the runner set
				// before asking.
				var files []string
				if fresh, ok := a.store.Task(t.ID); ok && kind == "ask" {
					files = fresh.Attach
				}
				a.tell(chat.Line{
					Agent: t.Agent, Job: t.ID, Who: chat.Agent,
					Text: text, Options: options, PickMany: many, Kind: kind,
					Files: files,
				}, srv.Log)
			},
			LoadWorkflows: func() map[string]*workflow.Workflow { return a.workflows(nil) },
			// What a registered codebase is and what proving a change to it
			// means. A lookup rather than the book: the runner has to know what
			// a repo's check is, never to decide which repos exist.
			Repos: a.repos.Find,
			// What a bot may change about how it works, and the changing. The same
			// pair the conversation uses, so a correction answered inside a job
			// reaches the instruction that starts the next run.
			Amendable: a.amendableFor,
			Amend: func(ag store.Agent, am []runner.Amendment) ([]string, map[string]bool) {
				return a.amend(ag, am, srv.Log)
			},
			// A routine's check, asked with the same ssh recipe proven from
			// inside this sandbox.
			Gate: gate.Gate{Probe: a.prober()}.Check,
			// A command routine's own probe - the same ssh recipe as the gate's,
			// with a timeout long enough for a real Scout scan (about seven
			// minutes) rather than the gate's 20-second default for a quick check.
			Probe: probe.Runner{ConfigDir: a.prober().ConfigDir, Timeout: 30 * time.Minute},
			Knock: a.knocker(srv.Log),
			// An offer, rather than a job started behind your back: work one
			// agent found for another arrives in the receiving agent's
			// conversation with a button, in both windows.
			Offer: func(to, from store.Agent, title, brief string) error {
				a.tell(chat.Line{
					Agent: to.ID, Who: chat.Agent, Kind: "propose",
					Text: firstNonEmpty(from.Name, from.ID) + " found something for you: " + title +
						"\n\nStart it and I will pick it up.",
					Propose: &chat.Proposal{Title: title, Brief: brief},
				}, srv.Log)
				return nil
			},
			Brain: runner.Claude{}, StateDir: a.layout.State,
			// Set only where the vault arrives as a clone rather than as this
			// machine's own folder - the server. nil on a desktop.
			Vault: vaultWriter(srv.Log),
			Log:   srv.Log,
		})
		a.runner = run
		go run.Run(context.Background())
		go a.tgListen(srv.Log)
		go a.backfillBotNames(srv.Log)
	}

	die(srv.Serve(fmt.Sprintf("127.0.0.1:%d", port)))
}

// ------------------------------------------------------------------ status

// openCounts is what is still outstanding, split by who it is outstanding on.
//
// Two different numbers, and the one that matters was the one left out. "waiting"
// is on an agent's list and will be picked up on its own; "waiting on you" is
// parked on a question and goes nowhere until it is answered. `knockbot status`
// counted the literal "waiting" only, so it printed `68 (0 waiting)` with three
// jobs sitting on questions - the single line whose job is to say whether
// anything needs you, reading zero when three things did.
//
// The two statuses are spelled "waiting" and "waiting on you", so a count written
// as a substring match would have been right by accident; these compare against
// the constants instead. Closed tasks are skipped - a finished job is not a queue.
func openCounts(tasks []store.Task) (queued, needYou int) {
	for _, t := range tasks {
		if t.Closed != "" {
			continue
		}
		switch t.Status {
		case store.StatusWaiting:
			queued++
		case store.StatusAsking:
			needYou++
		}
	}
	return queued, needYou
}

func (a *app) status() {
	snap := a.store.Snapshot()
	queued, needYou := openCounts(snap.Tasks)
	svc := serviceState()
	door := tunnel.Status()

	fmt.Printf("service    %s\n", svc)
	if door.Open {
		fmt.Printf("door       OPEN  %s/mcp\n", door.URL)
	} else if !door.Available {
		fmt.Printf("door       closed (tailscale not installed)\n")
	} else {
		fmt.Printf("door       closed - remote clients cannot reach KnockBot\n")
	}
	fmt.Printf("home       %s\n", a.layout.Home)
	// State copied from another machine points at folders that are not here.
	// Say so at the top rather than let it surface as one failed job at a time.
	if note := relocateWarning(a.layout); note != "" {
		fmt.Println()
		fmt.Println(note)
		fmt.Println()
	}
	fmt.Printf("agents     %d\n", len(snap.Agents))
	fmt.Printf("tasks      %d (%d queued", len(snap.Tasks), queued)
	if needYou > 0 {
		fmt.Printf(", %d waiting on you", needYou)
	}
	fmt.Printf(")\n")

	if oa, err := oauth.Open(a.layout.OAuthFile(), "", nil); err == nil {
		c, t := oa.Counts()
		fmt.Printf("clients    %d registered, %d live tokens\n", c, t)
	}
	if os.Getenv("KNOCKBOT_APPROVE_SECRET") == "" {
		fmt.Printf("\nnote       KNOCKBOT_APPROVE_SECRET is not set in this shell; the service\n" +
			"           reads it from ~/.config/knockbot/knockbot.env\n")
	}
}

// agentEdit changes an agent without changing its id.
//
// Everything about an agent was fixed at the moment it was created: to rename one,
// reword its rules or move it to another business meant editing state.json by hand
// and restarting - which is exactly the kind of thing that gets done wrong once and
// is then wrong for ever. Only the id stays put, because every job, grant, routine,
// desk folder and Telegram topic is keyed on it.
func (a *app) agentEdit(args []string) {
	if len(args) < 1 {
		die(fmt.Errorf(`usage: knockbot agent edit ID [--name "..."] [--job "..."] ` +
			`[--operates "..."] [--business NAME]`))
	}
	id := args[0]
	agent, ok := a.store.Agent(id)
	if !ok {
		die(fmt.Errorf("no agent %q - try: knockbot agents", id))
	}
	name := flagValue(args, "--name")
	job := flagValue(args, "--job")
	operates := flagValue(args, "--operates")
	business := flagValue(args, "--business")
	if name == "" && job == "" && operates == "" && business == "" {
		die(fmt.Errorf("nothing to change - give --name, --job, --operates or --business"))
	}

	from := agent.Project
	if business != "" && business != from {
		if a.businessNamed(business) == nil {
			die(fmt.Errorf("no business %q - try: knockbot business list", business))
		}
		for _, line := range a.moveAgentBelongings(id, from, business) {
			fmt.Println("  " + line)
		}
	}

	var changed []string
	if name != "" && name != agent.Name {
		if why := a.renameTopic(id, agent.Project, name); why != "" {
			fmt.Println("  " + why)
		}
	}
	die(a.updateAgent(id, func(ag *store.Agent) {
		if name != "" {
			ag.Name = name
			changed = append(changed, "name")
		}
		if job != "" {
			ag.Job = job
			changed = append(changed, "job")
		}
		if operates != "" {
			ag.Operates = operates
			changed = append(changed, "rules")
		}
		if business != "" {
			ag.Project = business
			changed = append(changed, "business")
		}
	}))

	fmt.Printf("%s updated: %s\n", id, strings.Join(changed, ", "))
	if business != "" && business != from {
		fmt.Printf("  jobs it already ran stay under %s, where they happened\n", from)
		fmt.Printf("  it gets a topic in %s's Telegram group on its next knock\n", business)
	}
	fmt.Println("  restart for the running service to see it: knockbot restart")
}

// moveAgentBelongings takes the things keyed to an agent's business with it: the
// desk it keeps between jobs, and the routines that fire its work.
//
// It exists in one place because it was in none. The viewer's move button set
// `ag.Project` and stopped there, so a moved agent lost the folder holding
// everything it had learned and kept routines aimed at a business it no longer
// worked in. Two ways to move an agent that mean different things is the same
// fault as two ways to derive an id — whichever one you did not use is the one
// that was right.
//
// Returns what happened, for the caller to report however it reports.
func (a *app) moveAgentBelongings(id, from, to string) []string {
	var said []string
	if oldHome, err := a.ws.AgentHome(from, id); err == nil {
		if newHome, err := a.ws.AgentHome(to, id); err == nil && oldHome != newHome {
			if err := moveDeskContents(oldHome, newHome); err != nil {
				said = append(said, "could not move its folder: "+err.Error())
			} else {
				said = append(said, "its folder moved to "+newHome)
			}
		}
	}
	for _, rt := range a.book.All() {
		if rt.Agent != id {
			continue
		}
		if err := a.book.Update(rt.ID, func(r *routine.Routine) { r.Project = to }); err == nil {
			said = append(said, "routine "+rt.ID+" moved with it")
		}
	}
	said = append(said, a.moveTopic(id, from, to)...)
	return said
}

// moveTopic closes the agent's thread in the business it is leaving and forgets it,
// so a topic in the old group stops taking messages and the new group makes a fresh
// one on the next knock.
//
// The thread is closed rather than deleted: a conversation is a record, and an
// agent moving business is no reason to lose what it said. Without this, a moved
// agent went on talking in the group it had left - to whoever still had access to
// it, which is exactly the thing moving it was meant to prevent.
func (a *app) moveTopic(id, from, to string) []string {
	biz := a.businessNamed(from)
	if biz == nil || biz.Topics == nil {
		return nil
	}
	thread, ok := biz.Topics[id]
	if !ok || thread == 0 {
		return nil
	}
	var said []string
	if b, _ := a.botFor(from); b != nil {
		if err := b.CloseTopic(thread); err != nil {
			said = append(said, "could not close its old topic: "+err.Error())
		} else {
			said = append(said, "its topic in "+from+"'s group is closed")
		}
	}
	_ = a.updateBusiness(from, func(x *business) { delete(x.Topics, id) })
	// An empty destination means it is being deleted rather than moved, and there
	// is no next knock to promise a topic for.
	if to != "" {
		said = append(said, "it gets a fresh topic in "+to+"'s group on its next knock")
	}
	return said
}

// renameTopic renames the agent's Telegram thread to match what it is now called.
// The topic was created with the agent's name and never revisited, so a renamed
// agent kept talking in a thread titled with the name it used to have.
func (a *app) renameTopic(id, project, name string) string {
	biz := a.businessNamed(project)
	if biz == nil || biz.Topics == nil {
		return ""
	}
	thread, ok := biz.Topics[id]
	if !ok || thread == 0 {
		return ""
	}
	b, _ := a.botFor(project)
	if b == nil {
		return ""
	}
	if err := b.RenameTopic(thread, name); err != nil {
		return "could not rename its Telegram topic: " + err.Error()
	}
	return "its Telegram topic is now called " + name
}

// moveDeskContents moves what an agent keeps into its folder under the new
// business, leaving anything already there alone.
func moveDeskContents(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return nil // nothing kept yet, nothing to move
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		src := filepath.Join(from, e.Name())
		dst := filepath.Join(to, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue // already there under the new business
		}
		if err := os.Rename(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) agents() {
	for _, ag := range a.store.Snapshot().Agents {
		caps := a.reg.Summarise(ag)
		state := ""
		if a.store.AgentPaused(ag.ID) {
			state = "  [PAUSED]"
		}
		fmt.Printf("%-10s %-28s project=%-10s waiting=%d%s\n", ag.ID, ag.Job, ag.Project,
			a.store.WaitingFor(ag.ID), state)
		fmt.Printf("           operates: %s\n", ag.Operates)
		fmt.Printf("           skills: %s\n", join(caps.Skills))
		fmt.Printf("           connections: %s\n", join(caps.Connections))
		if len(caps.NeedsApproval) > 0 {
			fmt.Printf("           needs approval: %s\n", join(caps.NeedsApproval))
		}
		if len(caps.HumanOnly) > 0 {
			fmt.Printf("           human only: %s\n", join(caps.HumanOnly))
		}
		fmt.Println()
	}
}

// ------------------------------------------------------------------ helpers

func join(xs []string) string {
	if len(xs) == 0 {
		return "none"
	}
	return strings.Join(xs, ", ")
}

func has(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// hasFlag answers whether a valueless flag was given. It skips the values of
// value-taking flags, so `--check --search-only` is a check command with an odd
// name and not a request for a search-only repo.
func hasFlag(args []string, flag string) bool {
	skip := false
	for _, a := range args {
		if skip {
			skip = false
			continue
		}
		if takesAValue(a) {
			skip = true
			continue
		}
		if a == flag {
			return true
		}
	}
	return false
}

// takesAValue is the one list of flags whose next argument belongs to them.
//
// It used to be an inline chain inside positional(), which meant adding a
// value-taking flag anywhere required remembering to add its name here too.
// --base, --check and --push were added to `repo add` without it, and the
// failure is silent: the value is read as a positional instead, so
// `repo add --base master wpsentry /path` registers a codebase called "master".
func takesAValue(a string) bool {
	switch a {
	case "--port", "--url", "--details",
		"--every", "--project", "--status",
		"--day", "--week", "--workflow",
		"--operates", "--name",
		"--command", "--place",
		"--check-command", "--check-place",
		"--knowledge", "--mcp-command",
		"--mcp-arg", "--mcp-env",
		"--base", "--check", "--push":
		return true
	}
	return false
}

func positional(args []string) []string {
	var out []string
	skip := false
	for _, a := range args {
		if skip {
			skip = false
			continue
		}
		if strings.HasPrefix(a, "--") {
			skip = takesAValue(a)
			continue
		}
		out = append(out, a)
	}
	return out
}

func pick(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}

func die(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "knockbot:", err)
		os.Exit(1)
	}
}
