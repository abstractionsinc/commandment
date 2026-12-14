package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValidDiagnosticCoordinatesObserveAbsenceOnCleanInspection(t *testing.T) {
	t.Parallel()
	type C struct{}
	run := func(context.Context, *C) error { return nil }
	definition := cli.Definition[C]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	insp := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	i, e := insp.Inspection()
	if e != nil {
		t.Fatal("bad premise: err (check 1): e is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("bad premise: err (check 2): i.Truncated = true, want false")
	}
	if len(i.Diagnostics) != 0 {
		t.Fatalf("bad premise: err (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 0)
	}

	insp.Require(t, clitest.DiagnosticAt(0).On(clitest.Command("absent")).Absent(), clitest.DiagnosticAt(0).On(clitest.RootCommand()).Absent())
}

func TestUnknownFlagInspectionFailsWithDiagnosticAtZero(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--missing"},
	}
	proof := clitest.Inspect(ctx, app, request)
	if _, err := proof.Inspection(); err == nil {
		t.Fatal("expected real unknown-flag failure")
	}
	proof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}
