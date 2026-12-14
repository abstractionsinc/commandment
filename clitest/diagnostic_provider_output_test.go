package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticProviderOutputIdentity(t *testing.T) {
	t.Parallel()
	for _, protected := range []bool{false, true} {
		name := "public"
		if protected {
			name = "protected"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := cli.CommandProviderOutputLocator{
				Index:    1,
				Kind:     cli.CommandEntryAlias,
				Key:      "source-key",
				Location: "source-location",
			}
			if protected {
				want = cli.CommandProviderOutputLocator{
					Kind:     cli.CommandEntryShortcut,
					Redacted: true,
				}
			}
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[struct{}]) error {
						if protected {
							b.Shortcut(cli.CommandPath{"absent"}, cli.CommandShortcut{
								Name: "broken",
								Args: []string{"--help"},
							}, cli.Source.Key("secret-provider-key"), cli.Source.Location("secret-provider-location"), cli.Source.Sensitive())
						} else {
							b.Command(cli.Command[struct{}]{
								Name: "discarded",
							})
							b.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{
								Name: "broken",
							}, cli.Source.Key("source-key"), cli.Source.Location("source-location"))
						}
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)
			diagnostic := clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch)
			check := func(ds []cli.Diagnostic) {
				t.Helper()
				if len(ds) != 1 {
					t.Fatalf("invalid provider output premise: len(ds) = %d, want %d", len(ds), 1)
				}
				if ds[0].Code != cli.DiagnosticInvalidCommandBatch {
					t.Fatalf("invalid provider output premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticInvalidCommandBatch)
				}
				if ds[0].Provider == 0 {
					t.Fatal("invalid provider output premise: ds[0].Provider == 0 = true, want false")
				}
				if ds[0].ProviderOutput == nil || *ds[0].ProviderOutput != want {
					t.Fatal("invalid provider output premise: ds[0].ProviderOutput == nil || *ds[0].ProviderOutput != want = true, want false")
				}
			}
			ctx := t.Context()
			request := cli.InspectionRequest{
				Args: []string{"missing"},
			}
			inspection := clitest.Inspect(ctx, app, request)
			i, err := inspection.Inspection()
			if err == nil {
				t.Fatal("expected complete rejected provider inspection (check 1): err is nil, want non-nil")
			}
			if i.Truncated {
				t.Fatal("expected complete rejected provider inspection (check 2): i.Truncated = true, want false")
			}

			check(i.Diagnostics)
			inspection.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ProviderOutput(want))
			completionRequest := cli.CompletionRequest{
				Args: []string{""},
				Cursor: cli.CompletionCursor{
					Argument: 0,
				},
			}
			completion := clitest.Complete(ctx, app, completionRequest)
			c, completionErr := completion.Completion()
			if completionErr == nil {
				t.Fatal("expected rejected provider completion with complete diagnostics (check 1): completionErr is nil, want non-nil")
			}
			if c.DiagnosticsTruncated {
				t.Fatal("expected rejected provider completion with complete diagnostics (check 2): c.DiagnosticsTruncated = true, want false")
			}

			check(c.Diagnostics)
			completion.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ProviderOutput(want))
			for _, failure := range []error{err, completionErr} {
				detached := clitest.Diagnostics(failure)
				check(detached.Report().Diagnostics)
				detached.Require(t, diagnostic.ProviderOutput(want))
			}
		})
	}
}
