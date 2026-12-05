package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/routine"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// A business is a bot, a group, and the agents in it. Few, long-lived, and set
// up once - which is why the one manual step, making a bot at BotFather, is
// acceptable here and was not acceptable per agent.

func (a *app) business(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		pos = []string{"list"}
	}
	switch pos[0] {
	case "list":
		a.businessList()
	case "add":
		need(pos, 2, `knockbot business add NAME`)
		a.businessAdd(strings.ToLower(pos[1]), args)
	case "pair":
		need(pos, 2, "knockbot business pair NAME")
		a.businessPair(pos[1])
	case "spend-report":
		need(pos, 2, `knockbot business spend-report NAME --every "Tuesday 08:00" | off`)
		a.businessSpendReport(pos[1], args)
	case "migrate":
		need(pos, 2, "knockbot business migrate NAME")
		a.migrateSingleBot(strings.ToLower(pos[1]))
	case "remove", "rm":
		need(pos, 2, "knockbot business remove NAME")
		a.businessRemove(pos[1], has(args, "--yes"))
	default:
		die(fmt.Errorf("knockbot business list | add NAME | pair NAME | remove NAME"))
	}
}

func (a *app) businessList() {
	names := a.businessNames()
	if len(names) == 0 {
		fmt.Println("No businesses yet.\n\n  knockbot business add boxwood")
		return
	}
	agents := map[string]int{}
	for _, ag := range a.store.Snapshot().Agents {
		agents[ag.Project]++
	}
	for _, name := range names {
		b := a.businessNamed(name)
		state := "not paired"
		if b.ChatID != 0 {
			state = fmt.Sprintf("chat %d", b.ChatID)
			if b.Forum {
				state += fmt.Sprintf(", %d topic(s)", len(b.Topics))
			} else {
				state += ", no topics"
			}
		}
		fmt.Printf("%-14s %-28s %d agent(s)\n", name, state, agents[name])
	}
}

func (a *app) businessAdd(name string, args []string) {
	if a.businessNamed(name) != nil {
		die(fmt.Errorf("%s already exists — pair it with: knockbot business pair %s", name, name))
	}
	token := flagValue(args, "--token")
	if token == "" {
		fmt.Printf(`Setting up "%s".

1. Message @BotFather, send /newbot, and make a bot for this business.
2. Make a Telegram group for it, and turn on Topics
   (group name -> Edit -> Topics).
3. Add the bot to the group and make it an admin with Manage Topics.
   Without admin it cannot see ordinary messages, and pairing looks broken.

`, name)
		r := bufio.NewReader(os.Stdin)
		token = askSecret(r, "Paste the bot token:")
	}
	if token == "" {
		die(fmt.Errorf("a token is required"))
	}

	who, err := telegram.New(token, 0).Me()
	if err != nil {
		die(fmt.Errorf("that token was rejected: %w", err))
	}
	die(a.writeToken(name, token))
	die(a.updateBusiness(name, func(b *business) { b.Name = name }))
	fmt.Printf("\n@%s saved for %s.\n\n", who, name)
	a.businessPair(name)
}

// businessPair does not poll Telegram. The service already is, and Telegram
// hands each update to whichever caller asks first - so two pollers steal from
// each other and the pairing message gets answered by the wrong one.
func (a *app) businessPair(name string) {
	token, err := a.readToken(name)
	if err != nil {
		die(fmt.Errorf("%s has no bot yet — run: knockbot business add %s", name, name))
	}
	who, err := telegram.New(token, 0).Me()
	if err != nil {
		die(err)
	}

	code := fmt.Sprintf("knock-%04d", time.Now().UnixNano()%10000)
	// The offer itself does not expire; only this terminal wait does. Walking
	// away from the prompt leaves setup open, to be finished in the viewer or
	// by adding the bot to a group.
	deadline := time.Now().Add(3 * time.Minute)
	die(a.updateBusiness(name, func(b *business) {
		b.PairCode = code
		b.PairExpires = ""
	}))

	fmt.Printf("In %s's group, send:\n\n    /pair %s\n\nWaiting...\n", name, code)
	if !serviceRunning() {
		fmt.Println("\n(The service is not running, so nothing is listening.")
		fmt.Println(" Start it with: knockbot start)")
	}
	_ = who

	for time.Now().Before(deadline) {
		time.Sleep(2 * time.Second)
		b := a.businessNamed(name)
		if b != nil && b.PairCode == "" && b.ChatID != 0 {
			fmt.Printf("Paired to chat %d (topics: %v).\n", b.ChatID, b.Forum)
			if !b.Forum {
				fmt.Println("\nTopics are off, so every agent here shares one thread.")
				fmt.Println("Turn Topics on in the group and pair again for a thread each.")
			}
			return
		}
	}
	die(fmt.Errorf("nothing arrived in three minutes — is the bot in the group and an admin?\n"+
		"The offer is still open: finish it in the viewer, or add the bot to the group with\n    %s",
		telegram.InviteLink(who)))
}

// businessSpendReport sets when the weekly cost goes to the group.
func (a *app) businessSpendReport(name string, args []string) {
	if a.businessNamed(name) == nil {
		die(fmt.Errorf("no business %q", name))
	}
	if has(args, "off") || flagValue(args, "--every") == "off" {
		die(a.updateBusiness(name, func(b *business) { b.SpendReport, b.SpendNext = "", "" }))
		fmt.Printf("%s: no weekly spend report.\n", name)
		return
	}
	every := flagValue(args, "--every")
	if every == "" {
		b := a.businessNamed(name)
		if b.SpendReport == "" {
			fmt.Printf("%s has no spend report. Set one:\n", name)
			fmt.Printf(`  knockbot business spend-report %s --every "Tuesday 08:00"`+"\n", name)
			return
		}
		fmt.Printf("%s: %s · next %s\n", name, b.SpendReport, b.SpendNext)
		return
	}
	sched, err := routine.Parse(every)
	die(err)
	next := sched.Next(time.Now())
	die(a.updateBusiness(name, func(b *business) {
		b.SpendReport = every
		b.SpendNext = next.Format("2006-01-02T15:04:05")
	}))
	fmt.Printf("%s: %s\n  understood as: %s\n  first report: %s\n",
		name, every, sched.Describe(), next.Format("2006-01-02 15:04"))
}

func (a *app) businessRemove(name string, yes bool) {
	if !yes {
		fmt.Printf("This unpairs %s and forgets its topics. Its agents, jobs and\n", name)
		fmt.Printf("workspaces are untouched. Re-run with --yes.\n")
		return
	}
	die(deleteBusiness(a, name))
	fmt.Printf("%s removed. Its token is still at %s — delete it by hand if you mean to.\n",
		name, a.tokenPathFor(name))
}

func deleteBusiness(a *app, name string) error {
	st := a.loadTG()
	delete(st.Businesses, name)
	return a.saveTG(st)
}

// migrateSingleBot moves a pairing made before businesses existed. Rather than
// ask someone to redo a group they already set up - topics, admin, the lot -
// the old chat becomes a named business and the token moves with it.
func (a *app) migrateSingleBot(name string) {
	old := map[string]any{}
	oldPath := a.tgStatePath()
	_ = readJSONInto(oldPath, &old)
	chat, _ := old["chat_id"].(float64)
	if chat == 0 {
		die(fmt.Errorf("nothing to migrate: no old pairing in %s", oldPath))
	}
	forum, _ := old["forum"].(bool)
	topics := map[string]int64{}
	if raw, ok := old["topics"].(map[string]any); ok {
		for agent, id := range raw {
			if f, ok := id.(float64); ok {
				topics[agent] = int64(f)
			}
		}
	}

	legacy := filepath.Join(a.confDir(), "telegram-token")
	raw, err := os.ReadFile(legacy)
	if err != nil {
		die(fmt.Errorf("no old token at %s", legacy))
	}
	die(a.writeToken(name, strings.TrimSpace(string(raw))))
	die(a.updateBusiness(name, func(b *business) {
		b.Name, b.ChatID, b.Forum, b.Topics = name, int64(chat), forum, topics
	}))
	fmt.Printf("%s now owns chat %d with %d topic(s).\n", name, int64(chat), len(topics))
	fmt.Printf("The old token file is still at %s; delete it when you are happy.\n", legacy)
}

func readJSONInto(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
