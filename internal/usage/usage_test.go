package usage

import (
	"path/filepath"
	"testing"
	"time"
)

func ledger(t *testing.T, b Budget) *Ledger {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	l.Budget = b
	return l
}

func TestAWarningFiresOncePerThreshold(t *testing.T) {
	l := ledger(t, Budget{Day: 1.00, WarnAt: []float64{0.5, 1.0}})

	if w := l.Record(Entry{Agent: "ledger", CostUSD: 0.20}); w != "" {
		t.Errorf("warned too early: %q", w)
	}
	w := l.Record(Entry{Agent: "ledger", CostUSD: 0.40}) // now 60%
	if w == "" {
		t.Fatal("no warning at 60% of a 50% threshold")
	}
	// Every step after that must not shout again.
	if again := l.Record(Entry{Agent: "ledger", CostUSD: 0.05}); again != "" {
		t.Errorf("warned twice for the same threshold: %q", again)
	}
	// Crossing the next threshold is worth one more.
	if w := l.Record(Entry{Agent: "ledger", CostUSD: 0.40}); w == "" {
		t.Error("no warning when the budget was passed entirely")
	}
}

func TestNoBudgetMeansNoWarnings(t *testing.T) {
	l := ledger(t, Budget{WarnAt: []float64{0.5}})
	if w := l.Record(Entry{CostUSD: 999}); w != "" {
		t.Errorf("warned against a budget nobody set: %q", w)
	}
}

func TestTotalsAndByAgent(t *testing.T) {
	l := ledger(t, DefaultBudget())
	l.Record(Entry{Agent: "ledger", CostUSD: 0.10, InTok: 100, OutTok: 20})
	l.Record(Entry{Agent: "inbox", CostUSD: 0.30, InTok: 300, OutTok: 60})

	tt := l.Since(StartOfDay(time.Now()))
	if tt.Steps != 2 || tt.Cost < 0.39 || tt.Cost > 0.41 {
		t.Errorf("totals wrong: %+v", tt)
	}
	by := l.ByAgent(StartOfDay(time.Now()))
	if by["inbox"].Cost < 0.29 || by["ledger"].Steps != 1 {
		t.Errorf("per-agent wrong: %+v", by)
	}
}

func TestOldEntriesAreOutsideTheWindow(t *testing.T) {
	l := ledger(t, DefaultBudget())
	l.Record(Entry{Agent: "ledger", CostUSD: 5,
		When: time.Now().AddDate(0, 0, -30).Format(stamp)})
	if tt := l.Since(StartOfDay(time.Now())); tt.Steps != 0 {
		t.Errorf("last month counted against today: %+v", tt)
	}
}

func TestStartOfWeekIsMonday(t *testing.T) {
	sunday := time.Date(2026, 9, 13, 15, 0, 0, 0, time.Local) // a Sunday
	if got := StartOfWeek(sunday); got.Weekday() != time.Monday || got.Day() != 7 {
		t.Errorf("week starts %s %d, want Monday 7", got.Weekday(), got.Day())
	}
}

// The field names are not ours and have changed before. Missing accounting must
// never fail a job.
// Measured against a real `claude -p --output-format json` on 2026-09-09.
func TestParseClaudeJSONReadsTheRealShape(t *testing.T) {
	e := ParseClaudeJSON([]byte(`{"duration_api_ms":38120,"stop_reason":"end_turn",
		"total_cost_usd":0.697,
		"usage":{"input_tokens":28,"cache_creation_input_tokens":39053,
		"cache_read_input_tokens":522379,"output_tokens":1807},
		"modelUsage":{"claude-opus-5[1m]":{"inputTokens":28}}}`))
	if e.InTok != 28 || e.OutTok != 1807 {
		t.Errorf("tokens: %+v", e)
	}
	// Read and written are two numbers. Both arrive on every step and only the
	// read used to be kept, so the ledger was silent about the half that costs -
	// and about whether a prompt is growing, which only creation shows.
	if e.CacheTok != 522379 {
		t.Errorf("cache read: %d, want 522379", e.CacheTok)
	}
	if e.NewCacheTok != 39053 {
		t.Errorf("cache creation: %d, want 39053 - the expensive half was dropped", e.NewCacheTok)
	}
	if e.CostUSD < 0.69 || e.CostUSD > 0.70 {
		t.Errorf("cost: %v", e.CostUSD)
	}
	if e.Millis != 38120 {
		t.Errorf("duration came from duration_api_ms, got %d", e.Millis)
	}
	if e.Model != "claude-opus-5[1m]" {
		t.Errorf("model comes from the modelUsage key, got %q", e.Model)
	}
}

func TestParseClaudeJSONIsTolerant(t *testing.T) {
	e := ParseClaudeJSON([]byte(`{"model":"claude-opus-5","total_cost_usd":0.0123,
		"duration_ms":4200,"usage":{"input_tokens":1200,"output_tokens":340,
		"cache_read_input_tokens":900}}`))
	if e.Model != "claude-opus-5" || e.InTok != 1200 || e.OutTok != 340 || e.Millis != 4200 {
		t.Errorf("did not read a well-formed result: %+v", e)
	}
	if e.CostUSD < 0.012 || e.CostUSD > 0.013 {
		t.Errorf("cost wrong: %v", e.CostUSD)
	}
	// Flat shape, no nested usage object.
	if flat := ParseClaudeJSON([]byte(`{"input_tokens":5,"output_tokens":6}`)); flat.InTok != 5 {
		t.Errorf("flat shape not handled: %+v", flat)
	}
	// Garbage is zero, not a panic and not an error that kills a job.
	if bad := ParseClaudeJSON([]byte(`not json at all`)); bad.InTok != 0 || bad.CostUSD != 0 {
		t.Errorf("garbage produced numbers: %+v", bad)
	}
}

func TestBar(t *testing.T) {
	if got := Bar(0.5, 1.0, 10); got != "[#####-----]  50%" {
		t.Errorf("bar = %q", got)
	}
	if got := Bar(5, 1.0, 10); got != "[##########] 500%" {
		t.Errorf("over budget should fill, not overflow: %q", got)
	}
	if got := Bar(1, 0, 4); got != "····  no budget set" {
		t.Errorf("no budget should say so: %q", got)
	}
}

// A budget somebody removed must stay removed. Zero used to read as "nothing
// was said", so the next write from a process still holding the old number put
// it back - a limit nobody had asked for, enforcing itself again.
func TestClearingABudgetSurvivesAnotherProcess(t *testing.T) {
	l := ledger(t, Budget{Week: 25, WarnAt: []float64{1.0}})
	if err := l.SaveBudget(); err != nil {
		t.Fatal(err)
	}
	other, err := Open(l.path)
	if err != nil {
		t.Fatal(err)
	}
	other.Budget.Week = 0
	if err := other.SaveBudget(); err != nil {
		t.Fatal(err)
	}
	// The first ledger still believes in 25. Its next write must not restore it.
	l.Record(Entry{Task: "t1", CostUSD: 0.10})
	fresh, err := Open(l.path)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Budget.Week != 0 {
		t.Errorf("a removed budget came back: $%.2f a week", fresh.Budget.Week)
	}
}
