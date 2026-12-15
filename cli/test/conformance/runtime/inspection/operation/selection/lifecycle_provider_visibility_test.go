package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Hidden and provider-produced declarations remain inspectable and invocable,
// but catalog inclusion, lifecycle state, and provider-local presentation never
// set effective presentation visibility.
func TestInspectionLifecycleAndProviderVisibilityStayIndependent(t *testing.T) { //nolint:tparallel // Subtests share provider and handler call counters and assert sequential demand totals.
	t.Parallel()
	type remoteConfig struct{ Name string }
	type config struct{ Hidden, Old bool }
	providerCalls, remoteRuns, rootRuns := 0, 0, 0
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.Hidden).Hidden().Long("hidden")
			root.Flags.Bool(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{DeprecatedIn: "1.0.0"})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Localization(cli.Localization{DefaultLocale: "de"})
				batch.Command(cli.Command[remoteConfig]{
					Name:    "remote",
					Hidden:  true,
					Release: cli.ReleaseLifecycle{DeprecatedIn: "1.0.0"},
					Declare: func(remote *cli.CommandBuilder[remoteConfig]) {
						remote.Flags.String(&remote.Config.Name).Long("name")
					},
					Run: func(context.Context, *remoteConfig) error { remoteRuns++; return nil },
				})
				return nil
			})
		},
		Run: func(context.Context, *config) error { rootRuns++; return nil },
	}
	app := clitest.Compile(t, definition)
	for _, test := range []struct { //nolint:paralleltest // Shares provider and handler call counters; parallel execution would race.

		name string
		args []string
	}{
		{name: "catalog", args: nil},
		{name: "hidden invocation", args: []string{"--hidden", "--old"}},
		{name: "provider command invocation", args: []string{"remote", "--name", "kept"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := providerCalls
			got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: test.args})
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}
			if providerCalls != before+1 {
				t.Fatalf("Inspect provider calls = %d, want %d", providerCalls, before+1)
			}
			root := got.Commands[got.Selection.Command.Root]
			spellings := map[string]cli.FlagSpellingInspection{}
			for _, spelling := range got.FlagSpellings {
				spellings[spelling.Spelling.Text] = spelling
			}
			hidden := spellings["--hidden"]
			if hidden.ID == 0 || !hidden.Available || hidden.Visible {
				t.Fatalf("hidden spelling = %+v, want inspectable but not visible", hidden)
			}
			if flag := got.Flags[hidden.Flag]; !flag.Hidden || !flag.Available || flag.Visible {
				t.Fatalf("hidden flag = %+v, want hidden declaration inspectable", flag)
			}
			old := spellings["--old"]
			if old.ID == 0 || !old.Available || !old.Visible || old.LifecycleState != cli.LifecycleStateDeprecated {
				t.Fatalf("deprecated visible spelling = %+v", old)
			}
			var remoteEntry cli.CommandEntryInspection
			for _, id := range root.CommandEntries {
				entry := got.CommandEntries[id]
				if entry.Name == "remote" {
					remoteEntry = entry
				}
			}
			if remoteEntry.ID == 0 || !remoteEntry.Hidden || !remoteEntry.Available || remoteEntry.Visible {
				t.Fatalf("provider entry = %+v", remoteEntry)
			}
			if remoteEntry.LifecycleState != cli.LifecycleStateDeprecated || remoteEntry.Provider == 0 {
				t.Fatalf("provider entry lifecycle/provider = %+v", remoteEntry)
			}
			provider, ok := got.CommandProviders[remoteEntry.Provider]
			if !ok || provider.Localization == nil || provider.Localization.DefaultLocale != "de" || provider.Outcome != cli.CommandProviderOutcomeAccepted {
				t.Fatalf("provider-local retention = %+v", provider)
			}
			remote, ok := got.Commands[getInspectionTarget(t, remoteEntry)]
			if !ok || !remote.Hidden || !remote.Available || remote.Visible || remote.LifecycleState != cli.LifecycleStateDeprecated {
				t.Fatalf("hidden provider command = %+v", remote)
			}
			if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
		})
	}
	if providerCalls != 6 || remoteRuns != 1 || rootRuns != 2 {
		t.Fatalf("authorized demand: providers=%d remoteRuns=%d rootRuns=%d", providerCalls, remoteRuns, rootRuns)
	}
}

func getInspectionTarget(t *testing.T, entry cli.CommandEntryInspection) cli.CommandID {
	t.Helper()
	if len(entry.TargetPath) == 0 {
		t.Fatalf("entry %v has no target path", entry.ID)
	}
	return entry.TargetPath[len(entry.TargetPath)-1]
}
