package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/dalwaut/knockbot-harness/internal/usage"
)

func (a *app) usage(args []string) {
	if pos := positional(args); len(pos) > 0 && pos[0] == "budget" {
		a.usageBudget(pos)
		return
	}
	now := time.Now()
	day := a.led.Since(usage.StartOfDay(now))
	week := a.led.Since(usage.StartOfWeek(now))
	b := a.led.Budget

	if b.Day == 0 && b.Week == 0 {
		fmt.Printf("today  $%6.2f    no budget set\n", day.Cost)
		fmt.Printf("week   $%6.2f    no budget set\n", week.Cost)
	} else {
		fmt.Printf("today  $%6.2f / $%6.2f  %s\n", day.Cost, b.Day, usage.Bar(day.Cost, b.Day, 28))
		fmt.Printf("week   $%6.2f / $%6.2f  %s\n", week.Cost, b.Week, usage.Bar(week.Cost, b.Week, 28))
	}
	fmt.Printf("\n%d step(s) today · %s tokens in · %s out\n",
		day.Steps, commas(day.InTok), commas(day.OutTok))

	by := a.led.ByAgent(usage.StartOfWeek(now))
	if len(by) > 0 {
		fmt.Println("\nthis week, by agent:")
		names := make([]string, 0, len(by))
		for k := range by {
			names = append(names, k)
		}
		sort.Slice(names, func(i, j int) bool { return by[names[i]].Cost > by[names[j]].Cost })
		for _, n := range names {
			t := by[n]
			fmt.Printf("  %-12s $%6.2f  %d step(s)\n", n, t.Cost, t.Steps)
		}
	}

	if b.Day == 0 && b.Week == 0 {
		fmt.Println("\nNo budget set, so there is nothing to warn you about. Set one:")
		fmt.Println("  knockbot usage budget --day 5 --week 25")
	}
	if day.Cost == 0 && day.Steps > 0 {
		fmt.Println("\nNote: steps ran but reported no cost. On a subscription that is")
		fmt.Println("normal - the token counts above are the real signal.")
	}
}

func (a *app) usageBudget(pos []string) {
	changed := false
	args := os.Args[1:]
	if v := flagValue(args, "--day"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		die(err)
		a.led.Budget.Day = f
		changed = true
	}
	if v := flagValue(args, "--week"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		die(err)
		a.led.Budget.Week = f
		changed = true
	}
	if changed {
		die(a.led.SaveBudget())
		if a.led.Budget.Day == 0 && a.led.Budget.Week == 0 {
			fmt.Println("No budget. Nothing will warn you, and nothing will stop.")
			fmt.Println("Spending is still counted: knockbot usage")
			return
		}
		fmt.Printf("Budget: $%.2f/day, $%.2f/week.\n", a.led.Budget.Day, a.led.Budget.Week)
		fmt.Println("You'll get a knock at 50%, 80% and 100% of each — once per threshold.")
		return
	}
	fmt.Printf("Budget: $%.2f/day, $%.2f/week\n", a.led.Budget.Day, a.led.Budget.Week)
	fmt.Println("Change it: knockbot usage budget --day 5 --week 25")
}

func commas(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
