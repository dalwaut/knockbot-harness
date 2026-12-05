package main

import (
	"fmt"
	"path/filepath"

	"github.com/dalwaut/knockbot-harness/internal/settings"
)

func (a *app) settings(args []string) {
	path := filepath.Join(a.layout.State, "settings.json")
	s := settings.Load(path)
	pos := positional(args)

	if len(pos) == 0 {
		for _, line := range s.Describe() {
			fmt.Println(line)
		}
		fmt.Println("\nChange one:")
		fmt.Println("  knockbot settings wait-at-gate on|off")
		fmt.Println("  knockbot settings max-concurrent 2      (0 = no limit)")
		fmt.Println("  knockbot settings max-steps 40")
		fmt.Println("  knockbot settings max-rounds 20 | none | workflow")
		return
	}
	if len(pos) < 2 {
		die(fmt.Errorf("usage: knockbot settings NAME VALUE"))
	}

	die(s.Set(pos[0], pos[1]))

	die(settings.Save(path, s))
	for _, line := range s.Describe() {
		fmt.Println(line)
	}
	fmt.Println("\nIn effect within a few seconds. No restart needed.")
}
