package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dalwaut/knockbot-harness/internal/workflow"
)

// workflowDirs: the ones shipped with the app, then the ones you wrote. Yours
// win, so a local edit is not overwritten by an upgrade.
func (a *app) workflowDirs() []string {
	dirs := []string{filepath.Join(a.layout.Home, "workflows")}
	if exe, err := os.Executable(); err == nil {
		dirs = append([]string{filepath.Join(filepath.Dir(exe), "..", "workflows")}, dirs...)
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "workflows"))
	}
	return dirs
}

func (a *app) workflows(log func(string)) map[string]*workflow.Workflow {
	all := map[string]*workflow.Workflow{}
	for _, d := range a.workflowDirs() {
		ws, errs := workflow.LoadDir(d)
		for _, e := range errs {
			if log != nil {
				log("!!! workflow rejected: " + e.Error())
			}
		}
		for id, w := range ws {
			all[id] = w
		}
	}
	return all
}

func (a *app) listWorkflows() {
	all := a.workflows(func(s string) { fmt.Fprintln(os.Stderr, s) })
	if len(all) == 0 {
		fmt.Println("No workflows found. They are .json files in:")
		for _, d := range a.workflowDirs() {
			fmt.Println("  " + d)
		}
		return
	}
	for id, w := range all {
		fmt.Printf("%-16s %s\n", id, w.Name)
		fmt.Printf("                 %d steps", len(w.Steps))
		for _, s := range w.Steps {
			if s.Checkpoint {
				fmt.Printf(" · checkpoint at %s", s.ID)
			}
			if s.Loop != nil {
				switch cap := s.Loop.Cap(0); cap {
				case 0:
					fmt.Printf(" · loop at %s (no cap)", s.ID)
				default:
					fmt.Printf(" · loop at %s (max %d)", s.ID, cap)
				}
			}
		}
		fmt.Printf("\n                 done = %s\n", w.Fill(w.Result.Requirement))
	}
}
