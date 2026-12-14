package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A removed or not-yet-introduced command has a real authored command record
// but no visible place in CommandOrder. Without the unavailable detail, the
// exact command collection is proved from the complete ordered observation.
func TestUnavailableCommandDetailTopologyAndCompleteOrderControl(t *testing.T) {
	t.Parallel()

	root := clitest.RootCommand()
	served := clitest.Command("served")
	retired := clitest.Command("retired")
	ctx := t.Context()
	app := unavailableCommandDetailApplication(t, true)
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		served.Available(),
		retired.Exists(),
		retired.Unavailable(),
		retired.NotVisible(),
	}
	proof.Require(t, inspectionExpectations2...)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if observed.Truncated {
		t.Fatal("invalid topology premise: truncated (check 1): observed.Truncated = true, want false")
	}
	if len(observed.Commands) != len(observed.CommandOrder)+1 {
		t.Fatal("invalid topology premise: truncated (check 2): len(observed.Commands) != len(observed.CommandOrder)+1 = true, want false")
	}

	ordered := make(map[cli.CommandID]bool, len(observed.CommandOrder))
	for _, id := range observed.CommandOrder {
		ordered[id] = true
	}
	for id, command := range observed.Commands {
		if command.Name == "retired" && ordered[id] {
			t.Fatalf("retired command %v appeared in CommandOrder", id)
		}
	}

	// Positive control: without the unavailable detail the same exact
	// collection is proved from the complete ordered observation.
	proofApp := unavailableCommandDetailApplication(t, false)
	proof3 := clitest.Inspect(ctx, proofApp, cli.InspectionRequest{})
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.CommandsExactly(root, served),
		root.ChildrenExactly(served),
	}
	proof3.Require(t, inspectionExpectations3...)
}

func unavailableCommandDetailApplication(t *testing.T, withUnavailable bool) cli.Application {
	t.Helper()
	type config struct{}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "command-detail-authority",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "served",
			})
			if withUnavailable {
				command := cli.Command[config]{
					Name: "retired",
					Release: cli.ReleaseLifecycle{
						RemovedIn: "2.0.0",
					},
				}
				root.Subcommands.Command(command)
			}
		},
	}
	return clitest.Compile(t, definition)
}
