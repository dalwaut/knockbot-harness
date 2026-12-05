package main

import "testing"

// A picked answer is a choice, not a message.
//
// Picking an option used to post the option's text back into the conversation as
// though Dale had typed it - the same thing said twice - and it was the only
// record of what was chosen, so when the job closed and the question stopped
// offering buttons the conversation kept the answer and lost the question.
//
// So a reply is only suppressed when it IS one of the answers that were offered.
// Anything else is a message and still belongs in the conversation as one, which
// is what this rule decides.
func TestOnlyAnOfferedAnswerIsAChoice(t *testing.T) {
	options := []string{
		"Mark 4.8 built but unverified",
		"Leave 4.8 open until the branch is green",
		"Open a job to get the branch green",
	}
	for _, yes := range []string{
		"Mark 4.8 built but unverified",
		// Case and surrounding space are how it is drawn, not what it says.
		"  mark 4.8 BUILT but unverified  ",
		// Pick-many arrives as its choices joined with "; ", the same join the
		// tick list uses. Comparing the whole reply against one option is the bug
		// that filed every ticked list as a refusal, so this splits first.
		"Mark 4.8 built but unverified; Open a job to get the branch green",
	} {
		if !offered(yes, options) {
			t.Errorf("%q is one of the offered answers and was treated as a message", yes)
		}
	}
	for _, no := range []string{
		"",
		"   ",
		// A typed reply that happens to mention one. It is prose, and prose is a
		// message - suppressing it would delete something Dale said.
		"Mark 4.8 built but unverified, and tell me why the branch went red",
		"leave it with me",
		// One real choice and one thing nobody offered is not a clean pick.
		"Mark 4.8 built but unverified; burn it down",
		// A trailing separator leaves an empty part, which is not an answer.
		"Mark 4.8 built but unverified;",
	} {
		if offered(no, options) {
			t.Errorf("%q is not one of the offered answers and was swallowed as a choice", no)
		}
	}
	// A question that offered nothing cannot have been answered by picking.
	if offered("anything", nil) {
		t.Error("a question with no options had an answer read as a choice")
	}
}
