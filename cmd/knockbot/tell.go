package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/chat"
	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// One conversation, two windows.
//
// The desk and the phone are not two products. Anything an agent says is said
// once, kept once, and shown in both places in whatever shape that place has -
// a bubble here, a message in its topic there. The alternative is what we had:
// a running commentary on the desktop and silence on the phone, or the same
// thing said twice in different words.

// knockKinds are the lines the knocker already sends to Telegram, with a card
// and buttons. Mirroring them as well would say everything twice.
// "drafts" is here because the list rides on the question's knock; forwarding the
// desk's line as well put it in Telegram twice.
var knockKinds = map[string]bool{"ask": true, "gate": true, "done": true, "failed": true, "drafts": true}

// saidAlready is true when the last thing said about this job means the same
// thing as what is about to be said. "On it - that's t0032" followed by "Picked
// up t0032" is one event reported twice, and the second one is noise.
var sameAs = map[string][]string{
	"start": {"taken", "queued", "settled", "resumed"},
}

func (a *app) saidAlready(line chat.Line) bool {
	kinds := sameAs[line.Kind]
	if kinds == nil || line.Job == "" {
		return false
	}
	lines := a.chat.For(line.Agent, 4)
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i].Job != line.Job {
			continue
		}
		for _, k := range kinds {
			if lines[i].Kind == k {
				return true
			}
		}
		return false
	}
	return false
}

// stagesFor is the shape of a job: its workflow's steps, or nothing when the
// job is a free-text brief and has no plan to show.
func (a *app) stagesFor(t store.Task) []chat.Stage {
	if t.Workflow == "" {
		return nil
	}
	wf, ok := a.workflows(nil)[t.Workflow]
	if !ok {
		return nil
	}
	var out []chat.Stage
	for _, s := range wf.Steps {
		label := s.ID
		if s.Checkpoint || s.Approval == "required" {
			label += " ·"
		}
		out = append(out, chat.Stage{ID: s.ID, Label: label, State: chat.StageWaiting})
	}
	return out
}

// folds are the things a job says about itself, which all belong on its one
// line rather than under it. A job used to speak three times before it had
// anything to report - "Picked up Watch the harness", a summary of the step,
// then its question - and reading a thread meant reading the same piece of work
// announce itself over and over. A failure and an approval gate are NOT here on
// purpose: those stop everything, and a message that stops everything has
// earned its own place in the conversation.
var folds = map[string]bool{
	"start": true, "queued": true, "step": true, "ask": true, "done": true,
}

// progress folds a job's news into the one line it lives on, instead of adding
// a message that says roughly what the last one said. Four near-identical lines
// at the end of a job - published, recorded, finished, finished - is three
// messages too many, and the fourth is the only one anybody reads.
func (a *app) progress(line chat.Line, log func(string)) bool {
	if line.Job == "" || !folds[line.Kind] {
		return false
	}
	t, ok := a.store.Task(line.Job)
	if !ok {
		return false
	}
	asking, done := line.Kind == "ask", line.Kind == "done"
	card, found := a.chat.Card(line.Agent, line.Job)
	if !found {
		// The first thing said makes the line. It carries the plan from the
		// start so you can see what is coming, not only what has happened.
		if !asking && !done {
			line.Kind = "progress"
		}
		line.Progress = a.stagesFor(t)
		markStages(line.Progress, t.Step, done)
		a.chat.Say(line)
		if done {
			a.closeIfNothingWanted(t.ID)
		}
		return true
	}
	a.chat.Update(card.ID, func(l *chat.Line) {
		// A question is the news, and what the step just did is the sentence
		// before it. Said as two messages - "Recorded your approval against all
		// six" and "What should I do next with the six?", thirty seconds and one
		// bubble apart - it reads as an agent talking to itself.
		if asking && strings.TrimSpace(l.Text) != "" && l.Kind != "ask" {
			l.Text = strings.TrimSpace(l.Text) + "\n\n" + line.Text
		} else {
			l.Text = line.Text
		}
		if len(line.Files) > 0 {
			l.Files = line.Files
		}
		// The choices belong to the question, and a question that replaces an
		// earlier one must not keep the old answers.
		l.Options, l.PickMany = line.Options, line.PickMany
		if l.Progress == nil {
			l.Progress = a.stagesFor(t)
		}
		markStages(l.Progress, t.Step, done)
		l.When = line.When
		switch {
		case done:
			l.Kind = "progress-done"
		case asking:
			l.Kind = "ask"
		default:
			// Back to work after a question was answered.
			l.Kind = "progress"
		}
	})
	if done {
		a.closeIfNothingWanted(t.ID)
	}
	return true
}

// closeIfNothingWanted puts a finished job away by itself.
//
// Closing used to be a thing you did to every job by hand, which meant a list
// of jobs that had been read weeks ago and a real one hiding among them. A job
// that ended cleanly and is not waiting on anybody has nothing left to decide,
// so it closes itself and the conversation carries the result. Anything that
// failed, was parked at a gate, or is asking a question stays open on purpose:
// those are the ones worth a second look, and the only ones left to dismiss.
func (a *app) closeIfNothingWanted(id string) {
	t, ok := a.task(id)
	if !ok || t.Closed != "" {
		return
	}
	if t.Status != store.StatusDone || t.Asking != "" || t.ApprovedStep != "" {
		return
	}
	_ = a.store.Close(id)
}

// markStages says where the work has got to: everything before the current step
// is done, the current one is in hand, the rest are still to come.
func markStages(stages []chat.Stage, current string, finished bool) {
	// Nothing has run yet. The line is made the moment the job is picked up
	// now, not at the end of its first step, and "no current step" used to fall
	// through every case below and mark the whole plan done - a job that had
	// not started showing as finished.
	if current == "" && !finished {
		for i := range stages {
			stages[i].State = chat.StageWaiting
		}
		if len(stages) > 0 {
			stages[0].State = chat.StageDoing
		}
		return
	}
	seen := false
	for i := range stages {
		switch {
		case finished:
			stages[i].State = chat.StageDone
		case stages[i].ID == current:
			stages[i].State = chat.StageDoing
			seen = true
		case !seen:
			stages[i].State = chat.StageDone
		default:
			stages[i].State = chat.StageWaiting
		}
	}
}

// tell records a line and shows it wherever this agent can be reached.
func (a *app) tell(line chat.Line, log func(string)) {
	if a.saidAlready(line) {
		return
	}
	if line.When == "" {
		line.When = time.Now().Format("2006-01-02T15:04:05")
	}
	if a.progress(line, log) {
		// The card is the desk's version of a running commentary. Telegram
		// hears about a finish from the knocker, with its card and buttons -
		// saying it here as well is the same news twice, thirty seconds apart.
		return
	}
	saved := a.chat.Say(line)
	// The window in front of you, first and without waiting for anything.
	if a.wake != nil {
		a.wake()
	}
	if knockKinds[line.Kind] || line.Who == chat.You {
		return
	}
	a.sendLater(func() { a.toTelegram(saved, log) })
}

// startOutbound runs one worker for everything KnockBot says to Telegram.
//
// One worker, not one goroutine per message: two lines sent a millisecond apart
// must arrive in that order, and Telegram decides order by which request lands
// first. A queue of one keeps that guarantee while taking the network off the
// path that answers the desk.
func (a *app) startOutbound(log func(string)) {
	a.outbound = make(chan func(), 256)
	go func() {
		for job := range a.outbound {
			job()
		}
	}()
}

// sendLater queues an outbound message. If the queue is somehow full - a very
// slow Telegram and a very busy agent - it is sent here rather than dropped.
// Late is survivable; missing is not.
func (a *app) sendLater(job func()) {
	if a.outbound == nil {
		job()
		return
	}
	select {
	case a.outbound <- job:
	default:
		job()
	}
}

// toTelegram puts one line in the agent's own topic, in Telegram's shape.
func (a *app) toTelegram(line chat.Line, log func(string)) {
	agent, ok := a.store.Agent(line.Agent)
	if !ok || agent.Project == "" {
		return
	}
	b, _ := a.botFor(agent.Project)
	if b == nil {
		return // not on Telegram, which is a choice and not a fault
	}
	b = b.In(a.topicFor(agent.Project, b, line.Agent))

	// RichText escapes as it goes, so what an agent wrote arrives formatted
	// rather than with its asterisks showing.
	text := telegram.RichText(line.Text)
	if line.Who == chat.System {
		text = "<i>" + text + "</i>"
	}
	if line.Job != "" {
		text = "<code>" + telegram.Escape(line.Job) + "</code>  " + text
	}
	if len(line.Files) > 0 {
		text += "\n\n" + telegram.CodeFilenames(strings.Join(line.Files, "  ·  "))
	}
	var rows telegram.Rows
	// The answers, each one a tap, from the list the line carries. Telegram used to
	// dig them out of the question text with Choices(), which found nothing whenever
	// an agent phrased its choices as prose - and then offered Go ahead / Stop,
	// which answers a different question from the one that was asked.
	if len(line.Options) > 0 && line.Job != "" {
		if line.PickMany {
			// Telegram has no checkbox and no submit. A button per answer would
			// send the first tap and discard the rest, which is the one thing a
			// pick-several question must not do, so the options are numbered in
			// the text and answered by typing. telegram.PickManyText writes that,
			// here and on the job card, because it was written twice.
			text += "\n\n" + telegram.PickManyText(line.Options)
		} else {
			// The data here is the option's text, not its number as the job
			// card sends. Left alone deliberately: a number is resolved against
			// the *task's* options, and a chat line's list is not provably the
			// same list, so switching this would risk recording the wrong
			// answer. Logged rather than guessed at.
			for i, opt := range line.Options {
				label := opt
				if len(label) > 48 {
					label = label[:47] + "…"
				}
				rows = append(rows, []telegram.Button{{
					Label: label,
					// telegram.AnswerData sends the words when they fit in the 64
					// bytes a callback carries, and the option's number when they do
					// not. Over that, Telegram refuses the whole message, so one long
					// option used to take the entire card down and show nothing.
					Data: telegram.AnswerData(line.Job, opt, i+1, line.ID),
				}})
			}
		}
	}
	if line.Propose != nil {
		// The same offer the desktop makes, as a button rather than a form.
		rows = append(rows, []telegram.Button{{Label: "▶ Start it",
			Data: telegram.VerbStart + ":" + line.Agent}})
	} else if line.Job != "" {
		rows = append(rows, []telegram.Button{{Label: "Open",
			Data: telegram.VerbOpen + ":" + line.Job}})
	}
	var err error
	if rows != nil {
		err = b.SendRows(text, rows)
	} else {
		err = b.Send(text, nil)
	}
	if err != nil {
		log("!!! telegram: " + err.Error())
	}
}

// converse is what happens when somebody talks to an agent, from either window.
func (a *app) converse(agentID, text string, log func(string)) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "nothing to send"
	}
	agent, ok := a.store.Agent(agentID)
	if !ok {
		return "no agent " + agentID
	}
	a.tell(chat.Line{Agent: agentID, Who: chat.You, Text: text}, log)

	// A gate is the one thing a sentence cannot settle. An approval has to be
	// pressed, or "yes, go on" in the middle of a paragraph becomes permission
	// to publish.
	for _, t := range a.store.Snapshot().Tasks {
		if t.Agent == agentID && t.Status == store.StatusAsking && t.Closed == "" &&
			a.gateStep(t) != "" {
			a.tell(chat.Line{
				Agent: agentID, Job: t.ID, Who: chat.Agent, Kind: "gate-note",
				Text: "Noted — but " + t.ID + " is waiting at a gate, and I can't take " +
					"a yes in the chat as approval. Press Approve and I'll carry on.",
			}, log)
			return ""
		}
	}

	// Everything else goes to the agent, including a message that arrives while
	// it is waiting for an answer. It decides whether what you said settles the
	// question - "which of these would you pick?" is not an answer, and
	// recording it as one sends the job somewhere nobody chose.
	go a.agentReplies(agent, text, log)
	return ""
}

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// startProposal takes up work an agent offered in conversation. The offer is
// the line it was made on, so accepting it cannot pick up a different job than
// the one you read.
func (a *app) startProposal(lineID string, log func(string)) string {
	for _, l := range a.chat.All() {
		if l.ID != lineID {
			continue
		}
		if l.Propose == nil {
			return "that offer has gone"
		}
		payload, err := jsonOf(map[string]string{
			"title": l.Propose.Title, "brief": l.Propose.Brief,
		})
		if err != nil {
			return "could not read that offer"
		}
		if why := a.viewerJobNew(l.Agent, payload, log); why != "" {
			return why
		}
		return ""
	}
	return "that offer has gone"
}

// answerAnythingLeftHanging replies to a message the service was killed in the
// middle of answering.
//
// A reply is a goroutine - `go a.agentReplies(...)` - and a restart takes it with
// no trace. Dale asked the Sentry how the sites looked at 21:51:12; the service
// was replaced at 21:51:27, fifteen seconds later, by a deploy of mine. His
// message is in the conversation, the answer never came, and nothing anywhere
// said why. From where he sat the agent had simply ignored him.
//
// The message was never lost; the answer was. So on the way up, any conversation
// whose newest line is his gets answered. A restart is then a pause rather than a
// dropped sentence, which matters more the more often the thing is deployed - and
// tonight it was deployed eleven times.
//
// A failed reply posts a system line of its own, so a conversation cannot sit
// here being retried on every restart.
func (a *app) answerAnythingLeftHanging(log func(string)) {
	for _, agent := range a.store.Snapshot().Agents {
		lines := a.chat.For(agent.ID, 1)
		if len(lines) == 0 || lines[len(lines)-1].Who != chat.You {
			continue
		}
		last := lines[len(lines)-1]
		log(fmt.Sprintf("*** %s was left mid-answer by a restart, answering now: %s",
			agent.ID, truncate(last.Text, 80)))
		go a.agentReplies(agent, last.Text, log)
	}
}

// lineAsk is a chat line as the viewer should show it: the question, and the
// answers worth a tap.
//
// Both decided here, because they are one decision. When the choices were scraped
// out of the text, the text they came from must not be shown as well, or the line
// reads "1. yes 2. no" above two buttons saying the same thing. A line the agent
// gave a proper list for is shown exactly as written: its text is its own words,
// not something to edit.
func lineAsk(given []string, text string) (string, []string) {
	if len(given) > 0 {
		return text, given
	}
	opts := lineOptions(nil, text)
	if len(opts) == 0 {
		return text, nil
	}
	return telegram.QuestionBefore(text), opts
}

// lineOptions is the answers a chat line offers, decided once, server side.
//
// The agent's own list wins. A line without one is scraped, because a bot that
// wrote "1) this 2) that" despite being told not to is still offering a choice and
// a restricted choice should always arrive as buttons.
//
// Server side, and in Go, on purpose. This used to be done again in the viewer by
// a JavaScript copy of the same idea, and the two did not match: Go accepted "1)"
// and "1.", the JavaScript accepted "1)" only, with a single digit. So a bot
// numbering its choices "1." got buttons on a phone and a wall of prose in the
// app. Both surfaces now read one list that was split in one place.
func lineOptions(given []string, text string) []string {
	if len(given) > 0 {
		return given
	}
	// Choices, not OfferedAnswers: OfferedAnswers returns the numbers, which is
	// what a Telegram button needs because its callback carries 64 bytes. The
	// viewer shows the words, so it needs the words.
	var out []string
	for _, c := range telegram.Choices(text) {
		out = append(out, c.Text)
	}
	return out
}

// answerFromLine turns a tapped number back into the words the line actually offered.
//
// The line is named in the callback rather than assumed, because a chat line's options
// and its task's options are written by the same code today and nothing enforces that
// they match. Resolving against the wrong list records an answer nobody gave, silently,
// which is worse than the over-long send this replaces failing loudly.
//
// Falls back to what arrived if the line is gone: a stale button is better answered
// literally than answered wrongly.
func (a *app) answerFromLine(task, lineID, n, raw string) string {
	t, ok := a.store.Task(task)
	if !ok {
		return raw
	}
	for _, l := range a.chat.For(t.Agent, 0) {
		if l.ID != lineID {
			continue
		}
		if text := telegram.AnswerText(l.Options, l.Text, n); text != "" {
			return text
		}
		return raw
	}
	return raw
}
