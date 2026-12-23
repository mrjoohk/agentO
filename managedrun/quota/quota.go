// Package quota ranks the workers a task may go to by how much of their
// subscriptions is left (B23). It is a pure rule over what the host last
// read: it asks nobody and knows no CLI.
//
// The aim is to waste as little as possible of what was paid for: a
// subscription with much left and a near reset comes first, for what is left
// is lost at the reset; one used faster than its time passes is spared.
package quota

import (
	"math"
	"slices"
	"sort"
	"time"
)

// longWindow divides the windows: a longer one is worth saving and ranks the
// workers, a shorter one only has to have room.
const longWindow = 24 * 60

// minTimeShare keeps a window about to reset from ranking without bound.
const minTimeShare = 0.02

// Fit values of a task (plan.Role.Fit).
const (
	FitAny     = "any"
	FitOrdered = "ordered"
)

// Why an option is left out. The host gives the first five; the engine gives
// the run's own (a model that could not be used, a limited subscription, the
// reviewer, the plan's limit on one account); the reserves are the rule's.
const (
	ExcludedNotReady     = "not_ready"
	ExcludedByOwner      = "excluded"
	ExcludedGone         = "gone"
	ExcludedRisk         = "risk"
	ExcludedPaid         = "paid"
	ExcludedStartFailed  = "start_failed"
	ExcludedQuota        = "quota"
	ExcludedReviewer     = "reviewer"
	ExcludedCapacity     = "account_capacity"
	ExcludedShortReserve = "short_reserve"
	ExcludedLongReserve  = "long_reserve"
)

// Passes reports whether what leaves an option out ends by itself: a limit
// starts over, a worker of the account gets done. The others end when
// somebody changes something.
func Passes(excluded string) bool {
	switch excluded {
	case ExcludedQuota, ExcludedCapacity, ExcludedShortReserve, ExcludedLongReserve:
		return true
	}
	return false
}

// Window is one limit of a subscription.
type Window struct {
	ID string
	// Minutes is its length; a window of unknown length is not used.
	Minutes int
	// Remaining is what is left of it, 0 to 1.
	Remaining float64
	// ResetsAt is when it starts over; nil for one not used yet.
	ResetsAt *time.Time
}

// State is what the host last read of the subscription a pair uses.
type State struct {
	Windows []Window
	ReadAt  time.Time
	// ExtraUsage is true when use beyond the subscription is billed: its
	// reserve then stays whole to the end of the window (D09).
	ExtraUsage bool
}

// Pair is a worker of the plan on one account.
type Pair struct {
	Binding string
	// Account is the host's ID of the account.
	Account string
	// Key names the subscription limit the pair uses: pairs with the same key
	// use the same one.
	Key string
	// Excluded is why the host leaves the pair out, "" when it does not.
	Excluded string
	// BackAt is when an excluded pair can be used again, when that is known.
	BackAt *time.Time
	// State is nil when nothing was read.
	State *State
}

// Settings are the owner's numbers.
type Settings struct {
	// WeeklyReserve and ShortReserve are the shares of a window (longer than
	// a day, and shorter) kept for the owner. They shrink as its reset nears.
	WeeklyReserve, ShortReserve float64
	// SwitchMargin is how much better a later option must score to be taken
	// over an earlier one.
	SwitchMargin float64
	// StaleAfter is how old a reading may be; an older one counts as none.
	StaleAfter time.Duration
}

// Option is a pair as the rule sees it.
type Option struct {
	Binding string `json:"binding"`
	Account string `json:"account,omitempty"`
	Key     string `json:"quota_key,omitempty"`
	// Excluded is why the option cannot be taken, "" when it can.
	Excluded string `json:"excluded,omitempty"`
	// Score is what is left divided by the share of the time that is left:
	// above 1 some of it would be lost at the reset. Nil when not known.
	Score *float64 `json:"score,omitempty"`
	// Window, Remaining and ResetsAt are the limit that decided.
	Window    string     `json:"window,omitempty"`
	Minutes   int        `json:"window_minutes,omitempty"`
	Remaining *float64   `json:"remaining,omitempty"`
	ResetsAt  *time.Time `json:"resets_at,omitempty"`
	ReadAt    *time.Time `json:"read_at,omitempty"`

	score  float64
	backAt *time.Time
	order  int
	rank   int
	// known is true when a reading that is not too old was compared.
	known bool
}

// Ranking is the rule's answer.
type Ranking struct {
	// Fit is how the options were compared.
	Fit string `json:"fit"`
	// Picked is true when Options[0] is the one to take; false when every
	// option is left out.
	Picked bool `json:"picked"`
	// Options are all pairs: the pick, then what would come after it, then
	// those left out.
	Options []Option `json:"options"`
	// BackAt is, without a pick, the earliest time a left-out option can be
	// used again, when one is known.
	BackAt *time.Time `json:"back_at,omitempty"`
}

// Rank orders pairs, which come in the plan's order of workers and, within a
// worker, the host's order of accounts. With FitAny all are compared; else
// the first worker with an option left is taken and only its accounts are.
func Rank(pairs []Pair, fit string, set Settings, now time.Time) Ranking {
	r := Ranking{Fit: FitOrdered, Options: make([]Option, 0, len(pairs))}
	if fit == FitAny {
		r.Fit = FitAny
	}
	workers := map[string]int{}
	for i, p := range pairs {
		if _, ok := workers[p.Binding]; !ok {
			workers[p.Binding] = len(workers)
		}
		o := judge(p, set, now)
		o.order = i
		if r.Fit == FitOrdered {
			o.rank = workers[p.Binding]
		}
		r.Options = append(r.Options, o)
	}
	sort.SliceStable(r.Options, func(i, j int) bool {
		a, b := r.Options[i], r.Options[j]
		if (a.Excluded == "") != (b.Excluded == "") {
			return a.Excluded == ""
		}
		if a.Excluded != "" {
			return a.order < b.order
		}
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if (a.Score == nil) != (b.Score == nil) {
			return a.Score != nil // what is not known comes after what is
		}
		if a.score != b.score {
			return a.score > b.score
		}
		return a.order < b.order
	})
	if len(r.Options) == 0 {
		return r
	}
	if r.Options[0].Excluded != "" {
		for _, o := range r.Options {
			if o.backAt != nil && (r.BackAt == nil || o.backAt.Before(*r.BackAt)) {
				r.BackAt = o.backAt
			}
		}
		return r
	}
	r.Picked = true
	// Close to the best score, the plan's order decides: the pick must not
	// change with every small move of the numbers.
	best, pick := r.Options[0], 0
	for i, o := range r.Options {
		if o.Excluded == "" && o.rank == best.rank && o.Score != nil && o.score >= best.score*(1-set.SwitchMargin) && o.order < r.Options[pick].order {
			pick = i
		}
	}
	if pick > 0 {
		o := r.Options[pick]
		r.Options = slices.Insert(slices.Delete(r.Options, pick, pick+1), 0, o)
	}
	return r
}

// judge scores one pair or says why it is left out.
func judge(p Pair, set Settings, now time.Time) Option {
	o := Option{Binding: p.Binding, Account: p.Account, Key: p.Key, Excluded: p.Excluded, backAt: p.BackAt}
	if p.State == nil {
		return o
	}
	at := p.State.ReadAt.UTC()
	o.ReadAt = &at
	if set.StaleAfter > 0 && now.Sub(p.State.ReadAt) > set.StaleAfter {
		return o
	}
	o.known = true
	show := func(w Window, left float64) {
		left = math.Round(left*1e4) / 1e4
		o.Window, o.Minutes, o.Remaining, o.ResetsAt = w.ID, w.Minutes, &left, nil
		if w.ResetsAt != nil && w.ResetsAt.After(now) {
			t := w.ResetsAt.UTC()
			o.ResetsAt = &t
		}
	}
	short, long := false, false
	var blockedUntil *time.Time
	untilKnown := true
	for _, w := range p.State.Windows {
		if w.Minutes <= 0 || math.IsNaN(w.Remaining) {
			continue
		}
		left, share := min(max(w.Remaining, 0), 1), 1.0
		switch {
		case w.ResetsAt == nil: // not started: all its time is ahead
		case !w.ResetsAt.After(now): // it started over after the reading
			left = 1
		default:
			share = min(max(w.ResetsAt.Sub(now).Minutes()/float64(w.Minutes), minTimeShare), 1)
		}
		isLong := w.Minutes > longWindow
		reserve := set.ShortReserve
		if isLong {
			reserve = set.WeeklyReserve
		}
		if !p.State.ExtraUsage {
			reserve *= share
		}
		if left <= reserve {
			short, long = short || !isLong, long || isLong
			switch {
			case w.ResetsAt == nil:
				untilKnown = false
				if blockedUntil == nil {
					show(w, left)
				}
			case blockedUntil == nil || w.ResetsAt.After(*blockedUntil):
				t := w.ResetsAt.UTC()
				blockedUntil = &t
				show(w, left)
			}
			continue
		}
		if s := left / share; isLong && !short && !long && (o.Score == nil || s < o.score) {
			o.score = s
			shown := math.Round(s*100) / 100
			o.Score = &shown
			show(w, left)
		}
	}
	if !short && !long {
		return o
	}
	o.Score, o.score = nil, 0
	if o.Excluded != "" {
		return o // the host's reason stands
	}
	o.Excluded = ExcludedLongReserve
	if short {
		o.Excluded = ExcludedShortReserve
	}
	if untilKnown {
		o.backAt = blockedUntil
	}
	return o
}

// How much is left for a worker, in one word (Supply).
const (
	SupplyPlenty  = "plenty"
	SupplyNormal  = "normal"
	SupplyLow     = "low"
	SupplyUnknown = "unknown"
)

// Supply says in one word how much is left for one worker over the accounts
// it can run on: plenty when some of it would be lost at the reset, low when
// no account can take work now, unknown when nothing recent was read. readAt
// is when that was read, nil when it was not. It is for a reader that must
// not go by the numbers (the planning agent).
func Supply(pairs []Pair, set Settings, now time.Time) (word string, readAt *time.Time) {
	word = SupplyUnknown
	rank := map[string]int{SupplyLow: 1, SupplyUnknown: 2, SupplyNormal: 3, SupplyPlenty: 4}
	best := 0
	for _, p := range pairs {
		o := judge(p, set, now)
		w := SupplyUnknown
		switch {
		case o.Excluded != "":
			w = SupplyLow
		case o.Score != nil && o.score >= 1:
			w = SupplyPlenty
		case o.known:
			w = SupplyNormal
		}
		if rank[w] > best {
			best, word, readAt = rank[w], w, nil
			if o.known {
				readAt = o.ReadAt
			}
		}
	}
	return word, readAt
}
