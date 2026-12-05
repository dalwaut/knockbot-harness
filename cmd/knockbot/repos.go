package main

import (
	"fmt"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/repo"
)

// repoCmd manages the short list of codebases an agent may be given a job in.
//
// Deliberately the command line and not the app. Registering a repository says
// "an agent may write here, and this command decides whether what it wrote is
// good" - which is the most consequential sentence in the whole system, and not
// one to make two taps away from everything else.
func (a *app) repoCmd(args []string) {
	pos := positional(args)
	if len(pos) == 0 {
		a.repoList()
		return
	}
	switch pos[0] {
	case "list":
		a.repoList()
	case "add":
		if len(pos) < 3 {
			die(fmt.Errorf("usage: knockbot repo add NAME PATH " +
				"[--base main] [--check './verify.sh'] [--push /path/to/mirror.git] " +
				"[--search-only]"))
		}
		r := repo.Repo{
			Name: pos[1], Path: pos[2],
			Base:       flagValue(args, "--base"),
			Check:      flagValue(args, "--check"),
			Push:       flagValue(args, "--push"),
			SearchOnly: hasFlag(args, "--search-only"),
		}
		die(a.repos.Add(r))
		fmt.Printf("%s registered.\n", r.Name)
		// The service reads this file once, at startup. So "registered." is a
		// true statement about the file and not yet one about the running
		// service, and the gap between those two has already cost a session an
		// hour. Say it here rather than leaving it to be rediscovered.
		fmt.Println("Restart the service before anything can use it: " +
			"systemctl --user restart knockbot")
		if r.SearchOnly {
			fmt.Println("Search-only, so it can be read and not worked in. It will " +
				"not be offered as somewhere to do a job, and it needs no check and " +
				"no mirror because there is no branch to prove or hand over.")
			return
		}
		if r.Check == "" {
			fmt.Println("No check, so nothing done here can ever be proved — " +
				"and a job in it will stop rather than call itself finished. " +
				"Add one with --check './verify.sh'.")
		}
		if r.Push == "" {
			fmt.Println("Nowhere to hand a branch to, so finished work stays in " +
				"its own working copy. Add one with --push.")
		}
	case "remove":
		if len(pos) < 2 {
			die(fmt.Errorf("usage: knockbot repo remove NAME"))
		}
		die(a.repos.Remove(pos[1]))
		fmt.Printf("%s is no longer registered. Jobs already in it keep their branches.\n", pos[1])
	default:
		die(fmt.Errorf("knockbot repo list | add NAME PATH | remove NAME"))
	}
}

func (a *app) repoList() {
	all := a.repos.All()
	if len(all) == 0 {
		fmt.Println("No codebases registered, so no agent can be given a job in one.")
		fmt.Println("  knockbot repo add knockbot ~/Work/KnockBot --check './verify.sh' \\")
		fmt.Println("      --push /srv/knockbot/KnockBot.git")
		return
	}
	for _, r := range all {
		fmt.Printf("%-12s %s\n", r.Name, r.Path)
		if r.SearchOnly {
			fmt.Printf("%-12s searchable only, no job can be opened here\n", "")
			continue
		}
		fmt.Printf("%-12s from %s\n", "", r.BaseOr())
		fmt.Printf("%-12s proved by %s\n", "", orNone(r.Check))
		fmt.Printf("%-12s handed to %s\n", "", orNone(r.Push))
	}
}

func orNone(s string) string {
	if strings.TrimSpace(s) == "" {
		return "— nothing"
	}
	return s
}
