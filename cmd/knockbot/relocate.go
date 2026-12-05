package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Moving KnockBot to another machine.
//
// Most of what KnockBot keeps is portable, but three kinds of value are not:
// the job folders recorded in `state.json`, the `dir:` and `file:` credentials
// in `registry.json`, and the ssh places - which stop being remote when
// KnockBot is running on the machine they name. A copy of the state folder to
// another box with none of that rewritten looks fine and then fails one job at
// a time: a working copy that is not there, a key that cannot be read, a check
// that reports the host is down because it is trying to ssh to itself.
//
// So this is one command that says what it would change, and changes it only
// when told to. It never runs while the service does: a rewrite underneath a
// running runner is how two versions of the truth get written back.

type change struct {
	file string
	was  string
	now  string
	what string
}

func (a *app) doRelocate(args []string) {
	to := flagValue(args, "--to")
	from := flagValue(args, "--from")
	host := flagValue(args, "--this-host")
	apply := has(args, "--apply")

	if to == "" {
		to = a.layout.Home
	}
	if from == "" {
		from = guessOldHome(a.layout)
	}
	if from == "" {
		die(fmt.Errorf("could not work out which paths to rewrite; pass --from /old/home"))
	}
	if from == to && host == "" {
		fmt.Println("Nothing to do: the paths in this state already point here.")
		fmt.Println("Pass --this-host <name> as well if this machine is now one of the")
		fmt.Println("places it used to ssh to.")
		return
	}
	// Never rewrite underneath a running runner - that is two versions of the
	// truth being written back. But only when it is *this* state the service is
	// using: relocating a copy while the service works on its own folder is
	// exactly what somebody preparing a move does.
	if apply && serviceRunning() && sameHome(serviceHome(), a.layout.Home) {
		die(fmt.Errorf("the service is running on this same folder - stop it first: systemctl --user stop knockbot"))
	}

	var all []change
	all = append(all, a.rewriteState(from, to)...)
	all = append(all, a.rewriteRegistry(from, to)...)
	all = append(all, a.rewritePlaces(host)...)
	// A credential can sit outside KNOCKBOT_HOME - `file:` secrets live under
	// the account's own config folder - and on another machine the account has
	// a different name. Rewriting the state folder and leaving those behind is
	// how a move ends with an agent that cannot read its key.
	newAccount := flagValue(args, "--account") // e.g. /home/ops, when the account is renamed too
	if oldUser, newUser := userHomes(from, newAccount); oldUser != "" && oldUser != newUser {
		for _, f := range []string{"registry.json", "state.json", "routines.json"} {
			all = append(all, textChanges(filepath.Join(a.layout.State, f), oldUser, newUser, "account")...)
		}
	}

	if len(all) == 0 {
		fmt.Println("Nothing to change.")
		return
	}
	byFile := map[string][]change{}
	for _, c := range all {
		byFile[c.file] = append(byFile[c.file], c)
	}
	files := make([]string, 0, len(byFile))
	for f := range byFile {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		fmt.Printf("\n%s\n", f)
		seen := map[string]bool{}
		for _, c := range byFile[f] {
			line := fmt.Sprintf("  %-9s %s\n            -> %s", c.what, c.was, c.now)
			if seen[line] {
				continue
			}
			seen[line] = true
			fmt.Println(line)
		}
		fmt.Printf("  (%d value(s))\n", len(byFile[f]))
	}

	if !apply {
		fmt.Println("\nNothing was changed. Run it again with --apply to write it,")
		fmt.Println("with the service stopped.")
		return
	}
	for _, f := range files {
		if err := a.writeRelocated(f, byFile[f]); err != nil {
			die(err)
		}
	}
	fmt.Println("\nWritten. Each file's previous version is beside it as .before-relocate.")
	fmt.Println("Check with: knockbot status   then start the service.")
}

// guessOldHome reads the home the state was written on, from the job folders
// themselves - the machine being moved from is not always around to ask.
func guessOldHome(l layoutish) string {
	var state struct {
		Tasks []struct {
			Workspace string `json:"workspace"`
		} `json:"tasks"`
	}
	if err := readJSONFile(filepath.Join(l.State, "state.json"), &state); err != nil {
		return ""
	}
	for _, t := range state.Tasks {
		if t.Workspace == "" {
			continue
		}
		// .../<home>/workspaces/<business>/jobs/<id>
		if i := strings.Index(t.Workspace, string(filepath.Separator)+"workspaces"+string(filepath.Separator)); i > 0 {
			return t.Workspace[:i]
		}
	}
	return ""
}

type layoutish = struct {
	Home       string
	State      string
	Workspaces string
	LogPath    string
}

func readJSONFile(path string, into any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

func (a *app) rewriteState(from, to string) []change {
	return textChanges(filepath.Join(a.layout.State, "state.json"), from, to, "job folder")
}

func (a *app) rewriteRegistry(from, to string) []change {
	return textChanges(filepath.Join(a.layout.State, "registry.json"), from, to, "credential")
}

// textChanges finds every occurrence of the old home in a file, as whole path
// prefixes. The rewrite is textual on purpose: these files hold paths inside
// several shapes - a task field, a "dir:" credential, a "file:" credential -
// and a parser per shape is a parser to forget to update.
func textChanges(path, from, to, what string) []change {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	body := string(b)
	if !strings.Contains(body, from) {
		return nil
	}
	var out []change
	for _, field := range quoted(body) {
		if !strings.Contains(field, from) {
			continue
		}
		out = append(out, change{file: path, was: field, now: strings.ReplaceAll(field, from, to), what: what})
	}
	return out
}

// quoted pulls the JSON string values out of a file without caring what shape
// the document is.
func quoted(body string) []string {
	var out []string
	for i := 0; i < len(body); i++ {
		if body[i] != '"' {
			continue
		}
		j := i + 1
		for j < len(body) && body[j] != '"' {
			if body[j] == '\\' {
				j++
			}
			j++
		}
		if j >= len(body) {
			break
		}
		out = append(out, body[i+1:j])
		i = j
	}
	return out
}

// rewritePlaces drops the machine KnockBot now runs on from the list of places
// it reaches by ssh. A service cannot ssh to itself from inside its own
// sandbox, and a check that tries reports the host is down - which reads like
// a network fault and is not one.
func (a *app) rewritePlaces(host string) []change {
	if host == "" {
		return nil
	}
	path := filepath.Join(a.layout.State, "places.json")
	var places []string
	if err := readJSONFile(path, &places); err != nil {
		return nil
	}
	var out []change
	for _, p := range places {
		name := p
		if _, after, ok := strings.Cut(p, "@"); ok {
			name = after
		}
		if strings.EqualFold(name, host) {
			out = append(out, change{file: path, was: p, now: "", what: "place"})
		}
	}
	return out
}

func (a *app) writeRelocated(path string, cs []change) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	backup := path + ".before-relocate"
	if err := os.WriteFile(backup, b, 0o600); err != nil {
		return err
	}
	body := string(b)
	if filepath.Base(path) == "places.json" {
		var places []string
		if err := json.Unmarshal(b, &places); err != nil {
			return err
		}
		kept := []string{} // [] and not null: a file that reads "null" is one more thing to explain
		for _, p := range places {
			drop := false
			for _, c := range cs {
				if c.was == p && c.now == "" {
					drop = true
				}
			}
			if !drop {
				kept = append(kept, p)
			}
		}
		out, err := json.MarshalIndent(kept, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(path, append(out, '\n'), 0o600)
	}
	for _, c := range cs {
		body = strings.ReplaceAll(body, `"`+c.was+`"`, `"`+c.now+`"`)
	}
	// It still has to be JSON afterwards. A file that parses is the only
	// evidence that a textual rewrite did what it looked like it did.
	var probe any
	if err := json.Unmarshal([]byte(body), &probe); err != nil {
		return fmt.Errorf("the rewrite would have broken %s (%v); the file is untouched, "+
			"its copy is at %s", path, err, backup)
	}
	return os.WriteFile(path, []byte(body), 0o600)
}

// userHomes works out the account folder the old state was written under, and
// this machine's. "/home/me/.local/share/knockbot" -> "/home/me",
// and whatever $HOME is here.
func userHomes(oldHome, override string) (was, now string) {
	now = strings.TrimRight(override, string(filepath.Separator))
	if now == "" {
		var err error
		now, err = os.UserHomeDir()
		if err != nil {
			return "", ""
		}
	}
	marker := filepath.Join(".local", "share", "knockbot")
	if !strings.HasSuffix(oldHome, marker) {
		return "", now
	}
	return strings.TrimSuffix(strings.TrimSuffix(oldHome, marker), string(filepath.Separator)), now
}

// serviceHome is where the running service keeps its state, read from systemd
// rather than assumed.
func serviceHome() string {
	out, err := systemctlOut("show", "-p", "Environment", unit)
	if err != nil {
		return ""
	}
	// systemd prints it as `Environment=KNOCKBOT_HOME=... PATH=...`, so the
	// first field carries the property name as well as the first value.
	for _, field := range strings.Fields(strings.TrimPrefix(strings.TrimSpace(out), "Environment=")) {
		if v, ok := strings.CutPrefix(field, "KNOCKBOT_HOME="); ok {
			return v
		}
	}
	return ""
}

func sameHome(a, b string) bool {
	if a == "" || b == "" {
		return true // cannot tell - assume it is the same and refuse
	}
	x, _ := filepath.Abs(filepath.Clean(a))
	y, _ := filepath.Abs(filepath.Clean(b))
	return x == y
}

// relocateNote is printed by `knockbot status` on a machine whose state still
// points somewhere else, because the failure is otherwise one job at a time.
func relocateWarning(l layoutish) string {
	old := guessOldHome(l)
	if old == "" || old == l.Home {
		return ""
	}
	return fmt.Sprintf("!!! this state was written on %s and still points there.\n"+
		"    Jobs will not find their working copies. Fix it with:\n"+
		"      knockbot relocate --from %s --to %s\n"+
		"    (add --apply once it looks right; %s)", old, old, l.Home, time.Now().Format("2006-01-02"))
}
