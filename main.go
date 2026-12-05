// Command volunteer-shift-scheduler-go makes a fair volunteer schedule and a gaps report.
package main

import (
	"os"

	"example.com/volunteer-shift-scheduler-go/internal/sched"
)

func main() {
	os.Exit(sched.Main(os.Args[1:], os.Stdout, os.Stderr))
}
