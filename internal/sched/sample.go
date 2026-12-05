package sched

import (
	"fmt"
	"slices"
	"strings"
)

// The synthetic "Demo Community Pantry" month. No random numbers.
type sampleShift struct{ id, date, start, end, role1, role2 string }

type samplePerson struct {
	id, roles string
	cap       int
	pref      string
}

var sampleShifts = []sampleShift{
	{"S01", "2026-07-04", "09:00", "13:00", "sorter", "driver"},
	{"S02", "2026-07-04", "13:00", "17:00", "greeter", "cashier"},
	{"S03", "2026-07-11", "09:00", "13:00", "sorter", "driver"},
	{"S04", "2026-07-11", "13:00", "17:00", "greeter", "cashier"},
	{"S05", "2026-07-18", "09:00", "13:00", "sorter", "driver"},
	{"S06", "2026-07-18", "13:00", "17:00", "greeter", "cashier"},
	{"S07", "2026-07-25", "09:00", "13:00", "sorter", "driver"},
	{"S08", "2026-07-25", "13:00", "17:00", "greeter", "cashier"},
	{"S09", "2026-07-05", "10:00", "14:00", "sorter", "greeter"},
	{"S10", "2026-07-12", "10:00", "14:00", "sorter", "greeter"},
	{"S11", "2026-07-19", "10:00", "14:00", "sorter", "greeter"},
	{"S12", "2026-07-26", "10:00", "14:00", "sorter", "greeter"},
	{"S13", "2026-07-01", "17:00", "20:00", "cashier", "driver"},
	{"S14", "2026-07-08", "17:00", "20:00", "cashier", "driver"},
	{"S15", "2026-07-15", "17:00", "20:00", "cashier", "driver"},
	{"S16", "2026-07-22", "17:00", "20:00", "cashier", "driver"},
	{"S17", "2026-07-29", "17:00", "20:00", "cashier", "driver"},
	{"S18", "2026-07-04", "11:00", "15:00", "sorter", "driver"},     // overlaps S01 and S02 (GAP004)
	{"S19", "2026-07-30", "09:00", "12:00", "greeter", "cashier"},   // no one can attend (GAP001)
	{"S20", "2026-07-31", "14:00", "18:00", "sorter", "translator"}, // no one is a translator (GAP002)
}

var samplePeople = []samplePerson{
	{"V01", "driver|sorter", 16, "driver"},
	{"V02", "driver|cashier", 12, "driver"},
	{"V03", "driver", 4, "driver"}, // cap of 4 hours, the only driver on S05 and S07 (GAP003)
	{"V04", "driver|greeter", 12, "greeter"},
	{"V05", "driver|sorter", 10, "sorter"},
	{"V06", "sorter", 8, "sorter"},
	{"V07", "sorter|greeter", 8, "greeter"},
	{"V08", "sorter", 12, "sorter"},
	{"V09", "sorter|cashier", 8, "cashier"},
	{"V10", "sorter", 8, "sorter"},
	{"V11", "sorter|greeter", 12, "sorter"},
	{"V12", "sorter", 6, "sorter"},
	{"V13", "greeter", 8, "greeter"},
	{"V14", "greeter|cashier", 8, "cashier"},
	{"V15", "greeter", 12, "greeter"},
	{"V16", "greeter|sorter", 6, "greeter"},
	{"V17", "greeter", 8, "greeter"},
	{"V18", "cashier", 8, "cashier"},
	{"V19", "cashier|greeter", 12, "cashier"},
	{"V20", "cashier", 8, "cashier"},
	{"V21", "cashier|sorter", 10, "cashier"},
	{"V22", "cashier", 8, "cashier"},
	{"V23", "cashier|greeter", 8, "greeter"},
	{"V24", "sorter|driver|greeter|cashier", 40, "sorter"}, // fairness stress: cap 40
}

// On these shifts only the listed people may drive.
var onlyDriver = map[string][]string{"S01": {"V02"}, "S18": {"V02"}, "S05": {"V03"}, "S07": {"V03"}}

// sampleAvailable is the fixed availability pattern. i and j count from 1.
func sampleAvailable(i int, p samplePerson, j int, sid string) bool {
	drivers, restricted := onlyDriver[sid]
	switch {
	case sid == "S19":
		return false
	case p.id == "V03":
		return sid == "S05" || sid == "S07"
	case p.id == "V24":
		return !restricted
	case restricted && slices.Contains(strings.Split(p.roles, "|"), "driver"):
		return slices.Contains(drivers, p.id)
	}
	return (i+2*j)%3 != 0
}

// SampleFiles gives the three synthetic input files by file name.
func SampleFiles() map[string]string {
	shifts := []string{"shift_id,date,start,end,role,seats"}
	for _, s := range sampleShifts {
		for _, role := range []string{s.role1, s.role2} {
			shifts = append(shifts, strings.Join([]string{s.id, s.date, s.start, s.end, role, "1"}, ","))
		}
	}
	people := []string{"person_id,name,roles,max_hours,preferred_role"}
	avail := []string{"person_id,shift_id"}
	for i, p := range samplePeople {
		people = append(people, fmt.Sprintf("%s,Volunteer %02d,%s,%d,%s", p.id, i+1, p.roles, p.cap, p.pref))
		for j, s := range sampleShifts {
			if sampleAvailable(i+1, p, j+1, s.id) {
				avail = append(avail, p.id+","+s.id)
			}
		}
	}
	join := func(l []string) string { return strings.Join(l, "\n") + "\n" }
	return map[string]string{"shifts.csv": join(shifts), "people.csv": join(people), "availability.csv": join(avail)}
}

// SampleNames is the write order of the sample files.
var SampleNames = []string{"shifts.csv", "people.csv", "availability.csv"}
