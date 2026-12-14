package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRetainedValueRelationsUnderTruncation(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second                   int
		Source, Derived, Mode, Conflict string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			source := root.Values.String(&root.Config.Source)
			compute := func(_ context.Context, _ *config, d cli.Dependencies) (string, error) {
				v, _ := d.Get(source)
				return v, nil
			}
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(compute).From(source))
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ResolveWith(mode, cli.Value.KeepLast())
			root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
			root.Flags.String(&root.Config.Conflict).Occurrences(cli.Count.Between(1, 2)).Long("conflict")
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--mode", "one", "--mode", "two", "--conflict", "one", "--conflict", "two", "--first", "bad", "--second", "bad"}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: args,
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated relation premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid truncated relation premise (check 2): i.Truncated = false, want true")
	}

	root := clitest.RootCommand()
	source, derived := root.ValueAt(2), root.ValueAt(3)
	mode, conflict := root.Flag("--mode").Value(), root.Flag("--conflict").Value()
	r := i.Commands[i.CommandOrder[0]]
	if len(r.Values) != 6 {
		t.Fatalf("invalid relation value inventory: %v", r.Values)
	}
	derivedRecord := i.Values[r.Values[3]]
	modeRecord := i.Values[r.Values[4]]
	conflictRecord := i.Values[r.Values[5]]
	if len(derivedRecord.Producers) != 1 {
		t.Fatalf("invalid retained relation inventory (check 1): len(derivedRecord.Producers) = %d, want %d", len(derivedRecord.Producers), 1)
	}
	if len(derivedRecord.Producers[0].BlockedBy) != 1 {
		t.Fatalf("invalid retained relation inventory (check 2): len(derivedRecord.Producers[0].BlockedBy) = %d, want %d", len(derivedRecord.Producers[0].BlockedBy), 1)
	}
	if len(derivedRecord.Producers[0].Dependencies) != 1 {
		t.Fatalf("invalid retained relation inventory (check 3): len(derivedRecord.Producers[0].Dependencies) = %d, want %d", len(derivedRecord.Producers[0].Dependencies), 1)
	}
	if len(modeRecord.Candidates) != 2 {
		t.Fatalf("invalid retained relation inventory (check 4): len(modeRecord.Candidates) = %d, want %d", len(modeRecord.Candidates), 2)
	}
	if len(conflictRecord.Candidates) != 2 {
		t.Fatalf("invalid retained relation inventory (check 5): len(conflictRecord.Candidates) = %d, want %d", len(conflictRecord.Candidates), 2)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	first := mode.CandidateAt(0)
	conflictFirst := conflict.CandidateAt(0)
	producer := derived.ProducerAt(0)
	expectations := []clitest.InspectionExpectation{
		failure,
		producer.BlockedByExactly(clitest.ValueByID(r.Values[2])),
		producer.DependenciesExactly(source),
		first.SuppressedByExactly(clitest.ValueCandidateByID(modeRecord.Candidates[1])),
		conflictFirst.ConflictsWithExactly(clitest.ValueCandidateByID(conflictRecord.Candidates[1])),
	}
	proof.Require(t, expectations...)
}
