# Golden cases

Each folder is one case. The original Python tool (`volunteer-shift-scheduler`) made every expected file:
it ran with the arguments in `args.txt`, in the case folder, on the synthetic input files in that folder.

| File | Content |
|---|---|
| `args.txt` | Command line, one token per line. A token that names a file in the folder is a path in that folder. |
| `expected.out` | Standard output of the original, with LF line ends. |
| `expected.err` | Standard error of the original (empty for most cases). |
| `expected.code` | Exit code of the original. |

`TestGolden` in `internal/sched/golden_test.go` runs the port with the same arguments and needs equal
stdout, stderr, and exit code.

| Case | Kind | What it covers |
|---|---|---|
| `clean-assign-json`, `clean-assign-text` | clean | The worked example of the README: all seats filled, score 1.00, exit 0. |
| `demo` | planted defects | The built-in "Demo Community Pantry" month: GAP001 to GAP004, 2 swaps, self-check. |
| `pantry-assign-json`, `-text`, `-csv` | planted defects | The same month from files, in the three output formats. |
| `pantry-no-swaps-json` | edge | `--max-swaps 0`. |
| `pantry-check`, `pantry-fairness` | planted defects | `check` and `fairness` on the schedule that the original wrote. |
| `edge-assign-json`, `edge-assign-text` | edge | Decimal cap 7.5, cap 0 (FAIR001), quoted name with a comma, empty name, blank line, multi-seat shift, touching shifts, SCH002, SCH005, `--format=json`. |
| `check-defects` | planted defects | A hand schedule that breaks SCH010 to SCH015. |
| `bad-input` | edge | SCH001, SCH003, SCH004, and INPUT errors: exit 2, messages on stderr. |

All data is synthetic.
