package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"
	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
	"github.com/dalwaut/knockbot-harness/internal/usage"
	"github.com/dalwaut/knockbot-harness/internal/workspace"
)

func (a *app) confDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".config", "knockbot")
	}
	return a.layout.State
}

// ------------------------------------------------------------------ command

func (a *app) telegram(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		pos = []string{"status"}
	}
	switch pos[0] {
	case "status":
		a.tgStatus()
	case "off":
		need(pos, 2, "knockbot telegram off BUSINESS")
		die(store.WithLock(a.tgStatePath(), func() error {
			st := a.loadTG()
			delete(st.Businesses, pos[1])
			return a.saveTG(st)
		}))
		fmt.Printf("%s unpaired. Its token is still there.\n", pos[1])
	case "test":
		need(pos, 2, "knockbot telegram test BUSINESS")
		a.tgTest(pos[1])
	case "check":
		need(pos, 2, "knockbot telegram check BUSINESS")
		a.tgCheckCmd(pos[1])
	default:
		die(fmt.Errorf("knockbot telegram status | check BUSINESS | test BUSINESS | off BUSINESS\n" +
			"To set one up: knockbot business add NAME"))
	}
}

// tgCheckCmd is the same look the viewer takes, at the desk. Paired is not
// connected: it prints what Telegram says, and fixes the topics it can.
func (a *app) tgCheckCmd(name string) {
	if a.businessNamed(name) == nil {
		die(fmt.Errorf("no business %s", name))
	}
	c := a.checkChat(name, func(s string) { fmt.Println(s) })
	if c == nil {
		die(fmt.Errorf("no business %s", name))
	}
	if c.Err != "" {
		die(fmt.Errorf("%s: %s", name, c.Err))
	}
	mark := func(ok bool) string {
		if ok {
			return "ok  "
		}
		return "NO  "
	}
	fmt.Printf("%s  %s\n", name, c.Title)
	fmt.Printf("  %sgroup claimed\n", mark(true))
	fmt.Printf("  %stopics on\n", mark(c.Forum))
	fmt.Printf("  %sbot is an admin\n", mark(c.Admin))
	fmt.Printf("  %sbot may manage topics\n", mark(c.Topics))
	if len(c.Missing) > 0 {
		fmt.Printf("  %sa topic each: %s still without one\n", mark(false), strings.Join(c.Missing, ", "))
	} else {
		fmt.Printf("  %sa topic each\n", mark(true))
	}
	if !c.Forum {
		fmt.Println("\nTurn Topics on: group name -> Edit -> Topics, then check again.")
	}
	if !c.Admin || !c.Topics {
		fmt.Println("\nMake the bot an admin with Manage Topics, then check again.")
	}
}

func (a *app) tgStatus() {
	names := a.businessNames()
	if len(names) == 0 {
		fmt.Println("No businesses yet.")
		fmt.Println("  knockbot business add boxwood")
		return
	}
	for _, name := range names {
		b, why := a.botFor(name)
		if b == nil {
			fmt.Printf("%-14s %s\n", name, why)
			continue
		}
		who, err := b.Me()
		if err != nil {
			fmt.Printf("%-14s token rejected — %v\n", name, err)
			continue
		}
		biz := a.businessNamed(name)
		topics := "no topics (plain chat)"
		if biz.Forum {
			topics = fmt.Sprintf("%d topic(s)", len(biz.Topics))
		}
		fmt.Printf("%-14s @%s · chat %d · %s\n", name, who, biz.ChatID, topics)
	}
}

func (a *app) tgTest(name string) {
	b, why := a.botFor(name)
	if b == nil {
		die(fmt.Errorf("%s", why))
	}
	// Prefer a real question: a test whose buttons cannot do anything only
	// proves the message arrived, not that answering works.
	for _, t := range a.store.Snapshot().Tasks {
		if t.Status != store.StatusAsking || t.Project != name {
			continue
		}
		// Built the same way a real knock is. A test that assembles its own
		// card proves the message arrives and nothing about the buttons a
		// knock actually carries - which is how a gate reached the phone with
		// nothing to approve with, for as long as it did.
		_, k, card := a.knockCard(t, t.Asking)
		die(b.In(a.topicFor(name, b, t.Agent)).SendRows(k.Format(), card.Buttons()))
		fmt.Printf("Sent %s's real question. Tapping a button will answer it.\n", t.ID)
		return
	}
	k := telegram.Knock{TaskID: "t0000", Agent: "KnockBot", Title: "Test knock",
		Body:   "The knock works. Nothing is waiting on you in " + name + ".",
		Asking: false}
	die(b.Send(k.Format(), nil))
	fmt.Println("Sent.")
}

// ------------------------------------------------------------------ topics

// topicFor returns the thread an agent talks in, making it the first time.
// Agents each get their own conversation inside their business's group.
func (a *app) topicFor(name string, b *telegram.Bot, agentID string) int64 {
	biz := a.businessNamed(name)
	if biz == nil || !biz.Forum {
		return 0
	}
	if id, ok := biz.Topics[agentID]; ok && id != 0 {
		return id
	}
	colour := telegram.TopicColours[len(biz.Topics)%len(telegram.TopicColours)]
	thread, err := b.CreateTopic(a.agentName(agentID), colour)
	if err != nil {
		return 0 // no topic is survivable; General still works
	}
	_ = a.updateBusiness(name, func(x *business) {
		if x.Topics == nil {
			x.Topics = map[string]int64{}
		}
		x.Topics[agentID] = thread
	})
	_ = b.In(thread).Send("🚪 <b>"+telegram.Escape(a.agentName(agentID))+"</b> talks here.", nil)
	return thread
}

// agentForThread is the reverse: whose conversation is this? Commands sent in
// an agent's topic are about that agent.
func (a *app) agentForThread(biz *business, thread int64) string {
	if biz == nil || thread == 0 {
		return ""
	}
	for agent, id := range biz.Topics {
		if id == thread {
			return agent
		}
	}
	return ""
}

// ----------------------------------------------------------------- listener

// tgListen polls every business's bot. One goroutine each, each waiting for
// setup rather than checking once - a bot added later must not need a restart.
func (a *app) tgListen(log func(string)) {
	running := map[string]bool{}
	for {
		for _, name := range a.businessNames() {
			if running[name] {
				continue
			}
			running[name] = true
			go a.listenTo(name, log)
		}
		time.Sleep(20 * time.Second)
	}
}

func (a *app) listenTo(name string, log func(string)) {
	var offset int64
	announced := ""
	var admins map[int64]bool
	var adminsAt time.Time

	for {
		b, why := a.listenBot(name)
		if b == nil {
			// Say it once. A business with no bot is a choice, not a fault,
			// and a log that repeats it every twenty seconds buries the
			// things that are.
			if announced != why {
				log("    " + why)
				announced = why
			}
			time.Sleep(20 * time.Second)
			continue
		}
		who, err := b.Me()
		if err != nil {
			if announced != err.Error() {
				log("Telegram " + name + ": " + err.Error())
				announced = err.Error()
			}
			time.Sleep(30 * time.Second)
			continue
		}
		if announced != who {
			state := "listening"
			paired := false
			if biz := a.businessNamed(name); biz == nil || biz.ChatID == 0 {
				state = "listening, not paired yet"
			} else {
				paired = true
			}
			log(fmt.Sprintf("--- telegram @%s %s for %s ---", who, state, name))
			announced = who
			if paired {
				// A business paired before this ran may have agents with no
				// topic, because topics used to be made lazily. Start is the
				// cheapest moment to notice.
				a.refreshChat(name, b, log)
			}
			offset = 0
			if err := b.SetCommands(telegram.Commands()); err != nil {
				log("!!! telegram menu: " + err.Error())
			}
		}

		a.maybeSpendReport(name, b, log)

		ups, err := b.Poll(offset, 50)
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}
		for _, u := range ups {
			offset = u.ID + 1
			if u.Joined {
				a.botLanded(name, u, b, log)
				continue
			}
			// Both pairing answers arrive from a chat this business is not
			// paired with, so they are read before the checks that need one.
			if a.tryPairTap(name, u, b, log) {
				continue
			}
			if a.tryPair(name, u, b, log) {
				continue
			}
			biz := a.businessNamed(name)
			if biz == nil {
				continue
			}
			switch {
			case u.ChatID == biz.ChatID:
				a.tgHandle(name, b.In(u.Thread), u, log)
			case u.ChatID > 0:
				// A direct message. Anyone who finds a bot can message it, so
				// only the people who administer its group may drive it.
				if time.Since(adminsAt) > 10*time.Minute {
					if ids, err := b.Admins(); err == nil {
						admins = map[int64]bool{}
						for _, id := range ids {
							admins[id] = true
						}
						adminsAt = time.Now()
					}
				}
				if admins[u.ChatID] {
					a.tgHandle(name, b.To(u.ChatID), u, log)
				}
			}
		}
	}
}

// maybeSpendReport posts the weekly cost when its time has come. Marking it
// sent before posting, in the same write that reads it, is what stops a slow
// send producing two reports.
func (a *app) maybeSpendReport(name string, b *telegram.Bot, log func(string)) {
	biz := a.businessNamed(name)
	if biz == nil || biz.SpendReport == "" || biz.SpendNext == "" {
		return
	}
	now := time.Now()
	due, err := time.ParseInLocation("2006-01-02T15:04:05", biz.SpendNext, now.Location())
	if err != nil || due.After(now) {
		return
	}
	sched, err := routine.Parse(biz.SpendReport)
	if err != nil {
		return
	}
	_ = a.updateBusiness(name, func(x *business) {
		x.SpendNext = sched.Next(now).Format("2006-01-02T15:04:05")
	})
	log("*** weekly spend report for " + name)
	_ = b.Send(a.spendReport(name, now), nil)
}

// botLanded is the bot being added to a group. With an offer open it is the
// fluid half of setup: one tap on the invite link, Telegram puts the bot in
// whichever group the person picks, and the bot asks from inside whether this
// is the right one. Nothing is claimed here — anyone can add a bot to any
// group, so the claim waits for a tap on a card only that group can see.
func (a *app) botLanded(name string, u telegram.Update, b *telegram.Bot, log func(string)) {
	biz := a.businessNamed(name)
	if biz == nil {
		return
	}
	if biz.ChatID == u.ChatID {
		// Re-added to, or promoted in, the group it already works in. Worth a
		// look: being made an admin is usually what was missing.
		a.refreshChat(name, b, log)
		return
	}
	if biz.PairCode == "" {
		// No offer open. Somebody added the bot to a group of their own, and
		// claiming it would move the whole business into a stranger's room.
		log(fmt.Sprintf("    %s: added to chat %d with no setup open — ignored", name, u.ChatID))
		return
	}
	log(fmt.Sprintf("*** %s: bot landed in %q (%d), asking whether it is the one",
		name, u.Title, u.ChatID))
	into := telegram.New(b.Token, u.ChatID)
	_ = into.Send(
		"\U0001f44b Is this <b>"+telegram.Escape(a.businessLabel(name))+"</b>'s group?",
		[]telegram.Button{
			{Label: "Yes, this is it", Data: fmt.Sprintf("pair:yes:%d", u.ChatID)},
			{Label: "No", Data: "pair:no:0"},
		})
}

// tryPairTap answers the card botLanded posted. It is read before anything
// that needs a paired chat, because by definition it arrives from one that is
// not paired yet.
func (a *app) tryPairTap(name string, u telegram.Update, b *telegram.Bot, log func(string)) bool {
	if !strings.HasPrefix(u.Tapped, "pair:") {
		return false
	}
	parts := strings.SplitN(u.Tapped, ":", 3)
	if len(parts) != 3 {
		return false
	}
	into := telegram.New(b.Token, u.ChatID)
	ack := func(note string) { _ = into.AnswerCallback(u.CallbackID, note) }
	biz := a.businessNamed(name)
	if biz == nil || biz.PairCode == "" {
		ack("That setup is already finished")
		return true
	}
	if parts[1] != "yes" {
		ack("Left alone")
		_ = into.Send("Fine — I will stay quiet here. Start setup again when you know which group it is.", nil)
		return true
	}
	if fmt.Sprintf("%d", u.ChatID) != parts[2] {
		// The card was forwarded somewhere else. Claim the chat the tap came
		// from, never the one the button remembers.
		ack("")
		return true
	}
	ack("Paired")
	a.claimChat(name, u.ChatID, b, log)
	return true
}

// tryPair is the typed fallback: /pair knock-1234, for a client that will not
// show the button, or a person who would rather type. An open offer does not
// expire — it ends when a group is claimed, or when the offer is cancelled.
// Three minutes used to be the whole of it, which is less time than making a
// group, turning Topics on and promoting a bot actually takes.
func (a *app) tryPair(name string, u telegram.Update, b *telegram.Bot, log func(string)) bool {
	biz := a.businessNamed(name)
	if biz == nil || biz.PairCode == "" || u.Text == "" ||
		!strings.Contains(u.Text, biz.PairCode) {
		return false
	}
	a.claimChat(name, u.ChatID, b, log)
	return true
}

// claimChat is the one place a business becomes paired, whichever way it was
// answered. It asks the group what it is rather than believing the update:
// is_forum on a message is only right by accident, and what rights the bot
// holds is not in a message at all.
func (a *app) claimChat(name string, chatID int64, b *telegram.Bot, log func(string)) {
	biz := a.businessNamed(name)
	if biz == nil {
		return
	}
	into := telegram.New(b.Token, chatID)
	chat, err := into.Chat()
	if err != nil {
		log("!!! " + name + ": could not read that group: " + err.Error())
		_ = into.Send("I cannot read this group. Make me an admin and try again.", nil)
		return
	}
	moved := biz.ChatID != chatID
	_ = a.updateBusiness(name, func(x *business) {
		x.ChatID, x.Forum = chatID, chat.IsForum
		x.PairCode, x.PairExpires = "", ""
		if moved {
			// Thread ids mean nothing in a different chat.
			x.Topics, x.Board = nil, nil
		}
	})
	log(fmt.Sprintf("*** %s paired to chat %d (topics: %v)", name, chatID, chat.IsForum))

	made := a.ensureTopics(name, into, log)
	msg := "\U0001f6aa <b>" + telegram.Escape(a.businessLabel(name)) + "</b> paired. "
	switch {
	case !chat.IsForum:
		msg += "Topics are off, so every agent shares this one thread. " +
			"Turn them on — group name \u2192 Edit \u2192 Topics — and each agent gets its own."
	case len(made) > 0:
		msg += "Each agent has its own topic: " + strings.Join(made, ", ") + "."
	default:
		msg += "Topics are on — each agent here gets its own thread."
	}
	_ = into.Send(msg, nil)
}

// ensureTopics gives every agent in the business the topic it does not have
// yet, and returns the ones it made. Topics used to appear only when somebody
// first spoke to an agent, so a freshly paired business looked empty: the
// group connected, the agents there, and not one of them with a thread.
// Pairing is the moment to fix that, not the first knock.
func (a *app) ensureTopics(name string, b *telegram.Bot, log func(string)) []string {
	biz := a.businessNamed(name)
	if biz == nil || biz.ChatID == 0 || !biz.Forum {
		return nil
	}
	var made []string
	for _, ag := range a.store.Snapshot().Agents {
		if ag.Project != name {
			continue
		}
		if id, ok := biz.Topics[ag.ID]; ok && id != 0 {
			continue
		}
		if thread := a.topicFor(name, b, ag.ID); thread != 0 {
			made = append(made, ag.Name)
			log("    " + ag.ID + " has its own topic in " + name + "'s group")
		} else {
			log("!!! " + name + ": no topic for " + ag.ID +
				" — is the bot an admin with Manage Topics?")
		}
		biz = a.businessNamed(name) // topicFor wrote; read it back
	}
	return made
}

// refreshChat re-reads what the group says about itself and acts on the
// difference — Topics turned on after pairing is the common one, and nothing
// announces it. Safe to call often: it writes only when something changed.
func (a *app) refreshChat(name string, b *telegram.Bot, log func(string)) {
	biz := a.businessNamed(name)
	if biz == nil || biz.ChatID == 0 {
		return
	}
	into := telegram.New(b.Token, biz.ChatID)
	chat, err := into.Chat()
	if err != nil {
		return
	}
	if chat.IsForum != biz.Forum {
		_ = a.updateBusiness(name, func(x *business) { x.Forum = chat.IsForum })
		log(fmt.Sprintf("*** %s: topics are now %v in its group", name, chat.IsForum))
	}
	if chat.IsForum {
		a.ensureTopics(name, into, log)
	}
}

// chatCheck is the stored answer to "is this actually working?".
type chatCheck struct {
	At      string   `json:"at"`
	Title   string   `json:"title,omitempty"`
	Kind    string   `json:"kind,omitempty"`
	Forum   bool     `json:"forum"`
	Admin   bool     `json:"admin"`
	Topics  bool     `json:"manage_topics"`
	Missing []string `json:"missing,omitempty"`
	// Named err, not error, because that is what the viewer reads. It was
	// `json:"error"` and so every failure arrived as undefined - falsey, and
	// therefore indistinguishable from "that was fine". A check that had failed
	// drew itself as a check that had passed.
	Err string `json:"err,omitempty"`
}

// checkChat asks Telegram everything setup needs to know, fixes what it can,
// and records what it found. It is the difference between a wizard that says
// "connected" because a code was typed and one that says it because the bot is
// an admin in a forum where every agent has a thread.
//
// It repairs as it goes: Topics turned on since pairing are picked up here,
// and any agent without a topic gets one. What it cannot fix - a bot that is
// not an admin - it names.
func (a *app) checkChat(name string, log func(string)) *chatCheck {
	now := time.Now().Format("2006-01-02 15:04")
	biz := a.businessNamed(name)
	if biz == nil {
		return nil
	}
	save := func(c *chatCheck) *chatCheck {
		_ = a.updateBusiness(name, func(x *business) { x.Check = c })
		return c
	}
	b, why := a.listenBot(name)
	if b == nil {
		return save(&chatCheck{At: now, Err: why})
	}
	if biz.ChatID == 0 {
		return save(&chatCheck{At: now, Err: "no group yet"})
	}
	into := a.followMigrations(name, telegram.New(b.Token, biz.ChatID))
	// Ask something that acts on the chat first. getChat describes a retired id
	// as though it were live - a basic group with no admins - so checking with
	// getChat alone is how setup came to insist on work that was already done.
	// This call is what makes Telegram admit the group has moved, and the move
	// is followed inside the client before anything else is read.
	if _, err := into.Members(); err != nil {
		return save(&chatCheck{At: now, Err: err.Error()})
	}
	biz = a.businessNamed(name)
	chat, err := into.Chat()
	if err != nil {
		return save(&chatCheck{At: now, Err: err.Error()})
	}
	// A basic group that is given Topics becomes a supergroup, and Telegram
	// issues it a brand new id. Nothing here used to compare the id it asked
	// about with the id that answered, so the moment somebody followed the
	// instructions the stored id pointed at a group that no longer existed -
	// and every knock after that went nowhere, quietly.
	if chat.ID != 0 && chat.ID != biz.ChatID {
		old := biz.ChatID
		_ = a.updateBusiness(name, func(x *business) { x.ChatID = chat.ID })
		log(fmt.Sprintf("*** %s: its group migrated, %d is now %d", name, old, chat.ID))
		biz = a.businessNamed(name)
		into = telegram.New(b.Token, chat.ID)
	}
	c := &chatCheck{At: now, Title: chat.Title, Kind: chat.Kind, Forum: chat.IsForum}
	if id, _, err := into.MeID(); err == nil {
		if r, err := into.Rights(id); err == nil {
			c.Admin, c.Topics = r.Admin, r.ManageTopics
		}
	}
	if chat.IsForum != biz.Forum {
		_ = a.updateBusiness(name, func(x *business) { x.Forum = chat.IsForum })
		log(fmt.Sprintf("*** %s: topics are now %v in its group", name, chat.IsForum))
	}
	if chat.IsForum {
		a.ensureTopics(name, into, log)
	}
	// Whatever is still without one after that is a real gap, not a lazy one.
	biz = a.businessNamed(name)
	for _, ag := range a.store.Snapshot().Agents {
		if ag.Project != name {
			continue
		}
		if id, ok := biz.Topics[ag.ID]; !ok || id == 0 {
			c.Missing = append(c.Missing, ag.Name)
		}
	}
	return save(c)
}

// businessLabel is what a person calls this business, falling back to the id
// it was made with. Only ever displayed.
func (a *app) businessLabel(name string) string {
	if b := a.businessNamed(name); b != nil && b.Label != "" {
		return b.Label
	}
	return name
}

// ----------------------------------------------------------------- handling

func (a *app) tgHandle(name string, b *telegram.Bot, u telegram.Update, log func(string)) {
	biz := a.businessNamed(name)

	if u.Tapped != "" {
		a.tgTap(name, b, u, log)
		return
	}
	if u.Text == "" {
		return
	}

	// A reply to a knock is about that job, and beats a half-finished "create a
	// job" conversation. Otherwise starting to make a job and then answering
	// something else feeds the answer into the new job's brief.
	if replyTask := telegram.TaskIn(u.ReplyTo); replyTask != "" {
		a.tgAnswer(b, replyTask, u.Text, log)
		return
	}

	// Otherwise a conversation in progress takes the line before anything reads
	// it as a command.
	if a.tgPending(name, b, u.Text, log) {
		return
	}

	low := strings.ToLower(u.Text)
	switch {
	case low == "/jobs" || low == "jobs":
		a.tgJobs(name, b)
		return
	case low == "/agents" || low == "agents":
		a.tgAgents(name, b)
		return
	case low == "/newagent" || low == "newagent":
		a.tgNewAgent(name, b)
		return
	case low == "/spend" || low == "spend":
		a.tgSpend(name, b)
		return
	case low == "/start" || low == "/help" || low == "help":
		a.tgHelp(name, b)
		return
	case strings.HasPrefix(low, "files"):
		a.tgFiles(name, b, strings.TrimSpace(u.Text[5:]))
		return
	}

	// Feedback asked for by the Note button is not an answer: it goes to the
	// agent as a change to make, and the job is not treated as approved.
	if biz != nil && biz.AwaitingNote != "" {
		task := biz.AwaitingNote
		_ = a.updateBusiness(name, func(x *business) { x.AwaitingNote = "" })
		var found bool
		_ = a.store.UpdateTask(task, func(t *store.Task) {
			found = true
			t.Details += "\n\n[note from Dale] " + u.Text
			// A command task reads no brief and must not be re-queued; the
			// note is kept either way. See store.Task.BackOnTheList.
			t.BackOnTheList()
			t.StoppedAsking()
			t.Held, t.HeldSince = false, ""
		})
		if found {
			log(fmt.Sprintf("*** %s got a note: %s", task, u.Text))
			_ = b.SendRows("Noted on <code>"+task+"</code> — it will act on that.",
				telegram.Rows{{{Label: "Open", Data: telegram.VerbOpen + ":" + task}}})
			return
		}
	}

	// In an agent's own thread, what plain text means depends on whether that
	// agent is waiting on you.
	if agent := a.agentForThread(biz, b.Thread); agent != "" && u.ReplyTo == "" {
		if n, _ := telegram.ParseNumbered(u.Text); n == 0 && !strings.HasPrefix(u.Text, "/") {
			// The same conversation as on the desk, through the same code. The
			// agent decides whether what you said answers its question, asks
			// for work, or is just talking - rather than this deciding for it
			// and turning "can we shorten that" into a second job.
			if why := a.converse(agent, u.Text, log); why != "" {
				_ = b.Send(telegram.Escape(why), nil)
			}
			return
		}
	}

	// With no reply to anchor it, a number first means "this job on the last
	// list" - worth more on a phone than an id nobody can type without a typo.
	if n, rest := telegram.ParseNumbered(u.Text); n > 0 {
		task := a.boardID(name, n)
		if task == "" {
			_ = b.Send("I do not have a job "+fmt.Sprint(n)+" on the last list.\n"+
				"<i>Answering an agent? Reply to its message instead.</i>", nil)
			return
		}
		if rest == "" {
			a.tgFiles(name, b, fmt.Sprint(n))
			return
		}
		a.tgAnswer(b, task, rest, log)
		return
	}

	_ = b.Send("Reply <i>to the knock</i> so I know which job you mean.", nil)
}

func (a *app) tgTap(name string, b *telegram.Bot, u telegram.Update, log func(string)) {
	action, task, answer := telegram.ParseTap(u.Tapped)
	ack := func(note string) { _ = b.AnswerCallback(u.CallbackID, note) }

	switch action {
	case telegram.VerbBoard:
		a.tgJobs(name, b)
		ack("")
	case telegram.VerbStart:
		if why := a.startProposal(task, log); why != "" {
			ack(why)
			return
		}
		ack("On it")
	case telegram.VerbOpen:
		a.tgCard(name, b, task)
		ack("")
	case telegram.VerbFiles:
		a.tgFiles(name, b, task)
		ack("")
	case telegram.VerbSend:
		a.tgFiles(name, b, task+" "+answer)
		ack("Sending")
	case telegram.VerbDiff:
		a.tgDiff(b, task)
		ack("")
	case telegram.VerbWhy:
		a.tgWhy(b, task)
		ack("")
	case telegram.VerbSpend:
		a.tgSpend(name, b)
		ack("")
	case telegram.VerbAnswer, "ans":
		// A tapped option carries its number, because a callback has 64 bytes
		// and an option can be a sentence. What gets recorded is the sentence.
		// A tapped option carries its number when its words would not fit in the 64
		// bytes a callback allows, and then says which list the number belongs to:
		// "3:m42" is the third option on chat line m42. Both, because a bare number
		// has to be resolved against some list and there are two - the task's and the
		// line's - and resolving against the wrong one records an answer nobody gave.
		if n, lineID, ok := telegram.SplitAnswer(answer); ok {
			switch {
			case lineID != "":
				answer = a.answerFromLine(task, lineID, n, answer)
			default:
				if t, found := a.store.Task(task); found {
					if text := telegram.AnswerText(t.Options, t.Asking, n); text != "" {
						answer = text
					}
				}
			}
		}
		a.tgAnswer(b, task, answer, log)
		ack("Answered")
	case telegram.VerbStop, "stop":
		_ = a.store.UpdateTask(task, func(t *store.Task) {
			t.Status = store.StatusCancelled
			t.SetNote("telegram-stopped", "stopped from Telegram")
		})
		log("*** " + task + " stopped from Telegram")
		ack("Stopped")
		_ = b.Send("Stopped <code>"+task+"</code>.", nil)
	case telegram.VerbLater:
		until := time.Now().Add(time.Hour)
		if err := a.store.Snooze(task, until); err != nil {
			ack("Could not snooze")
			return
		}
		log(fmt.Sprintf("*** %s snoozed until %s", task, until.Format("15:04")))
		ack("Back in an hour")
		_ = b.Send("<code>"+task+"</code> will knock again at "+until.Format("15:04")+".", nil)
	case telegram.VerbEdit:
		_ = a.updateBusiness(name, func(x *business) { x.AwaitingNote = task })
		ack("")
		_ = b.Send("Send your note for <code>"+task+"</code>. It goes to the agent as "+
			"feedback — it does <b>not</b> approve anything.", nil)
	case telegram.VerbSkip:
		_ = a.store.UpdateTask(task, func(t *store.Task) {
			t.SkipGates = true
			// A command task has no gates to skip, and must not be re-queued
			// by a button that claims to turn them off.
			t.BackOnTheList()
			t.StoppedAsking()
			t.Held, t.HeldSince = false, ""
		})
		log("*** " + task + " will finish without stopping at its gates")
		ack("Gates off for this job")
		_ = b.Send("<code>"+task+"</code> will finish without asking again.\n"+
			"<i>What it would have asked is recorded in the job.</i>", nil)
	case telegram.VerbApprove:
		if err := a.store.Approve(task, answer); err != nil {
			ack("Could not")
			return
		}
		log(fmt.Sprintf("*** %s: step %s approved", task, answer))
		ack("Approved")
		_ = b.Send("Approved — <code>"+task+"</code> will run <code>"+
			telegram.Escape(answer)+"</code> now.", nil)
	case telegram.VerbReject:
		_ = a.store.UpdateTask(task, func(t *store.Task) {
			t.Status = store.StatusCancelled
			t.SetNote("telegram-refused", "approval refused")
			t.StoppedAsking()
			t.Held, t.HeldSince = false, ""
		})
		log("*** " + task + ": approval refused")
		ack("Refused")
		_ = b.Send("Refused. <code>"+task+"</code> stopped before that step ran.", nil)
	case telegram.VerbClose:
		// Closing something still open ends it as well. "Done with this" on a
		// live job means both, and leaving it running after you have closed it
		// is how an agent keeps working on something nobody is watching.
		if t, ok := a.task(task); ok && !store.Finished(t.Status) {
			_ = a.store.UpdateTask(task, func(x *store.Task) {
				x.Status = store.StatusDone
				x.Asking, x.Options, x.PickMany, x.Decides = "", nil, false, ""
				x.Held, x.HeldSince = false, ""
				if x.Note == "" {
					x.SetNote("telegram-closed", "closed while open — you said it was done")
				}
			})
		}
		if err := a.store.Close(task); err != nil {
			ack("Could not")
			return
		}
		log("*** " + task + " closed")
		ack("Closed")
		_ = b.Send("<code>"+task+"</code> closed. It stays on record — "+
			"<code>jobs closed</code> lists them.", nil)
	case telegram.VerbAgain:
		a.tgAgain(b, task, log)
		ack("")
	case telegram.VerbPause:
		paused := !a.store.AgentPaused(task)
		_ = a.store.PauseAgent(task, paused)
		word := "paused"
		if !paused {
			word = "working again"
		}
		log(fmt.Sprintf("*** agent %s %s", task, word))
		ack(word)
		_ = b.Send("<b>"+telegram.Escape(a.agentName(task))+"</b> is "+word+".", nil)
	case telegram.VerbAgents:
		a.tgAgents(name, b)
		ack("")
	case telegram.VerbAgent:
		a.tgAgentCard(name, b, task)
		ack("")
	case telegram.VerbAgentNew:
		a.tgNewAgent(name, b)
		ack("")
	case telegram.VerbAgentCaps:
		a.tgCaps(name, b, task)
		ack("")
	case telegram.VerbGrant:
		a.tgGrant(name, b, task, answer, true, log)
		ack("Granted")
	case telegram.VerbApproval:
		c := a.reg.Find(answer)
		if c == nil {
			ack("Gone")
			return
		}
		next := registry.NextApproval(c.Approval)
		if err := a.reg.SetApproval(answer, next); err != nil {
			ack("Could not")
			return
		}
		log(fmt.Sprintf("*** %s now %s (from Telegram)", answer, next))
		ack(string(next))
		a.tgCaps(name, b, task)
	case telegram.VerbRevoke:
		a.tgGrant(name, b, task, answer, false, log)
		ack("Taken away")
	case telegram.VerbAgentEdit:
		a.setPending(name, &pending{Kind: "editoperates", Agent: task})
		ack("")
		_ = b.Send("Send the new operating rules for <b>"+
			telegram.Escape(a.agentName(task))+"</b>.\n"+
			"<i>Include what it must never do. Send</i> <code>cancel</code> <i>to leave it.</i>", nil)
	case telegram.VerbAgentJob:
		a.setPending(name, &pending{Kind: "newjob", Agent: task,
			Draft: map[string]string{"project": name}})
		ack("")
		_ = b.Send("What should <b>"+telegram.Escape(a.agentName(task))+"</b> do?\n"+
			"<i>First line becomes the title; the rest is the brief.</i>", nil)
	default:
		ack("")
	}
}

func (a *app) tgHelp(name string, b *telegram.Bot) {
	_ = b.SendRows("<b>"+telegram.Escape(name)+"</b>\n\n"+
		"<b>/jobs</b> — the board, then a number to open one\n"+
		"<b>/agents</b> — who works here · <b>/newagent</b> — add one\n"+
		"<b>/spend</b> — what this business has cost\n\n"+
		"In an agent's topic, just type what you want it to do.\n"+
		"Typing works too: <code>2 your answer</code>, <code>files 2</code>.",
		telegram.Rows{{{Label: "📋 Jobs", Data: telegram.VerbBoard},
			{Label: "🤖 Agents", Data: telegram.VerbAgents},
			{Label: "$ Spend", Data: telegram.VerbSpend}}})
}

// ------------------------------------------------------------------- board

func (a *app) tgJobs(name string, b *telegram.Bot) {
	biz := a.businessNamed(name)
	only := a.agentForThread(biz, b.Thread)

	var jobs []telegram.Job
	for _, t := range a.store.Snapshot().Tasks {
		if t.Project != name {
			continue // this group is this business, and nothing else
		}
		if only != "" && t.Agent != only {
			continue
		}
		// A finished job stays on the board until it is closed. Dropping it the
		// moment it ends means a result nobody read quietly disappears.
		if store.Finished(t.Status) && t.Closed != "" {
			continue
		}
		jobs = append(jobs, telegram.Job{ID: t.ID, Status: t.Status,
			Agent: a.agentName(t.Agent), Title: t.Title, Asking: t.Asking,
			Steps: t.Steps, AgentPaused: a.store.AgentPaused(t.Agent),
			// Note was declared on the board line and printed by the "failed"
			// case, but nothing ever filled it: a stopped job read "stopped:"
			// with nothing after the colon.
			Note: t.Note, NoteBy: t.NoteBy})
	}
	msg, ids := telegram.Board{Jobs: jobs}.Render()
	header := "<b>" + telegram.Escape(name) + "</b>"
	if only != "" {
		header = "<b>" + telegram.Escape(a.agentName(only)) + "</b>"
	}
	a.rememberBoard(name, ids)
	rows := telegram.BoardButtons(ids)
	if only != "" {
		rows = append(rows, []telegram.Button{
			{Label: "＋ Give it work", Data: telegram.VerbAgentJob + ":" + only},
			{Label: "🔑 What it may use", Data: telegram.VerbAgentCaps + ":" + only}})
	}
	_ = b.SendRows(header+"\n"+msg, rows)
}

// askingJobFor is the one job this agent is waiting on you about, if any. With
// more than one there is no obvious answer, so it asks rather than guesses.
func (a *app) askingJobFor(project, agent string) string {
	var found string
	for _, t := range a.store.Snapshot().Tasks {
		if t.Project == project && t.Agent == agent && t.Status == store.StatusAsking {
			if found != "" {
				return "" // two open questions: which one did you mean?
			}
			found = t.ID
		}
	}
	return found
}

func (a *app) rememberBoard(name string, ids []string) {
	_ = a.updateBusiness(name, func(x *business) { x.Board = ids })
}

func (a *app) boardID(name string, n int) string {
	biz := a.businessNamed(name)
	if biz == nil || n < 1 || n > len(biz.Board) {
		return ""
	}
	return biz.Board[n-1]
}

// refreshBoard keeps the numbers honest. Without it they go stale as soon as a
// new job appears and "2 go ahead" answers the wrong one.
func (a *app) refreshBoard(name string) {
	var jobs []telegram.Job
	for _, t := range a.store.Snapshot().Tasks {
		if t.Project != name {
			continue
		}
		jobs = append(jobs, telegram.Job{ID: t.ID, Status: t.Status,
			Agent: a.agentName(t.Agent), Title: t.Title, Asking: t.Asking, Steps: t.Steps,
			Note: t.Note, NoteBy: t.NoteBy})
	}
	_, ids := telegram.Board{Jobs: jobs}.Render()
	a.rememberBoard(name, ids)
}

// -------------------------------------------------------------------- cards

func (a *app) tgCard(name string, b *telegram.Bot, id string) {
	t, ok := a.task(id)
	if !ok {
		_ = b.Send("No job <code>"+telegram.Escape(id)+"</code>.", nil)
		return
	}
	c := telegram.Card{
		ID: t.ID, Agent: a.agentName(t.Agent), AgentID: t.Agent, Title: t.Title,
		Status: t.Status, Asking: t.Asking, Brief: t.Details, Last: t.Note,
		LastBy: t.NoteBy, Steps: t.Steps,
		Round: t.Round, Files: len(workspaceFiles(t.Workspace)),
		Spent: a.led.SpentOn(t.ID), AgentPaused: a.store.AgentPaused(t.Agent),
		Closed: t.Closed, GateStep: a.gateStep(t),
		Options: t.Options, PickMany: t.PickMany,
	}
	if c.Last == "" && t.Workspace != "" {
		c.Last = lastStep(a.ws, t.Workspace)
	}
	_ = b.SendRows(c.Render(), c.Buttons())
}

// lastStep is the most recent thing the agent did. The opening commit is not
// one of those - reporting "Job t0020 opened" as the last thing that happened
// says nothing and reads like the job is stuck.
func lastStep(ws *workspace.Manager, dir string) string {
	hist, err := ws.History(dir)
	if err != nil || hist == "" {
		return ""
	}
	line := strings.SplitN(hist, "\n", 2)[0]
	if _, rest, ok := strings.Cut(line, ": "); ok {
		return rest
	}
	if strings.Contains(line, " opened") {
		return ""
	}
	return line
}

// gateStep is the step this job is waiting to be allowed to run, if any.
func (a *app) gateStep(t store.Task) string {
	if t.Status != store.StatusAsking || t.Workflow == "" || t.Step == "" {
		return ""
	}
	if t.ApprovedStep == t.Step {
		return "" // already allowed
	}
	wf := a.workflows(nil)[t.Workflow]
	if wf == nil {
		return ""
	}
	if s := wf.Step(t.Step); s != nil && s.Approval == "required" {
		return s.ID
	}
	return ""
}

func (a *app) agentName(id string) string {
	if ag, ok := a.store.Agent(id); ok && ag.Name != "" {
		return ag.Name
	}
	return id
}

func (a *app) task(id string) (store.Task, bool) {
	for _, t := range a.store.Snapshot().Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return store.Task{}, false
}

// -------------------------------------------------------------------- files

func (a *app) tgFiles(name string, b *telegram.Bot, rest string) {
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		_ = b.Send("Which job? <code>files 1</code>, from the numbers in <code>jobs</code>.", nil)
		return
	}
	task := a.resolveTask(name, fields[0])
	if task == "" {
		_ = b.Send("No job "+telegram.Escape(fields[0])+". Send <code>jobs</code> for the list.", nil)
		return
	}
	t, ok := a.task(task)
	if !ok || t.Workspace == "" {
		_ = b.Send("<code>"+task+"</code> has no working copy yet.", nil)
		return
	}
	files := workspaceFiles(t.Workspace)
	if len(files) == 0 {
		_ = b.Send("<code>"+task+"</code> has produced nothing yet.", nil)
		return
	}
	if len(fields) > 1 {
		var idx int
		if _, err := fmt.Sscanf(fields[1], "%d", &idx); err == nil && idx >= 1 && idx <= len(files) {
			p := filepath.Join(t.Workspace, files[idx-1])
			caption := "<code>" + task + "</code> · <code>" +
				telegram.Escape(files[idx-1]) + "</code>"
			if err := b.SendFile(p, caption); err != nil {
				_ = b.Send("Could not send it: "+telegram.Escape(err.Error()), nil)
			}
			return
		}
	}
	_ = b.SendRows("<code>"+task+"</code> — "+telegram.CodeFilenames(telegram.Escape(t.Title))+
		"\n<i>Tap one to read it.</i>", telegram.FileButtons(task, files))
}

func (a *app) resolveTask(name, s string) string {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err == nil && n >= 1 {
		return a.boardID(name, n)
	}
	if _, ok := a.task(s); ok {
		return s
	}
	return ""
}

// workspaceFiles lists what is in the job folder, BRIEF.md included.
//
// It was filtered out on the grounds that it is what you gave the agent rather
// than a result - which is true and beside the point: on a job that has not
// produced anything yet it is the only thing there, and "has produced nothing"
// with no way to see what it was told is the least useful answer available.
// Only the harness's own scratch is hidden.
func workspaceFiles(dir string) []string {
	var out []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") {
			continue
		}
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ------------------------------------------------------------------ details

func (a *app) tgDiff(b *telegram.Bot, id string) {
	t, ok := a.task(id)
	if !ok || t.Workspace == "" {
		_ = b.Send("Nothing to show for <code>"+telegram.Escape(id)+"</code>.", nil)
		return
	}
	diff, err := a.ws.SinceStart(t.Workspace)
	if err != nil || strings.TrimSpace(diff) == "" {
		diff = "(nothing changed yet)"
	}
	_ = b.SendRows("<code>"+id+"</code> — what changed\n<pre>"+telegram.Escape(diff)+"</pre>",
		telegram.Rows{{{Label: "← Job", Data: telegram.VerbOpen + ":" + id}}})
}

// tgWhy is the story so far rather than the last line, which is what you need
// when the last summary alone does not explain the question being asked.
func (a *app) tgWhy(b *telegram.Bot, id string) {
	t, ok := a.task(id)
	if !ok || t.Workspace == "" {
		_ = b.Send("Nothing recorded for <code>"+telegram.Escape(id)+"</code> yet.", nil)
		return
	}
	hist, err := a.ws.History(t.Workspace)
	if err != nil || hist == "" {
		_ = b.Send("No history for <code>"+id+"</code>.", nil)
		return
	}
	lines := strings.Split(hist, "\n")
	if len(lines) > 4 {
		lines = lines[:4]
	}
	var out strings.Builder
	fmt.Fprintf(&out, "<code>%s</code> — what it has done\n", id)
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if _, rest, ok := strings.Cut(line, ": "); ok {
			line = rest
		}
		fmt.Fprintf(&out, "• %s\n", telegram.Escape(line))
	}
	_ = b.SendRows(out.String(),
		telegram.Rows{{{Label: "← Job", Data: telegram.VerbOpen + ":" + id}}})
}

func (a *app) tgAgain(b *telegram.Bot, id string, log func(string)) {
	if _, ok := a.task(id); !ok {
		_ = b.Send("No job <code>"+telegram.Escape(id)+"</code>.", nil)
		return
	}
	old, fresh, err := a.again(id)
	if err != nil {
		_ = b.Send("Could not: "+telegram.Escape(err.Error()), nil)
		return
	}
	log(fmt.Sprintf("*** %s is a re-run of %s", fresh.ID, old.ID))
	_ = b.SendRows("<code>"+fresh.ID+"</code> queued, a fresh copy of <code>"+old.ID+
		"</code>."+againSays(fresh),
		telegram.Rows{{{Label: "Open", Data: telegram.VerbOpen + ":" + fresh.ID}}})
}

func (a *app) tgAnswer(b *telegram.Bot, task, answer string, log func(string)) {
	// A gate is not a question. "yes" typed at one is a reply, not consent -
	// approving has its own button so that agreeing to run something is a
	// deliberate act rather than a word that happened to look like one.
	if t, ok := a.task(task); ok {
		if gate := a.gateStep(t); gate != "" {
			_ = b.SendRows("<code>"+task+"</code> is waiting on your <b>approval</b> "+
				"to run <code>"+telegram.Escape(gate)+"</code>. Use the button — "+
				"a typed reply is not an approval.",
				telegram.Rows{{{Label: "✓ Approve", Data: telegram.VerbApprove + ":" + task + ":" + gate},
					{Label: "✕ Refuse", Data: telegram.VerbReject + ":" + task}}})
			return
		}
	}
	// A finished command task has no question standing: it only knocked. A
	// reply to that knock is new work for the same agent, not an answer, and
	// the runner is what can start it - only it can hand a fresh task a
	// workspace. a.replyTo is the one funnel every surface uses.
	newJobID, d, decided, err := a.replyTo(task, "Dale (Telegram)", answer)
	if err != nil {
		_ = b.Send("I could not find <code>"+telegram.Escape(task)+"</code>.", nil)
		return
	}
	if newJobID != "" {
		log(fmt.Sprintf("*** %s started from a reply to %s", newJobID, task))
		_ = b.SendRows("<code>"+newJobID+"</code> queued from your reply to <code>"+task+"</code>.",
			telegram.Rows{{{Label: "Open", Data: telegram.VerbOpen + ":" + newJobID}}})
		return
	}
	log(fmt.Sprintf("*** %s answered from Telegram: %s", task, answer))
	// The choice goes onto the question here too, or the desk would show a
	// question with four dim options and no sign which was taken - about a
	// decision that was made, on a phone, an hour ago.
	a.markAnswered(task, answer)
	if decided {
		log(fmt.Sprintf("*** %s: %s (%s)", d.About, yesNo(d.Yes), d.Answer))
	}
	agent := task
	if t, ok := a.task(task); ok {
		agent = a.agentName(t.Agent)
	}
	_ = b.SendRows(telegram.Ack(agent, task),
		telegram.Rows{{{Label: "← Jobs", Data: telegram.VerbBoard}}})
}

func (a *app) tgSpend(name string, b *telegram.Bot) {
	_ = b.SendRows(a.spendReport(name, time.Now()),
		telegram.Rows{{{Label: "← Jobs", Data: telegram.VerbBoard}}})
}

// spendReport is the total first, then one bullet per agent. The total is what
// you want at a glance; the breakdown is what you want when the total surprises
// you, and that order is the wrong way round in most dashboards.
func (a *app) spendReport(name string, now time.Time) string {
	perAgent := map[string]float64{}
	var day, week float64
	for _, e := range a.led.EntriesSince(usage.StartOfWeek(now)) {
		t, ok := a.task(e.Task)
		if !ok || t.Project != name {
			continue
		}
		week += e.CostUSD
		perAgent[t.Agent] += e.CostUSD
		if e.When >= usage.StartOfDay(now).Format("2006-01-02T15:04:05") {
			day += e.CostUSD
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "<b>%s — $%.2f this week</b>\n<i>$%.2f today</i>\n",
		telegram.Escape(name), week, day)

	// Every agent in the roster, including the ones that cost nothing. A zero
	// is information: it says that agent did not work, not that it is missing.
	type row struct {
		name string
		cost float64
	}
	var rows []row
	for _, ag := range a.store.Snapshot().Agents {
		if ag.Project != name {
			continue
		}
		rows = append(rows, row{a.agentName(ag.ID), perAgent[ag.ID]})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].cost > rows[j].cost })
	if len(rows) == 0 {
		b.WriteString("\n<i>no agents yet</i>")
	}
	for _, r := range rows {
		fmt.Fprintf(&b, "\n• %s — $%.2f", telegram.Escape(r.name), r.cost)
	}
	if bud := a.led.Budget; bud.Week > 0 {
		fmt.Fprintf(&b, "\n\n<i>across everything: $%.2f of $%.2f this week</i>",
			a.led.Since(usage.StartOfWeek(now)).Cost, bud.Week)
	}
	return b.String()
}

// ------------------------------------------------------------------- knocks

// knockCard builds one knock: the job as it stands now, the message, and the
// buttons. Split out from knocker so it can be tested without a bot - every
// way a knock has been wrong was decided here, not in the sending.
//
// The refresh is the point of it. The runner hands over the job as it held it
// at the start of the step: it parks the job in the store and then knocks, so
// in the copy we are given Status is still "running" and Asking is still
// empty. Built from that, a knock decided the job was not asking anything and
// carried no answer buttons at all - a gate reached the phone with nothing to
// tap but Stop, and the only way to approve anything was the desk.
func (a *app) knockCard(t store.Task, message string) (store.Task, telegram.Knock, telegram.Card) {
	if fresh, ok := a.task(t.ID); ok {
		t = fresh
	}
	asking := t.Status == store.StatusAsking || t.Asking != ""
	k := telegram.Knock{TaskID: t.ID, Agent: a.agentName(t.Agent),
		Title: t.Title, Body: message, Asking: asking,
		// A command task's body is a command's stdout, byte for byte, and the
		// whole feature exists so nothing rewrites it. The prose pipeline in
		// the formatter would: it reflows an inline "1) … 2) …" onto separate
		// lines and wraps a URL ending .jpg in a code span, which kills the
		// link. This is the refresh above earning its keep a second time - the
		// copy the runner hands over is the task as it was, and t.Command is
		// read off the fresh one.
		Verbatim: t.Command != ""}
	card := telegram.Card{ID: t.ID, AgentID: t.Agent, Status: t.Status,
		Asking: firstNonEmpty(t.Asking, boolText(asking, message, "")),
		Steps:  t.Steps, Files: len(workspaceFiles(t.Workspace)),
		// Without this a gate knock offered "Go ahead", which answers with
		// words - and words are not an approval, so the gate stayed shut and
		// the job knocked again. The board card has always set it; the knock,
		// the one that actually reaches a phone, never did.
		GateStep:    a.gateStep(t),
		AgentPaused: a.store.AgentPaused(t.Agent),
		// The answers the agent listed. Without these the knock scraped the
		// question text and found nothing whenever a bot did what the prompt
		// told it, so it offered "Go ahead" to a question that was not a
		// yes-or-no one.
		Options:  t.Options,
		PickMany: t.PickMany,
		Closed:   t.Closed}
	return t, k, card
}

// knocker is how the runner reaches a person: through the bot for the job's
// business, in that agent's thread. It always logs as well - a knock that only
// went to a phone with no signal is one nobody can find afterwards.
func (a *app) knocker(log func(string)) func(store.Task, string) {
	return func(t store.Task, message string) {
		log(fmt.Sprintf("*** KNOCK [%s] %s", t.ID, message))

		t, k, card := a.knockCard(t, message)
		b, why := a.botForJob(t)
		if b == nil {
			log("    not sent: " + why)
			return
		}
		b = b.In(a.topicFor(t.Project, b, t.Agent))
		// Queued with everything else outbound, so a slow send holds up the
		// network and not the agent taking its next step.
		a.sendLater(func() {
			if err := b.SendRows(k.Format(), card.Buttons()); err != nil {
				log("!!! telegram: " + err.Error())
			}
			// What the question carries, as files right under it: one tap to
			// read the draft, and the question itself stays short.
			for _, p := range attachmentsFor(t, k) {
				if err := b.SendFile(p, "<code>"+t.ID+"</code> · "+
					telegram.Escape(filepath.Base(p))); err != nil {
					log("!!! telegram file: " + err.Error())
				}
			}
			a.refreshBoard(t.Project)
		})
	}
}

// attachmentsFor is the files a knock sends under itself: only a question's,
// and only ones still in the job's working copy. A finished or news knock sends
// none, so a draft is handed over once, with the question it belongs to.
func attachmentsFor(t store.Task, k telegram.Knock) []string {
	if !k.Asking || t.Workspace == "" {
		return nil
	}
	var out []string
	for _, n := range t.Attach {
		p := filepath.Join(t.Workspace, filepath.Base(n))
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func boolText(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}
