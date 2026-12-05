package sched

import (
	"math"
	"math/big"
	"slices"
	"strings"
	"testing"
)

const d1 = "2026-07-01"

const (
	shiftHead  = "shift_id,date,start,end,role,seats\n"
	onePerson  = "person_id,name,roles,max_hours,preferred_role\nP1,A,x,8,\n"
	noAvail    = "person_id,shift_id\n"
	peopleHead = "person_id,name,roles,max_hours,preferred_role\n"
)

func TestInputCodes(t *testing.T) {
	tests := []struct {
		name, shifts, people, want string
	}{
		{"SCH001 short hour", shiftHead + "S1,2026-07-01,9:00,13:00,x,1\n", onePerson, "SCH001"},
		{"SCH001 crosses midnight", shiftHead + "S1,2026-07-01,22:00,02:00,x,1\n", onePerson, "SCH001"},
		{"SCH001 hour 24", shiftHead + "S1,2026-07-01,09:00,24:00,x,1\n", onePerson, "SCH001"},
		{"SCH001 bad date", shiftHead + "S1,2026-02-30,09:00,13:00,x,1\n", onePerson, "SCH001"},
		{"SCH003 duplicate", shiftHead + "S1,2026-07-01,09:00,13:00,x,1\nS1,2026-07-01,09:00,13:00,x,2\n", onePerson, "SCH003"},
		{"SCH004 zero", shiftHead + "S1,2026-07-01,09:00,13:00,x,0\n", onePerson, "SCH004"},
		{"SCH004 negative", shiftHead + "S1,2026-07-01,09:00,13:00,x,-1\n", onePerson, "SCH004"},
		{"SCH004 text", shiftHead + "S1,2026-07-01,09:00,13:00,x,abc\n", onePerson, "SCH004"},
		{"SCH004 decimal", shiftHead + "S1,2026-07-01,09:00,13:00,x,2.5\n", onePerson, "SCH004"},
		{"SCH004 empty", shiftHead + "S1,2026-07-01,09:00,13:00,x,\n", onePerson, "SCH004"},
		{"INPUT missing column", "shift_id,date,start,end,role\n", onePerson, "INPUT"},
		{"INPUT bad max_hours", shiftHead, peopleHead + "P1,A,x,eight,\n", "INPUT"},
		{"INPUT duplicate person", shiftHead, peopleHead + "P1,A,x,8,\nP1,B,x,8,\n", "INPUT"},
		{"INPUT empty shifts file", "", onePerson, "INPUT"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := codesOf(tc.shifts, tc.people, noAvail); !slices.Contains(got, tc.want) {
				t.Errorf("codes %v, want %s", got, tc.want)
			}
		})
	}
}

func TestInputClean(t *testing.T) {
	got := codesOf(shiftHead+"S1,2026-07-01,09:00,13:00,x,2\n", onePerson, noAvail)
	if len(got) != 0 {
		t.Errorf("clean input gave %v", got)
	}
}

func TestSCH002IsAWarning(t *testing.T) {
	in := build(t, []shiftRow{sh("S1", d1, "09:00", "13:00", "zzz")}, []personRow{pr("P1")}, nil)
	if len(in.Issues) != 1 || in.Issues[0].Code != "SCH002" || in.Issues[0].Severity != "warning" {
		t.Errorf("issues %v", in.Issues)
	}
}

func TestSCH005RowIsSkipped(t *testing.T) {
	in := build(t, []shiftRow{sh("S1", d1, "09:00", "13:00", "x")}, []personRow{pr("P1")},
		[][2]string{{"P1", "S1"}, {"P1", "NOPE"}, {"PX", "S1"}})
	if len(in.Avail["P1"]) != 1 || !in.Avail["P1"]["S1"] {
		t.Errorf("avail %v", in.Avail["P1"])
	}
	n := 0
	for _, is := range in.Issues {
		if is.Code == "SCH005" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("SCH005 count %d, want 2", n)
	}
}

func TestCSVQuotingAndRoles(t *testing.T) {
	people := peopleHead + "P1,\"Doe, Jane\",sorter| driver ,7.5,driver\n"
	in, err := LoadInputs(shiftHead+"S1,2026-07-01,09:00,13:00,\"sorter\",2\n", people, noAvail)
	if err != nil {
		t.Fatal(err)
	}
	p := in.People["P1"]
	if p.Name != "Doe, Jane" || !p.Roles["sorter"] || !p.Roles["driver"] || len(p.Roles) != 2 {
		t.Errorf("person %+v", p)
	}
	if p.MaxHours.Cmp(big.NewRat(15, 2)) != 0 {
		t.Errorf("max hours %v", p.MaxHours)
	}
	s := in.Shifts[0]
	if s.Role != "sorter" || s.Seats != 2 || s.Minutes() != 240 {
		t.Errorf("shift %+v", s)
	}
}

func TestEligible(t *testing.T) {
	two := []shiftRow{sh("S1", d1, "09:00", "13:00", "x"), sh("S2", d1, "12:00", "16:00", "x")}
	touch := []shiftRow{sh("S1", d1, "09:00", "13:00", "x"), sh("S2", d1, "13:00", "16:00", "x")}
	nextDay := []shiftRow{sh("S1", d1, "09:00", "13:00", "x"), sh("S2", "2026-07-02", "09:00", "13:00", "x")}
	sameShift := []shiftRow{sh("S1", d1, "09:00", "13:00", "x"), sh("S1", d1, "09:00", "13:00", "y")}
	both := [][2]string{{"P1", "S1"}, {"P1", "S2"}}
	tests := []struct {
		name   string
		shifts []shiftRow
		person personRow
		avail  [][2]string
		give   bool // give the first shift to P1 before the test
		want   bool
	}{
		{"needs availability", two[:1], pr("P1"), nil, false, false},
		{"available", two[:1], pr("P1"), both[:1], false, true},
		{"needs role", two[:1], pr("P1").withRoles("y"), both[:1], false, false},
		{"not twice in one shift", sameShift, pr("P1").withRoles("x|y"), both[:1], true, false},
		{"overlap blocks", two, pr("P1"), both, true, false},
		{"touching ends are fine", touch, pr("P1"), both, true, true},
		{"4 + 4 = 8 is within a cap of 8", nextDay, pr("P1"), both, true, true},
		{"4 + 4 passes a cap of 7.5", nextDay, pr("P1").withCap("7.5"), both, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := build(t, tc.shifts, []personRow{tc.person}, tc.avail)
			p := newPlan(in)
			if tc.give {
				p.give(seat{in.Shifts[0], 1}, "P1")
			}
			target := in.Shifts[len(in.Shifts)-1]
			if got := p.eligible("P1", target); got != tc.want {
				t.Errorf("eligible = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestScarceSeatIsFilledFirst(t *testing.T) {
	in := build(t, []shiftRow{sh("A", d1, "09:00", "13:00", "x"), sh("B", "2026-07-02", "09:00", "13:00", "x")},
		[]personRow{pr("P1"), pr("P2")}, [][2]string{{"P1", "A"}, {"P2", "A"}, {"P1", "B"}})
	r := Run(in, 0)
	o := owners(r)
	if o["A/x/1"] != "P2" || o["B/x/1"] != "P1" || len(r.Gaps) != 0 {
		t.Errorf("owners %v gaps %d", o, len(r.Gaps))
	}
}

func TestPickKeyTieBreaks(t *testing.T) {
	three := []shiftRow{sh("S1", d1, "09:00", "13:00", "x"), sh("S2", "2026-07-02", "09:00", "13:00", "x"),
		sh("S3", "2026-07-03", "09:00", "13:00", "x")}
	allOf := func(ids ...string) [][2]string {
		var a [][2]string
		for _, id := range ids {
			for _, s := range three {
				a = append(a, [2]string{id, s.id})
			}
		}
		return a
	}
	tests := []struct {
		name   string
		shifts []shiftRow
		people []personRow
		avail  [][2]string
		want   []string // person per row
	}{
		{"load uses the cap", three, []personRow{pr("P1"), pr("P2").withCap("16")}, allOf("P1", "P2"),
			[]string{"P1", "P2", "P2"}},
		{"preferred role first",
			[]shiftRow{sh("S1", d1, "09:00", "13:00", "sorter")},
			[]personRow{pr("P1").withRoles("sorter|driver").withPref("driver"),
				pr("P2").withRoles("sorter|driver").withPref("sorter")},
			[][2]string{{"P1", "S1"}, {"P2", "S1"}}, []string{"P2"}},
		{"idle longest", three, []personRow{pr("P1").withCap("16"), pr("P2").withCap("16")},
			[][2]string{{"P2", "S1"}, {"P1", "S2"}, {"P1", "S3"}, {"P2", "S3"}}, []string{"P2", "P1", "P2"}},
		{"person ID last", three[:1], []personRow{pr("P1").withName("Zed"), pr("P2").withName("Amy")},
			[][2]string{{"P1", "S1"}, {"P2", "S1"}}, []string{"P1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := Run(build(t, tc.shifts, tc.people, tc.avail), 0)
			var got []string
			for _, row := range r.Rows {
				got = append(got, row.PersonID)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSwapImprove(t *testing.T) {
	dates := []string{"2026-07-01", "2026-07-02", "2026-07-03", "2026-07-04"}
	var shifts []shiftRow
	for i, id := range []string{"A", "B", "C", "D"} {
		shifts = append(shifts, sh(id, dates[i], "09:00", "13:00", "x"))
	}
	pairAB := [][2]string{{"P1", "A"}, {"P1", "B"}, {"P2", "A"}, {"P2", "B"}}
	tests := []struct {
		name     string
		people   []personRow
		avail    [][2]string
		owners   map[string]string
		max      int
		wantN    int
		wantOwns map[string]string
	}{
		{"lowers the spread", []personRow{pr("P1"), pr("P2")}, pairAB,
			map[string]string{"A": "P1", "B": "P1"}, 200, 1, map[string]string{"A": "P2", "B": "P1"}},
		{"stops when there is no gain", []personRow{pr("P1"), pr("P2")}, pairAB,
			map[string]string{"A": "P1", "B": "P2"}, 200, 0, map[string]string{"A": "P1", "B": "P2"}},
		{"stuck pair moves on", []personRow{pr("P1"), pr("P2"), pr("P3")},
			[][2]string{{"P1", "A"}, {"P1", "B"}, {"P2", "C"}, {"P2", "D"}, {"P3", "C"}},
			map[string]string{"A": "P1", "B": "P1", "C": "P2", "D": "P2"}, 200, 1,
			map[string]string{"A": "P1", "B": "P1", "C": "P3", "D": "P2"}},
		{"max swaps 0 changes nothing", []personRow{pr("P1"), pr("P2")}, pairAB,
			map[string]string{"A": "P1", "B": "P1"}, 0, 0, map[string]string{"A": "P1", "B": "P1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := build(t, shifts, tc.people, tc.avail)
			p := newPlan(in)
			for _, s := range in.Shifts {
				if id, ok := tc.owners[s.ID]; ok {
					p.give(seat{s, 1}, id)
				}
			}
			if n := p.swapImprove(tc.max); n != tc.wantN {
				t.Errorf("moves %d, want %d", n, tc.wantN)
			}
			for sid, want := range tc.wantOwns {
				if got := p.owner[seatKey{sid, "x", 1}]; got != want {
					t.Errorf("%s owner %s, want %s", sid, got, want)
				}
			}
		})
	}
}

func TestGapCodes(t *testing.T) {
	one := []shiftRow{sh("S1", d1, "09:00", "13:00", "x")}
	tests := []struct {
		name   string
		shifts []shiftRow
		people []personRow
		avail  [][2]string
		code   string
		text   string
	}{
		{"GAP001", one, []personRow{pr("P1")}, nil, "GAP001", "no one is available for this shift."},
		{"GAP002", one, []personRow{pr("P1").withRoles("y")}, [][2]string{{"P1", "S1"}}, "GAP002",
			"people are available, but no one can do the role x."},
		{"GAP003", one, []personRow{pr("P1").withCap("2").withName("Pat Low")}, [][2]string{{"P1", "S1"}}, "GAP003",
			"1 person can work as x but would pass the hour cap: Pat Low."},
		{"GAP004", append(slices.Clone(one), sh("S2", d1, "11:00", "15:00", "x")),
			[]personRow{pr("P1").withName("Sam Busy")}, [][2]string{{"P1", "S1"}, {"P1", "S2"}}, "GAP004",
			"Wed Jul 01, 11:00-15:00, x, seat 1: no one is free who can do this role. 1 person can work as x but is busy: Sam Busy."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := Run(build(t, tc.shifts, tc.people, tc.avail), 200)
			if len(r.Gaps) != 1 {
				t.Fatalf("gaps %d, want 1", len(r.Gaps))
			}
			g := r.Gaps[0]
			if g.Code != tc.code || !strings.HasSuffix(g.Sentence(), tc.text) {
				t.Errorf("got %s %q", g.Code, g.Sentence())
			}
		})
	}
}

func TestNoGapWhenFilled(t *testing.T) {
	r := Run(build(t, []shiftRow{sh("S1", d1, "09:00", "13:00", "x")}, []personRow{pr("P1")},
		[][2]string{{"P1", "S1"}}), 200)
	if len(r.Gaps) != 0 || r.Filled() != 1 {
		t.Errorf("gaps %d filled %d", len(r.Gaps), r.Filled())
	}
}

func TestJain(t *testing.T) {
	rats := func(xs ...int64) []*big.Rat {
		var out []*big.Rat
		for _, x := range xs {
			out = append(out, big.NewRat(x, 2))
		}
		return out
	}
	tests := []struct {
		name  string
		loads []*big.Rat
		want  float64
	}{
		{"equal loads give 1", rats(1, 1, 1), 1},
		{"one person does all gives 1/n", rats(2, 0, 0, 0), 0.25},
		{"all zero gives 1", rats(0, 0, 0), 1},
		{"empty gives 1", nil, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Jain(tc.loads); math.Abs(got-tc.want) > 1e-12 {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFAIR001(t *testing.T) {
	in := build(t, []shiftRow{sh("S1", d1, "09:00", "13:00", "x")},
		[]personRow{pr("P1").withCap("0"), pr("P2")}, [][2]string{{"P1", "S1"}, {"P2", "S1"}})
	r := Run(in, 200)
	f := Measure(in.People, r.Minutes, r.Population())
	if !slices.Equal(f.ZeroIDs, []string{"P1"}) {
		t.Errorf("zero ids %v", f.ZeroIDs)
	}
	if !strings.Contains(TextReport("T", r, f, in.Issues, in.People), "FAIR001 Name P1 (P1)") {
		t.Error("FAIR001 line is missing")
	}
}

func TestNoFAIR001WhenEveryoneWorks(t *testing.T) {
	in := build(t, []shiftRow{sh("S1", d1, "09:00", "13:00", "x")}, []personRow{pr("P1")}, [][2]string{{"P1", "S1"}})
	r := Run(in, 200)
	if strings.Contains(TextReport("T", r, Measure(in.People, r.Minutes, r.Population()), nil, in.People), "FAIR001") {
		t.Error("FAIR001 fired")
	}
}

const checkShifts = shiftHead +
	"S1,2026-07-01,09:00,13:00,x,3\nS2,2026-07-01,11:00,15:00,x,1\nS3,2026-07-02,09:00,13:00,y,1\n" +
	"S4,2026-07-03,09:00,13:00,x,2\nS5,2026-07-03,13:00,17:00,x,1\n"
const checkPeople = peopleHead + "P1,Ann,x,4,\nP2,Bob,x|y,20,\nP3,Cy,x,20,\nP4,Di,x,20,\n"
const checkAvail = "person_id,shift_id\nP1,S4\nP1,S5\nP2,S1\nP2,S2\nP3,S4\nP4,S3\nP2,S3\nP3,S1\n"
const schedHead = "shift_id,date,start,end,role,seat,person_id,name\n"

func TestCheckRules(t *testing.T) {
	tests := []struct {
		name, rows, want string
	}{
		{"SCH010 not available", "S1,,,,x,1,P4,\n", "SCH010"},
		{"SCH011 role not allowed", "S3,,,,y,1,P4,\n", "SCH011"},
		{"SCH012 overlap", "S1,,,,x,1,P2,\nS2,,,,x,1,P2,\n", "SCH012"},
		{"SCH013 over cap", "S4,,,,x,1,P1,\nS5,,,,x,1,P1,\n", "SCH013"},
		{"SCH014 twice in a shift", "S1,,,,x,1,P2,\nS1,,,,x,2,P2,\n", "SCH014"},
		{"SCH015 unknown person", "S1,,,,x,1,P99,\n", "SCH015"},
		{"SCH015 seat does not exist", "S1,,,,x,4,P2,\n", "SCH015"},
		{"SCH015 seat used twice", "S1,,,,x,1,P2,\nS1,,,,x,1,P3,\n", "SCH015"},
		{"SCH015 unknown shift", "S9,,,,x,1,P2,\n", "SCH015"},
		{"clean schedule", "S1,,,,x,1,P2,\nS1,,,,x,2,P3,\nS4,,,,x,1,P1,\n", ""},
	}
	in, err := LoadInputs(checkShifts, checkPeople, checkAvail)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CheckSchedule(schedHead+tc.rows, in)
			if err != nil {
				t.Fatal(err)
			}
			var codes []string
			for _, p := range res.Problems {
				codes = append(codes, p.Code)
			}
			switch {
			case tc.want == "" && len(codes) != 0:
				t.Errorf("want no problem, got %v", codes)
			case tc.want != "" && !slices.Equal(codes, []string{tc.want}):
				t.Errorf("got %v, want [%s]", codes, tc.want)
			}
		})
	}
}

func TestPythonFloatFormat(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0.0"}, {18, "18.0"}, {3.5, "3.5"}, {0.9333, "0.9333"}, {1.0 / 3, "0.3333333333333333"},
		{1e-05, "1e-05"}, {1e16, "1e+16"}, {round4(0.72222222), "0.7222"}, {round4(0.99995), "1.0"},
	}
	for _, tc := range tests {
		b, _ := pyFloat(tc.in).MarshalJSON()
		if string(b) != tc.want {
			t.Errorf("%v -> %s, want %s", tc.in, b, tc.want)
		}
	}
}

func TestDeterministic(t *testing.T) {
	render := func() string {
		f := SampleFiles()
		in, err := LoadInputs(f["shifts.csv"], f["people.csv"], f["availability.csv"])
		if err != nil {
			t.Fatal(err)
		}
		r := Run(in, 200)
		return RowsToCSV(r.Rows) + JSONReport("T", r, Measure(in.People, r.Minutes, r.Population()), in.Issues)
	}
	if render() != render() {
		t.Error("two runs differ")
	}
}

func TestDemoNeverBreaksCapOrDoubleBooks(t *testing.T) {
	f := SampleFiles()
	in, _ := LoadInputs(f["shifts.csv"], f["people.csv"], f["availability.csv"])
	r := Run(in, 200)
	for id, held := range r.plan.slots {
		if big.NewRat(int64(r.Minutes[id]), 1).Cmp(in.People[id].capMinutes()) > 0 {
			t.Errorf("%s passes the cap", id)
		}
		for i, a := range held {
			for _, b := range held[i+1:] {
				if a.shift.ID == b.shift.ID || overlap(a.shift, b.shift) {
					t.Errorf("%s double booked %s %s", id, a.shift.ID, b.shift.ID)
				}
			}
		}
	}
	for _, g := range r.Gaps {
		if g.Code == "GAP005" {
			t.Error("demo gave GAP005")
		}
	}
}

func TestRowsToCSVQuotesOnlyWhenNeeded(t *testing.T) {
	got := RowsToCSV([]Row{{"S1", d1, "09:00", "13:00", "x", 1, "P1", "Doe, \"Jo\""}, {"S1", d1, "09:00", "13:00", "x", 2, "", ""}})
	want := "shift_id,date,start,end,role,seat,person_id,name\n" +
		"S1,2026-07-01,09:00,13:00,x,1,P1,\"Doe, \"\"Jo\"\"\"\n" +
		"S1,2026-07-01,09:00,13:00,x,2,,\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestGapSentencePlural(t *testing.T) {
	s := &Shift{ID: "S1", Date: "2026-07-04", Start: 540, End: 780, Role: "driver", Seats: 1}
	g := Gap{Shift: s, Num: 2, Code: "GAP004", Busy: []string{"Volunteer 01", "Volunteer 02"}}
	want := "Sat Jul 04, 09:00-13:00, driver, seat 2: no one is free who can do this role. " +
		"2 people can work as driver but are busy: Volunteer 01, Volunteer 02."
	if got := g.Sentence(); got != want {
		t.Errorf("got %q", got)
	}
}
