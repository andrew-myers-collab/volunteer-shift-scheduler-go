package sched

import (
	"fmt"
	"strings"
)

// Gap is one empty seat with its reason code.
type Gap struct {
	Shift  *Shift
	Num    int
	Code   string   // GAP001 to GAP005
	Capped []string // names of qualified people who would pass the cap
	Busy   []string // names of qualified people who are busy
}

// classify finds the reason for an empty seat. The first code that fits wins.
func (p *plan) classify(s *Shift, num int) Gap {
	g := Gap{Shift: s, Num: num}
	var avail, qualified []string
	for _, id := range p.ids {
		if p.in.Avail[id][s.ID] {
			avail = append(avail, id)
			if p.in.People[id].Roles[s.Role] {
				qualified = append(qualified, id)
			}
		}
	}
	switch {
	case len(avail) == 0:
		g.Code = "GAP001"
		return g
	case len(qualified) == 0:
		g.Code = "GAP002"
		return g
	}
	busyCount := 0
	for _, id := range qualified {
		name := p.in.People[id].Name
		if p.capped(id, s) {
			g.Capped = append(g.Capped, name)
		} else if p.busy(id, s) {
			g.Busy = append(g.Busy, name)
			busyCount++
		}
	}
	switch {
	case len(g.Capped) > 0:
		g.Code = "GAP003"
	case busyCount > 0 && busyCount == len(qualified):
		g.Code = "GAP004"
	default:
		g.Code = "GAP005"
	}
	return g
}

func countPeople(n int) string {
	if n == 1 {
		return "1 person"
	}
	return fmt.Sprintf("%d people", n)
}

// Sentence is one plain sentence for the coordinator.
func (g Gap) Sentence() string {
	s := g.Shift
	head := fmt.Sprintf("%s, %s, seat %d: ", s.Label(), s.Role, g.Num)
	switch g.Code {
	case "GAP001":
		return head + "no one is available for this shift."
	case "GAP002":
		return head + fmt.Sprintf("people are available, but no one can do the role %s.", s.Role)
	}
	var b strings.Builder
	b.WriteString(head + "no one is free who can do this role.")
	if len(g.Capped) > 0 {
		fmt.Fprintf(&b, " %s can work as %s but would pass the hour cap: %s.",
			countPeople(len(g.Capped)), s.Role, strings.Join(g.Capped, ", "))
	}
	if len(g.Busy) > 0 {
		verb := "are"
		if len(g.Busy) == 1 {
			verb = "is"
		}
		fmt.Fprintf(&b, " %s can work as %s but %s busy: %s.",
			countPeople(len(g.Busy)), s.Role, verb, strings.Join(g.Busy, ", "))
	}
	return b.String()
}
