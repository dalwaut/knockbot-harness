package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/registry"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// Dale, 2026-10-13: "our draft content in a temporary file attached to the
// message so we can click and view it". A question carries its draft as a file
// in the job's working copy, named on the task, shown on the desk line, and the
// question itself stays short.
func TestAQuestionCarriesItsAttachment(t *testing.T) {
	brain := &fakeBrain{steps: []Step{{
		State: StateAsk, Summary: "draft ready", Asking: "Send it?",
		Options: []string{"Approve and send", "Replied by email"}, WantsWords: true,
		Attach: []Attachment{{Name: "draft-reply", Text: "Hello,\n\nWe are open daily.\n"}},
	}}}
	r, st := harness(t, brain)
	var knocked string
	r.Knock = func(_ store.Task, m string) { knocked = m }
	var lineFiles []string
	r.Say = func(_ store.Task, _ string, files []string, kind string) {
		if kind == "ask" {
			lineFiles = files
		}
	}
	tk := task(t, st)

	// Without SayWithOptions the plain line carries the files.
	r.SayWithOptions = nil
	r.work(context.Background(), tk)

	got, _ := find(st, tk.ID)
	if got.Status != store.StatusAsking {
		t.Fatalf("status = %q", got.Status)
	}
	if len(got.Attach) != 1 || got.Attach[0] != "draft-reply.txt" {
		t.Fatalf("attach on the task = %v", got.Attach)
	}
	body, err := os.ReadFile(filepath.Join(got.Workspace, "draft-reply.txt"))
	if err != nil || !strings.Contains(string(body), "We are open daily.") {
		t.Fatalf("the draft is not in the working copy: %q %v", body, err)
	}
	if len(lineFiles) != 1 || lineFiles[0] != "draft-reply.txt" {
		t.Errorf("the desk line does not carry the file: %v", lineFiles)
	}
	if strings.Contains(knocked, noChange) {
		t.Errorf("the knock still ends in %q: %q", noChange, knocked)
	}
	// Answering clears it, with everything else that described the question.
	_ = st.UpdateTask(tk.ID, func(u *store.Task) { u.StoppedAsking() })
	got, _ = find(st, tk.ID)
	if got.Attach != nil {
		t.Errorf("an answered question still names its attachment: %v", got.Attach)
	}
}

// A name is confined to the working copy, gets an extension a phone can open,
// and two of the same name do not overwrite each other.
func TestAttachmentNamesStayInTheFolder(t *testing.T) {
	dir := t.TempDir()
	got := writeAttachments(dir, []Attachment{
		{Name: "../../etc/passwd", Text: "x"},
		{Name: ".hidden", Text: "y"},
		{Name: "", Text: "z"},
		{Name: "skip-me.txt", Text: "   "},
		{Name: "four.txt", Text: "over the cap"},
	})
	want := []string{"passwd.txt", "hidden.txt", "attachment.txt"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("names = %v, want %v", got, want)
	}
	for _, n := range got {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s not written in the folder: %v", n, err)
		}
	}
	dup := writeAttachments(t.TempDir(), []Attachment{{Name: "a.txt", Text: "1"}, {Name: "a.txt", Text: "2"}})
	if strings.Join(dup, ",") != "a.txt,a-2.txt" {
		t.Errorf("same name twice = %v", dup)
	}
}

// And the step prompt tells every agent the field exists, or none will use it.
func TestPromptOffersAttach(t *testing.T) {
	p := Prompt(store.Agent{ID: "a", Name: "A", Job: "j"}, store.Task{ID: "t1", Title: "x", Project: "p"}, registry.Summary{}, 1, nil, nil, "/desk", 5*time.Minute, nil, nil)
	if !strings.Contains(p, `"attach"`) {
		t.Error("the step format does not mention attach")
	}
}
