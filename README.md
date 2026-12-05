# volunteer-shift-scheduler-go

[![ci](https://github.com/andrew-myers-collab/volunteer-shift-scheduler-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/volunteer-shift-scheduler-go/actions/workflows/ci.yml)

A Go port of the Python tool `volunteer-shift-scheduler`, with the same rules and the same results on the same synthetic data.

## Problem
A volunteer coordinator fills shifts by hand, so the same few people get most shifts and some shifts stay empty with no explanation.
This tool reads shifts, roles, and availability, assigns people by a fair rule, and prints a gaps report that says why each empty seat is empty.
Go 1.22 or later, standard library only.

## Quick start
```
go run . demo
go run . sample-data --out sample
go run . assign sample/shifts.csv sample/people.csv sample/availability.csv --out schedule.csv
go run . check schedule.csv sample/shifts.csv sample/people.csv sample/availability.csv
go run . fairness schedule.csv sample/people.csv
go test ./...
```
`assign` options: `--out FILE.csv` (write the schedule CSV), `--format text|csv|json` (what to print, default `text`), `--max-swaps N` (default 200).
Exit codes: 0 = every seat filled and no rule broken; 1 = at least one gap or a broken rule; 2 = usage error or bad input.
The `demo` command exits 0 when its own check finds no broken rule, even though it shows planted gaps.
The files in `samples/` are the same as the output of `sample-data`.

## Sample output
Output of `go run . demo` (synthetic "Demo Community Pantry" month). It is byte-equal to the output of the original:
```
Demo Community Pantry: 40 seats, 35 filled, 5 gaps.
Hours per person: min 3.0, max 18.0. Fairness score 0.93 (1.00 = equal).
Swap improvement moved 2 assignments.
Input notes:
  SCH002 warning: no person has the role 'translator'
Gaps:
  Sat Jul 04, 11:00-15:00, driver, seat 1: no one is free who can do this role. 1 person can work as driver but is busy: Volunteer 02. [GAP004]
  Sat Jul 25, 09:00-13:00, driver, seat 1: no one is free who can do this role. 1 person can work as driver but would pass the hour cap: Volunteer 03. [GAP003]
  Thu Jul 30, 09:00-12:00, cashier, seat 1: no one is available for this shift. [GAP001]
  Thu Jul 30, 09:00-12:00, greeter, seat 1: no one is available for this shift. [GAP001]
  Fri Jul 31, 14:00-18:00, translator, seat 1: people are available, but no one can do the role translator. [GAP002]
Self-check: 35 filled seats checked against rules SCH010 to SCH015: 0 broken.
```
Start of `assign ... --format json`:
```
{
  "label": "Schedule",
  "seats": 40,
  "filled": 35,
  "gaps": [ ... ],
  "fairness": {
    "score": 0.93,
    ...
```

## Input files
`shifts.csv`: `shift_id,date,start,end,role,seats`. `date` is YYYY-MM-DD, times are `HH:MM` 24-hour, `seats` is an integer of 1 or more. One row per role per shift. A shift that crosses midnight is refused.
`people.csv`: `person_id,name,roles,max_hours,preferred_role`. `roles` are separated by `|`. `max_hours` is the cap for the whole period.
`availability.csv`: `person_id,shift_id`. One row per shift the person can work. A person with no rows has no availability.

Input codes: `SCH001` bad date or time, or a shift that crosses midnight; `SCH002` no person has the role (warning); `SCH003` duplicate shift row; `SCH004` seats is not a positive integer; `SCH005` unknown person or shift in availability (warning, the row is skipped).
`SCH001`, `SCH003`, `SCH004` and other bad input stop the run with exit code 2. Problems that have no code (missing column, bad `max_hours`, duplicate `person_id`) are reported as `INPUT`.
The `check` command reads a schedule made by hand and reports `SCH010` person not available, `SCH011` role not allowed, `SCH012` overlap, `SCH013` over the hour cap, `SCH014` person twice in one shift, `SCH015` unknown id (also a seat that does not exist or is used twice).

## The fair method
1. Each shift row becomes `seats` seats.
2. A person can take a seat when: they are available, they can do the role, they are not in another seat of the same shift, no shift they hold overlaps in time (touching ends are fine), and the new hours stay at or under their cap.
3. Seats with the fewest possible people go first.
4. For each seat, the smallest key wins: load (hours divided by cap), preferred role first, fewer shifts, idle longest, person ID. No random part.
5. If no one can take a seat, it is a gap.
6. Swap improvement moves one seat at a time from the highest load to the lowest load while that narrows the gap, up to `--max-swaps` moves. Empty seats are then tried again.
7. Fairness score: Jain's index over the loads of people who have any availability. Each such person with no shift is listed as `FAIR001`.

Gap codes, checked in this order: `GAP001` no one is available; `GAP002` no one available can do the role; `GAP003` qualified people would pass their hour cap (named); `GAP004` qualified people are all busy (named); `GAP005` other (it should not occur).

## Design notes
- Package `internal/sched` holds the logic; `main.go` only passes `os.Args` to `sched.Main`. Each command writes to an `io.Writer`, so tests run commands in-process.
- Loads use `math/big.Rat`, so the comparisons are exact, as in the original (Python `Fraction`). The fairness score is computed exactly and then converted to `float64` once.
- Sorting uses `slices.SortStableFunc` with `cmp.Or` chains for the multi-part keys of the original, so the order of rows and gaps is the same.
- The JSON report uses `encoding/json` with structs in the key order of the original. A small `pyFloat` type prints floats as Python does (`18.0`, `0.9333`), and non-ASCII text is escaped as `\uXXXX`, as Python `json.dumps` does by default.
- The CSV writer quotes only fields with a comma, a quote, or a line break, as Python `csv` does. The reader uses `encoding/csv` with lazy quotes and variable field counts.
- Golden tests: `golden/` holds 13 cases made by the original. See `golden/README.md`.

## Differences from the original
- Command-line parsing is a small hand parser, not Python `argparse`. Option names, values, and exit codes are the same. Two things differ: an abbreviated option (for example `--max` for `--max-swaps`) is refused, and the usage and error text of a usage error is worded differently.
- The text of the `cannot read FILE: REASON` error uses Go error text for reasons other than a missing file. A missing file gives `No such file or directory`, as in the original.
- When `--out` or `sample-data` cannot write a file, the original stops with a Python traceback (exit 1). The port prints an `INPUT error` line and exits 2.
- A file that is not valid UTF-8 stops the original with a traceback; the port reads the bytes as they are.
- The Python unit tests are ported in spirit, not one by one. No rule of the original was left out. The original has no HTML or SVG output, so nothing of that kind is missing.

## Limits
- The method is a heuristic. It does not claim an optimal or perfectly fair schedule.
- It does not send messages, make calendars, or let volunteers swap shifts.
- A person with `max_hours` of 0 can never be assigned and counts in the fairness score if they have availability.
- Times are on one calendar date. A shift cannot cross midnight.
- `fairness SCHEDULE PEOPLE` has no availability file. It counts every person in `people.csv` and does not check `FAIR001`.

## All data is synthetic
All data is synthetic. All names, IDs, and dates in the samples, tests, golden files, and demo are made up ("Volunteer 01", "Demo Community Pantry"). No real person or organization is used.

## Reference
Jain, Chiu, Hawe (1984), "A Quantitative Measure of Fairness and Discrimination for Resource Allocation in Shared Computer Systems", DEC technical report 301. The tool takes the formula only.

## License
MIT. See `LICENSE`.
