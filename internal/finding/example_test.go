package finding

import "fmt"

// Overwatch's real finding 2.4, in the shape. Kept as an example so the rendered
// form is visible in the source and changes to it show up in a diff.
func ExampleFinding_Markdown() {
	f := Finding{
		Breaks: "A bot can see a connection and cannot use it.",
		Costs: "Tasker told you the ClickUp connector was attached and the query " +
			"\"wasn't permitted\". Both halves were true, which is the worst version.",
		Choice:     "Should a conversation be able to use a connection that needs no approval?",
		Options:    []string{"Yes, if it needs no approval", "No, chat stays read-only", "Per connection, I decide each"},
		Confidence: Certain,
		Evidence: "15:46:36 · internal/runner/talk.go:141-145\n" +
			"quick.MCPServers = nil strips every server chat was given",
		Fix: "Keep servers whose approval is `none`, strip the rest.",
		Ref: "overwatch/2026-10-06/1",
	}
	fmt.Print(f.Markdown())
	// Output:
	// ### A bot can see a connection and cannot use it
	//
	// Tasker told you the ClickUp connector was attached and the query "wasn't permitted". Both halves were true, which is the worst version.
	//
	// **Should a conversation be able to use a connection that needs no approval?**
	//
	// - [ ] 1. Yes, if it needs no approval
	// - [ ] 2. No, chat stays read-only
	// - [ ] 3. Per connection, I decide each
	//
	// **Not answered.** Nothing happens until somebody picks one.
	// **How sure:** certain · `overwatch/2026-10-06/1`
	//
	// > [!note]- Evidence
	// > 15:46:36 · internal/runner/talk.go:141-145
	// > quick.MCPServers = nil strips every server chat was given
	// >
	// > **Fix:** Keep servers whose approval is `none`, strip the rest.
}
