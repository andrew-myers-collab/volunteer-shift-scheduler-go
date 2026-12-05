package sched

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const usage = `usage: shiftsched <command> [options]

commands:
  assign SHIFTS PEOPLE AVAIL [--out FILE.csv] [--format text|csv|json] [--max-swaps N]
  check SCHEDULE SHIFTS PEOPLE AVAIL
  fairness SCHEDULE PEOPLE
  sample-data --out DIR
  demo

exit codes: 0 = every seat filled and no rule broken; 1 = a gap or a broken rule;
2 = usage error or bad input.
`

type command struct {
	positional []string
	options    []string // each option takes one value
	run        func(c *call) int
}

var commands = map[string]command{
	"assign":      {[]string{"shifts", "people", "avail"}, []string{"--out", "--format", "--max-swaps"}, cmdAssign},
	"check":       {[]string{"schedule", "shifts", "people", "avail"}, nil, cmdCheck},
	"fairness":    {[]string{"schedule", "people"}, nil, cmdFairness},
	"sample-data": {nil, []string{"--out"}, cmdSample},
	"demo":        {nil, nil, cmdDemo},
}

// call is one parsed command line with its output streams.
type call struct {
	pos       []string
	opt       map[string]string
	maxSwaps  int
	out, errw io.Writer
}

// Main runs one command line and gives the exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	c, code := parseArgs(args, stdout, stderr)
	if c == nil {
		return code
	}
	return commands[args[0]].run(c)
}

func parseArgs(args []string, stdout, stderr io.Writer) (*call, int) {
	fail := func(msg string) (*call, int) {
		fmt.Fprint(stderr, usage)
		fmt.Fprintf(stderr, "shiftsched: error: %s\n", msg)
		return nil, 2
	}
	if len(args) == 0 {
		return fail("a command is required")
	}
	if args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return nil, 0
	}
	spec, ok := commands[args[0]]
	if !ok {
		return fail(fmt.Sprintf("invalid command '%s'", args[0]))
	}
	c := &call{opt: map[string]string{}, out: stdout, errw: stderr}
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		tok := rest[i]
		switch {
		case tok == "--":
			c.pos = append(c.pos, rest[i+1:]...)
			i = len(rest)
		case tok == "-h" || tok == "--help":
			fmt.Fprint(stdout, usage)
			return nil, 0
		case strings.HasPrefix(tok, "-") && tok != "-":
			name, val, hasVal := strings.Cut(tok, "=")
			if !slices.Contains(spec.options, name) {
				return fail("unrecognized argument: " + tok)
			}
			if !hasVal {
				if i+1 >= len(rest) {
					return fail(fmt.Sprintf("argument %s: expected one argument", name))
				}
				i++
				val = rest[i]
			}
			c.opt[name] = val
		default:
			c.pos = append(c.pos, tok)
		}
	}
	if len(c.pos) != len(spec.positional) {
		return fail(fmt.Sprintf("%s needs %d file arguments: %s", args[0], len(spec.positional),
			strings.Join(spec.positional, " ")))
	}
	if f, ok := c.opt["--format"]; ok && f != "text" && f != "csv" && f != "json" {
		return fail(fmt.Sprintf("argument --format: invalid choice: '%s' (choose from text, csv, json)", f))
	}
	c.maxSwaps = 200
	if v, ok := c.opt["--max-swaps"]; ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fail(fmt.Sprintf("argument --max-swaps: invalid int value: '%s'", v))
		}
		c.maxSwaps = n
	}
	if args[0] == "sample-data" && c.opt["--out"] == "" {
		return fail("the following arguments are required: --out")
	}
	if c.maxSwaps < 0 {
		fmt.Fprintln(stderr, "--max-swaps must be 0 or more")
		return nil, 2
	}
	return c, 0
}

// inputFailed prints the issues of an input error and gives exit code 2.
func (c *call) inputFailed(err error) int {
	var ie *InputError
	if errors.As(err, &ie) {
		for _, is := range ie.Issues {
			fmt.Fprintln(c.errw, is)
		}
	} else {
		fmt.Fprintln(c.errw, "INPUT error:", err)
	}
	return 2
}

func readFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		reason := err.Error()
		var pe *fs.PathError
		if errors.Is(err, fs.ErrNotExist) {
			reason = "No such file or directory"
		} else if errors.As(err, &pe) {
			reason = pe.Err.Error()
		}
		return "", inputErr("INPUT", fmt.Sprintf("cannot read %s: %s", path, reason))
	}
	return strings.TrimPrefix(string(b), "\xef\xbb\xbf"), nil // drop a UTF-8 byte order mark
}

// readAll reads the files in order and stops at the first that fails.
func readAll(paths ...string) ([]string, error) {
	var out []string
	for _, p := range paths {
		t, err := readFile(p)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func loadFiles(shifts, people, avail string) (*Inputs, error) {
	t, err := readAll(shifts, people, avail)
	if err != nil {
		return nil, err
	}
	return LoadInputs(t[0], t[1], t[2])
}

func fairnessOf(in *Inputs, r *Result) Fairness {
	return Measure(in.People, r.Minutes, r.Population())
}

func cmdAssign(c *call) int {
	in, err := loadFiles(c.pos[0], c.pos[1], c.pos[2])
	if err != nil {
		return c.inputFailed(err)
	}
	r := Run(in, c.maxSwaps)
	fair := fairnessOf(in, r)
	csvText := RowsToCSV(r.Rows)
	if out := c.opt["--out"]; out != "" {
		if err := os.WriteFile(out, []byte(csvText), 0o644); err != nil {
			return c.inputFailed(inputErr("INPUT", fmt.Sprintf("cannot write %s: %v", out, err)))
		}
	}
	switch c.opt["--format"] {
	case "csv":
		fmt.Fprint(c.out, csvText)
	case "json":
		fmt.Fprint(c.out, JSONReport("Schedule", r, fair, in.Issues))
	default:
		fmt.Fprint(c.out, TextReport("Schedule", r, fair, in.Issues, in.People))
	}
	if len(r.Gaps) > 0 {
		return 1
	}
	return 0
}

func cmdCheck(c *call) int {
	in, err := loadFiles(c.pos[1], c.pos[2], c.pos[3])
	if err != nil {
		return c.inputFailed(err)
	}
	text, err := readFile(c.pos[0])
	if err != nil {
		return c.inputFailed(err)
	}
	res, err := CheckSchedule(text, in)
	if err != nil {
		return c.inputFailed(err)
	}
	for _, p := range res.Problems {
		fmt.Fprintln(c.out, p)
	}
	fmt.Fprintf(c.out, "Checked %d filled seats: %d rule problems, %d unfilled seats.\n",
		res.Filled, len(res.Problems), res.Unfilled)
	if len(res.Problems) > 0 || res.Unfilled > 0 {
		return 1
	}
	return 0
}

func cmdFairness(c *call) int {
	t, err := readAll(c.pos[1])
	if err != nil {
		return c.inputFailed(err)
	}
	var issues []Issue
	people, err := loadPeople(t[0], &issues)
	if err == nil && len(issues) > 0 {
		err = &InputError{issues}
	}
	if err != nil {
		return c.inputFailed(err)
	}
	sched, err := readFile(c.pos[0])
	if err != nil {
		return c.inputFailed(err)
	}
	rows, err := readCSV(sched, []string{"person_id", "start", "end"}, "schedule")
	if err != nil {
		return c.inputFailed(err)
	}
	minutes := map[string]int{}
	for _, row := range rows {
		pid := row.vals["person_id"]
		if pid == "" {
			continue
		}
		start, end := parseTime(row.vals["start"]), parseTime(row.vals["end"])
		if people[pid] == nil || start < 0 || end < 0 || end <= start {
			return c.inputFailed(inputErr("SCH015", fmt.Sprintf("schedule line %d: bad person or time", row.line)))
		}
		minutes[pid] += end - start
	}
	ids := make([]string, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	fair := Measure(people, minutes, ids)
	fmt.Fprintln(c.out, FairnessLine(fair))
	for _, id := range ids {
		hours, _ := people[id].MaxHours.Float64()
		fmt.Fprintf(c.out, "  %s (%s): %.1f of %.1f hours\n", people[id].Name, id, float64(minutes[id])/60, hours)
	}
	if len(fair.ZeroIDs) > 0 {
		fmt.Fprintf(c.out, "%d people have no shift. This command has no availability file, "+
			"so it does not check FAIR001. The assign command does.\n", len(fair.ZeroIDs))
	}
	return 0
}

func cmdSample(c *call) int {
	dir := c.opt["--out"]
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return c.inputFailed(inputErr("INPUT", fmt.Sprintf("cannot make %s: %v", dir, err)))
	}
	files := SampleFiles()
	for _, name := range SampleNames {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			return c.inputFailed(inputErr("INPUT", fmt.Sprintf("cannot write %s: %v", name, err)))
		}
	}
	fmt.Fprintf(c.out, "Wrote shifts.csv, people.csv and availability.csv to %s\n", dir)
	return 0
}

func cmdDemo(c *call) int {
	f := SampleFiles()
	in, err := LoadInputs(f["shifts.csv"], f["people.csv"], f["availability.csv"])
	if err != nil {
		return c.inputFailed(err)
	}
	r := Run(in, 200)
	fmt.Fprint(c.out, TextReport("Demo Community Pantry", r, fairnessOf(in, r), in.Issues, in.People))
	check, err := CheckSchedule(RowsToCSV(r.Rows), in)
	if err != nil {
		return c.inputFailed(err)
	}
	for _, p := range check.Problems {
		fmt.Fprintln(c.out, p)
	}
	fmt.Fprintf(c.out, "Self-check: %d filled seats checked against rules SCH010 to SCH015: %d broken.\n",
		check.Filled, len(check.Problems))
	if len(check.Problems) > 0 {
		return 1
	}
	return 0
}
