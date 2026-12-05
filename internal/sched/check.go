package sched

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
)

// CheckResult is the outcome of a check of a schedule made by hand.
type CheckResult struct {
	Problems []Issue
	Filled   int
	Unfilled int
}

// CheckSchedule tests a schedule CSV against rules SCH010 to SCH015.
func CheckSchedule(text string, in *Inputs) (*CheckResult, error) {
	rows, err := readCSV(text, []string{"shift_id", "role", "seat", "person_id"}, "schedule")
	if err != nil {
		return nil, err
	}
	byKey := map[[2]string]*Shift{}
	for _, s := range in.Shifts {
		byKey[[2]string{s.ID, s.Role}] = s
	}
	res := &CheckResult{Problems: []Issue{}}
	bad := func(code string, line int, msg string) {
		res.Problems = append(res.Problems, Issue{code, "error", fmt.Sprintf("schedule line %d: %s", line, msg)})
	}
	type entry struct {
		st   seat
		pid  string
		line int
	}
	var entries []entry
	used := map[seatKey]bool{}
	for _, row := range rows {
		r := row.vals
		pid := r["person_id"]
		if pid == "" {
			continue // a gap row
		}
		s := byKey[[2]string{r["shift_id"], r["role"]}]
		num, numErr := strconv.Atoi(r["seat"])
		if numErr != nil || !seatsRE.MatchString(r["seat"]) {
			num = 0
		}
		switch {
		case s == nil:
			bad("SCH015", row.line, fmt.Sprintf("unknown shift or role %s/%s", r["shift_id"], r["role"]))
		case num < 1 || num > s.Seats:
			bad("SCH015", row.line, fmt.Sprintf("seat '%s' does not exist in %s/%s", r["seat"], s.ID, s.Role))
		case used[seat{s, num}.key()]:
			bad("SCH015", row.line, fmt.Sprintf("seat %s of %s/%s is used twice", r["seat"], s.ID, s.Role))
		case in.People[pid] == nil:
			bad("SCH015", row.line, "unknown person "+pid)
		default:
			used[seat{s, num}.key()] = true
			entries = append(entries, entry{seat{s, num}, pid, row.line})
		}
	}
	slices.SortStableFunc(entries, func(a, b entry) int { return compareSeat(a.st, b.st) })

	held := map[string][]*Shift{}
	minutes := map[string]int{}
	for _, e := range entries {
		s, person := e.st.shift, in.People[e.pid]
		who := fmt.Sprintf("%s (%s)", person.Name, e.pid)
		where := fmt.Sprintf("%s %s, %s", s.ID, s.Label(), s.Role)
		if !in.Avail[e.pid][s.ID] {
			bad("SCH010", e.line, fmt.Sprintf("%s is not available for %s", who, where))
		}
		if !person.Roles[s.Role] {
			bad("SCH011", e.line, fmt.Sprintf("%s cannot do the role %s", who, s.Role))
		}
		same := slices.ContainsFunc(held[e.pid], func(h *Shift) bool { return h.ID == s.ID })
		if same {
			bad("SCH014", e.line, fmt.Sprintf("%s is in shift %s more than once", who, s.ID))
		} else if slices.ContainsFunc(held[e.pid], func(h *Shift) bool { return overlap(h, s) }) {
			bad("SCH012", e.line, fmt.Sprintf("%s has another shift that overlaps %s", who, where))
		}
		held[e.pid] = append(held[e.pid], s)
		minutes[e.pid] += s.Minutes()
		if big.NewRat(int64(minutes[e.pid]), 1).Cmp(person.capMinutes()) > 0 {
			hours, _ := person.MaxHours.Float64()
			bad("SCH013", e.line, fmt.Sprintf("%s is over the cap of %.1f hours", who, hours))
		}
	}
	total := 0
	for _, s := range in.Shifts {
		total += s.Seats
	}
	res.Filled, res.Unfilled = len(used), total-len(used)
	return res, nil
}
