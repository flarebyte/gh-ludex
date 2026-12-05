package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUsageRoutesOutput(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		status  int
		message string
	}{
		{nil, 0, "Usage:"},
		{[]string{"audit", "--help"}, 0, "gh ludex audit"},
		{[]string{"tokens", "--help"}, 0, "--format"},
		{[]string{"files", "--help"}, 0, "json or chart"},
		{[]string{"files", "--format", "table"}, 2, "invalid --format"},
		{[]string{"unknown"}, 2, "unknown command"},
		{[]string{"audit", "extra"}, 2, "unexpected argument"},
		{[]string{"commands", "--session", "-10"}, 2, "between -9 and 0"},
		{[]string{"commands", "--help"}, 0, "--limit"},
		{[]string{"commands", "--format", "chart", "--limit", "-1"}, 2, "--limit must be nonnegative"},
		{[]string{"commands", "--limit", "3"}, 2, "requires --format chart"},
		{[]string{"tokens", "--session", "0", "--format", "bad"}, 2, "invalid --format"},
		{[]string{"files", "--session", "abc"}, 2, "invalid value"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, &stdout, &stderr); got != tc.status {
				t.Fatalf("exit = %d, want %d", got, tc.status)
			}
			selected, empty := &stdout, &stderr
			if tc.status != 0 {
				selected, empty = &stderr, &stdout
			}
			if !strings.Contains(selected.String(), tc.message) || empty.Len() != 0 {
				t.Fatalf("unexpected output (stdout %q, stderr %q)", stdout.String(), stderr.String())
			}
		})
	}
}

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) {
	return 0, errors.New("fixture output is closed")
}

func TestReportDispatchPropagatesOutputFailures(t *testing.T) {
	fixtures, err := filepath.Abs("../../internal/session/testdata")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fixtures+string(os.PathListSeparator)+os.Getenv("PATH"))
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv("LUDEX_TEST_LIST", fmt.Sprintf(`{"data":[{"id":"root","cwd":%q,"source":"cli","updatedAt":1}]}`, cwd))

	for _, tc := range []struct {
		extra   []string
		content string
	}{
		{[]string{"files"}, `"files":[]`},
		{[]string{"commands"}, `"commands":[]`},
		{[]string{"tokens"}, `"rows":[]`},
		{[]string{"tokens", "--format", "table"}, "No recorded token activity."},
		{[]string{"tokens", "--format", "chart"}, "No recorded turn usage is available."},
	} {
		args := tc.extra
		var stdout, stderr bytes.Buffer
		if status := run(args, &stdout, &stderr); status != 0 || stderr.Len() != 0 ||
			!strings.Contains(stdout.String(), tc.content) {
			t.Fatalf("%v returned %d (stdout %q, stderr %q)", args, status, stdout.String(), stderr.String())
		}
		if status := run(args, closedOutput{}, &stderr); status != 1 {
			t.Fatalf("%v with a closed writer returned %d", args, status)
		}
	}
}

func TestCommandsKeepMachineReadableErrors(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"audit"}, `"reason":"codex_not_found"`},
		{[]string{"tokens", "--session", "0", "--format", "table"}, `"code":"session_discovery_failed"`},
	} {
		var stdout, stderr bytes.Buffer
		if got := run(tc.args, &stdout, &stderr); got != 1 || stderr.Len() != 0 ||
			!strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("%v returned %d (stdout %q, stderr %q)", tc.args, got, stdout.String(), stderr.String())
		}
	}
}
