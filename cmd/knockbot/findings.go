package main

import (
	"fmt"
	"strconv"
	"strings"
)

// answerFinding records what somebody chose about a finding, and returns why not
// if it could not.
//
// The answer may be the number on the button or the words on it: a person reading
// the list types "2", and a Telegram button sends the words. Anything else is
// refused, and the refusal says what was on offer.
//
// It lands twice on purpose. The book is where the finding's own state lives, and
// the decision store is where code reads an answer from: findings used to be
// approved in prose, in a Call column in a Markdown file in the vault, and on
// 2026-09-25 that column held three different phrasings of "approved", every one
// written by the agent whose work was being approved. A decision recorded in prose
// in a synced file is a note. It cannot gate anything.
func (a *app) answerFinding(ref, answer string) string {
	if a.found == nil {
		return "this install keeps no findings"
	}
	rec, ok := a.found.Find(ref)
	if !ok {
		return fmt.Sprintf("no finding called %s. `knockbot findings` lists the open ones", ref)
	}
	chosen := answer
	// A number, as it is printed in the list and on a button.
	if n, err := strconv.Atoi(strings.TrimSpace(answer)); err == nil {
		if n < 1 || n > len(rec.Options) {
			return fmt.Sprintf("%s offers %d answers, not %d", ref, len(rec.Options), n)
		}
		chosen = rec.Options[n-1]
	}
	if err := a.found.Answer(ref, chosen); err != nil {
		return err.Error()
	}
	// Yes is whether the answer was one. "No, chat stays read-only" is a real
	// answer and an obvious refusal, and an approval that treats every answer as
	// approval is not an approval.
	if _, err := a.store.DecideAsked(ref, rec.Choice, chosen, "Dale",
		yesish(chosen, rec.Options)); err != nil {
		return err.Error()
	}
	return ""
}

// findingsReport is the open findings, or everything with --all.
func (a *app) findingsReport(business string, all bool) string {
	if a.found == nil {
		return "this install keeps no findings.\n"
	}
	items := a.found.Open(business)
	if all {
		items = nil
		for _, r := range a.found.All() {
			if business == "" || r.Business == business {
				items = append(items, r)
			}
		}
	}
	if len(items) == 0 {
		if all {
			return "no findings.\n"
		}
		return "nothing open. Every finding has been answered.\n"
	}
	var b strings.Builder
	for _, r := range items {
		fmt.Fprintf(&b, "%s  %s  (%s, %s)\n", r.Ref, r.Breaks, r.Agent, r.Confidence)
		fmt.Fprintf(&b, "    %s\n", r.Choice)
		for i, o := range r.Options {
			mark := " "
			if r.Answer == o {
				mark = "*"
			}
			fmt.Fprintf(&b, "    %s %d) %s\n", mark, i+1, o)
		}
		if r.Settled() {
			fmt.Fprintf(&b, "    answered: %s\n", r.Answer)
		} else {
			// Said in these words because the document this replaces treated a
			// blank as agreement.
			b.WriteString("    not answered. Nothing happens until you pick one:\n")
			fmt.Fprintf(&b, "      knockbot decide %s 1\n", r.Ref)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// findings is `knockbot findings [BUSINESS] [--all]`.
func (a *app) findings(args []string) {
	pos := positional(args)
	business := ""
	if len(pos) > 0 {
		business = pos[0]
	}
	fmt.Print(a.findingsReport(business, has(args, "--all")))
}

// yesish reads an answer as approval or not, the conservative way: the first
// option is not automatically a yes, and a refusal worded politely is still a
// refusal.
func yesish(answer string, options []string) bool {
	low := strings.ToLower(strings.TrimSpace(answer))
	for _, no := range []string{"no,", "no ", "don't", "do not", "leave it", "stop",
		"neither", "not yet", "hold"} {
		if strings.HasPrefix(low, no) {
			return false
		}
	}
	return strings.HasPrefix(low, "yes") || strings.HasPrefix(low, "approve") ||
		strings.HasPrefix(low, "do it") || strings.HasPrefix(low, "go ahead")
}

// whyNotAFinding explains a reference that was meant to be a finding and was not.
//
// `knockbot decide REF ANSWER` serves two things: a finding, answered with one of
// the answers it offered, and anything else, answered yes or no. An answer that is
// neither yes nor no can only have been meant for a finding, so if the reference
// names none, the reference is the problem. Saying "say yes or no" there points at
// the half of the line that was right.
func (a *app) whyNotAFinding(ref string, answer ...string) string {
	// Only the first word is the verdict. The rest is why, which is the documented
	// form: `knockbot decide round4/4.8 yes "fix it, one row at a time"`. Joining
	// the lot and testing that for yes-or-no refused every decision that came with
	// a reason.
	if len(answer) == 0 || isYesOrNo(answer[0]) {
		return ""
	}
	return fmt.Sprintf("no finding called %s, and %q is not yes or no.\n"+
		"  Run \"knockbot findings\" to list the open ones with their references.",
		ref, strings.Join(answer, " "))
}

// isYesOrNo is the generic decide path's vocabulary, named once so the two places
// that must agree about it cannot stop agreeing.
func isYesOrNo(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "yes", "y", "approve", "approved", "ok",
		"no", "n", "refuse", "refused", "reject":
		return true
	}
	return false
}
