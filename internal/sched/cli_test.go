package sched

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	cliShifts = "shift_id,date,start,end,role,seats\nS1,2026-07-01,09:00,13:00,x,1\n"
	cliPeople = "person_id,name,roles,max_hours,preferred_role\nP1,Ann,x,8,\n"
)

func TestExitCodes(t *testing.T) {
	ok := func(t *testing.T) []string {
		return writeFiles(t, "shifts.csv", cliShifts, "people.csv", cliPeople, "avail.csv", "person_id,shift_id\nP1,S1\n")
	}
	tests := []struct {
		name    string
		args    func(t *testing.T) []string
		want    int
		errPart string
	}{
		{"all filled gives 0", func(t *testing.T) []string { return append([]string{"assign"}, ok(t)...) }, 0, ""},
		{"a gap gives 1", func(t *testing.T) []string {
			return append([]string{"assign"}, writeFiles(t, "s.csv", cliShifts, "p.csv", cliPeople, "a.csv", "person_id,shift_id\n")...)
		}, 1, ""},
		{"bad value gives 2", func(t *testing.T) []string {
			return append([]string{"assign"}, writeFiles(t, "s.csv", strings.Replace(cliShifts, "09:00", "9am", 1),
				"p.csv", cliPeople, "a.csv", "person_id,shift_id\n")...)
		}, 2, "SCH001"},
		{"empty file gives 2", func(t *testing.T) []string {
			return append([]string{"assign"}, writeFiles(t, "s.csv", "", "p.csv", cliPeople, "a.csv", "person_id,shift_id\n")...)
		}, 2, "missing column"},
		{"missing file gives 2", func(t *testing.T) []string {
			return []string{"assign", "nope.csv", "nope.csv", "nope.csv"}
		}, 2, "cannot read nope.csv: No such file or directory"},
		{"unknown command gives 2", func(t *testing.T) []string { return []string{"bogus"} }, 2, "invalid command"},
		{"no command gives 2", func(t *testing.T) []string { return nil }, 2, "required"},
		{"negative max swaps gives 2", func(t *testing.T) []string {
			return append(append([]string{"assign"}, ok(t)...), "--max-swaps", "-1")
		}, 2, "0 or more"},
		{"bad format gives 2", func(t *testing.T) []string {
			return append(append([]string{"assign"}, ok(t)...), "--format", "xml")
		}, 2, "invalid choice"},
		{"unknown option gives 2", func(t *testing.T) []string {
			return append(append([]string{"assign"}, ok(t)...), "--colour")
		}, 2, "unrecognized"},
		{"wrong file count gives 2", func(t *testing.T) []string { return []string{"check", "a.csv"} }, 2, "needs 4"},
		{"help gives 0", func(t *testing.T) []string { return []string{"--help"} }, 0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, errText := runMain(tc.args(t)...)
			if code != tc.want {
				t.Errorf("exit %d, want %d (stderr %q)", code, tc.want, errText)
			}
			if !strings.Contains(errText, tc.errPart) {
				t.Errorf("stderr %q does not contain %q", errText, tc.errPart)
			}
		})
	}
}

func TestDemo(t *testing.T) {
	code, out, _ := runMain("demo")
	if code != 0 {
		t.Errorf("demo exit %d, want 0", code)
	}
	if !strings.HasPrefix(out, "Demo Community Pantry: 40 seats, ") || !strings.Contains(out, ": 0 broken.") {
		t.Errorf("demo output:\n%s", out)
	}
	for _, g := range []string{"GAP001", "GAP002", "GAP003", "GAP004"} {
		if !strings.Contains(out, g) {
			t.Errorf("demo has no %s", g)
		}
	}
	if strings.Contains(out, "GAP005") {
		t.Error("demo has GAP005")
	}
}

func TestSampleDataThenAssignCheckFairness(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sample")
	if code, _, _ := runMain("sample-data", "--out", dir); code != 0 {
		t.Fatalf("sample-data exit %d", code)
	}
	files := SampleFiles()
	for _, n := range SampleNames {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || string(b) != files[n] {
			t.Fatalf("%s not written right: %v", n, err)
		}
	}
	shifts, people, avail := filepath.Join(dir, "shifts.csv"), filepath.Join(dir, "people.csv"), filepath.Join(dir, "availability.csv")
	sched := filepath.Join(dir, "out.csv")
	if code, out, _ := runMain("assign", shifts, people, avail, "--out", sched, "--format", "json"); code != 1 ||
		!strings.HasPrefix(out, "{\n  \"label\": \"Schedule\",") {
		t.Errorf("assign exit %d", code)
	}
	code, out, _ := runMain("check", sched, shifts, people, avail)
	if code != 1 || !strings.Contains(out, "0 rule problems") {
		t.Errorf("check exit %d: %s", code, out)
	}
	if code, _, _ := runMain("fairness", sched, people); code != 0 {
		t.Errorf("fairness exit %d", code)
	}
}

func TestFairnessBadRowGives2(t *testing.T) {
	paths := writeFiles(t, "sched.csv", schedHead+"S1,2026-07-01,13:00,09:00,x,1,P1,Ann\n", "people.csv", cliPeople)
	code, _, errText := runMain("fairness", paths[0], paths[1])
	if code != 2 || !strings.Contains(errText, "SCH015 error: schedule line 2: bad person or time") {
		t.Errorf("exit %d stderr %q", code, errText)
	}
}

func TestBOMIsIgnored(t *testing.T) {
	paths := writeFiles(t, "s.csv", "\xef\xbb\xbf"+cliShifts, "p.csv", cliPeople, "a.csv", "person_id,shift_id\nP1,S1\n")
	if code, out, errText := runMain(append([]string{"assign"}, paths...)...); code != 0 {
		t.Errorf("exit %d: %s %s", code, out, errText)
	}
}
