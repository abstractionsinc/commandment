package clitest_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProducedRepairTextEditSpan(t *testing.T) {
	t.Parallel()

	failure := repairError(t, "A1")
	report := clitest.Diagnostics(failure)
	produced := report.Report()
	if len(produced.Repairs) != 1 {
		t.Fatalf("invalid produced repair premise (check 1): len(produced.Repairs) = %d, want %d", len(produced.Repairs), 1)
	}
	if len(produced.Repairs[0].Sources) != 1 {
		t.Fatalf("invalid produced repair premise (check 2): len(produced.Repairs[0].Sources) = %d, want %d", len(produced.Repairs[0].Sources), 1)
	}
	if len(produced.Repairs[0].Sources[0].TextEdits) != 1 {
		t.Fatal("invalid produced repair premise (check 3): len(produced.Repairs[0].Sources[0].TextEdits) != 1 = true, want false")
	}

	edit := produced.Repairs[0].Sources[0].TextEdits[0]
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.RepairAt(0).Present(),
		clitest.RepairAt(0).SourceAt(0).TextEditCount(1),
		clitest.RepairAt(0).SourceAt(0).EntryEditCount(0),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Span(edit.Span),
		clitest.RepairAt(0).SourceAt(0).TextEditAt(0).Replacement(cli.InputReplacement{{
			Literal: "A1",
		}}),
	}
	report.Require(t, diagnosticReportExpectations...)
}

func TestInputSourceShortcutIdentity(t *testing.T) {
	t.Parallel()

	proof, sourceID, shortcut := shortcutInspection(t)
	proof.Require(t, clitest.InputSourceByID(sourceID).CommandShortcut(clitest.CommandEntryByID(shortcut)))
}

func repairError(t *testing.T, replacement string) error {
	t.Helper()
	type config struct{ Code string }
	parse := func(context.Context, []string) (string, error) {
		span2 := cli.Rejection.At(0, 0, 2)
		replacement2 := cli.Rejection.ReplaceWith(replacement)
		message := cli.Rejection.Message("def-code", "invalid def code", span2, replacement2)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	rejected := cli.TokenLanguage[string]{
		Name:   "def-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "def-repair",
		// Inspect evaluates value analysis only when the selected command is
		// runnable. Without a Run handler a non-runnable root selects automatic
		// Help and returns before parsing the flag value
		// (cli/grammar_availability.go:578-593; cli/inspection_operation.go:121-124).
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			code := root.Values.String(&root.Config.Code)
			root.Flags.Tokens(code, rejected).Long("code")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--code", "ZZ"},
	}
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected token language")
	}
	return fmt.Errorf("inspect rejected def repair: %w", err)
}

func shortcutInspection(t *testing.T) (clitest.InspectionResult, cli.InputSourceID, cli.CommandEntryID) {
	t.Helper()
	type childConfig struct{ Value string }
	definition := cli.Definition[struct{}]{
		Name: "def-shortcut",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *childConfig) error { return nil }
			command := cli.Command[childConfig]{
				Name: "child",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Flags.String(&child.Config.Value).Long("value")
					child.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--value", "x"},
					})
				},
			}
			root.Subcommands.Command(command)
		},
	}
	ctx := t.Context()
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"quick"},
	}
	proof := clitest.Inspect(ctx, app, request)
	raw, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid shortcut inspection premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid shortcut inspection premise (check 2): raw.Truncated = true, want false")
	}

	for id, source := range raw.Sources {
		if source.CommandShortcut != 0 {
			return proof, id, source.CommandShortcut
		}
	}
	t.Fatal("fixture did not produce a shortcut source")
	return clitest.InspectionResult{}, cli.InputSourceID{}, 0
}
