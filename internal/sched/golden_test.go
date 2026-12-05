package sched

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const goldenDir = "../../golden"

// TestGolden runs each case in golden/ and compares stdout, stderr and the exit
// code with the output of the original Python tool.
func TestGolden(t *testing.T) {
	entries, err := os.ReadDir(goldenDir)
	if err != nil {
		t.Fatal(err)
	}
	cases := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		cases++
		dir := filepath.Join(goldenDir, e.Name())
		t.Run(e.Name(), func(t *testing.T) {
			read := func(name string) string {
				b, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				return lf(string(b))
			}
			args := strings.Fields(read("args.txt"))
			for i, a := range args {
				if _, err := os.Stat(filepath.Join(dir, a)); err == nil {
					args[i] = filepath.Join(dir, a)
				}
			}
			wantCode, _ := strconv.Atoi(strings.TrimSpace(read("expected.code")))
			code, out, errText := runMain(args...)
			if code != wantCode {
				t.Errorf("exit code %d, want %d", code, wantCode)
			}
			if want := read("expected.out"); lf(out) != want {
				t.Errorf("stdout differs\n--- got\n%s\n--- want\n%s", out, want)
			}
			if want := read("expected.err"); lf(errText) != want {
				t.Errorf("stderr differs\n--- got\n%s\n--- want\n%s", errText, want)
			}
		})
	}
	if cases < 3 {
		t.Fatalf("only %d golden cases", cases)
	}
}

// TestSampleFilesMatchOriginal compares the built-in sample with the files the original wrote.
func TestSampleFilesMatchOriginal(t *testing.T) {
	files := SampleFiles()
	for _, dir := range []string{"../../samples", filepath.Join(goldenDir, "pantry-assign-json")} {
		for _, name := range SampleNames {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if lf(string(b)) != files[name] {
				t.Errorf("%s/%s differs from SampleFiles", dir, name)
			}
		}
	}
}
