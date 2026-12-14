package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestExpectedDomainDependencyAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Region, Mode string }
	cause := errors.New("provider independent failure")
	for _, fail := range []bool{false, true} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Run: run,
			Declare: func(b *cli.CommandBuilder[config]) {
				region := b.Values.String(&b.Config.Region)
				b.Values.Default(region, "region")
				domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
					d.Value("one", "one")
					return nil
				}, region)
				mode := b.Values.Value(&b.Config.Mode, domain)
				b.Flags.ValueFor(mode).Long("mode")
				provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
					if fail {
						return cause
					}
					return nil
				}
				b.Subcommands.CommandsFrom(provideCommands)
			},
		}
		app := clitest.Compile(t, definition)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--mode", "one"},
		}
		proof := clitest.Inspect(ctx, app, request)
		raw, err := proof.Inspection()
		root := raw.Commands[raw.CommandOrder[0]]
		if raw.Truncated {
			t.Fatal("invalid fixture (check 1): raw.Truncated = true, want false")
		}
		if len(raw.ValueDomains) != 1 {
			t.Fatal("invalid fixture (check 2): len(raw.ValueDomains) != 1 = true, want false")
		}
		if len(raw.ValueDomains[0].Dependencies) != 1 {
			t.Fatal("invalid fixture (check 3): len(raw.ValueDomains[0].Dependencies) != 1 = true, want false")
		}
		if len(root.Values) < 2 {
			t.Fatal("invalid fixture (check 4): len(root.Values) < 2 = true, want false")
		}

		loc := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
		expected := clitest.RootCommand().ValueAt(0)
		if fail {
			if !errors.Is(err, cause) {
				t.Fatal("incomplete namespace premise failed (check 1): !errors.Is(err, cause) = true, want false")
			}
			if root.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
				t.Fatal("incomplete namespace premise failed (check 2): root.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
			}

			f := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
			proof.Require(t, f, loc.DependenciesExactly(expected))
			continue
		}
		if err != nil {
			t.Fatal("complete premise failed (check 1): err is non-nil, want nil")
		}
		if raw.Status != cli.InspectionStatusReady {
			t.Fatalf("complete premise failed (check 2): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("complete premise failed (check 3): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}

		proof.Require(t, loc.DependenciesExactly(expected))
	}
}
