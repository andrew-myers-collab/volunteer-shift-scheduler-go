package sched

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shiftRow, personRow and avail build small test inputs.
type shiftRow struct {
	id, date, start, end, role string
	seats                      int
}

type personRow struct {
	id, roles string
	cap       string
	pref      string
	name      string
}

func sh(id, date, start, end, role string) shiftRow { return shiftRow{id, date, start, end, role, 1} }

func pr(id string) personRow { return personRow{id: id, roles: "x", cap: "8"} }

func (p personRow) withRoles(r string) personRow { p.roles = r; return p }
func (p personRow) withCap(c string) personRow   { p.cap = c; return p }
func (p personRow) withPref(r string) personRow  { p.pref = r; return p }
func (p personRow) withName(n string) personRow  { p.name = n; return p }

func texts(shifts []shiftRow, people []personRow, avail [][2]string) (string, string, string) {
	var s, p, a strings.Builder
	s.WriteString("shift_id,date,start,end,role,seats\n")
	for _, r := range shifts {
		fmt.Fprintf(&s, "%s,%s,%s,%s,%s,%d\n", r.id, r.date, r.start, r.end, r.role, r.seats)
	}
	p.WriteString("person_id,name,roles,max_hours,preferred_role\n")
	for _, r := range people {
		name := r.name
		if name == "" {
			name = "Name " + r.id
		}
		fmt.Fprintf(&p, "%s,%s,%s,%s,%s\n", r.id, name, r.roles, r.cap, r.pref)
	}
	a.WriteString("person_id,shift_id\n")
	for _, r := range avail {
		fmt.Fprintf(&a, "%s,%s\n", r[0], r[1])
	}
	return s.String(), p.String(), a.String()
}

func build(t *testing.T, shifts []shiftRow, people []personRow, avail [][2]string) *Inputs {
	t.Helper()
	in, err := LoadInputs(texts(shifts, people, avail))
	if err != nil {
		t.Fatalf("LoadInputs: %v", err)
	}
	return in
}

// codesOf gives the issue codes of a load, errors or warnings.
func codesOf(shiftsText, peopleText, availText string) []string {
	var issues []Issue
	in, err := LoadInputs(shiftsText, peopleText, availText)
	if ie, ok := err.(*InputError); ok {
		issues = ie.Issues
	} else if in != nil {
		issues = in.Issues
	}
	var out []string
	for _, is := range issues {
		out = append(out, is.Code)
	}
	return out
}

// owners maps "shift/role/seat" to the person ID.
func owners(r *Result) map[string]string {
	m := map[string]string{}
	for _, row := range r.Rows {
		m[fmt.Sprintf("%s/%s/%d", row.ShiftID, row.Role, row.Seat)] = row.PersonID
	}
	return m
}

// runMain runs the command line and gives the code, stdout and stderr.
func runMain(args ...string) (int, string, string) {
	var out, errw bytes.Buffer
	code := Main(args, &out, &errw)
	return code, out.String(), errw.String()
}

// writeFiles writes name/text pairs into a new temp folder and gives the paths in order.
func writeFiles(t *testing.T, pairs ...string) []string {
	t.Helper()
	dir := t.TempDir()
	var paths []string
	for i := 0; i+1 < len(pairs); i += 2 {
		p := filepath.Join(dir, pairs[i])
		if err := os.WriteFile(p, []byte(pairs[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	return paths
}

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
