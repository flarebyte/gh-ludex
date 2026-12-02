package tokens

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestWriteTablePreservesOrderZeroAndUnknown(t *testing.T) {
	const stamp = "2026-01-01T12:00:00Z"
	report := Report{
		Rows: []Row{
			{ThreadID: "b", Agent: "worker", Turn: renderPtr(1), Timestamp: renderPtr(stamp),
				Type: "read", Description: "Read a file", DurationMS: renderPtr(int64(15)), InputTokens: renderPtr(int64(0)), OutputTokens: renderPtr(int64(3))},
			{ThreadID: "a", Agent: "main", Type: "session_total", Description: "Recorded thread total"},
		},
		CurrentCodebaseSizeBytes: renderPtr(int64(0)),
	}
	report.Session.ID = "session"
	report.Warnings = []string{"partial_history"}
	var output bytes.Buffer
	if err := WriteTable(&output, report); err != nil {
		t.Fatal(err)
	}
	want := `Session session
Warning: partial_history
Current tracked checkout size: 0 bytes
Time (UTC)                     Thread  Turn  Type
    Duration (ms) / Input / Cached input / Output / Reasoning output
2026-01-01T12:00:00Z           T2      1     read
    15 / 0 / - / 3 / -
    Read a file
-                              T1      -     session_total
    - / - / - / - / -
    Recorded thread total
Threads
  T1 main (a)
  T2 worker (b)
`
	if got := output.String(); got != want {
		t.Fatalf("table differs:\n%s", got)
	}
}

func TestTerminalRenderersEscapeLabelsAndPropagateErrors(t *testing.T) {
	label := strings.Repeat("短", 20) + "\n\x1b[2J\u202e"
	report := Report{Rows: []Row{
		{ThreadID: "id", Agent: label, Turn: renderPtr(1), Description: label},
	}}
	report.Session.ID = label
	for _, render := range []func(io.Writer, Report) error{WriteTable, WriteChart} {
		var output bytes.Buffer
		if err := render(&output, report); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(output.String(), "\n") {
			if len(line) > 78 {
				t.Fatalf("line too wide: %q", line)
			}
			for _, char := range line {
				if char < ' ' || char > '~' {
					t.Fatalf("unsafe terminal character in %q", line)
				}
			}
		}
		if !strings.Contains(output.String(), `\n\x1b[2J\u202e`) {
			t.Fatalf("full escaped label not present:\n%s", &output)
		}
		if err := render(rendererFailure{}, report); !errors.Is(err, errRendererFailure) {
			t.Fatalf("render returned %v", err)
		}
	}
}

type rendererFailure struct{}

var errRendererFailure = errors.New("closed output")

func (rendererFailure) Write([]byte) (int, error) { return 0, errRendererFailure }

func renderPtr[T any](value T) *T { return &value }
