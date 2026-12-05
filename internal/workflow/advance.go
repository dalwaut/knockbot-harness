package workflow

import "fmt"

// Outcome is what the runner should do after a step.
type Outcome struct {
	NextStep string // "" means the job is finished
	Ask      string // non-empty means park and knock with this question
	Done     bool
	Failed   string
	Round    int // which round of a loop we are on, 0 outside a loop
}

// StepReport is what the agent said at the end of a step, in workflow terms.
type StepReport struct {
	State   string // continue | done | ask | blocked
	Summary string
	Asking  string
	Why     string
	// Satisfied is the agent's judgement, at a loop step, on whether the loop's
	// "until" condition has been met.
	Satisfied bool
}

// Advance is the whole state machine. Given where we are and what the agent
// said, it says what happens next.
//
// Loops are first-class here rather than being repeated questions: because the
// workflow names the loop, this can count rounds, enforce the way out, and stop
// at the cap - none of which is possible when every checkpoint is just another
// question.
func (w *Workflow) Advance(stepID string, round int, r StepReport) Outcome {
	return w.AdvanceWithCap(stepID, round, r, 0)
}

// AdvanceWithCap is Advance with a round limit that overrides the workflow's.
// capOverride: 0 uses the workflow's own, negative means no cap at all.
func (w *Workflow) AdvanceWithCap(stepID string, round int, r StepReport, capOverride int) Outcome {
	step := w.Step(stepID)
	if step == nil {
		return Outcome{Failed: fmt.Sprintf("step %q is not in workflow %s", stepID, w.ID)}
	}

	switch r.State {
	case "blocked":
		return Outcome{Failed: r.Why}
	case "done":
		// An agent may finish the whole job early; believe it only at the last
		// step, otherwise it has finished a step, not the work.
		if step.Next == "" {
			return Outcome{Done: true}
		}
	case "ask":
		// Where the answer lands depends on why it asked.
		//
		// At a checkpoint, asking IS the step doing its job, so the answer
		// moves the work on. At a loop step it is the same: showing the work
		// and waiting IS the round, so it must be counted and capped - handled
		// below. Anywhere else the agent hit something mid-step and resumes
		// where it was, or answering a passing question would skip work.
		if step.Checkpoint {
			return Outcome{NextStep: nextOf(step), Ask: r.Asking, Round: round}
		}
		if step.Loop == nil {
			return Outcome{NextStep: stepID, Ask: r.Asking, Round: round}
		}
	}

	// A checkpoint always stops, whatever the agent thought.
	if step.Checkpoint && r.State != "ask" {
		ask := r.Asking
		if ask == "" {
			ask = w.Fill(step.Ask)
		}
		return Outcome{NextStep: nextOf(step), Ask: ask, Round: round}
	}

	if step.Loop != nil {
		if r.Satisfied {
			return Outcome{NextStep: nextOf(step)}
		}
		round++
		cap := step.Loop.Cap(capOverride)
		if cap > 0 && round > cap {
			why := step.Loop.OnExhausted
			if why == "" {
				why = fmt.Sprintf("%d rounds without agreement", cap)
			}
			return Outcome{Failed: why}
		}
		// Round trip: show it, wait, then revise. Prefer the agent's own
		// wording when it wrote one - it knows what changed this round.
		ask := r.Asking
		if ask == "" {
			ask = fmt.Sprintf("%s — %s", w.Fill(step.Loop.Show), w.Fill(step.Loop.Until))
		}
		label := fmt.Sprintf("Round %d of %d.", round, cap)
		if cap == 0 {
			label = fmt.Sprintf("Round %d.", round)
		}
		return Outcome{
			NextStep: step.Loop.Revise,
			Ask:      label + " " + ask,
			Round:    round,
		}
	}

	if step.Next == "" {
		return Outcome{Done: true}
	}
	return Outcome{NextStep: step.Next, Round: round}
}

func nextOf(s *Step) string { return s.Next }
