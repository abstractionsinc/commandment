package conformance

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func containsFailureDiagnostic(e error, c cli.DiagnosticCode) bool {
	for _, d := range cli.Diagnostics(e).Diagnostics {
		if d.Code == c {
			return true
		}
	}
	return false
}

type wideFailureError []error

func (w wideFailureError) Error() string   { return "wide" }
func (w wideFailureError) Unwrap() []error { return w }

type wrappedFailureError struct{ e error }

func (u wrappedFailureError) Error() string { return "unary" }
func (u wrappedFailureError) Unwrap() error { return u.e }
func wideFailure(width int, e error) *wideFailureError {
	w := make(wideFailureError, width)
	w[0] = wrappedFailureError{e: e}
	for i := 1; i < width; i++ {
		w[i] = errors.New("ordinary")
	}
	return &w
}

func TestDiagnosticsRetainsCanonicalPrefixOfWideAggregate(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{Name: "tool", Run: func(context.Context, *struct{}) error { return nil }}
	a := clitest.Compile(t, definition)
	_, e := a.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--unknown"}})
	if !containsFailureDiagnostic(e, cli.DiagnosticUnknownFlag) {
		t.Fatal("invalid diagnostic fixture", e)
	}
	for _, n := range []int{20, 4095, 4096} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			t.Parallel()
			r := cli.Diagnostics(wideFailure(n, e))
			t.Logf("diagnostics=%d truncated=%v", len(r.Diagnostics), r.Truncated)
			if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != cli.DiagnosticUnknownFlag {
				t.Fatalf("width %d lost canonical diagnostic: %+v", n, r)
			}
		})
	}
}

func TestDiagnosticsReportsIncompleteDiscoveryWithoutInventingPayload(t *testing.T) {
	t.Parallel()
	ordinary := errors.New("ordinary")
	for _, test := range []struct {
		count     int
		truncated bool
	}{{0, false}, {4094, false}, {4095, false}, {4096, true}, {5000, true}} {
		t.Run(strconv.Itoa(test.count), func(t *testing.T) {
			t.Parallel()
			// The aggregate root counts. Trailing nil slots never consume capacity.
			graph := make(wideFailureError, test.count+3)
			for index := range test.count {
				graph[index] = ordinary
			}
			report := cli.Diagnostics(graph)
			if len(report.Diagnostics) != 0 || len(report.Sources) != 0 || len(report.Origins) != 0 || len(report.Repairs) != 0 || report.Truncated != test.truncated {
				t.Fatalf("count=%d diagnostics=%d truncated=%v want %v", test.count, len(report.Diagnostics), report.Truncated, test.truncated)
			}
		})
	}
}
