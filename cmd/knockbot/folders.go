package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

// The two folders that belong to somebody rather than to a job.
//
// A job's working copy is temporary by design: it exists for that job and its
// history is the job's history. But a business accumulates things that outlive
// any job - a price list, a tone-of-voice note, a spreadsheet somebody drops in
// - and an agent accumulates what it needs to remember between jobs. Both
// folders already existed on disk and neither was reachable from the app, so
// people put business knowledge in a vault path and hoped.
//
//	workspaces/<business>/shared    the business's folder, every agent there
//	workspaces/<business>/agents/<id>  one agent's own
//
// Reading and writing them from the viewer is deliberately plain: list, open,
// drop a file in, take one out. It is a folder, not a document system.

const dropLimit = 25 << 20 // 25 MB: big enough for a spreadsheet, small enough to notice

// folderPath turns "biz:vela" or "agent:poster" into a real folder, or says why
// not. Nothing else is addressable, which is the whole of the bounds check.
func (a *app) folderPath(where string) (string, string) {
	kind, id, ok := strings.Cut(where, ":")
	if !ok || id == "" {
		return "", "which folder?"
	}
	switch kind {
	case "biz":
		if a.businessNamed(id) == nil {
			return "", "no business " + id
		}
		root, err := a.ws.ProjectRoot(id)
		if err != nil {
			return "", err.Error()
		}
		return filepath.Join(root, "shared"), ""
	case "agent":
		ag, ok := a.store.Agent(id)
		if !ok {
			return "", "no agent " + id
		}
		p, err := a.ws.AgentHome(ag.Project, ag.ID)
		if err != nil {
			return "", err.Error()
		}
		return p, ""
	}
	return "", "which folder?"
}

// inside resolves a path within one of the two folders, or says why not.
//
// The folders are browsable now, so a path arrives from the page rather than
// only a file name - and a path is exactly what tries to climb out. It is
// cleaned, joined, and then checked two ways: that the result is still under
// the folder on paper, and that it still is once any symlink on the way has
// been followed. A link pointing at /etc is a folder on paper and /etc in fact.
func (a *app) inside(where, rel string) (root, full, why string) {
	root, why = a.folderPath(where)
	if why != "" {
		return "", "", why
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", "", err.Error()
	}
	rel = strings.TrimSpace(strings.ReplaceAll(rel, "\\", "/"))
	clean := filepath.Clean("/" + rel) // rooted, so ".." cannot climb above it
	full = filepath.Join(root, clean)
	if r, err := filepath.Rel(root, full); err != nil || strings.HasPrefix(r, "..") {
		return "", "", "that is outside the folder"
	}
	for _, part := range strings.Split(strings.Trim(clean, "/"), "/") {
		if strings.HasPrefix(part, ".") && part != "" {
			return "", "", "hidden files are not part of the folder"
		}
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", "cannot read that folder"
	}
	// Follow links on the part that exists; a file about to be created does not.
	probe := full
	for {
		if _, err := os.Lstat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	if realProbe, err := filepath.EvalSymlinks(probe); err == nil {
		if r, err := filepath.Rel(realRoot, realProbe); err != nil || strings.HasPrefix(r, "..") {
			return "", "", "that leads outside the folder"
		}
	}
	return root, full, ""
}

type dropped struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	When string `json:"when"`
	Dir  bool   `json:"dir,omitempty"`
}

// folderList is what the viewer draws. Folders inside are shown but not walked:
// an agent may organise its own corner, and a list that recurses turns a
// working folder into a file browser.
func (a *app) folderList(where, sub string) (string, string) {
	root, dir, why := a.inside(where, sub)
	if why != "" {
		return "", why
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", "that folder is not there any more"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "cannot read that folder"
	}
	out := []dropped{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue // .git and friends are not somebody's files
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, dropped{Name: e.Name(), Size: info.Size(),
			When: info.ModTime().Format("2006-01-02T15:04:05"), Dir: e.IsDir()})
	}
	// Folders first, then newest first: the structure is what you came to see,
	// and within it the thing that just arrived.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return out[i].When > out[j].When
	})
	rel, _ := filepath.Rel(root, dir)
	if rel == "." {
		rel = ""
	}
	b, err := json.Marshal(map[string]any{"where": where, "sub": filepath.ToSlash(rel),
		"root": root, "path": dir, "files": out})
	if err != nil {
		return "", err.Error()
	}
	return string(b), ""
}

// folderRead opens one file for the pop-up window. Same reader as a job's
// files, same size cap, same refusal to climb out of the folder.
func (a *app) folderRead(where, name string) (string, string) {
	_, full, why := a.inside(where, name)
	if why != "" {
		return "", why
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return "", "cannot read " + filepath.Base(name)
	}
	if len(b) > 200_000 {
		b = b[:200_000]
	}
	return string(b), ""
}

// folderDrop puts a file in. The name is taken to pieces and rebuilt from its
// last element, so a helpful browser sending "../../etc/thing" puts a file
// called "thing" in the folder and nothing anywhere else.
func (a *app) folderDrop(raw string, log func(string)) string {
	var in struct {
		Where string `json:"where"`
		Sub   string `json:"sub"`
		Name  string `json:"name"`
		Data  string `json:"data"` // base64, so a spreadsheet arrives intact
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	_, dir, why := a.inside(in.Where, in.Sub)
	if why != "" {
		return why
	}
	name := filepath.Base(strings.TrimSpace(in.Name))
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return "that file needs a name"
	}
	body, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		return "that file could not be read"
	}
	if len(body) > dropLimit {
		return fmt.Sprintf("that file is %d MB; the limit here is %d MB",
			len(body)>>20, dropLimit>>20)
	}
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
		return err.Error()
	}
	log(fmt.Sprintf("*** %s dropped into %s (%d bytes)", name, in.Where, len(body)))
	return ""
}

// folderRemove takes one out. No recycling bin: the folder is the thing being
// managed, and a delete that leaves the file somewhere else is a lie.
func (a *app) folderRemove(raw string, log func(string)) string {
	var in struct {
		Where string `json:"where"`
		Name  string `json:"name"` // a path within the folder
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	root, full, why := a.inside(in.Where, in.Name)
	if why != "" {
		return why
	}
	if full == root {
		return "the folder itself cannot be removed"
	}
	name := filepath.Base(full)
	if info, err := os.Stat(full); err == nil && info.IsDir() {
		// One file at a time is a decision; a whole tree at once is an accident
		// waiting for a mis-click.
		if entries, _ := os.ReadDir(full); len(entries) > 0 {
			return name + " still has things in it - empty it first"
		}
	}
	if err := os.Remove(full); err != nil {
		return "could not remove " + name
	}
	log("*** " + in.Name + " removed from " + in.Where)
	return ""
}

// folderMake adds a folder inside, so a business can organise what it keeps.
func (a *app) folderMake(raw string, log func(string)) string {
	var in struct {
		Where string `json:"where"`
		Sub   string `json:"sub"`
		Name  string `json:"name"`
	}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return "could not read that"
	}
	name := filepath.Base(strings.TrimSpace(in.Name))
	if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
		return "the folder needs a name"
	}
	_, full, why := a.inside(in.Where, filepath.Join(in.Sub, name))
	if why != "" {
		return why
	}
	if _, err := os.Stat(full); err == nil {
		return name + " already exists"
	}
	if err := os.MkdirAll(full, 0o755); err != nil {
		return err.Error()
	}
	log("*** folder " + filepath.Join(in.Sub, name) + " made in " + in.Where)
	return ""
}

// folderReveal opens a folder in this machine's file manager, so it can be
// looked at and managed the ordinary way - renamed, sorted, dragged about -
// rather than through a list in a web page.
//
// It is launched as its own transient unit rather than as a child of the
// service. The service runs sandboxed; a file manager started inside that
// sandbox inherits it, and a file manager that cannot write where you point it
// looks broken for no visible reason. A transient unit starts from the user
// session instead, with the desktop's own environment.
func (a *app) folderReveal(where, sub string, log func(string)) string {
	var full, why string
	if name, ok := strings.CutPrefix(where, "business:"); ok {
		// The whole business, for you: its jobs, its agents' folders and the
		// shared one. Only for opening in the file manager - agents are never
		// given this, because it holds every other agent's private folder.
		if a.businessNamed(name) == nil {
			return "no business " + name
		}
		root, err := a.ws.ProjectRoot(name)
		if err != nil {
			return err.Error()
		}
		full = root
	} else if _, full, why = a.inside(where, sub); why != "" {
		return why
	}
	if info, err := os.Stat(full); err != nil || !info.IsDir() {
		return "that folder is not there"
	}
	if os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") == "" {
		return "there is no desktop on this machine to open it on"
	}
	opener := "xdg-open"
	if _, err := exec.LookPath(opener); err != nil {
		return "no file manager is set up on this machine"
	}
	var cmd *exec.Cmd
	if _, err := exec.LookPath("systemd-run"); err == nil {
		cmd = exec.Command("systemd-run", "--user", "--collect", "--quiet", "--", opener, full)
	} else {
		cmd = exec.Command(opener, full)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return "could not open it: " + strings.TrimSpace(string(out))
	}
	log("*** opened " + full + " in the file manager")
	return ""
}

// holds is the viewer-side version of the runner's question: granted, and on.
func (a *app) holds(agent store.Agent, capID string) bool {
	usable, _ := a.reg.Effective(agent)
	for _, c := range usable {
		if c.ID == capID {
			return true
		}
	}
	return false
}
