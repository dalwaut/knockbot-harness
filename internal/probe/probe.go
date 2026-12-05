// Package probe answers cheap questions about a place - a local folder, or a
// folder on another machine - without a model.
//
// It exists for the checks a scheduled job runs before it is allowed to start:
// "is there anything in the suggestions folder?" costs nothing to answer with
// find, and a few dollars a week to answer by starting an agent to look.
//
// Remote places are reached over ssh, and the way that works from inside the
// service is not the way it works from a shell. The service runs sandboxed
// (ProtectSystem=strict under a user manager), and in that sandbox root-owned
// files show up owned by nobody - so ssh refuses the system-wide config in
// /etc/ssh and gives up before connecting. The fix is to never read it: ssh is
// run with its own config, its own known_hosts in a folder the service may
// write, and no prompts, ever. Proven against a real host from inside a copy
// of the service's sandbox before any of this was written.
package probe

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Place is where a check looks.
type Place struct {
	Host string // "" means this machine; otherwise [user@]host for ssh
	Path string
}

var remote = regexp.MustCompile(`^([A-Za-z0-9._-]+@)?([A-Za-z0-9._-]+):(/.*|~.*)$`)

// Parse reads "user@host:/path", "host:/path", "/path" or "~/path".
func Parse(s string) (Place, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Place{}, errors.New("no place given")
	}
	if m := remote.FindStringSubmatch(s); m != nil {
		return Place{Host: m[1] + m[2], Path: m[3]}, nil
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") {
		return Place{Path: s}, nil
	}
	return Place{}, fmt.Errorf("%q is not a path or host:path", s)
}

func (p Place) String() string {
	if p.Host == "" {
		return p.Path
	}
	return p.Host + ":" + p.Path
}

// Runner runs a shell command at a place. ConfigDir is where the service keeps
// its own ssh known_hosts; it must be somewhere the sandbox lets it write.
type Runner struct {
	ConfigDir string
	Timeout   time.Duration
}

// shell builds the process that runs command at p, locally or over ssh. One
// place, so Run and RunSplit cannot drift into reaching a machine differently.
func (r Runner) shell(ctx context.Context, p Place, command string) *exec.Cmd {
	if p.Host == "" {
		return exec.CommandContext(ctx, "sh", "-c", command)
	}
	known := filepath.Join(r.ConfigDir, "known_hosts")
	_ = os.MkdirAll(r.ConfigDir, 0o700)
	return exec.CommandContext(ctx, "ssh",
		// Never read /etc/ssh: inside the service's sandbox it looks
		// wrongly owned and ssh refuses to start.
		"-F", "/dev/null",
		// Never wait for a person: no password, no passphrase, no
		// "are you sure you want to continue connecting".
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=8",
		// Learn a new host's key once, into a file the service may write;
		// refuse if a known host's key ever changes.
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile="+known,
		"-o", "LogLevel=ERROR",
		p.Host, command)
}

func (r Runner) timeout() time.Duration {
	if r.Timeout == 0 {
		return 20 * time.Second
	}
	return r.Timeout
}

// trouble turns a failed run into the sentence a person reads. Shared by Run
// and RunSplit so a machine that is down says the same thing either way.
func (r Runner) trouble(ctx context.Context, p Place, said string, err error) error {
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s did not answer within %s", p, r.timeout())
	}
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if p.Host != "" && errors.As(err, &exit) && exit.ExitCode() == 255 && said == "" {
		// ssh's own failure, with nothing said. Almost always the login:
		// the wrong user, no key this machine can use, or a tailnet policy
		// that refuses that user. Say which thing to look at.
		return fmt.Errorf("%s: could not log in to %s — check the user in "+
			"user@host, and that this machine may ssh there without a password",
			p, p.Host)
	}
	return fmt.Errorf("%s: %s", p, firstLine(firstNonEmpty(said, err.Error())))
}

// Run runs command in a shell - on this machine, or on the place's host.
// A place that cannot be reached is an error, never an empty answer: a check
// that silently reads "nothing there" when the server was down would skip work
// that was waiting, and one that read "something there" would pay to find out.
//
// Run reads both streams into one answer, and trims whitespace off both ends.
// That is right for a check, which is asking a yes/no question of a machine and
// wants everything the machine said. It is wrong for anything whose stdout is a
// payload - see RunSplit. internal/gate is built on this shape and stays on it.
func (r Runner) Run(ctx context.Context, p Place, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout())
	defer cancel()

	out, err := r.shell(ctx, p, command).CombinedOutput()
	text := strings.TrimSpace(string(out))
	return text, r.trouble(ctx, p, text, err)
}

// RunSplit is Run with the two streams kept apart.
//
// It exists because a command routine's stdout becomes a Telegram message byte
// for byte, and CombinedOutput welds stderr into it. That is not a hypothetical:
// the first user of this prints the human message on stdout and its JSON result
// on stderr, so every successful run would send the client's group a JSON blob
// stuck to the end of the message.
//
// stdout is trimmed of trailing newlines and nothing else - TrimSpace would eat
// leading whitespace, which is part of the payload. stderr is trimmed at both
// ends, because it is read by a person and not reproduced.
//
// Separate from Run rather than replacing it: internal/gate shares this Runner
// and depends on Run's current shape, and a check that stopped seeing stderr
// would start reading "nothing there" from a machine that was complaining.
func (r Runner) RunSplit(ctx context.Context, p Place, command string) (stdout, stderr string, err error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout())
	defer cancel()

	cmd := r.shell(ctx, p, command)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()

	stdout = strings.TrimRight(outBuf.String(), "\n")
	stderr = strings.TrimSpace(errBuf.String())
	return stdout, stderr, r.trouble(ctx, p, firstNonEmpty(stderr, strings.TrimSpace(stdout)), runErr)
}

// quote makes a path safe inside a single-quoted shell word, keeping a leading
// ~ outside the quotes so the far shell still expands it.
func quote(path string) string {
	home := ""
	if strings.HasPrefix(path, "~/") {
		home, path = "~/", path[2:]
	} else if path == "~" {
		return "~"
	}
	return home + "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

// Entries counts what is directly inside a folder. kind is "d" for folders,
// "f" for files, or "" for anything.
func (r Runner) Entries(ctx context.Context, p Place, kind string) (int, error) {
	typ := ""
	if kind == "d" || kind == "f" {
		typ = " -type " + kind
	}
	cmd := fmt.Sprintf("test -d %s || { echo 'no such folder'; exit 3; }; "+
		"find %s -mindepth 1 -maxdepth 1%s | wc -l", quote(p.Path), quote(p.Path), typ)
	out, err := r.Run(ctx, p, cmd)
	if err != nil {
		return 0, err
	}
	var n int
	if _, err := fmt.Sscanf(lastLine(out), "%d", &n); err != nil {
		return 0, fmt.Errorf("%s: could not read the count from %q", p, out)
	}
	return n, nil
}

func firstLine(s string) string { l, _, _ := strings.Cut(s, "\n"); return l }

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// Entry is one thing inside a folder.
type Entry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

// List returns what is directly inside a folder, folders first. Capped, because
// a browser that tries to show a node_modules is a browser that hangs.
func (r Runner) List(ctx context.Context, p Place, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 500
	}
	cmd := fmt.Sprintf("test -d %s || { echo 'no such folder'; exit 3; }; "+
		"find %s -mindepth 1 -maxdepth 1 -printf '%%y\\t%%s\\t%%f\\n' 2>/dev/null | head -n %d",
		quote(p.Path), quote(p.Path), limit)
	out, err := r.Run(ctx, p, cmd)
	if err != nil {
		return nil, err
	}
	var dirs, files []Entry
	for _, line := range strings.Split(out, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 || parts[2] == "" {
			continue
		}
		var size int64
		fmt.Sscanf(parts[1], "%d", &size)
		e := Entry{Name: parts[2], Dir: parts[0] == "d", Size: size}
		if e.Dir {
			dirs = append(dirs, e)
		} else {
			files = append(files, e)
		}
	}
	sortEntries(dirs)
	sortEntries(files)
	return append(dirs, files...), nil
}

func sortEntries(es []Entry) {
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && strings.ToLower(es[j].Name) < strings.ToLower(es[j-1].Name); j-- {
			es[j], es[j-1] = es[j-1], es[j]
		}
	}
}

// Tree is a shallow outline of a place: folders to a depth, and the files that
// say what a folder is (READMEs, manifests, a few of the rest). It is what the
// helper is shown when asked to find something, so it has to be small enough to
// read and rich enough to recognise an app, a data folder or a backup area.
func (r Runner) Tree(ctx context.Context, p Place, depth, limit int) (string, error) {
	if depth <= 0 {
		depth = 3
	}
	if limit <= 0 {
		limit = 400
	}
	cmd := fmt.Sprintf("test -d %s || { echo 'no such folder'; exit 3; }; cd %s && "+
		"find . -mindepth 1 -maxdepth %d "+
		"\\( -name node_modules -o -name .git -o -name __pycache__ -o -name .venv -o -name dist -o -name build \\) -prune -o "+
		"\\( -type d -printf 'd %%P/\\n' \\) -o "+
		"\\( -type f \\( -iname 'readme*' -o -name package.json -o -name '*.md' -o -name '*.toml' -o -name '*.service' -o -name requirements.txt -o -name app.py -o -name main.go \\) -printf 'f %%P\\n' \\) "+
		"2>/dev/null | head -n %d", quote(p.Path), quote(p.Path), depth, limit)
	return r.Run(ctx, p, cmd)
}
