package probe

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := map[string]Place{
		"ops@homeserver:/srv/x": {Host: "ops@homeserver", Path: "/srv/x"},
		"backup-box:~/drop":               {Host: "backup-box", Path: "~/drop"},
		"/home/me/inbox":                  {Path: "/home/me/inbox"},
		"~/inbox":                         {Path: "~/inbox"},
	}
	for in, want := range cases {
		got, err := Parse(in)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	if _, err := Parse("just-a-word"); err == nil {
		t.Error("a bare word is neither a path nor host:path")
	}
}

func TestEntriesCountsWhatIsThere(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "one"), 0o755)
	_ = os.Mkdir(filepath.Join(dir, "two words"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "note.md"), []byte("x"), 0o644)
	r := Runner{ConfigDir: t.TempDir()}
	p := Place{Path: dir}
	if n, err := r.Entries(context.Background(), p, "d"); err != nil || n != 2 {
		t.Errorf("folders = %d, %v; want 2", n, err)
	}
	if n, err := r.Entries(context.Background(), p, ""); err != nil || n != 3 {
		t.Errorf("everything = %d, %v; want 3", n, err)
	}
}

// A folder that is not there is an error, not zero. Zero means "nothing to do";
// a missing folder means the check is pointed at the wrong place, and treating
// the two the same skips work for ever without anyone noticing.
func TestAMissingFolderIsNotZero(t *testing.T) {
	r := Runner{ConfigDir: t.TempDir()}
	if _, err := r.Entries(context.Background(), Place{Path: "/definitely/not/here"}, "d"); err == nil {
		t.Error("a missing folder counted as empty")
	}
}

// RunSplit keeps the streams apart, because stdout is a payload: a command
// routine's stdout becomes a Telegram message byte for byte.
func TestRunSplitKeepsTheStreamsApart(t *testing.T) {
	r := Runner{ConfigDir: t.TempDir()}
	out, errOut, err := r.RunSplit(context.Background(), Place{},
		`printf 'the message'; echo '{"json":1}' >&2`)
	if err != nil {
		t.Fatal(err)
	}
	if out != "the message" {
		t.Errorf("stdout = %q, want %q", out, "the message")
	}
	if errOut != `{"json":1}` {
		t.Errorf("stderr = %q, want the JSON on its own", errOut)
	}
}

// Trailing newlines go, because a shell adds one; leading whitespace stays,
// because it is part of what was printed.
func TestRunSplitTrimsOnlyTrailingNewlines(t *testing.T) {
	r := Runner{ConfigDir: t.TempDir()}
	out, _, err := r.RunSplit(context.Background(), Place{}, `printf '  padded  \n\n'`)
	if err != nil {
		t.Fatal(err)
	}
	if out != "  padded  " {
		t.Errorf("stdout = %q, want %q", out, "  padded  ")
	}
}

// Run is unchanged, and must stay unchanged: internal/gate shares this Runner
// and reads one answer holding everything the machine said. A check that
// stopped seeing stderr would read "nothing there" from a machine that was
// complaining, and skip work that was waiting.
func TestRunStillCombinesBothStreamsAndTrimsBothEnds(t *testing.T) {
	r := Runner{ConfigDir: t.TempDir()}
	out, err := r.Run(context.Background(), Place{}, `printf '  said  \n'; echo complained >&2`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "said") || !strings.Contains(out, "complained") {
		t.Errorf("Run lost one of the streams: %q", out)
	}
	if strings.HasPrefix(out, " ") || strings.HasSuffix(out, "\n") {
		t.Errorf("Run stopped trimming both ends: %q", out)
	}
}
