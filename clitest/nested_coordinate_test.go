package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValidNestedCoordinateOnMissingCommandDoesNotExist(t *testing.T) {
	t.Parallel()
	type config struct{ A bool }
	appRun := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "review",
		Run:     appRun,
		Declare: func(root *cli.CommandBuilder[config]) { root.Flags.Bool(&root.Config.A).Long("alpha") },
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspect := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	{
		i, err := inspect.Inspection()
		if err != nil {
			t.Fatal("bad fixture (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("bad fixture (check 2): i.Truncated = true, want false")
		}
	}

	missing := clitest.Command("missing")
	missingForm := missing.ArgumentFormAt(0)
	schema.Require(t, missingForm.DoesNotExist())
	reference.Require(t, missingForm.DoesNotExist())
	inspect.Require(t, missingForm.DoesNotExist())
}

func TestUnknownSignalPolicyEndpointDoesNotExist(t *testing.T) {
	t.Parallel()
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run:  run,
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	s := schema.Schema()
	r, referenceErr := reference.Reference()
	i, inspectionErr := inspection.Inspection()
	if referenceErr != nil {
		t.Fatal("invalid complete signal premise: reference (check 1): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("invalid complete signal premise: reference (check 2): inspectionErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid complete signal premise: reference (check 3): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid complete signal premise: reference (check 4): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}
	if len(s.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 5): len(s.SignalPolicies) = %d, want %d", len(s.SignalPolicies), 0)
	}
	if len(r.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 6): len(r.SignalPolicies) = %d, want %d", len(r.SignalPolicies), 0)
	}
	if len(i.SignalPolicies) != 0 {
		t.Fatalf("invalid complete signal premise: reference (check 7): len(i.SignalPolicies) = %d, want %d", len(i.SignalPolicies), 0)
	}

	valid := clitest.SignalPolicyByID(123).ActionAt(0).SignalEndpoint().DoesNotExist()
	schema.Require(t, valid)
	reference.Require(t, valid)
	inspection.Require(t, valid)
}

func TestNestedValuePropertyCoordinatesPositiveAndTruncatedPremises(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second int
		Mode          string
		Tags          []string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "value", "--tag", "first", "--tag", "second"},
	}
	ready := clitest.Inspect(ctx, app, request)
	complete, err := ready.Inspection()
	if err != nil {
		t.Fatal("invalid complete coordinate premise: status (check 1): err is non-nil, want nil")
	}
	if complete.Truncated {
		t.Fatal("invalid complete coordinate premise: status (check 2): complete.Truncated = true, want false")
	}
	if complete.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid complete coordinate premise: status (check 3): complete.Status = %v, want %v", complete.Status, cli.InspectionStatusReady)
	}

	mode := clitest.RootCommand().Flag("--mode").Value()
	tags := clitest.RootCommand().Flag("--tag").Value()
	expectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		mode.Resolved(),
		mode.CandidateAt(0).Disposition(cli.ValueCandidateDispositionEffective),
		tags.ElementsExactly(tags.CandidateAt(0).ElementAt(0), tags.CandidateAt(1).ElementAt(0)),
	}
	ready.Require(t, expectations...)

	truncatedProofRequest := cli.InspectionRequest{
		Args: []string{"--mode", "value", "--tag", "first", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, app, truncatedProofRequest)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated coordinate premise: err (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("invalid truncated coordinate premise: err (check 2): truncated.Truncated = false, want true")
	}
	truncatedProof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}
