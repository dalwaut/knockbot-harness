// Package usage keeps a running tally of what KnockBot has spent.
//
// It tracks KnockBot's own consumption, not the account's. There is no
// scriptable way to read a subscription's remaining allowance - `/usage` is an
// interactive command with no CLI equivalent - so the honest thing to report is
// what this machine burned, against a budget you set.
package usage

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/store"
)

const stamp = "2006-01-02T15:04:05"

// Entry is one step's worth of spending.
type Entry struct {
	When     string `json:"when"`
	Agent    string `json:"agent"`
	Task     string `json:"task"`
	Step     int    `json:"step"`
	Model    string `json:"model,omitempty"`
	InTok    int    `json:"in_tokens,omitempty"`
	OutTok   int    `json:"out_tokens,omitempty"`
	CacheTok int    `json:"cache_tokens,omitempty"`
	// NewCacheTok is cache CREATION, which CacheTok is not.
	//
	// Both numbers arrive on every step and only one was kept: whichever of the
	// two keys was found first, which in a real answer is always the read. So the
	// ledger recorded half a million tokens read and said nothing about the forty
	// thousand written, and creation is the half that costs - "a step costs about
	// 77 cents, mostly cache creation" was measured by hand because the ledger
	// could not say it.
	//
	// It is also the number that answers whether an agent's prompt is growing.
	// Reads rise and fall with what is cached; creation rises when the prompt
	// itself gets bigger. Asking the ledger which of those was happening was the
	// point of recording any of this, and it was the one column missing.
	NewCacheTok int     `json:"new_cache_tokens,omitempty"`
	CostUSD     float64 `json:"cost_usd,omitempty"`
	Millis      int     `json:"ms,omitempty"`
}

// Budget is what you are willing to spend. Zero means no budget, and no bar -
// a limit nobody set should not be reported as if it were real.
type Budget struct {
	Day  float64 `json:"day_usd"`
	Week float64 `json:"week_usd"`
	// WarnAt are the fractions that earn a knock, e.g. 0.5, 0.8, 1.0.
	WarnAt []float64 `json:"warn_at"`
}

func DefaultBudget() Budget {
	return Budget{WarnAt: []float64{0.5, 0.8, 1.0}}
}

type Ledger struct {
	mu      sync.Mutex
	path    string
	Entries []Entry `json:"entries"`
	Budget  Budget  `json:"budget"`
	// Warned records which threshold has already been knocked about, per
	// period, so a warning fires once rather than on every step after it.
	Warned map[string]bool `json:"warned"`
}

func Open(path string) (*Ledger, error) {
	l := &Ledger{path: path}
	if err := store.ReadJSON(path, l); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	l.path = path
	if l.Warned == nil {
		l.Warned = map[string]bool{}
	}
	if l.Budget.WarnAt == nil {
		l.Budget = DefaultBudget()
	}
	return l, nil
}

func (l *Ledger) save() error { return store.WriteJSON(l.path, l) }

// reload picks up another process's writes. The service records spending while
// the CLI sets budgets against the same file; without this, one silently
// overwrites the other.
func (l *Ledger) reload() {
	var fresh Ledger
	if err := store.ReadJSON(l.path, &fresh); err == nil {
		l.Entries = fresh.Entries
		if fresh.Warned != nil {
			l.Warned = fresh.Warned
		}
		// Whatever is on disk wins, including a budget somebody has just
		// removed. Treating zero as "nothing was said" meant a cleared budget
		// came back the next time this process wrote the file.
		l.Budget = fresh.Budget
	}
}

// Record adds an entry and reports any budget threshold it just crossed.
// Returns "" when nothing needs saying.
func (l *Ledger) Record(e Entry) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e.When == "" {
		e.When = time.Now().Format(stamp)
	}
	var warning string
	_ = store.WithLock(l.path, func() error {
		l.reload()
		l.Entries = append(l.Entries, e)
		warning = l.checkLocked(time.Now())
		return l.save()
	})
	return warning
}

// Totals over a window.
type Totals struct {
	Cost   float64
	InTok  int
	OutTok int
	Steps  int
}

func (l *Ledger) Since(t time.Time) Totals {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reload()
	return l.sinceLocked(t)
}

func (l *Ledger) sinceLocked(t time.Time) Totals {
	var tt Totals
	for _, e := range l.Entries {
		when, err := time.ParseInLocation(stamp, e.When, time.Local)
		if err != nil || when.Before(t) {
			continue
		}
		tt.Cost += e.CostUSD
		tt.InTok += e.InTok
		tt.OutTok += e.OutTok
		tt.Steps++
	}
	return tt
}

// ByAgent totals since a time, for the "who is spending it" question.
func (l *Ledger) ByAgent(t time.Time) map[string]Totals {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reload()
	out := map[string]Totals{}
	for _, e := range l.Entries {
		when, err := time.ParseInLocation(stamp, e.When, time.Local)
		if err != nil || when.Before(t) {
			continue
		}
		tt := out[e.Agent]
		tt.Cost += e.CostUSD
		tt.InTok += e.InTok
		tt.OutTok += e.OutTok
		tt.Steps++
		out[e.Agent] = tt
	}
	return out
}

func StartOfDay(now time.Time) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
}

// StartOfWeek is Monday, because that is how a working week is counted.
func StartOfWeek(now time.Time) time.Time {
	d := StartOfDay(now)
	back := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -back)
}

func (l *Ledger) checkLocked(now time.Time) string {
	for _, p := range []struct {
		name   string
		budget float64
		since  time.Time
	}{
		{"today", l.Budget.Day, StartOfDay(now)},
		{"this week", l.Budget.Week, StartOfWeek(now)},
	} {
		if p.budget <= 0 {
			continue
		}
		spent := l.sinceLocked(p.since).Cost
		frac := spent / p.budget
		for _, threshold := range l.Budget.WarnAt {
			if frac < threshold {
				continue
			}
			key := fmt.Sprintf("%s|%s|%.2f", p.name, p.since.Format("2006-01-02"), threshold)
			if l.Warned[key] {
				continue
			}
			l.Warned[key] = true
			return fmt.Sprintf("Usage %s is at %.0f%% of budget — $%.2f of $%.2f.",
				p.name, frac*100, spent, p.budget)
		}
	}
	return ""
}

// Bar is a plain progress bar. Nothing clever; you should be able to read it in
// a terminal at a glance.
func Bar(spent, budget float64, width int) string {
	if budget <= 0 {
		return strings.Repeat("·", width) + "  no budget set"
	}
	frac := spent / budget
	filled := int(frac * float64(width))
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}
	return "[" + strings.Repeat("#", filled) + strings.Repeat("-", width-filled) + "]" +
		fmt.Sprintf(" %3.0f%%", frac*100)
}

// ParseClaudeJSON pulls what it can out of `claude -p --output-format json`.
//
// Deliberately tolerant: the field names are not ours and have changed before.
// Anything missing stays zero rather than failing the step - a job must not die
// because the accounting moved.
func ParseClaudeJSON(out []byte) Entry {
	var raw map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		return Entry{}
	}
	e := Entry{
		Model:   str(raw, "model"),
		CostUSD: num(raw, "total_cost_usd", "cost_usd", "costUSD"),
		Millis:  int(num(raw, "duration_ms", "duration_api_ms", "durationMs")),
	}
	// The model is not top-level; it is the key of the per-model breakdown.
	if e.Model == "" {
		if mu, ok := raw["modelUsage"].(map[string]any); ok {
			for name := range mu {
				e.Model = name
				break
			}
		}
	}
	u, _ := raw["usage"].(map[string]any)
	if u == nil {
		u = raw
	}
	e.InTok = int(num(u, "input_tokens", "inputTokens"))
	e.OutTok = int(num(u, "output_tokens", "outputTokens"))
	// Read and written are two numbers, not one. num() takes the first key it
	// finds, so asking it for both in one call kept the read and dropped the
	// write every single time.
	e.CacheTok = int(num(u, "cache_read_input_tokens"))
	e.NewCacheTok = int(num(u, "cache_creation_input_tokens"))
	return e
}

func str(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func num(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok {
			return v
		}
	}
	return 0
}

// SaveBudget persists a budget change made from the command line.
func (l *Ledger) SaveBudget() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	budget := l.Budget
	return store.WithLock(l.path, func() error {
		l.reload()
		l.Budget = budget // ours wins; it is the change being made
		return l.save()
	})
}

// SpentOn is what one job has cost so far.
func (l *Ledger) SpentOn(task string) float64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reload()
	var total float64
	for _, e := range l.Entries {
		if e.Task == task {
			total += e.CostUSD
		}
	}
	return total
}

// EntriesSince is the raw entries in a window, for callers that need to filter
// them further - by business, say.
func (l *Ledger) EntriesSince(t time.Time) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reload()
	var out []Entry
	for _, e := range l.Entries {
		when, err := time.ParseInLocation(stamp, e.When, time.Local)
		if err != nil || when.Before(t) {
			continue
		}
		out = append(out, e)
	}
	return out
}
