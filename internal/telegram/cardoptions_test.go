package telegram

import "strings"

import "testing"

// buttonLabels flattens an inline keyboard so a test can say what it expects to
// see without caring which row something landed on.
func buttonLabels(rows Rows) []string {
	var out []string
	for _, row := range rows {
		for _, b := range row {
			out = append(out, b.Label)
		}
	}
	return out
}

func hasLabelContaining(rows Rows, want string) bool {
	for _, l := range buttonLabels(rows) {
		if strings.Contains(l, want) {
			return true
		}
	}
	return false
}

// A job card on a phone must offer the answers the agent actually listed.
//
// The card had no Options field at all, so it scraped them out of the question
// text and found nothing whenever an agent followed its own instructions. The
// prompt tells every bot "put the question in asking and the choices in options",
// "never number them yourself" and "never write the choices into the question as
// prose" - so a bot that obeyed got no answer buttons on a phone, and a bot that
// disobeyed got them. The same fault was fixed for chat lines in tell.go and left
// standing on the job card, which is the one that actually reaches a phone.
func TestAJobCardOffersTheOptionsTheAgentListed(t *testing.T) {
	c := Card{
		ID: "t0001", Status: "waiting on you", AgentID: "poster",
		Asking:  "Which of these should go out first?",
		Options: []string{"the ad rate card", "the events roundup", "neither yet"},
	}

	rows := c.Buttons()
	for _, want := range []string{"the ad rate card", "the events roundup", "neither yet"} {
		if !hasLabelContaining(rows, want) {
			t.Errorf("no button for %q; buttons were %v", want, buttonLabels(rows))
		}
	}
}

// The structured list wins over anything scraped out of the question, the same
// way the viewer's job payload already decides it. Two surfaces answering this
// differently is how a question ends up with different answers on each.
func TestTheListedOptionsBeatTheScrapedOnes(t *testing.T) {
	c := Card{
		ID: "t0002", Status: "waiting on you", AgentID: "poster",
		Asking:  "Ready to publish? 1) yes 2) no",
		Options: []string{"publish it now", "hold it until Friday"},
	}

	rows := c.Buttons()
	if !hasLabelContaining(rows, "publish it now") {
		t.Errorf("the agent's own options were ignored: %v", buttonLabels(rows))
	}
	for _, scraped := range []string{"· yes", "· no"} {
		if hasLabelContaining(rows, scraped) {
			t.Errorf("a scraped answer %q was offered alongside the real list: %v",
				scraped, buttonLabels(rows))
		}
	}
}

// Telegram has no checkbox and no submit, so a button per answer would send the
// first tap and discard the rest - the one thing a pick-several question must not
// do. tell.go answers this by numbering them in the text and saying so, and the
// card must answer it the same way rather than inventing a second behaviour.
func TestAPickManyCardDoesNotOfferOneTapPerAnswer(t *testing.T) {
	c := Card{
		ID: "t0003", Status: "waiting on you", AgentID: "poster",
		Asking:   "Which of these need a rewrite?",
		Options:  []string{"the intro", "the pricing table", "the footer"},
		PickMany: true,
	}

	if hasLabelContaining(c.Buttons(), "the intro") {
		t.Error("a pick-several question offered one tap per answer, " +
			"so the first tap would decide and the rest be thrown away")
	}
	body := c.Render()
	for _, want := range []string{"1) the intro", "2) the pricing table", "3) the footer"} {
		if !strings.Contains(body, want) {
			t.Errorf("the card did not number %q for a typed reply:\n%s", want, body)
		}
	}
	if !strings.Contains(body, "Several can apply") {
		t.Errorf("the card did not say several can apply:\n%s", body)
	}
}

// A callback carries 64 bytes and Telegram refuses the whole send when it is longer.
//
// A chat line's answer button puts the option's text in the callback, which fits right
// up until it does not: "a:" plus a job id plus two colons is about nine bytes, so an
// option over about fifty-five takes the message down with it, and the person sees no
// message at all rather than a long button.
func TestAnAnswerCallbackFitsInTelegramsLimit(t *testing.T) {
	long := "yes, publish it on Friday morning once the photographs are back from the " +
		"printer and Devon has had a look at the headline"
	for i, opt := range []string{"yes", long} {
		data := AnswerData("t0001", opt, i+1, "m1")
		if len(data) > CallbackMax {
			t.Errorf("callback for %q is %d bytes, over the %d Telegram allows: %q",
				trim(opt, 20), len(data), CallbackMax, data)
		}
	}
}

// A short answer still travels as its own words, because that is what makes the answer
// readable in the record without looking anything up.
func TestAShortAnswerTravelsAsItsWords(t *testing.T) {
	if got := AnswerData("t0001", "publish it", 1, "m1"); got != VerbAnswer+":t0001:publish it" {
		t.Errorf("a short answer was not sent as itself: %q", got)
	}
}

// A long one travels as its number, and the number is what the handler resolves.
func TestALongAnswerTravelsAsItsNumber(t *testing.T) {
	long := strings.Repeat("x", 200)
	got := AnswerData("t0001", long, 3, "")
	if len(got) > CallbackMax {
		t.Fatalf("still too long: %d bytes", len(got))
	}
	// The number has to actually be in there. The first version of this test only
	// checked the words were absent, which an empty answer also satisfies.
	if got != VerbAnswer+":t0001:3" {
		t.Errorf("a long answer did not travel as its number: %q", got)
	}
}

// A long answer says which list its number belongs to, so it cannot be resolved against
// the wrong one.
func TestALongAnswerNamesTheListItCameFrom(t *testing.T) {
	long := strings.Repeat("x", 200)
	got := AnswerData("t0001", long, 3, "m42")
	if len(got) > CallbackMax {
		t.Fatalf("too long: %d bytes", len(got))
	}
	if got != VerbAnswer+":t0001:3:m42" {
		t.Fatalf("got %q", got)
	}
	n, line, ok := SplitAnswer("3:m42")
	if !ok || n != "3" || line != "m42" {
		t.Errorf("SplitAnswer(%q) = %q, %q, %v", "3:m42", n, line, ok)
	}
}

// A job card has always sent a bare number against the task's own list, and still does.
func TestABareNumberStillMeansTheTasksList(t *testing.T) {
	n, line, ok := SplitAnswer("2")
	if !ok || n != "2" || line != "" {
		t.Errorf("SplitAnswer(%q) = %q, %q, %v", "2", n, line, ok)
	}
}

// Words are not a number and are not resolved.
func TestWordsAreNotResolved(t *testing.T) {
	if _, _, ok := SplitAnswer("yes, go ahead"); ok {
		t.Error("an answer in its own words was taken for a number")
	}
}
