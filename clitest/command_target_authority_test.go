package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCommandRelationshipsUseRetainedIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *struct{}) error { return nil }
			command := cli.Command[struct{}]{
				Name: "leaf",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					reject := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { return false, nil }
					child.Rule.Check("first", reject)
					child.Rule.Check("second", reject)
				},
			}
			root.Subcommands.Command(command).Default()
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	s := schema.Schema()
	leaf := clitest.Command("leaf")
	if len(s.Commands[s.Root].Children) != 1 {
		t.Fatalf("invalid static relationship premise (check 1): len(s.Commands[s.Root].Children) = %d, want %d", len(s.Commands[s.Root].Children), 1)
	}
	if len(s.Commands[s.Root].CommandDefaults) != 1 {
		t.Fatalf("invalid static relationship premise (check 2): len(s.Commands[s.Root].CommandDefaults) = %d, want %d", len(s.Commands[s.Root].CommandDefaults), 1)
	}

	leafID := s.Commands[s.Root].Children[0]
	defID := s.Commands[s.Root].CommandDefaults[0]
	def := clitest.CommandDefaultByID(defID)
	entry := leaf.CanonicalEntry()
	exact := clitest.CommandByID(leafID)
	schema.Require(t, def.Target(exact), entry.Targets(exact))
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, def.Target(exact), entry.Targets(exact))
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"leaf"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid retained relationship premise: error (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid retained relationship premise: error (check 2): i.Truncated = false, want true")
	}
	if len(i.Diagnostics) != 1 {
		t.Fatalf("invalid retained relationship premise: error (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
	}
	if len(i.Tokens) != 1 {
		t.Fatal("invalid retained relationship premise: error (check 4): len(i.Tokens) != 1 = true, want false")
	}
	if i.Tokens[0].Command != s.Root {
		t.Fatal("invalid retained relationship premise: error (check 5): i.Tokens[0].Command != s.Root = true, want false")
	}
	if i.CommandDefaults[defID].Target != leafID {
		t.Fatal("invalid retained relationship premise: error (check 6): i.CommandDefaults[defID].Target != leafID = true, want false")
	}

	const foreign = 999999
	if _, ok := i.Commands[foreign]; ok {
		t.Fatal("foreign command has detail")
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	token := clitest.TokenAt(0)
	proof.Require(t, failure, def.Target(exact), entry.Targets(exact), token.OwnedBy(clitest.CommandByID(s.Root)))
}
