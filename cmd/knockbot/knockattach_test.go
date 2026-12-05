package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/store"
	"github.com/dalwaut/knockbot-harness/internal/telegram"
)

// A question sends its attachments under itself; news sends none, and a name
// that is not in the working copy any more is skipped rather than failing the
// knock.
func TestAKnockSendsOnlyAQuestionsAttachments(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "draft-reply.txt"), []byte("Hello"), 0o644)
	tk := store.Task{ID: "t1", Workspace: dir, Attach: []string{"draft-reply.txt", "gone.txt"}}

	got := attachmentsFor(tk, telegram.Knock{Asking: true})
	if len(got) != 1 || got[0] != filepath.Join(dir, "draft-reply.txt") {
		t.Fatalf("question attachments = %v", got)
	}
	if got := attachmentsFor(tk, telegram.Knock{Asking: false}); len(got) != 0 {
		t.Errorf("news knock sent files: %v", got)
	}
}
