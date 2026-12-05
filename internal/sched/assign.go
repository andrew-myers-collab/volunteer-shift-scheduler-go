package sched

import (
	"cmp"
	"math/big"
	"slices"
	"strings"
)

// seat is one place to fill in one shift row.
type seat struct {
	shift *Shift
	num   int
}

type seatKey struct {
	id, role string
	num      int
}

func (s seat) key() seatKey { return seatKey{s.shift.ID, s.shift.Role, s.num} }

func compareSeat(a, b seat) int {
	return cmp.Or(compareShift(a.shift, b.shift), cmp.Compare(a.num, b.num))
}

// plan is the working state: who holds which seat.
type plan struct {
	in      *Inputs
	ids     []string // person IDs, sorted
	minutes map[string]int
	slots   map[string][]seat
	owner   map[seatKey]string
}

func newPlan(in *Inputs) *plan {
	p := &plan{in: in, minutes: map[string]int{}, slots: map[string][]seat{}, owner: map[seatKey]string{}}
	for id := range in.People {
		p.ids = append(p.ids, id)
		p.minutes[id] = 0
	}
	slices.Sort(p.ids)
	return p
}

// loadOf is minutes divided by the cap in minutes; 0 when the cap is 0.
func loadOf(minutes int, maxHours *big.Rat) *big.Rat {
	if maxHours.Sign() <= 0 {
		return new(big.Rat)
	}
	capMin := new(big.Rat).Mul(maxHours, big.NewRat(60, 1))
	return new(big.Rat).Quo(big.NewRat(int64(minutes), 1), capMin)
}

func (p *plan) load(pid string) *big.Rat { return loadOf(p.minutes[pid], p.in.People[pid].MaxHours) }

func (p *plan) qualified(pid string, s *Shift) bool {
	return p.in.Avail[pid][s.ID] && p.in.People[pid].Roles[s.Role]
}

// busy is true when the person holds this shift or one that overlaps it.
func (p *plan) busy(pid string, s *Shift) bool {
	for _, held := range p.slots[pid] {
		if held.shift.ID == s.ID || overlap(held.shift, s) {
			return true
		}
	}
	return false
}

func (p *plan) capped(pid string, s *Shift) bool {
	total := big.NewRat(int64(p.minutes[pid]+s.Minutes()), 1)
	return total.Cmp(p.in.People[pid].capMinutes()) > 0
}

// eligible applies rule 2: available, role ok, not busy, within the hour cap.
func (p *plan) eligible(pid string, s *Shift) bool {
	return p.qualified(pid, s) && !p.busy(pid, s) && !p.capped(pid, s)
}

func (p *plan) lastEnd(pid string) int {
	end := -1
	for _, held := range p.slots[pid] {
		end = max(end, held.shift.Day*1440+held.shift.End)
	}
	return end
}

// comparePick applies rule 4: load, preferred role, shift count, idle longest, person ID.
func (p *plan) comparePick(a, b string, s *Shift) int {
	pref := func(id string) int {
		if p.in.People[id].Preferred == s.Role {
			return 0
		}
		return 1
	}
	return cmp.Or(p.load(a).Cmp(p.load(b)), cmp.Compare(pref(a), pref(b)),
		cmp.Compare(len(p.slots[a]), len(p.slots[b])), cmp.Compare(p.lastEnd(a), p.lastEnd(b)),
		strings.Compare(a, b))
}

func (p *plan) give(st seat, pid string) {
	p.owner[st.key()] = pid
	p.slots[pid] = append(p.slots[pid], st)
	p.minutes[pid] += st.shift.Minutes()
}

func (p *plan) takeBack(st seat, pid string) {
	delete(p.owner, st.key())
	p.slots[pid] = slices.DeleteFunc(p.slots[pid], func(x seat) bool { return x.key() == st.key() })
	p.minutes[pid] -= st.shift.Minutes()
}

// choose gives the best eligible person for the seat, or "".
func (p *plan) choose(st seat) string {
	best := ""
	for _, id := range p.ids {
		if p.eligible(id, st.shift) && (best == "" || p.comparePick(id, best, st.shift) < 0) {
			best = id
		}
	}
	return best
}

// swapImprove applies rule 6. It moves seats from the highest load to the
// lowest load and returns the number of moves.
func (p *plan) swapImprove(maxSwaps int) int {
	var pool []string
	for _, id := range p.ids {
		if len(p.in.Avail[id]) > 0 && p.in.People[id].MaxHours.Sign() > 0 {
			pool = append(pool, id)
		}
	}
	byLoad := func(a, b string) int { return cmp.Or(p.load(a).Cmp(p.load(b)), strings.Compare(a, b)) }
	done := 0
	for done < maxSwaps && len(pool) > 1 {
		low := slices.MinFunc(pool, byLoad)
		highs := slices.Clone(pool)
		slices.SortFunc(highs, func(a, b string) int {
			return cmp.Or(p.load(b).Cmp(p.load(a)), strings.Compare(a, b))
		})
		moved := false
		for _, high := range highs {
			if high == low || len(p.slots[high]) == 0 {
				continue
			}
			highLoad, lowCap := p.load(high), p.in.People[low].MaxHours
			spread := new(big.Rat).Sub(highLoad, p.load(low))
			shortest := p.slots[high][0].shift.Minutes()
			for _, h := range p.slots[high] {
				shortest = min(shortest, h.shift.Minutes())
			}
			if spread.Cmp(loadOf(shortest, lowCap)) <= 0 {
				return done // no gain is possible
			}
			held := slices.Clone(p.slots[high])
			slices.SortFunc(held, compareSeat)
			for _, st := range held {
				if !p.eligible(low, st.shift) {
					continue
				}
				newLow := loadOf(p.minutes[low]+st.shift.Minutes(), lowCap)
				newHigh := loadOf(p.minutes[high]-st.shift.Minutes(), p.in.People[high].MaxHours)
				if newLow.Cmp(highLoad) <= 0 && new(big.Rat).Sub(newHigh, newLow).Cmp(spread) < 0 {
					p.takeBack(st, high)
					p.give(st, low)
					moved = true
					break
				}
			}
			if moved {
				break // start a new round
			}
		}
		if !moved {
			break // every high person is stuck
		}
		done++
	}
	return done
}

// Result is the outcome of one assignment run.
type Result struct {
	Rows    []Row
	Gaps    []Gap
	Swaps   int
	Minutes map[string]int
	plan    *plan
}

// Filled counts the rows that have a person.
func (r *Result) Filled() int {
	n := 0
	for _, row := range r.Rows {
		if row.PersonID != "" {
			n++
		}
	}
	return n
}

// Run makes the schedule: scarce seats first, greedy pick, swap improvement, refill.
func Run(in *Inputs, maxSwaps int) *Result {
	p := newPlan(in)
	var seats []seat
	for _, s := range in.Shifts {
		for n := 1; n <= s.Seats; n++ {
			seats = append(seats, seat{s, n})
		}
	}
	scarcity := map[seatKey]int{}
	for _, st := range seats {
		for _, id := range p.ids {
			if p.eligible(id, st.shift) {
				scarcity[st.key()]++
			}
		}
	}
	order := slices.Clone(seats)
	slices.SortStableFunc(order, func(a, b seat) int {
		return cmp.Or(cmp.Compare(scarcity[a.key()], scarcity[b.key()]), compareSeat(a, b))
	})
	fill := func() {
		for _, st := range order {
			if _, taken := p.owner[st.key()]; taken {
				continue
			}
			if id := p.choose(st); id != "" {
				p.give(st, id)
			}
		}
	}
	fill()
	swaps := p.swapImprove(maxSwaps)
	fill() // swaps can free capacity, so try the empty seats again

	byTime := slices.Clone(seats)
	slices.SortStableFunc(byTime, compareSeat)
	res := &Result{Rows: []Row{}, Gaps: []Gap{}, Swaps: swaps, Minutes: p.minutes, plan: p}
	for _, st := range byTime {
		s, pid := st.shift, p.owner[st.key()]
		name := ""
		if pid != "" {
			name = in.People[pid].Name
		} else {
			res.Gaps = append(res.Gaps, p.classify(s, st.num))
		}
		res.Rows = append(res.Rows, Row{s.ID, s.Date, fmtTime(s.Start), fmtTime(s.End), s.Role, st.num, pid, name})
	}
	res.reconcile(seats)
	return res
}

// reconcile checks that seat and hour totals match. A mismatch is a program bug.
func (r *Result) reconcile(seats []seat) {
	if len(r.Rows) != len(seats) || len(r.Rows) != r.Filled()+len(r.Gaps) {
		panic("seat totals do not reconcile")
	}
	filled, held := 0, 0
	for _, st := range seats {
		if _, ok := r.plan.owner[st.key()]; ok {
			filled += st.shift.Minutes()
		}
	}
	for _, m := range r.Minutes {
		held += m
	}
	if filled != held {
		panic("hour totals do not reconcile")
	}
}

// Population gives the people with any availability, in ID order.
func (r *Result) Population() []string {
	var out []string
	for _, id := range r.plan.ids {
		if len(r.plan.in.Avail[id]) > 0 {
			out = append(out, id)
		}
	}
	return out
}
