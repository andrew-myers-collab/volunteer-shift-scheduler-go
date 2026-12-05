package sched

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

var csvHeader = []string{"shift_id", "date", "start", "end", "role", "seat", "person_id", "name"}

// csvField quotes a value only when it holds a comma, a quote, or a line break.
func csvField(v string) string {
	if strings.ContainsAny(v, ",\"\r\n") {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

// RowsToCSV writes the schedule CSV with LF line ends.
func RowsToCSV(rows []Row) string {
	var b strings.Builder
	b.WriteString(strings.Join(csvHeader, ",") + "\n")
	for _, r := range rows {
		f := []string{r.ShiftID, r.Date, r.Start, r.End, r.Role, strconv.Itoa(r.Seat), r.PersonID, r.Name}
		for i := range f {
			f[i] = csvField(f[i])
		}
		b.WriteString(strings.Join(f, ",") + "\n")
	}
	return b.String()
}

// FairnessLine is the one-line hours and score summary.
func FairnessLine(f Fairness) string {
	return fmt.Sprintf("Hours per person: min %.1f, max %.1f. Fairness score %.2f (1.00 = equal).",
		f.MinHours, f.MaxHours, f.Score)
}

// TextReport is the main text report of the assign command.
func TextReport(label string, r *Result, f Fairness, issues []Issue, people map[string]*Person) string {
	lines := []string{
		fmt.Sprintf("%s: %d seats, %d filled, %d gaps.", label, len(r.Rows), r.Filled(), len(r.Gaps)),
		FairnessLine(f),
		fmt.Sprintf("Swap improvement moved %d assignments.", r.Swaps),
	}
	for _, id := range f.ZeroIDs {
		lines = append(lines, fmt.Sprintf("FAIR001 %s (%s) had availability but got no shift.", people[id].Name, id))
	}
	if len(issues) > 0 {
		lines = append(lines, "Input notes:")
		for _, is := range issues {
			lines = append(lines, "  "+is.String())
		}
	}
	if len(r.Gaps) > 0 {
		lines = append(lines, "Gaps:")
	} else {
		lines = append(lines, "No gaps.")
	}
	for _, g := range r.Gaps {
		lines = append(lines, fmt.Sprintf("  %s [%s]", g.Sentence(), g.Code))
	}
	return strings.Join(lines, "\n") + "\n"
}

// pyFloat prints a float the way Python repr does (18.0, 0.9333, 1e-05).
type pyFloat float64

func (f pyFloat) MarshalJSON() ([]byte, error) {
	x := float64(f)
	a := math.Abs(x)
	switch {
	case a != 0 && (a < 1e-4 || a >= 1e16):
		s := strconv.FormatFloat(x, 'e', -1, 64)
		return []byte(s), nil
	case x == math.Trunc(x):
		return []byte(strconv.FormatFloat(x, 'f', 1, 64)), nil
	default:
		return []byte(strconv.FormatFloat(x, 'f', -1, 64)), nil
	}
}

// round4 rounds to 4 decimals like Python round(x, 4).
func round4(x float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 4, 64), 64)
	return v
}

type jsonGap struct {
	ShiftID string `json:"shift_id"`
	Date    string `json:"date"`
	Role    string `json:"role"`
	Seat    int    `json:"seat"`
	Code    string `json:"code"`
	Text    string `json:"text"`
}

type jsonFairness struct {
	Score    pyFloat  `json:"score"`
	MinHours pyFloat  `json:"min_hours"`
	MaxHours pyFloat  `json:"max_hours"`
	Zero     []string `json:"zero_shift_people"`
}

type jsonReport struct {
	Label    string       `json:"label"`
	Seats    int          `json:"seats"`
	Filled   int          `json:"filled"`
	Gaps     []jsonGap    `json:"gaps"`
	Fairness jsonFairness `json:"fairness"`
	Swaps    int          `json:"swaps"`
	Issues   []string     `json:"issues"`
	Schedule []Row        `json:"schedule"`
}

// JSONReport is the JSON report: the same keys, order, and 2-space indent as the original.
func JSONReport(label string, r *Result, f Fairness, issues []Issue) string {
	rep := jsonReport{
		Label: label, Seats: len(r.Rows), Filled: r.Filled(), Gaps: []jsonGap{},
		Fairness: jsonFairness{pyFloat(round4(f.Score)), pyFloat(f.MinHours), pyFloat(f.MaxHours), f.ZeroIDs},
		Swaps:    r.Swaps, Issues: []string{}, Schedule: r.Rows,
	}
	for _, g := range r.Gaps {
		rep.Gaps = append(rep.Gaps, jsonGap{g.Shift.ID, g.Shift.Date, g.Shift.Role, g.Num, g.Code, g.Sentence()})
	}
	for _, is := range issues {
		rep.Issues = append(rep.Issues, is.String())
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		panic(err) // the report holds only strings, ints, and finite floats
	}
	return asciiOnly(buf.String())
}

// asciiOnly escapes each non-ASCII rune as \uXXXX, the same as Python ensure_ascii.
// Non-ASCII runes occur only inside JSON strings, so this is safe on the whole text.
func asciiOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 0x80 {
			b.WriteRune(r)
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&b, `\u%04x`, u)
		}
	}
	return b.String()
}
