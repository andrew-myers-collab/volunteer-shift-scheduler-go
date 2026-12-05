// Package sched reads shifts, people, and availability, makes a fair
// schedule, explains each gap, and checks schedules made by hand.
package sched

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	weekdays = [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	months   = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

	timeRE  = regexp.MustCompile(`^(\d{2}):(\d{2})$`)
	dateRE  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	seatsRE = regexp.MustCompile(`^\d+$`)
	hoursRE = regexp.MustCompile(`^\d+(\.\d+)?$`)
)

// Issue is one input or rule finding.
type Issue struct {
	Code     string
	Severity string // "error" or "warning"
	Message  string
}

func (i Issue) String() string { return i.Code + " " + i.Severity + ": " + i.Message }

// InputError stops a run. It holds the error issues.
type InputError struct{ Issues []Issue }

func (e *InputError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		parts[i] = is.String()
	}
	return strings.Join(parts, "; ")
}

func inputErr(code, msg string) *InputError {
	return &InputError{[]Issue{{code, "error", msg}}}
}

// Shift is one row of shifts.csv: one role in one shift.
type Shift struct {
	ID    string
	Date  string
	Start int // minutes after midnight
	End   int
	Role  string
	Seats int
	Day   int // proleptic Gregorian ordinal, 0001-01-01 = 1
}

// Minutes is the length of the shift.
func (s *Shift) Minutes() int { return s.End - s.Start }

// Label is the human date and time, for example "Sat Jul 04, 09:00-13:00".
func (s *Shift) Label() string {
	t, _ := time.Parse("2006-01-02", s.Date)
	return fmt.Sprintf("%s %s %02d, %s-%s", weekdays[t.Weekday()], months[t.Month()-1],
		t.Day(), fmtTime(s.Start), fmtTime(s.End))
}

// compareShift orders shifts by date, start, shift ID, then role.
func compareShift(a, b *Shift) int {
	return cmp.Or(strings.Compare(a.Date, b.Date), cmp.Compare(a.Start, b.Start),
		strings.Compare(a.ID, b.ID), strings.Compare(a.Role, b.Role))
}

// overlap is true when two shifts share time on one date. Touching ends do not count.
func overlap(a, b *Shift) bool {
	return a.Day == b.Day && a.Start < b.End && b.Start < a.End
}

// Person is one row of people.csv.
type Person struct {
	ID        string
	Name      string
	Roles     map[string]bool
	MaxHours  *big.Rat
	Preferred string
}

// capMinutes is the hour cap in minutes, as an exact fraction.
func (p *Person) capMinutes() *big.Rat {
	return new(big.Rat).Mul(p.MaxHours, big.NewRat(60, 1))
}

// Row is one schedule row. A gap row has an empty PersonID and Name.
type Row struct {
	ShiftID  string `json:"shift_id"`
	Date     string `json:"date"`
	Start    string `json:"start"`
	End      string `json:"end"`
	Role     string `json:"role"`
	Seat     int    `json:"seat"`
	PersonID string `json:"person_id"`
	Name     string `json:"name"`
}

// Inputs holds the three input files after the checks.
type Inputs struct {
	Shifts []*Shift
	People map[string]*Person
	Avail  map[string]map[string]bool // person ID -> shift IDs
	Issues []Issue                    // warnings only
}

func fmtTime(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// parseTime reads HH:MM. It returns -1 for a bad value.
func parseTime(s string) int {
	m := timeRE.FindStringSubmatch(s)
	if m == nil {
		return -1
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return -1
	}
	return h*60 + mi
}

// parseDate reads YYYY-MM-DD and returns the day ordinal, or 0 for a bad date.
func parseDate(s string) int {
	if !dateRE.MatchString(s) {
		return 0
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil || t.Year() < 1 {
		return 0
	}
	return int(t.Unix()/86400) + 719163 // 719163 = ordinal of 1970-01-01
}

type csvRow struct {
	line int
	vals map[string]string
}

// readCSV gives the data rows with trimmed values. Rows with only empty values are skipped.
func readCSV(text string, required []string, name string) ([]csvRow, error) {
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil && err != io.EOF {
		return nil, inputErr("INPUT", fmt.Sprintf("%s: %v", name, err))
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	var missing []string
	for _, c := range required {
		if !slices.Contains(header, c) {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return nil, inputErr("INPUT", fmt.Sprintf("%s: missing column %s", name, strings.Join(missing, ", ")))
	}
	var out []csvRow
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, inputErr("INPUT", fmt.Sprintf("%s: %v", name, err))
		}
		vals := make(map[string]string, len(header))
		for _, h := range header {
			vals[h] = ""
		}
		filled := false
		for i, h := range header {
			if i < len(rec) {
				vals[h] = strings.TrimSpace(rec[i])
			}
		}
		for _, v := range vals {
			filled = filled || v != ""
		}
		if filled {
			line, _ := r.FieldPos(len(rec) - 1)
			out = append(out, csvRow{line, vals})
		}
	}
	return out, nil
}

func loadShifts(text string, issues *[]Issue) ([]*Shift, error) {
	rows, err := readCSV(text, []string{"shift_id", "date", "start", "end", "role", "seats"}, "shifts.csv")
	if err != nil {
		return nil, err
	}
	var shifts []*Shift
	seen := map[[2]string]bool{}
	for _, row := range rows {
		r := row.vals
		where := fmt.Sprintf("shifts.csv line %d", row.line)
		add := func(code, msg string) { *issues = append(*issues, Issue{code, "error", where + ": " + msg}) }
		if r["shift_id"] == "" || r["role"] == "" {
			add("INPUT", "shift_id and role are required")
			continue
		}
		ok := true
		day := parseDate(r["date"])
		if day == 0 {
			add("SCH001", fmt.Sprintf("bad date '%s'", r["date"]))
			ok = false
		}
		start, end := parseTime(r["start"]), parseTime(r["end"])
		if start < 0 || end < 0 {
			add("SCH001", fmt.Sprintf("bad time '%s'-'%s' (use HH:MM)", r["start"], r["end"]))
			ok = false
		} else if end <= start {
			add("SCH001", "shift crosses midnight or ends before it starts")
			ok = false
		}
		seats, aerr := strconv.Atoi(r["seats"])
		if !seatsRE.MatchString(r["seats"]) || aerr != nil || seats < 1 {
			add("SCH004", fmt.Sprintf("seats '%s' is not a positive integer", r["seats"]))
			ok = false
		}
		key := [2]string{r["shift_id"], r["role"]}
		if seen[key] {
			add("SCH003", fmt.Sprintf("duplicate row for shift %s, role %s", key[0], key[1]))
			ok = false
		}
		seen[key] = true
		if ok {
			shifts = append(shifts, &Shift{r["shift_id"], r["date"], start, end, r["role"], seats, day})
		}
	}
	return shifts, nil
}

func loadPeople(text string, issues *[]Issue) (map[string]*Person, error) {
	rows, err := readCSV(text, []string{"person_id", "name", "roles", "max_hours", "preferred_role"}, "people.csv")
	if err != nil {
		return nil, err
	}
	people := map[string]*Person{}
	for _, row := range rows {
		r := row.vals
		where := fmt.Sprintf("people.csv line %d", row.line)
		pid := r["person_id"]
		switch {
		case pid == "":
			*issues = append(*issues, Issue{"INPUT", "error", where + ": person_id is required"})
		case people[pid] != nil:
			*issues = append(*issues, Issue{"INPUT", "error", where + ": duplicate person_id " + pid})
		case !hoursRE.MatchString(r["max_hours"]):
			*issues = append(*issues, Issue{"INPUT", "error",
				fmt.Sprintf("%s: max_hours '%s' is not a number", where, r["max_hours"])})
		default:
			roles := map[string]bool{}
			for _, x := range strings.Split(r["roles"], "|") {
				if x = strings.TrimSpace(x); x != "" {
					roles[x] = true
				}
			}
			hours, _ := new(big.Rat).SetString(r["max_hours"])
			name := cmp.Or(r["name"], pid)
			people[pid] = &Person{pid, name, roles, hours, r["preferred_role"]}
		}
	}
	return people, nil
}

func loadAvailability(text string, people map[string]*Person, shifts []*Shift, issues *[]Issue) (map[string]map[string]bool, error) {
	rows, err := readCSV(text, []string{"person_id", "shift_id"}, "availability.csv")
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, s := range shifts {
		known[s.ID] = true
	}
	avail := map[string]map[string]bool{}
	for pid := range people {
		avail[pid] = map[string]bool{}
	}
	for _, row := range rows {
		pid, sid := row.vals["person_id"], row.vals["shift_id"]
		if people[pid] == nil || !known[sid] {
			*issues = append(*issues, Issue{"SCH005", "warning", fmt.Sprintf(
				"availability.csv line %d: unknown person '%s' or shift '%s'; the row is skipped", row.line, pid, sid)})
			continue
		}
		avail[pid][sid] = true
	}
	return avail, nil
}

// LoadInputs reads the three files from text. It returns an *InputError when an error remains.
func LoadInputs(shiftsText, peopleText, availText string) (*Inputs, error) {
	var issues []Issue
	shifts, err := loadShifts(shiftsText, &issues)
	if err != nil {
		return nil, err
	}
	people, err := loadPeople(peopleText, &issues)
	if err != nil {
		return nil, err
	}
	avail, err := loadAvailability(availText, people, shifts, &issues)
	if err != nil {
		return nil, err
	}
	held := map[string]bool{}
	for _, p := range people {
		for r := range p.Roles {
			held[r] = true
		}
	}
	var unheld []string
	for _, s := range shifts {
		if !held[s.Role] && !slices.Contains(unheld, s.Role) {
			unheld = append(unheld, s.Role)
		}
	}
	slices.Sort(unheld)
	for _, role := range unheld {
		issues = append(issues, Issue{"SCH002", "warning", fmt.Sprintf("no person has the role '%s'", role)})
	}
	var errs []Issue
	for _, is := range issues {
		if is.Severity == "error" {
			errs = append(errs, is)
		}
	}
	if len(errs) > 0 {
		return nil, &InputError{errs}
	}
	slices.SortStableFunc(shifts, compareShift)
	return &Inputs{shifts, people, avail, issues}, nil
}
