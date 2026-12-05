// Package finding is what a watching agent reports, in a shape.
//
// Overwatch watches the harness and reports faults in it. The findings read like
// this before there was a shape:
//
//	`runner.Ask` in `internal/runner/talk.go:141-145` sets
//	`quick.Tools = {Read, Glob, Grep}` and `quick.MCPConfig, quick.MCPServers
//	= "", nil` - it strips every server the chat had just been given.
//
// Every word of that is true and useful, and none of it helps the person who has
// to answer "so what do you want me to do?". Answering meant opening the codebase,
// which in practice meant opening a second AI session to have the finding
// explained before it could be decided on. A report nobody can act on is a report
// that does not land.
//
// The shape was in fact already written down, in prose, in the session document
// beside the findings - with the reason spelled out: "The rows in Rounds 1 to 4
// were table cells holding three hundred words each, which is unreadable however
// good the content is - and the agent that wrote Round 4 followed that format
// faithfully, so the shape was the fault and not the writing."
//
// The findings file next to it was a table of three-hundred-word cells. A shape
// stated in prose, beside the thing that ignores it, is not a shape. So it is
// fields and a Check here, and a finding that is not decidable is refused.
//
// See docs/00-STANDARDS.md section 2.
package finding

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// File is where an agent writes them, beside its step file.
const File = ".knockbot/findings.json"

// Confidence is a fixed set of three so it can be filtered and sorted.
//
// An agent's own words read better and cannot be counted: "show me only the
// certain ones" is impossible, and a hunch phrased confidently reads as a fact.
// The nuance goes in Costs and Evidence, which are sentences, where it belongs.
const (
	Certain = "certain"
	Likely  = "likely"
	Hunch   = "a hunch"
)

var confidences = []string{Certain, Likely, Hunch}

// Finding is one fault, written for the person who has to decide about it.
//
// The order of the fields is the order they are read in, and it is deliberate:
// what broke, who paid, what you are being asked, then the answers. Evidence and
// Fix come last and are rendered behind a tap, because a file and a line number in
// front of the question is what sent somebody to another AI session to have it
// explained.
type Finding struct {
	// Breaks is one sentence naming no file. "A bot can see a connection and
	// cannot use it."
	Breaks string `json:"breaks"`
	// Costs is what actually happened and who paid for it, with the agent and
	// the moment named. This is the part that makes a finding worth reading.
	Costs string `json:"costs"`
	// Choice is the question, in the form it will be answered.
	Choice string `json:"choice"`
	// Options are the answers, which become buttons. Two at least: a question
	// with one answer is a statement with a button on it.
	Options []string `json:"options"`
	// PickMany when several answers can hold together.
	PickMany bool `json:"pick_many,omitempty"`
	// Confidence is one of the three. Not the agent's own words.
	Confidence string `json:"confidence"`
	// Evidence is where to look: ids, timestamps, the file and line. Required,
	// because a finding with no evidence is an opinion.
	Evidence string `json:"evidence"`
	// Fix is what the agent would change, if it knows. Optional: finding a fault
	// and not knowing the cure is a real and useful state, and demanding a fix
	// is how a finding turns into a guess.
	Fix string `json:"fix,omitempty"`

	// Answer is what a person chose. Empty means nobody has, and that is not
	// agreement: see Settled.
	Answer string `json:"answer,omitempty"`
	// Ref is what a decision is recorded against, so the answer outlives the
	// document it was asked in.
	Ref string `json:"ref,omitempty"`
}

// Check refuses a finding that cannot be decided on.
//
// Every required field is one a person needs in order to answer. Fix is the only
// optional one, because not knowing the cure is honest.
func (f Finding) Check() error {
	var missing []string
	for _, r := range []struct {
		name, value string
	}{
		{"breaks", f.Breaks},
		{"costs", f.Costs},
		{"choice", f.Choice},
		{"evidence", f.Evidence},
	} {
		if strings.TrimSpace(r.value) == "" {
			missing = append(missing, r.name)
		}
	}
	if len(f.Options) < 2 {
		// Named as "options" either way: one answer and no answers are the same
		// failure from the reader's side, which is having nothing to choose.
		missing = append(missing, "options (at least two: one answer is not a choice)")
	}
	switch {
	case strings.TrimSpace(f.Confidence) == "":
		missing = append(missing, "confidence")
	case !has(confidences, f.Confidence):
		missing = append(missing, fmt.Sprintf("confidence must be one of %s, not %q",
			strings.Join(confidences, ", "), f.Confidence))
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("a finding has to be decidable without opening the code; this one is missing %s",
		strings.Join(missing, "; "))
}

// Settled says somebody has answered it.
//
// Not answering is not agreeing. The findings page used to say a blank Call column
// meant the stated verdict was accepted, so a finding nobody read approved whatever
// the agent had proposed for it - and the agent writes both the finding and the
// fix, which makes that it approving its own work by somebody being busy. It
// graded its own homework once already, on 2026-09-25.
func (f Finding) Settled() bool {
	return strings.TrimSpace(f.Answer) != ""
}

// Read takes the findings an agent wrote, and takes the file away.
//
// Clearing matters for the same reason the step file is cleared: yesterday's answer
// read as today's is a whole class of bug.
func Read(dir string) ([]Finding, error) {
	path := filepath.Join(dir, File)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil // writing none is the normal case
	}
	_ = os.Remove(path)

	// One or many. An agent that found three things should not have to pick one,
	// and one that found a single thing should not have to wrap it in a list.
	var many []Finding
	if err := json.Unmarshal(raw, &many); err == nil {
		return many, nil
	}
	var one Finding
	if err := json.Unmarshal(raw, &one); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", File, err)
	}
	return []Finding{one}, nil
}

func has(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
