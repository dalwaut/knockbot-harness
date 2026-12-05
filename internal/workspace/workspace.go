// Package workspace gives each business its own folder tree and each job a
// revision-tracked working copy. This is what stands in for the virtual
// machine KnockBot deliberately does not have.
//
//	<workspaces>/<project>/
//	    shared/          files agents on this project hand each other
//	    agents/<agent>/  one agent's own scratch space
//	    jobs/<task-id>/  one job's working copy - a git repo
//
// Two rules, and they are the whole point:
//
//  1. A path is resolved against ITS project. One that climbs out is REFUSED,
//     not clamped - a silent clamp turns a bug into a wrong answer with no
//     evidence that anything happened.
//  2. Every job is a git repo from the first second, so work can be read as a
//     diff and thrown away as a reset.
//
// What this does not do: unsend an email. Files only. The approval gate is the
// only thing in front of the one-way doors.
package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Manager struct{ Root string }

func New(root string) *Manager { return &Manager{Root: root} }

// OutsideWorkspace is returned when an agent tries to reach out of its project.
type OutsideWorkspace struct {
	Path, Project string
}

func (e *OutsideWorkspace) Error() string {
	return fmt.Sprintf("%q resolves outside %s's workspace", e.Path, e.Project)
}

func (m *Manager) ProjectRoot(project string) (string, error) {
	root := filepath.Join(m.Root, project)
	for _, d := range []string{"shared", "agents", "jobs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return "", err
		}
	}
	return root, nil
}

func (m *Manager) AgentHome(project, agent string) (string, error) {
	root, err := m.ProjectRoot(project)
	if err != nil {
		return "", err
	}
	p := filepath.Join(root, "agents", agent)
	return p, os.MkdirAll(p, 0o755)
}

// Resolve turns an agent-supplied path into a real one, or refuses it.
// Refuses anything absolute, anything that climbs out, and anything that
// reaches out through a symlink - resolution happens on the real path.
func (m *Manager) Resolve(project, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", &OutsideWorkspace{rel, project}
	}
	root, err := m.ProjectRoot(project)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(realRoot, rel)
	// Walk up to the nearest existing ancestor: the leaf may not exist yet,
	// but every symlink on the way to it must still be inside the project.
	probe := target
	for {
		if _, err := os.Lstat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	realProbe, err := filepath.EvalSymlinks(probe)
	if err != nil {
		return "", err
	}
	rest := strings.TrimPrefix(target, probe)
	final := filepath.Clean(realProbe + rest)
	if final != realRoot && !strings.HasPrefix(final, realRoot+string(os.PathSeparator)) {
		return "", &OutsideWorkspace{rel, project}
	}
	return final, nil
}

// ---------------------------------------------------------------- job repos

func git(dir string, args ...string) (string, error) {
	full := append([]string{
		"-c", "user.name=KnockBot",
		"-c", "user.email=knockbot@localhost",
		"-C", dir,
	}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, out)
	}
	return string(out), nil
}

// Job creates (or returns) a job's working copy. A git repo from the first
// second, with the brief committed before the agent touches anything - so
// every later diff is against a known point.
func (m *Manager) Job(project, taskID, brief string) (string, error) {
	root, err := m.ProjectRoot(project)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "jobs", taskID)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return dir, nil // reopening a job returns the same copy
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if _, err := git(dir, "init", "-q", "-b", "main"); err != nil {
		return "", err
	}
	// .knockbot is the agent's scratch space - step results and anything else
	// the harness needs. None of it is the job's work, and nothing there should
	// ever reach a commit.
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"),
		[]byte(".knockbot/\n"), 0o644); err != nil {
		return "", err
	}
	if brief == "" {
		brief = "# " + taskID + "\n\nNo brief was given.\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "BRIEF.md"), []byte(brief), 0o644); err != nil {
		return "", err
	}
	if _, err := git(dir, "add", "-A"); err != nil {
		return "", err
	}
	if _, err := git(dir, "commit", "-q", "-m", "Job "+taskID+" opened"); err != nil {
		return "", err
	}
	return dir, nil
}

// Changes is the diff the approval gate shows.
func (m *Manager) Changes(job string) (string, error) {
	if _, err := git(job, "add", "-A"); err != nil {
		return "", err
	}
	out, err := git(job, "diff", "--cached", "--stat")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "(nothing changed)", nil
	}
	return strings.TrimSpace(out), nil
}

// Snapshot commits whatever the agent has done. Returns "" if nothing changed.
func (m *Manager) Snapshot(job, message string) (string, error) {
	if _, err := git(job, "add", "-A"); err != nil {
		return "", err
	}
	staged, err := git(job, "diff", "--cached", "--name-only")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(staged) == "" {
		return "", nil
	}
	if _, err := git(job, "commit", "-q", "-m", message); err != nil {
		return "", err
	}
	out, err := git(job, "rev-parse", "--short", "HEAD")
	return strings.TrimSpace(out), err
}

// FilesIn is what one commit touched. The conversation uses it so a message
// carries the file that step made, rather than every file made so far - a
// draft repeated under each of six messages is noise, and the sixth copy is
// the one nobody reads.
func (m *Manager) FilesIn(job, sha string) []string {
	if sha == "" {
		return nil
	}
	out, err := git(job, "show", "--pretty=", "--name-only", sha)
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ".knockbot/") {
			continue
		}
		files = append(files, line)
	}
	return files
}

func (m *Manager) History(job string) (string, error) {
	out, err := git(job, "log", "--oneline")
	return strings.TrimSpace(out), err
}

// Discard throws away uncommitted work - the cheap version of deleting a VM.
func (m *Manager) Discard(job string) error {
	if _, err := git(job, "reset", "-q", "--hard"); err != nil {
		return err
	}
	_, err := git(job, "clean", "-qfd")
	return err
}

// RevertTo undoes a committed step.
func (m *Manager) RevertTo(job, commit string) error {
	_, err := git(job, "reset", "-q", "--hard", commit)
	return err
}

// SinceStart is what the agent has done to this job so far: everything from the
// opening commit to now. This is what the approval gate shows.
//
// Changes() shows only uncommitted work, which is almost always empty by the
// time anyone looks - the runner commits after every step. Showing that at the
// gate would present "nothing changed" for a job that had done plenty.
func (m *Manager) SinceStart(job string) (string, error) {
	root, err := git(job, "rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		return "", err
	}
	first := strings.TrimSpace(strings.Split(root, "\n")[0])
	out, err := git(job, "diff", "--stat", first, "HEAD")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "(nothing changed yet)", nil
	}
	return strings.TrimSpace(out), nil
}

// Worktree opens a job's working copy as a branch of a real repository.
//
// The difference from Job matters. An ordinary job starts from nothing, so
// everything the agent writes is its work. A job on a codebase starts from a
// codebase, so the work is a *diff* - and every mechanism already here reads
// correctly against it: Snapshot commits a step, SinceStart shows what changed,
// the approval gate shows that diff, and Discard throws it away.
//
// It is a worktree rather than a clone so the branch lands in the repository
// itself, where a person can fetch it. A clone would put the work somewhere
// only this process knows about.
func (m *Manager) Worktree(project, taskID, repoPath, base, branch string) (string, error) {
	root, err := m.ProjectRoot(project)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, "jobs", taskID)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return dir, nil // reopening a job returns the same copy
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	// Fresh every time. A worktree left behind by a job that was thrown away
	// makes git refuse the next one with the same name, and the message it
	// gives is about administrative files rather than about anything a person
	// did.
	_, _ = git(repoPath, "worktree", "prune")
	if out, err := git(repoPath, "worktree", "add", "-b", branch, dir, base); err != nil {
		return "", fmt.Errorf("could not open a working copy of %s at %s: %s",
			base, branch, strings.TrimSpace(out))
	}
	// .knockbot is the harness's scratch space - step results, the brief, the
	// output of the last check. None of it is the change, and in a real
	// repository it cannot be hidden with a .gitignore: that file belongs to
	// the project and editing it would be a change nobody asked for. So it is
	// excluded locally, which is what info/exclude is for.
	if err := excludeScratch(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(dir, ".knockbot"), 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// DropWorktree takes the working copy away and leaves the branch. Used when a
// job is thrown away: the change is still there to look at, and the folder
// stops holding a checkout of the whole codebase.
func (m *Manager) DropWorktree(repoPath, dir string) error {
	if _, err := git(repoPath, "worktree", "remove", "--force", dir); err != nil {
		return err
	}
	_, err := git(repoPath, "worktree", "prune")
	return err
}

// Prove runs the repository's own check from the top of a working copy and
// says whether it passed, with what it printed.
//
// Run here, by the harness, and never by the agent. It is the reason an agent
// working on code still needs no shell: it writes, and something that is not it
// decides whether what it wrote is good. An agent that could run the check
// could run anything, wearing the clothes of a code fix.
func (m *Manager) Prove(dir, check string, timeout time.Duration) (bool, string) {
	if strings.TrimSpace(check) == "" {
		return false, "no check is registered for this repo, so nothing can be proved"
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", check)
	cmd.Dir = dir
	// Its own process group, killed as a group.
	//
	// The plain CommandContext kills the shell and nothing it started, and then
	// CombinedOutput goes on waiting for pipes the survivors still hold. A 1
	// second timeout took 20.002 seconds to return and reported that the check
	// "was stopped", which it had not been - a real suite starts a web server
	// and a headless browser, and neither was being killed with the shell.
	//
	// The 20.002 seconds is measured. The orphans are the mechanism, not
	// something observed: the first reading that looked like a stray browser was
	// `pgrep -c -f google-chrome` matching its own command line, which is the
	// oldest trap in this house.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	// And stop waiting on the pipes shortly after. Without this, one descendant
	// that ignores the signal holds Wait open for ever, which is the hang this
	// timeout exists to prevent wearing the timeout's clothes.
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if ctx.Err() != nil {
		return false, "the check ran past " + timeout.String() + " and was stopped.\n\n" + tail(text, 4000)
	}
	if err != nil {
		return false, tail(text, 8000)
	}
	return true, tail(text, 4000)
}

// tail keeps the end of a long output. A failing suite says what failed at the
// bottom, and the top is the part that passed.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[len(s)-n:]
	if i := strings.IndexByte(cut, '\n'); i >= 0 {
		cut = cut[i+1:]
	}
	return "… (earlier output dropped)\n" + cut
}

// excludeScratch keeps .knockbot/ out of every commit made in this working copy.
//
// It goes in the COMMON git directory, not the worktree's own. `rev-parse
// --git-dir` inside a worktree answers .git/worktrees/<name>, and git does not
// read info/exclude from there - so writing it in the obvious place looks right,
// changes nothing, and the harness's step.json lands in the first commit.
//
// Appended rather than written, and only once: it is a file the repository may
// already be using, and clobbering somebody's local ignores to hide our scratch
// folder would be a poor trade.
func excludeScratch(dir string) error {
	common, err := git(dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return fmt.Errorf("could not find the repository behind %s: %w", dir, err)
	}
	base := strings.TrimSpace(common)
	if !filepath.IsAbs(base) {
		base = filepath.Join(dir, base)
	}
	info := filepath.Join(base, "info")
	if err := os.MkdirAll(info, 0o755); err != nil {
		return err
	}
	path := filepath.Join(info, "exclude")
	have, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(have), "\n") {
		if strings.TrimSpace(line) == ".knockbot/" {
			return nil
		}
	}
	text := string(have)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return os.WriteFile(path, []byte(text+".knockbot/\n"), 0o644)
}

// HandOff pushes a finished branch to where a person will pick it up.
//
// To the bare mirror on this machine, never to a remote that publishes. The
// agreement the whole of this is built on is that an agent prepares and proves,
// and a person merges and deploys - and an agent that could push to GitHub has
// quietly been given the second half.
func (m *Manager) HandOff(dir, push, branch string) (string, error) {
	if strings.TrimSpace(push) == "" {
		return "", fmt.Errorf("this repo has nowhere registered to hand a branch to")
	}
	if out, err := git(dir, "push", "--force-with-lease", push, branch); err != nil {
		return "", fmt.Errorf("could not hand over %s: %s", branch, strings.TrimSpace(out))
	}
	sha, err := git(dir, "rev-parse", "--short", "HEAD")
	return strings.TrimSpace(sha), err
}

// Diff is the whole change on this branch against where it started - what a
// person reads before merging it, and what the handoff note points at.
func (m *Manager) DiffAgainst(dir, base string) (string, error) {
	out, err := git(dir, "diff", "--stat", base+"...HEAD")
	return strings.TrimSpace(out), err
}

// Change is one commit, as somebody who did not write it would want it.
type Change struct {
	SHA string
	// Subject is the commit's first line - what changed, in a few words.
	Subject string
	// Plain is the first paragraph of the message: what it means, in sentences.
	// This codebase writes those on purpose, so the layman's description already
	// exists and does not need inventing - or worse, summarising by something
	// that would put it further from the truth.
	Plain string
}

// Between is what changed from one commit to another.
//
// Read out of the repository rather than kept anywhere: the commits are already
// the record, and a second copy of them would be a second thing to keep right.
func (m *Manager) Between(repoPath, from, to string) ([]Change, error) {
	if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
		return nil, nil
	}
	// Unit and record separators, because a commit message contains newlines
	// and tabs and anything else somebody felt like typing.
	out, err := git(repoPath, "log", "--no-merges",
		"--format=%h%x1f%s%x1f%b%x1e", from+".."+to)
	if err != nil {
		// The commits are not both in this repository - a build from a branch
		// that has since gone, or a clone that has not fetched. Not worth an
		// error anybody can act on: the viewer says it cannot tell instead.
		return nil, nil
	}
	var changes []Change
	for _, rec := range strings.Split(out, "\x1e") {
		parts := strings.SplitN(strings.TrimSpace(rec), "\x1f", 3)
		if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		c := Change{SHA: strings.TrimSpace(parts[0]), Subject: strings.TrimSpace(parts[1])}
		if len(parts) == 3 {
			c.Plain = firstParagraph(parts[2])
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// firstParagraph is the explanation, without the machinery around it.
//
// Trailers are dropped because "Co-Authored-By" is not a description of
// anything, and it is the last thing in every message here - so a naive "first
// few lines" would show it and nothing else on a one-paragraph commit.
func firstParagraph(body string) string {
	var para []string
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" {
			if len(para) > 0 {
				break
			}
			continue
		}
		if isTrailer(t) {
			break
		}
		para = append(para, t)
	}
	out := strings.Join(para, " ")
	// Long enough to say what it means, short enough to read in a corner.
	const most = 260
	if len(out) > most {
		if cut := strings.LastIndex(out[:most], " "); cut > 40 {
			out = out[:cut]
		} else {
			out = out[:most]
		}
		out += "…"
	}
	return out
}

// isTrailer is a "Key: value" line of the kind git puts at the foot of a
// message. Judged on shape rather than on a list of names, because the next one
// somebody adds should not need this function changing.
func isTrailer(line string) bool {
	key, _, found := strings.Cut(line, ": ")
	if !found || key == "" || strings.ContainsAny(key, " \t") && !strings.Contains(key, "-") {
		return false
	}
	for _, r := range key {
		if !(r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return true
}

// Diff is the change between two commits, as a person would read it.
//
// Capped: a week of work is a megabyte of diff, and a popup that takes a second
// to paint is a popup nobody opens twice. The stat comes first, because the
// shape of a change is the part worth seeing before any of its lines.
func (m *Manager) DiffText(repoPath, from, to string, limit int) (string, error) {
	stat, err := git(repoPath, "diff", "--stat", from+".."+to)
	if err != nil {
		return "", err
	}
	body, err := git(repoPath, "diff", from+".."+to)
	if err != nil {
		return "", err
	}
	out := strings.TrimSpace(stat) + "\n\n" + strings.TrimSpace(body)
	if limit > 0 && len(out) > limit {
		out = out[:limit] + "\n\n… (the rest is longer than this window; " +
			"git diff " + from + ".." + to + " has all of it)"
	}
	return out, nil
}
