// Package gate decides whether a routine has work to do, without a model.
//
// A routine that wakes an agent every hour to look at a folder spends a real
// step on a question find can answer. The gate answers it first, and only lets
// the agent start when there is something there.
//
// One rule runs through all of it: when the gate cannot tell - the host is down,
// the path is wrong, a command fails to run - the answer is "don't start, and
// say why". Guessing "there is work" pays to find out; guessing "there is none"
// quietly skips work for ever.
package gate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/probe"
	"github.com/dalwaut/knockbot-harness/internal/routine"
)

type Gate struct {
	Probe probe.Runner
}

// sh quotes a word for a remote or local shell.
func sh(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// path quotes a path, keeping a leading ~ where the shell can expand it.
func path(p string) string {
	if strings.HasPrefix(p, "~/") {
		return "~/" + sh(p[2:])
	}
	if p == "~" {
		return "~"
	}
	return sh(p)
}

// Check asks one check. previous is the fingerprint from last time, for the
// kinds that compare.
func (g Gate) Check(ctx context.Context, c routine.Check, previous string) (routine.Verdict, error) {
	place, err := probe.Parse(c.Place)
	if err != nil {
		return routine.Verdict{}, err
	}
	p := path(place.Path)

	switch c.Kind {
	case "not-empty":
		kind := ""
		if c.Folders {
			kind = "d"
		}
		n, err := g.Probe.Entries(ctx, place, kind)
		if err != nil {
			return routine.Verdict{}, err
		}
		what := "item"
		if c.Folders {
			what = "folder"
		}
		if n == 0 {
			return routine.Verdict{Why: "nothing in " + place.String()}, nil
		}
		return routine.Verdict{Work: true, Why: fmt.Sprintf("%d %s(s) in %s", n, what, place.String())}, nil

	case "changed":
		// Names, sizes and modification times, sorted - enough to notice a new,
		// removed or edited file without reading any of them.
		out, err := g.Probe.Run(ctx, place, fmt.Sprintf(
			"test -e %s || { echo 'not there'; exit 3; }; "+
				"find %s -maxdepth 3 -printf '%%P %%s %%T@\\n' 2>/dev/null | sort", p, p))
		if err != nil {
			return routine.Verdict{}, err
		}
		sum := sha256.Sum256([]byte(out))
		fp := hex.EncodeToString(sum[:8])
		switch {
		case previous == "":
			return routine.Verdict{Work: true, Fingerprint: fp,
				Why: "first look at " + place.String() + " — nothing to compare with yet"}, nil
		case previous == fp:
			return routine.Verdict{Fingerprint: fp, Why: "no change in " + place.String()}, nil
		default:
			return routine.Verdict{Work: true, Fingerprint: fp, Why: place.String() + " has changed"}, nil
		}

	case "contains":
		if c.Match == "" {
			return routine.Verdict{}, fmt.Errorf("a contains check needs something to look for")
		}
		flag := "-l"
		if c.Invert {
			flag = "-L" // files that do NOT contain it
		}
		include := ""
		if c.Include != "" {
			include = " --include=" + sh(c.Include)
		}
		// grep exits 1 when nothing matched, which is an answer, not a failure.
		out, err := g.Probe.Run(ctx, place, fmt.Sprintf(
			"test -e %s || { echo 'not there'; exit 3; }; "+
				"grep -rE %s%s -- %s %s 2>/dev/null; true", p, flag, include, sh(c.Match), p))
		if err != nil {
			return routine.Verdict{}, err
		}
		var files []string
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				files = append(files, l)
			}
		}
		verb := "contain"
		if c.Invert {
			verb = "do not contain"
		}
		if len(files) == 0 {
			return routine.Verdict{Why: fmt.Sprintf("no file in %s that %s %q", place.String(), strings.TrimSuffix(verb, "s")+"s", c.Match)}, nil
		}
		return routine.Verdict{Work: true,
			Why: fmt.Sprintf("%d file(s) that %s %q", len(files), verb, c.Match)}, nil

	case "new-lines":
		out, err := g.Probe.Run(ctx, place, fmt.Sprintf(
			"test -f %s || { echo 'no such file'; exit 3; }; wc -l < %s", p, p))
		if err != nil {
			return routine.Verdict{}, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(out))
		if err != nil {
			return routine.Verdict{}, fmt.Errorf("could not count the lines in %s", place.String())
		}
		fp := strconv.Itoa(n)
		was, _ := strconv.Atoi(previous)
		switch {
		case previous == "":
			return routine.Verdict{Fingerprint: fp, Why: fmt.Sprintf("%d lines in %s — counting from here", n, place.String())}, nil
		case n > was:
			return routine.Verdict{Work: true, Fingerprint: fp, Why: fmt.Sprintf("%d new line(s) in %s", n-was, place.String())}, nil
		default:
			return routine.Verdict{Fingerprint: fp, Why: "no new lines in " + place.String()}, nil
		}

	case "command":
		if strings.TrimSpace(c.Command) == "" {
			return routine.Verdict{}, fmt.Errorf("a command check needs a command")
		}
		// Run in the place's folder. Exit 0 means there is work; any other exit
		// means there is not - but a command that could not run at all is
		// reported by the ssh layer as an error, and stops the routine.
		// A subshell, so a command that says "exit 1" ends itself and not the
		// wrapper that reports its answer.
		out, err := g.Probe.Run(ctx, place, fmt.Sprintf("cd %s && ( %s ); echo \"__exit=$?\"", p, c.Command))
		if err != nil {
			return routine.Verdict{}, err
		}
		code := "1"
		if i := strings.LastIndex(out, "__exit="); i >= 0 {
			code = strings.TrimSpace(out[i+len("__exit="):])
			out = strings.TrimSpace(out[:i])
		}
		said := firstLine(out)
		if code == "0" {
			return routine.Verdict{Work: true, Why: "the check command said yes" + suffix(said)}, nil
		}
		return routine.Verdict{Why: "the check command said no (exit " + code + ")" + suffix(said)}, nil
	}
	return routine.Verdict{}, fmt.Errorf("unknown kind of check %q", c.Kind)
}

func firstLine(s string) string { l, _, _ := strings.Cut(strings.TrimSpace(s), "\n"); return l }

func suffix(s string) string {
	if s == "" {
		return ""
	}
	if len(s) > 120 {
		s = s[:119] + "…"
	}
	return ": " + s
}
