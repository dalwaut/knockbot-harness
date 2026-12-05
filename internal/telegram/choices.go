package telegram

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A numbered choice, read out of what an agent asked.
//
// The desk turns "1) leave it 2) publish it" into two buttons carrying those
// words. Telegram used to turn the same question into buttons labelled "1" and
// "2" - which is a menu with the menu torn off, and on a phone, where the
// question has scrolled away, it is a guess. Both surfaces read the question
// the same way now, and both show the words.
type Choice struct {
	N    string // "1"
	Text string // "leave it"
}

// marker finds a numbered option, inline or at the start of a line: "1)" or
// "1." followed by a space.
var marker = regexp.MustCompile(`(?m)(?:^|\s)(\d{1,2})[).]\s+`)

// Choices reads the options out of a question. Two is a choice; more than eight
// is prose that happens to have numbers in it, and turning that into buttons
// makes a wall of them.
func Choices(question string) []Choice {
	hits := marker.FindAllStringSubmatchIndex(question, -1)
	if len(hits) < 2 || len(hits) > 8 {
		return nil
	}
	var out []Choice
	for i, h := range hits {
		from := h[1]
		to := len(question)
		if i+1 < len(hits) {
			to = hits[i+1][0]
		}
		text := strings.TrimSpace(strings.Join(strings.Fields(question[from:to]), " "))
		if text == "" {
			continue
		}
		out = append(out, Choice{N: question[h[2]:h[3]], Text: text})
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// ChoiceText is the answer a tapped number stands for, so a callback can carry
// "2" - which fits Telegram's 64 bytes - and still record what was chosen.
func ChoiceText(question, n string) string {
	for _, c := range Choices(question) {
		if c.N == n {
			return c.Text
		}
	}
	return n
}

// Label is what the button says: the number, so it still matches the message,
// then the words, cut to something that fits on a phone.
func (c Choice) Label() string {
	text := c.Text
	if utf8.RuneCountInString(text) > 28 {
		r := []rune(text)
		cut := 27
		// Break on a word where there is one, so it does not read as a typo.
		for i := cut; i > 16; i-- {
			if r[i] == ' ' {
				cut = i
				break
			}
		}
		text = strings.TrimSpace(string(r[:cut])) + "…"
	}
	return c.N + " · " + text
}

// PickManyText is the numbered list a pick-several question becomes on Telegram,
// which has no checkbox and no submit.
//
// A button per answer would send the first tap and discard the rest, which is the
// one thing a pick-several question must not do. So the answers are numbered in
// the message and answered by typing, and it says so.
//
// One function because the chat line and the job card both need it and both used
// to be the place it was written.
func PickManyText(options []string) string {
	if len(options) == 0 {
		return ""
	}
	var numbered []string
	for i, opt := range options {
		numbered = append(numbered, fmt.Sprintf("%d) %s", i+1, Escape(opt)))
	}
	return strings.Join(numbered, "\n") +
		"\n\n<i>Several can apply, reply with the numbers you want, " +
		"or answer in the app where these are tick boxes.</i>"
}

// AnswerText turns a tapped button's data back into the answer it stands for.
//
// A callback carries 64 bytes and an option can be a sentence, so what travels is
// the option's number and what gets recorded is the words. The agent's own list is
// consulted first and the question is only scraped when there is no list, because
// a structured list is what the prompt asks every bot for and a scrape is the shim
// for one that wrote prose anyway.
func AnswerText(options []string, question, n string) string {
	if i, err := strconv.Atoi(n); err == nil && i >= 1 && i <= len(options) {
		return options[i-1]
	}
	return ChoiceText(question, n)
}

// AnswerButtons is one tappable answer per option, each carrying its number.
//
// One row each: a phone is narrow, and three long labels side by side truncate to
// nothing. The label shows the number and the words, so it still matches a
// message whose question has scrolled away.
func AnswerButtons(job string, options []string) Rows {
	var rows Rows
	for i, opt := range options {
		c := Choice{N: strconv.Itoa(i + 1), Text: opt}
		rows = append(rows, []Button{{
			Label: c.Label(),
			// The number here, always: a job card's answer is resolved against the
			// task's own options, which is where this list came from.
			Data: VerbAnswer + ":" + job + ":" + c.N,
		}})
	}
	return rows
}

// QuestionBefore is the question with its numbered choices taken off the end.
//
// The choices become buttons, so leaving them in the text shows them twice. The
// question is everything before the first marker, which is where an agent that
// numbers its options puts it.
func QuestionBefore(question string) string {
	hits := marker.FindAllStringSubmatchIndex(question, -1)
	if len(hits) < 2 || len(hits) > 8 {
		return question
	}
	return strings.TrimSpace(question[:hits[0][0]])
}

// CallbackMax is what Telegram allows in a button's callback data.
//
// Not a preference. Over this, the API refuses the whole sendMessage, so one long option
// takes the entire message down and the person sees nothing at all rather than a long
// button.
const CallbackMax = 64

// AnswerData is the callback for a button that answers with one option.
//
// The words when they fit in CallbackMax, because an answer that travels as itself is
// readable in the record without anything being looked up.
//
// When they do not, the number and the id of the line that offered it: "3:m42". Both,
// not just the number, because a number on its own has to be resolved against some list
// and there are two - the task's and the line's - written by the same code today with
// nothing enforcing that they match. Saying which list it came from is cheaper than
// proving they are the same, and it cannot go wrong later. A bare number resolved
// against the wrong list records an answer nobody gave, silently, which is worse than
// the long send failing loudly, and the long send failing loudly is what this replaces.
//
// n is one-based. line may be empty, in which case a long option falls back to the bare
// number and the task's list, which is what a job card has always done - its list is the
// task's.
func AnswerData(job, option string, n int, line string) string {
	data := VerbAnswer + ":" + job + ":" + option
	if len(data) <= CallbackMax {
		return data
	}
	short := strconv.Itoa(n)
	if line != "" {
		short += ":" + line
	}
	return VerbAnswer + ":" + job + ":" + short
}

// SplitAnswer reads a tapped answer back into the number and the line that offered it.
//
// Returns ok false for an answer that travelled as its own words, which is most of them
// and needs no resolving at all.
func SplitAnswer(rest string) (n, line string, ok bool) {
	num, after, hasLine := strings.Cut(rest, ":")
	if _, err := strconv.Atoi(num); err != nil {
		return "", "", false
	}
	if !hasLine {
		return num, "", true
	}
	return num, after, true
}
