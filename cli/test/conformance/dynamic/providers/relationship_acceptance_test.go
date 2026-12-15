package conformance

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderInvalidEffectiveRelationshipPreservesPeer(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"alias", "shortcut"} {
		for _, path := range []bool{false, true} {
			for _, reverse := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/path=%t/reverse=%t", kind, path, reverse), func(t *testing.T) {
					t.Parallel()
					invalidCalls, validCalls := 0, 0
					testDefinition := cli.Definition[struct{}]{
						Name: "tool", Release: cli.Release.Ordered("2", "1", "2"),
						Declare: func(root *cli.CommandBuilder[struct{}]) {
							invalid := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
								invalidCalls++
								old := batch.Command(cli.Command[struct{}]{Name: "old", Release: cli.ReleaseLifecycle{RemovedIn: "2"}})
								life := cli.ReleaseLifecycle{IntroducedIn: "2"}
								alias := cli.CommandAlias{Name: "alias", Release: life}
								shortcut := cli.CommandShortcut{Name: "shortcut", Args: []string{"--extra", "v"}, Release: life}
								switch {
								case kind == "alias" && path:
									batch.Alias(cli.CommandPath{"old"}, alias)
								case kind == "alias":
									batch.Alias(old, alias)
								case path:
									batch.Shortcut(cli.CommandPath{"old"}, shortcut)
								default:
									batch.Shortcut(old, shortcut)
								}
								return nil
							}
							valid := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
								validCalls++
								batch.Command(cli.Command[struct{}]{Name: "survivor"})
								return nil
							}
							if reverse {
								root.Subcommands.CommandsFrom(valid)
								root.Subcommands.CommandsFrom(invalid)
							} else {
								root.Subcommands.CommandsFrom(invalid)
								root.Subcommands.CommandsFrom(valid)
							}
						},
					}
					app := clitest.Compile(t, testDefinition)
					in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"survivor"}})
					counts := map[cli.CommandProviderOutcome]int{}
					for _, provider := range in.CommandProviders {
						counts[provider.Outcome]++
						if provider.Outcome == cli.CommandProviderOutcomeInvalid && len(provider.CommandEntries) != 0 {
							t.Fatal("invalid provider published entries")
						}
						if provider.Outcome == cli.CommandProviderOutcomeAccepted && (len(provider.CommandEntries) != 1 || in.CommandEntries[provider.CommandEntries[0]].Name != "survivor") {
							t.Fatalf("accepted peer entries=%v", provider.CommandEntries)
						}
					}
					if err == nil || counts[cli.CommandProviderOutcomeAccepted] != 1 || counts[cli.CommandProviderOutcomeInvalid] != 1 || invalidCalls != 1 || validCalls != 1 {
						t.Fatalf("outcomes=%v calls=(%d,%d) err=%v", counts, invalidCalls, validCalls, err)
					}
				})
			}
		}
	}
}
