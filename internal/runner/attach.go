package runner

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Attachment is one file a question carries: a name and its text. Text rather
// than a path the agent wrote, so the agent copies a value instead of having to
// write a file in the right place first - the step file is the one thing every
// agent already writes.
type Attachment struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

const (
	// maxAttachments keeps a question a question. More than this is a folder,
	// and `files` already shows a folder.
	maxAttachments = 3
	// maxAttachBytes is generous for a drafted email and small for anything a
	// phone should be handed unasked.
	maxAttachBytes = 256 << 10
)

// writeAttachments puts each attachment in the job's working copy and returns
// the names it wrote, in order. The working copy because that is the one folder
// every surface can already open a file from (`files`, the desk's chips), and
// it goes when the job does - which is what "temporary" means here.
//
// The name is confined to the folder: a path, a leading dot or nothing at all
// becomes a plain file name. A name with no extension gets .txt so a phone knows
// how to open it. Text over the cap is cut and says so, rather than refused - a
// question without its draft is worse than a draft that ends early and says why.
func writeAttachments(dir string, as []Attachment) []string {
	if dir == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, a := range as {
		if len(out) == maxAttachments {
			break
		}
		if strings.TrimSpace(a.Text) == "" {
			continue
		}
		name := attachName(a.Name)
		for i := 2; seen[name]; i++ {
			ext := filepath.Ext(name)
			name = strings.TrimSuffix(attachName(a.Name), ext) + "-" + strconv.Itoa(i) + ext
		}
		text := a.Text
		if len(text) > maxAttachBytes {
			text = trimToValidUTF8(text, maxAttachBytes) + "\n\n(cut: over 256 KB)"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func attachName(name string) string {
	n := filepath.Base(strings.TrimSpace(strings.ReplaceAll(name, "\\", "/")))
	n = strings.TrimLeft(n, ".")
	if n == "" || n == "/" {
		n = "attachment"
	}
	if filepath.Ext(n) == "" {
		n += ".txt"
	}
	return n
}
