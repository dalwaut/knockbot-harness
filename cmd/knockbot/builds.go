package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The builds this install has run, newest last.
//
// It exists so the app can say what changed rather than only that something
// did. The viewer reloads itself when the service is replaced - it has to, or
// yesterday's app runs against today's state - and a page that reloads under
// you with no explanation reads as a glitch. Two commits and the repository
// turn it into a sentence.
type build struct {
	Commit string `json:"commit"`
	When   string `json:"when"`
}

type buildLog struct {
	Builds []build `json:"builds"`
}

func (a *app) buildsFile() string { return filepath.Join(a.layout.State, "builds.json") }

// noteBuild records the running build if it is new, and returns the one before
// it. Called once at startup: the binary does not change underneath itself.
func (a *app) noteBuild() (previous string) {
	if !namedBuild() {
		return ""
	}
	var log buildLog
	_ = store.ReadJSON(a.buildsFile(), &log)
	now := buildID()
	if n := len(log.Builds); n > 0 {
		if log.Builds[n-1].Commit == now {
			if n > 1 {
				return log.Builds[n-2].Commit
			}
			return ""
		}
		previous = log.Builds[n-1].Commit
	}
	log.Builds = append(log.Builds, build{Commit: now, When: time.Now().Format(time.RFC3339)})
	// Enough to answer "what changed", not a history of the install.
	if len(log.Builds) > 50 {
		log.Builds = log.Builds[len(log.Builds)-50:]
	}
	_ = store.WriteJSON(a.buildsFile(), log)
	return previous
}

// whatsNew is the answer to "the app just reloaded — why?".
//
// Deliberately the commit subjects and nothing cleverer. They are written to be
// read by a person, which is the whole convention this codebase keeps, so the
// plain-language list somebody wants already exists and does not need
// summarising into something further from the truth.
func (a *app) whatsNew() (string, string) {
	type change struct {
		SHA string `json:"sha"`
		// Text is the headline; Plain is what it means, in sentences.
		Text  string `json:"text"`
		Plain string `json:"plain,omitempty"`
	}
	out := struct {
		From    string   `json:"from"`
		To      string   `json:"to"`
		Changes []change `json:"changes"`
		Why     string   `json:"why,omitempty"`
		Diff    string   `json:"diff,omitempty"`
		Count   int      `json:"count,omitempty"`
	}{To: buildID()}

	var log buildLog
	_ = store.ReadJSON(a.buildsFile(), &log)
	if n := len(log.Builds); n > 1 {
		out.From = log.Builds[n-2].Commit
	}
	switch {
	case !namedBuild():
		out.Why = "This build was made by hand, so it has no commit to look up."
	case out.From == "":
		out.Why = "This is the first build this install has seen, so there is nothing to compare it with."
	default:
		work, ok := a.repos.Find("knockbot")
		if !ok {
			out.Why = "No copy of the source is registered here, so I cannot read what changed. " +
				"Register one with: knockbot repo add knockbot <path>"
			break
		}
		lines, _ := a.ws.Between(work.Path, out.From, out.To)
		if len(lines) == 0 {
			out.Why = "The source here does not have both of those builds in it, so I cannot say " +
				"what changed between them. A fetch usually fixes it."
			break
		}
		for _, c := range lines {
			out.Changes = append(out.Changes,
				change{SHA: c.SHA, Text: c.Subject, Plain: c.Plain})
		}
		out.Diff = fmt.Sprintf("git diff %s..%s", out.From, out.To)
		out.Count = len(out.Changes)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err.Error()
	}
	return string(b), ""
}

// buildDiff is the change between the last two builds, in full.
//
// Asked for only when somebody presses "See diff" - a diff is expensive to read
// and most updates are noticed and dismissed without anybody wanting one.
func (a *app) buildDiff() (string, string) {
	var log buildLog
	_ = store.ReadJSON(a.buildsFile(), &log)
	if len(log.Builds) < 2 {
		return "", "there is only one build here, so there is nothing to compare"
	}
	from, to := log.Builds[len(log.Builds)-2].Commit, log.Builds[len(log.Builds)-1].Commit
	work, ok := a.repos.Find("knockbot")
	if !ok {
		return "", "no copy of the source is registered here, so I cannot read the diff"
	}
	text, err := a.ws.DiffText(work.Path, from, to, 200_000)
	if err != nil || strings.TrimSpace(text) == "" {
		return "", "the source here does not have both of those builds in it"
	}
	return text, ""
}
