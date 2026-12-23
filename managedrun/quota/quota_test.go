package quota

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var (
	now = time.Date(2030, 1, 7, 12, 0, 0, 0, time.UTC)
	set = Settings{WeeklyReserve: .10, ShortReserve: .20, SwitchMargin: .20, StaleAfter: 15 * time.Minute}
)

const week = 7 * 24 * 60

func in(h float64) *time.Time {
	t := now.Add(time.Duration(h * float64(time.Hour)))
	return &t
}

func weekly(left float64, reset *time.Time) Window {
	return Window{ID: "weekly", Minutes: week, Remaining: left, ResetsAt: reset}
}

func fiveHour(left float64, reset *time.Time) Window {
	return Window{ID: "5h", Minutes: 300, Remaining: left, ResetsAt: reset}
}

func pair(binding string, windows ...Window) Pair {
	return Pair{Binding: binding, Account: "acc", Key: binding + "/key", State: &State{Windows: windows, ReadAt: now.Add(-time.Minute)}}
}

// line is an option in short: its worker and its score, or why it is out.
func line(r Ranking) string {
	var out []string
	for _, o := range r.Options {
		s := o.Binding
		switch {
		case o.Excluded != "":
			s += "!" + o.Excluded
		case o.Score != nil:
			s += fmt.Sprintf("=%.2f", *o.Score)
		default:
			s += "=?"
		}
		out = append(out, s)
	}
	if !r.Picked {
		out = append(out, "none")
	}
	return strings.Join(out, " ")
}

// The table of the design (section 6, T-AQ13).
func TestRankExampleTable(t *testing.T) {
	r := Rank([]Pair{
		pair("e", weekly(.05, in(100))), pair("d", weekly(.50, in(120))), pair("c", weekly(1, nil)),
		pair("a", weekly(.70, in(24))), pair("b", weekly(.08, in(3))),
	}, FitAny, set, now)
	if got := line(r); got != "a=4.90 b=4.00 c=1.00 d=0.70 e!long_reserve" {
		t.Fatalf("ranking %s", got)
	}
	// b is within the margin of a: before it in the plan, b is taken.
	r = Rank([]Pair{pair("b", weekly(.08, in(3))), pair("a", weekly(.70, in(24)))}, FitAny, set, now)
	if got := line(r); got != "b=4.00 a=4.90" {
		t.Fatalf("within the margin %s", got)
	}
	r = Rank([]Pair{pair("d", weekly(.50, in(120))), pair("a", weekly(.70, in(24)))}, FitAny, set, now)
	if got := line(r); got != "a=4.90 d=0.70" {
		t.Fatalf("outside the margin %s", got)
	}
}

// The second table: what the planning agent wrote decides whether usage
// chooses between models (T-AQ24).
func TestRankFit(t *testing.T) {
	for _, tc := range []struct {
		first, second Pair
		any, ordered  string
	}{
		{pair("claude", weekly(.50, in(120))), pair("codex", weekly(.70, in(24))), "codex=4.90 claude=0.70", "claude=0.70 codex=4.90"},
		{pair("claude", weekly(.05, in(100))), pair("codex", weekly(.50, in(120))), "codex=0.70 claude!long_reserve", "codex=0.70 claude!long_reserve"},
	} {
		ps := []Pair{tc.first, tc.second}
		if got := line(Rank(ps, FitAny, set, now)); got != tc.any {
			t.Errorf("any: %s, want %s", got, tc.any)
		}
		for _, fit := range []string{FitOrdered, ""} {
			if got := line(Rank(ps, fit, set, now)); got != tc.ordered {
				t.Errorf("%q: %s, want %s", fit, got, tc.ordered)
			}
		}
	}
	// Ordered still chooses among the accounts of the first worker.
	x, y := pair("claude", weekly(.50, in(120))), pair("claude", weekly(.60, in(20)))
	x.Account, y.Account = "one", "two"
	r := Rank([]Pair{x, y, pair("codex", weekly(1, in(10)))}, FitOrdered, set, now)
	if r.Options[0].Account != "two" || r.Options[1].Account != "one" || r.Options[2].Binding != "codex" {
		t.Errorf("accounts %+v", r.Options)
	}
}

func TestRankReservesAndResets(t *testing.T) {
	extra := pair("w", weekly(.09, in(24)))
	extra.State.ExtraUsage = true
	for name, tc := range map[string]struct {
		p    Pair
		want string
	}{
		"the tighter long window counts":              {pair("w", weekly(.9, in(84)), Window{ID: "model", Minutes: week, Remaining: .4, ResetsAt: in(84)}), "w=0.80"},
		"a short window has room":                     {pair("w", weekly(.5, in(84)), fiveHour(.21, in(5))), "w=1.00"},
		"a short window is at its reserve":            {pair("w", weekly(.5, in(84)), fiveHour(.20, in(5))), "w!short_reserve none"},
		"the reserve shrinks to the reset":            {pair("w", weekly(.5, in(84)), fiveHour(.05, in(1))), "w=1.00"},
		"both are out: the short one is named":        {pair("w", weekly(.01, in(84)), fiveHour(.01, in(4))), "w!short_reserve none"},
		"nothing left":                                {pair("w", weekly(0, in(1))), "w!long_reserve none"},
		"billed beyond the plan: the reserve stays":   {extra, "w!long_reserve none"},
		"not billed: the same is free to use":         {pair("w", weekly(.09, in(24))), "w=0.63"},
		"a window that reset since the reading":       {pair("w", weekly(0, in(-.01))), "w=1.00"},
		"about to reset: bounded":                     {pair("w", weekly(.5, in(.01))), "w=25.00"},
		"a window of unknown length is not used":      {pair("w", Window{ID: "x", Remaining: 0}), "w=?"},
		"only a short window: usable, not comparable": {pair("w", fiveHour(.9, in(2))), "w=?"},
	} {
		if got := line(Rank([]Pair{tc.p}, FitAny, set, now)); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}

func TestRankUnknownComesAfterKnown(t *testing.T) {
	stale := pair("stale", weekly(0, in(24)))
	stale.State.ReadAt = now.Add(-16 * time.Minute)
	r := Rank([]Pair{{Binding: "unread"}, stale, pair("low", weekly(.2, in(160)))}, FitAny, set, now)
	if got := line(r); got != "low=0.21 unread=? stale=?" {
		t.Fatalf("ranking %s", got)
	}
	// The age of the old reading is told, its numbers are not.
	if o := r.Options[2]; o.ReadAt == nil || o.Remaining != nil {
		t.Fatalf("stale option %+v", o)
	}
	if got := line(Rank([]Pair{{Binding: "a"}, {Binding: "b"}}, FitAny, set, now)); got != "a=? b=?" {
		t.Fatalf("nothing known %s", got)
	}
	// Ordered: a worker nothing is known of keeps its place.
	if got := line(Rank([]Pair{{Binding: "a"}, pair("b", weekly(.9, in(10)))}, FitOrdered, set, now)); got != "a=? b=15.12" {
		t.Fatalf("ordered %s", got)
	}
}

func TestRankNothingLeft(t *testing.T) {
	limited := Pair{Binding: "limited", Excluded: ExcludedQuota, BackAt: in(3)}
	out := pair("out", weekly(0, in(1))) // the owner's reason stands over the empty week
	out.Excluded = ExcludedByOwner
	r := Rank([]Pair{limited, pair("short", weekly(.5, in(100)), fiveHour(0, in(2))), pair("both", weekly(0, in(100)), fiveHour(0, in(1))), out}, FitAny, set, now)
	if got := line(r); got != "limited!quota short!short_reserve both!short_reserve out!excluded none" {
		t.Fatalf("ranking %s", got)
	}
	if r.BackAt == nil || !r.BackAt.Equal(*in(2)) {
		t.Fatalf("back at %v", r.BackAt)
	}
	// Both of its windows have to start over.
	r = Rank([]Pair{pair("both", weekly(0, in(100)), fiveHour(0, in(1)))}, FitAny, set, now)
	if !r.BackAt.Equal(*in(100)) || r.Options[0].Window != "weekly" {
		t.Fatalf("both windows: back at %v, %+v", r.BackAt, r.Options[0])
	}
	if r = Rank(nil, FitAny, set, now); r.Picked || r.Options == nil {
		t.Fatalf("no pairs %+v", r)
	}
	if r = Rank([]Pair{{Binding: "x", Excluded: ExcludedNotReady}}, FitAny, set, now); r.BackAt != nil {
		t.Fatalf("unknown return %v", r.BackAt)
	}
}

// The answer is written to the run's ledger: the numbers it was made from are
// in it, rounded, and it reads back as it was.
func TestRankingIsARecord(t *testing.T) {
	r := Rank([]Pair{pair("w", weekly(1.0/3, in(24)))}, FitAny, set, now)
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"fit":"any","picked":true,"options":[{"binding":"w","account":"acc","quota_key":"w/key","score":2.33,"window":"weekly","window_minutes":10080,"remaining":0.3333,"resets_at":"2030-01-08T12:00:00Z","read_at":"2030-01-07T11:59:00Z"}]}`
	if string(b) != want {
		t.Fatalf("record %s", b)
	}
	var back Ranking
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if b2, _ := json.Marshal(back); !reflect.DeepEqual(b, b2) {
		t.Fatalf("read back %s", b2)
	}
}

// Supply is the best over the accounts of a worker: nothing old counts as a
// reading, and only a worker no account of which can take work is low.
func TestSupply(t *testing.T) {
	read := now.Add(-time.Minute)
	old := pair("b", weekly(.9, in(48)))
	old.State.ReadAt = now.Add(-time.Hour)
	out := pair("b", weekly(.9, in(48)))
	out.Excluded = ExcludedNotReady
	for name, tc := range map[string]struct {
		pairs []Pair
		want  string
		read  bool
	}{
		"nothing known of it":            {nil, SupplyUnknown, false},
		"never read":                     {[]Pair{{Binding: "b"}}, SupplyUnknown, false},
		"read too long ago":              {[]Pair{old}, SupplyUnknown, false},
		"ahead of its reset":             {[]Pair{pair("b", weekly(.9, in(48)))}, SupplyPlenty, true},
		"behind it":                      {[]Pair{pair("b", weekly(.5, in(160)))}, SupplyNormal, true},
		"read without a weekly limit":    {[]Pair{pair("b", fiveHour(.9, in(2)))}, SupplyNormal, true},
		"the reserve is reached":         {[]Pair{pair("b", weekly(.05, in(160)))}, SupplyLow, true},
		"left out by the host":           {[]Pair{out}, SupplyLow, true},
		"one of two accounts has some":   {[]Pair{pair("b", weekly(.05, in(160))), pair("b", weekly(.5, in(160)))}, SupplyNormal, true},
		"one account is not known":       {[]Pair{pair("b", weekly(.05, in(160))), old}, SupplyUnknown, false},
		"one is not known, one is known": {[]Pair{old, pair("b", weekly(.5, in(160)))}, SupplyNormal, true},
	} {
		got, at := Supply(tc.pairs, set, now)
		if got != tc.want || (at != nil) != tc.read || (at != nil && !at.Equal(read)) {
			t.Errorf("%s: %s read at %v, want %s", name, got, at, tc.want)
		}
	}
}

func TestPasses(t *testing.T) {
	for why, want := range map[string]bool{ExcludedQuota: true, ExcludedCapacity: true, ExcludedShortReserve: true, ExcludedLongReserve: true,
		ExcludedNotReady: false, ExcludedByOwner: false, ExcludedGone: false, ExcludedRisk: false, ExcludedPaid: false, ExcludedStartFailed: false,
		ExcludedReviewer: false, "": false} {
		if Passes(why) != want {
			t.Errorf("%q passes: %v", why, !want)
		}
	}
}
