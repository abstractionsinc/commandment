package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValueCandidateDeclarationUsesExactProducingSpelling(t *testing.T) {
	t.Parallel()

	type config struct{ Mode, Other string }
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
			root.Flags.String(&root.Config.Mode).Long("mode")
			root.Flags.String(&root.Config.Other).Long("other")
		},
	}
	app := clitest.Compile(t, definition)

	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.Root]

	findSpelling := func(text string) (cli.FlagID, cli.FlagSpellingID) {
		for _, flagID := range root.Flags {
			for _, spellingID := range schema.Flags[flagID].Spellings {
				if schema.FlagSpellings[spellingID].Spelling.Text == text {
					return flagID, spellingID
				}
			}
		}
		t.Fatalf("compiled schema has no spelling %q", text)
		return 0, 0
	}
	modeFlagID, modeSpellingID := findSpelling("--mode")
	_, otherSpellingID := findSpelling("--other")
	if modeFlagID == 0 {
		t.Fatal("invalid compiled spelling premise (check 1): modeFlagID == 0 = true, want false")
	}
	if modeSpellingID == 0 {
		t.Fatal("invalid compiled spelling premise (check 2): modeSpellingID == 0 = true, want false")
	}
	if otherSpellingID == 0 {
		t.Fatal("invalid compiled spelling premise (check 3): otherSpellingID == 0 = true, want false")
	}

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "on"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid candidate declaration premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid candidate declaration premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid candidate declaration premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	candidate := clitest.RootCommand().Flag("--mode").Value().CandidateAt(0)

	// Positive: the producing spelling is the exact declaration identity.
	proof.Require(t, clitest.InspectionReady(), candidate.Declaration(clitest.FlagSpellingByID(modeSpellingID)))
}
