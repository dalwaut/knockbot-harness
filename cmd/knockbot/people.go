package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// knockbot people — who may sign in from somewhere other than this machine.
//
// The desk needs no account: a request made here is the owner, which is how it has
// always been. These are for Avery and Devon, who need to be somebody in
// particular so that a business can be a boundary rather than a label.
func (a *app) peopleCmd(args []string) {
	pos := positional(args)
	verb := "list"
	if len(pos) > 0 {
		verb = pos[0]
	}
	switch verb {
	case "list", "":
		a.peopleList()
	case "add":
		need(pos, 3, `knockbot people add EMAIL "Name" [--admin] [--businesses a,b]`)
		p := people.Person{Email: pos[1], Name: pos[2]}
		if has(args, "--admin") {
			p.Admin = true
		}
		if v := flagValue(args, "--businesses"); v != "" {
			p.Businesses = commaList(v)
		}
		die(a.people.Add(p))
		fmt.Printf("%s added.\n", strings.ToLower(pos[1]))
		fmt.Println("  It cannot sign in until a password is set:")
		fmt.Printf("  knockbot people password %s\n", strings.ToLower(pos[1]))
	case "password", "passwd":
		need(pos, 2, "knockbot people password EMAIL")
		pw, err := askPassword()
		die(err)
		die(a.people.SetPassword(pos[1], pw))
		fmt.Printf("%s can sign in now. Any session it had is ended.\n", strings.ToLower(pos[1]))
	case "businesses", "business":
		need(pos, 3, "knockbot people businesses EMAIL a,b   (or - for none)")
		list := commaList(pos[2])
		if pos[2] == "-" {
			list = nil
		}
		die(a.people.Update(pos[1], func(p *people.Person) { p.Businesses = list }))
		fmt.Printf("%s now sees: %s\n", strings.ToLower(pos[1]), orBlank(strings.Join(list, ", ")))
	case "admin":
		need(pos, 3, "knockbot people admin EMAIL on|off")
		on := pos[2] == "on"
		die(a.people.Update(pos[1], func(p *people.Person) { p.Admin = on }))
		fmt.Printf("%s admin: %v\n", strings.ToLower(pos[1]), on)
	case "remove", "rm":
		need(pos, 2, "knockbot people remove EMAIL")
		die(a.people.Remove(pos[1]))
		fmt.Printf("%s removed, and their sessions ended.\n", strings.ToLower(pos[1]))
	default:
		die(fmt.Errorf("knockbot people list | add | password | businesses | admin | remove"))
	}
}

func (a *app) peopleList() {
	all := a.people.All()
	if len(all) == 0 {
		fmt.Println("Nobody yet. The desk needs no account; anyone else does:")
		fmt.Println(`  knockbot people add you@example.com "Your Name" --admin`)
		return
	}
	for _, p := range all {
		who := "member"
		if p.Admin {
			who = "OWNER"
		}
		sees := strings.Join(p.Businesses, ", ")
		if p.Admin {
			sees = "every business"
		} else if sees == "" {
			sees = "nothing yet"
		}
		pw := ""
		if !p.CanSignIn() {
			pw = "  [no password set — cannot sign in]"
		}
		fmt.Printf("%-28s %-6s %s%s\n", p.Email, who, sees, pw)
		if p.Name != "" || p.LastSeen != "" {
			fmt.Printf("%-28s %-6s %s\n", "", "", strings.TrimSpace(p.Name+"  last seen "+orBlank(p.LastSeen)))
		}
	}
}

// askPassword reads one without echoing it, and asks twice. Never an argument:
// a password on a command line is in the shell history and in ps.
func askPassword() (string, error) {
	fmt.Print("New password (not shown): ")
	one, err := readHidden()
	if err != nil {
		return "", err
	}
	fmt.Print("Again: ")
	two, err := readHidden()
	if err != nil {
		return "", err
	}
	if one != two {
		return "", fmt.Errorf("those did not match")
	}
	return one, nil
}

// readHidden reads a line without echoing it.
//
// Echo is turned off with stty rather than by poking termios through syscall:
// this is the only place in the app that needs it, and shelling out to the tool
// that already does it keeps the dependency count at zero and the code at four
// lines. If stty is not there - not a terminal, a pipe in a test - the read still
// works and the typing is simply visible, which is better than refusing to set a
// password at all.
func readHidden() (string, error) {
	if err := stty("-echo"); err == nil {
		defer func() { _ = stty("echo") }()
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Println()
	return strings.TrimSpace(line), err
}

func stty(arg string) error {
	c := exec.Command("stty", arg)
	c.Stdin = os.Stdin
	return c.Run()
}

func orBlank(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func commaList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
