package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/vaultgit"
)

// Writing the vault from a machine that does not own one.
//
// A workstation has `~/Vault` and a timer that carries what is written there to
// the rest of the fleet. A server has neither. It gets a clone of the hub
// repository instead, and KnockBot commits and pushes what an agent writes as
// part of the step that wrote it - so a note exists for everyone the moment the
// step ends, rather than whenever something next happens to run.
//
// Nothing here is set up on a desktop, and with nothing set up every call is a
// no-op: `Holds` finds no folders, so no step is ever wrapped.

func vaultWriter(log func(string)) *vaultgit.Writer {
	w := vaultgit.FromEnv()
	if w == nil {
		return nil
	}
	w.Log = log
	if _, err := os.Stat(w.GitDir); err != nil {
		log("!!! KNOCKBOT_VAULT_GIT is set but " + w.GitDir + " is not there — " +
			"run: knockbot vault setup <hub>")
		return nil
	}
	log("    vault: writing through " + w.Tree + " (git dir " + w.GitDir + ")")
	return w
}

func (a *app) doVault(args []string) {
	pos := positional(args)
	action := "status"
	if len(pos) > 0 {
		action = pos[0]
	}
	switch action {
	case "setup":
		if len(pos) < 2 {
			die(fmt.Errorf("usage: knockbot vault setup <hub>   e.g. /srv/git/vault.git"))
		}
		vaultSetup(pos[1])
	case "status":
		w := vaultgit.FromEnv()
		if w == nil {
			fmt.Println("This machine writes the vault directly - there is no clone.")
			fmt.Println("A server sets KNOCKBOT_VAULT_GIT and KNOCKBOT_VAULT_TREE, then:")
			fmt.Println("  knockbot vault setup /srv/git/vault.git")
			return
		}
		w.Log = func(s string) {}
		fmt.Printf("git dir   %s\n", w.GitDir)
		fmt.Printf("tree      %s\n", w.Tree)
		fmt.Printf("commits as  %s\n", w.Machine)
		if _, err := os.Stat(w.GitDir); err != nil {
			fmt.Println("\nNot set up yet: knockbot vault setup <hub>")
			return
		}
		if err := w.Before(); err != nil {
			fmt.Printf("\nnot ready: %v\n", err)
			return
		}
		fmt.Println("\nready - clean, and level with the hub")
	default:
		die(fmt.Errorf("knockbot vault setup <hub> | status"))
	}
}

// vaultSetup makes the clone: a git directory outside the work tree, so nothing
// an agent may write can reach a hook or a config file.
func vaultSetup(hub string) {
	w := vaultgit.FromEnv()
	if w == nil {
		die(fmt.Errorf("set KNOCKBOT_VAULT_GIT and KNOCKBOT_VAULT_TREE first " +
			"(in knockbot.env), then run this again"))
	}
	if _, err := os.Stat(w.GitDir); err == nil {
		die(fmt.Errorf("%s already exists - remove it first if you mean to start again", w.GitDir))
	}
	if inside(w.GitDir, w.Tree) || inside(w.Tree, w.GitDir) {
		die(fmt.Errorf("the git directory must be outside the work tree, or an agent could write to it"))
	}
	die(os.MkdirAll(filepath.Dir(w.GitDir), 0o755))
	die(os.MkdirAll(w.Tree, 0o755))

	fmt.Printf("Cloning %s\n", hub)
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			die(fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out))))
		}
	}
	run("clone", "--no-checkout", "--separate-git-dir", w.GitDir, hub, w.Tree+"/.git-temp")
	_ = os.RemoveAll(w.Tree + "/.git-temp")
	run("--git-dir", w.GitDir, "--work-tree", w.Tree, "config", "core.bare", "false")
	run("--git-dir", w.GitDir, "--work-tree", w.Tree, "checkout", "-f", "main")

	fmt.Printf("  tree      %s\n", w.Tree)
	fmt.Printf("  git dir   %s  (outside the tree, where no agent can reach it)\n", w.GitDir)
	fmt.Println("\nGrants now point inside the tree, e.g.")
	fmt.Printf("  dir:%s\n", filepath.Join(w.Tree, "Vault", "Agents", "Boxwood"))
	fmt.Println("\nNever grant a folder holding a file the fleet generates -")
	fmt.Println("Todo/Todo.md and Agents/Claude/Map.md are rebuilt by the vault")
	fmt.Println("script, and this clone does not have its merge driver.")
}

// inside is the containment test used everywhere else: in a folder, not merely
// spelled like it.
func inside(parent, child string) bool {
	p, _ := filepath.Abs(filepath.Clean(parent))
	c, _ := filepath.Abs(filepath.Clean(child))
	return c == p || strings.HasPrefix(c, p+string(filepath.Separator))
}
