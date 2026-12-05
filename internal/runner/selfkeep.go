package runner

import (
	"fmt"
	"regexp"
	"strings"
)

// A bot keeps itself right: a correction a person gave it is carried into the
// standing instruction that will make the next run, in a conversation or in a job.
//
// Dale, 2026-10-13: "all bots are supposed to be able to fix and upgrade
// themselves ... learn from past runs where the user asked for a change". The
// chat could reword a routine since 2026-10-06; a job could not, so a correction
// that arrived as an answer to a job's question reached that job's notes and no
// further. And nothing checked a bot's own account of what it had changed.

// changeWords are what a sentence says when it claims an instruction changed.
var changeWords = regexp.MustCompile(`(?i)\b(changed|updated|rewrote|rewritten|reworded|amended|edited|now says|now tells|now reads)\b`)

// Unmade is a line for every change the text claims to one of the agent's own
// routines, recipes or skills that did not land.
//
// A claim is a sentence naming one of them by id beside a word that says it
// changed. Deliberately crude, and failing toward saying too much: a false
// "not changed" costs a reader a second look, a false "changed" is how a bot says
// it learned something and then makes the same mistake on the next run.
func Unmade(text string, may Amendable, landed map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range amendableIDs(may) {
		if landed[id] || seen[id] {
			continue
		}
		named := regexp.MustCompile(`(?i)(^|[^\w-])` + regexp.QuoteMeta(id) + `($|[^\w-])`)
		for _, sentence := range sentences(text) {
			if named.MatchString(sentence) && changeWords.MatchString(sentence) {
				seen[id] = true
				out = append(out, fmt.Sprintf("Correction from KnockBot: %s was NOT changed. "+
					"It still says what it said before, so the next run will do what the "+
					"last one did.", id))
				break
			}
		}
	}
	return out
}

// amendableIDs is the id at the front of each "id — name" line.
func amendableIDs(may Amendable) []string {
	var ids []string
	for _, list := range [][]string{may.Routines, may.Workflows, may.Skills} {
		for _, line := range list {
			id := strings.TrimSpace(strings.SplitN(line, " — ", 2)[0])
			if id != "" {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func sentences(text string) []string {
	return regexp.MustCompile(`[.!?\n]+\s*`).Split(text, -1)
}
