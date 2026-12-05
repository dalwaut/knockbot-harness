package main

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The viewer decides whether Telegram setup is finished by reading fields off
// the check the server saved. If a name on one side does not match the other,
// nothing errors anywhere: the value simply reads as undefined, which in
// JavaScript is falsey and therefore indistinguishable from "that was fine".
//
// This asserts the contract both ways, by reading the keys out of the viewer
// itself so the test cannot drift from the code it is protecting.
func TestChatCheckCarriesEveryFieldTheViewerReads(t *testing.T) {
	src, err := os.ReadFile("../../web/app.js")
	if err != nil {
		t.Skipf("viewer source not readable: %v", err)
	}
	// telegramSetup is the only place a check is read, and it names it c.
	fn := string(src)
	start := strings.Index(fn, "function telegramSetup(")
	if start < 0 {
		t.Fatal("telegramSetup not found in web/app.js")
	}
	end := strings.Index(fn[start:], "\nfunction ")
	if end < 0 {
		end = len(fn) - start
	}
	body := fn[start : start+end]

	want := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bc\.([a-zA-Z_][a-zA-Z0-9_]*)`).FindAllStringSubmatch(body, -1) {
		want[m[1]] = true
	}
	if len(want) == 0 {
		t.Fatal("found no c.<field> reads; the regex or the viewer changed")
	}

	// Everything populated, so omitempty cannot hide a key that does exist.
	blob, err := json.Marshal(&chatCheck{
		At: "2026-09-24 09:00", Title: "Vela", Kind: "supergroup", Forum: true,
		Admin: true, Topics: true, Missing: []string{"desk"}, Err: "boom",
	})
	if err != nil {
		t.Fatal(err)
	}
	var have map[string]any
	if err := json.Unmarshal(blob, &have); err != nil {
		t.Fatal(err)
	}

	var missing []string
	for k := range want {
		if _, ok := have[k]; !ok {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		keys := make([]string, 0, len(have))
		for k := range have {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("the viewer reads c.%s, which the server never sends.\n"+
			"  server sends: %s\n"+
			"  so those read as undefined — falsey, and silently treated as fine",
			strings.Join(missing, ", c."), strings.Join(keys, ", "))
	}
}
