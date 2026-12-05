// Package vaultgit lets KnockBot write the vault from a machine that does not
// own it.
//
// On the desktop an agent edits `~/Vault` directly and the fleet's own sync
// timer carries it away. On the server there is no such timer and no such
// ownership: the vault arrives as a clone of the hub repository, and a note is
// only real once it has been pushed back. So a step that holds a vault grant is
// wrapped - refresh the clone before it runs, commit and push what it wrote
// straight after.
//
// The window is one step long. That is the whole reason this is not a timer: a
// fifteen-minute gap between an agent writing a note and the commit is fifteen
// minutes in which somebody else's machine can change the same file.
//
// Nothing here runs unless a clone is configured, so the desktop is untouched.
package vaultgit

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrConflict means somebody else changed the same file while the step was
// running, and this end has been put back to the incoming version. The work is
// gone; the caller decides whether to run the step again against the fresh
// file. It never leaves a rebase in progress.
var ErrConflict = errors.New("the vault changed underneath this step")

// ErrDirty means the tree had changes before the step started. KnockBot is the
// clone's only writer, so that is a fault to report, never something to merge.
var ErrDirty = errors.New("the vault clone had changes in it before this step")

type Writer struct {
	// GitDir is the bare git directory, kept outside every folder an agent may
	// write - so nothing an agent does can plant a hook or a config.
	GitDir string
	// Tree is the work tree an agent sees.
	Tree string
	// Machine names this writer in commit messages, e.g. "homeserver (knockbot)".
	Machine string
	// Log is optional.
	Log func(string)
}

// FromEnv builds the writer from the environment, or nil when this machine is
// not a vault writer - which is every desktop.
func FromEnv() *Writer {
	gitDir := strings.TrimSpace(os.Getenv("KNOCKBOT_VAULT_GIT"))
	tree := strings.TrimSpace(os.Getenv("KNOCKBOT_VAULT_TREE"))
	if gitDir == "" || tree == "" {
		return nil
	}
	machine := strings.TrimSpace(os.Getenv("KNOCKBOT_VAULT_MACHINE"))
	if machine == "" {
		host, _ := os.Hostname()
		machine = host + " (knockbot)"
	}
	return &Writer{GitDir: gitDir, Tree: tree, Machine: machine}
}

func (w *Writer) say(format string, a ...any) {
	if w != nil && w.Log != nil {
		w.Log(fmt.Sprintf(format, a...))
	}
}

// Holds reports whether any of these folders is inside the clone. It is how the
// runner knows a step is a vault step without knowing what the vault is.
func (w *Writer) Holds(dirs []string) []string {
	if w == nil {
		return nil
	}
	var in []string
	for _, d := range dirs {
		if within(w.Tree, d) {
			in = append(in, d)
		}
	}
	return in
}

// within is the same containment test used for workspace bounds: a path is
// inside a folder, not merely spelled like it ("/a/bc" is not inside "/a/b").
func within(parent, child string) bool {
	p, err := filepath.Abs(filepath.Clean(parent))
	if err != nil {
		return false
	}
	c, err := filepath.Abs(filepath.Clean(child))
	if err != nil {
		return false
	}
	return c == p || strings.HasPrefix(c, p+string(filepath.Separator))
}

// git runs one git command against the clone.
//
// Hooks and fsmonitor are turned off on every call rather than once in the
// config: a config file inside a work tree is something an agent could write,
// and a hook is a way to run anything at all.
func (w *Writer) git(args ...string) (string, error) {
	full := append([]string{
		"-c", "core.hooksPath=/dev/null",
		"-c", "core.fsmonitor=false",
		"--git-dir", w.GitDir,
		"--work-tree", w.Tree,
	}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = w.Tree
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("git %s: %s", strings.Join(args, " "), firstLine(text))
	}
	return text, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	if s == "" {
		return "no output"
	}
	return s
}

// Before refreshes the clone so the step works on what the fleet has now.
//
// It is a hard reset, not a merge: this clone has exactly one writer, so
// anything uncommitted in it is either a crash left behind or somebody working
// in the wrong place. Both are worth saying out loud rather than folding into a
// commit nobody meant to make.
func (w *Writer) Before() error {
	if w == nil {
		return nil
	}
	if out, err := w.git("status", "--porcelain"); err != nil {
		return err
	} else if out != "" {
		return fmt.Errorf("%w:\n%s", ErrDirty, out)
	}
	if _, err := w.git("fetch", "--quiet", "origin"); err != nil {
		return err
	}
	if _, err := w.git("reset", "--hard", "--quiet", "origin/main"); err != nil {
		return err
	}
	w.say("    vault refreshed from the hub")
	return nil
}

// After commits what the step wrote under the folders it was granted, and
// pushes.
//
// Only those folders: a step granted the Boxwood folder commits the Boxwood
// folder, never "everything that changed". An agent that wrote somewhere else
// has done something nobody asked for, and a blanket `git add -A` would make
// that permanent and untraceable.
func (w *Writer) After(dirs []string, message string) (changed bool, err error) {
	if w == nil || len(dirs) == 0 {
		return false, nil
	}
	paths, err := w.relative(dirs)
	if err != nil {
		return false, err
	}
	if _, err := w.git(append([]string{"add", "--"}, paths...)...); err != nil {
		return false, err
	}
	staged, err := w.git(append([]string{"diff", "--cached", "--name-only", "--"}, paths...)...)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(staged) == "" {
		// Nothing was written. Put back anything the add picked up elsewhere so
		// the next step starts clean.
		_, _ = w.git("reset", "--quiet")
		return false, nil
	}
	body := fmt.Sprintf("%s\n\nMachine: %s\n", message, w.Machine)
	if _, err := w.git("commit", "--quiet", "-m", body); err != nil {
		return false, err
	}
	w.say("    vault: committed %s", strings.Join(strings.Fields(staged), ", "))
	if err := w.push(); err != nil {
		return true, err
	}
	return true, nil
}

// push sends the commit to the hub, rebasing once onto whatever arrived while
// the step was running. A rebase that conflicts is abandoned, not resolved:
// this end is put back to the hub's version and the caller is told the work is
// gone, which is the only honest answer when nobody is at the keyboard.
func (w *Writer) push() error {
	if _, err := w.git("push", "--quiet", "origin", "HEAD:main"); err == nil {
		w.say("    vault: pushed")
		return nil
	}
	w.say("    vault: the hub moved on; rebasing")
	if _, err := w.git("fetch", "--quiet", "origin"); err != nil {
		return err
	}
	if _, err := w.git("rebase", "origin/main"); err != nil {
		_, _ = w.git("rebase", "--abort")
		_, _ = w.git("reset", "--hard", "--quiet", "origin/main")
		return ErrConflict
	}
	if _, err := w.git("push", "--quiet", "origin", "HEAD:main"); err != nil {
		// Beaten to it a second time. Do not spin: put the tree back and let
		// the caller decide, which for a job means asking a person.
		_, _ = w.git("reset", "--hard", "--quiet", "origin/main")
		return ErrConflict
	}
	w.say("    vault: pushed after rebasing")
	return nil
}

// Undo throws away anything the step wrote and returns to the hub's version. It
// is what happens after a conflict, before the one re-run.
func (w *Writer) Undo() error {
	if w == nil {
		return nil
	}
	if _, err := w.git("reset", "--hard", "--quiet", "origin/main"); err != nil {
		return err
	}
	_, err := w.git("clean", "-fdq", "--", ".")
	return err
}

func (w *Writer) relative(dirs []string) ([]string, error) {
	var out []string
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(w.Tree, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return nil, fmt.Errorf("%s is not inside the vault clone", d)
		}
		out = append(out, rel)
	}
	return out, nil
}

// Message is what a vault commit says: which job, which agent, and the date.
// Written for somebody reading `git log` on another machine months later, who
// has no idea what t0041 is unless the line says.
func Message(job, agent, title string) string {
	title = strings.TrimSpace(strings.ReplaceAll(title, "\n", " "))
	if len(title) > 60 {
		title = title[:57] + "..."
	}
	return fmt.Sprintf("%s: %s (%s, %s)", agent, title, job, time.Now().Format("2006-01-02"))
}
