package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A Diagnostic limit does not open a closed declaration catalog. Failed
// materialization does, independently of the retained Diagnostic count.
func TestCatalogAbsenceAuthority(t *testing.T) {
	t.Parallel()
	const missing = 987654321
	cases := []struct {
		name   string
		absent clitest.InspectionExpectation
	}{
		{
			name:   "action entry",
			absent: clitest.ActionEntryByID(missing).DoesNotExist(),
		},
		{
			name:   "flag",
			absent: clitest.FlagByID(missing).DoesNotExist(),
		},
		{
			name:   "command entry",
			absent: clitest.CommandEntryByID(missing).DoesNotExist(),
		},
		{
			name:   "argument form",
			absent: clitest.ArgumentFormByID(missing).DoesNotExist(),
		},
		{
			name:   "environment input",
			absent: clitest.EnvironmentInputByID(missing).DoesNotExist(),
		},
	}
	for _, mode := range []string{"closed", "limited"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			result := catalogInspection(t, mode)
			var checks []clitest.InspectionExpectation
			if mode == "limited" {
				checks = append(checks, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
			}
			for _, c := range cases {
				checks = append(checks, c.absent)
			}
			result.Require(t, checks...)
		})
	}
	t.Run("open", func(t *testing.T) {
		t.Parallel()
		result := catalogInspection(t, "open")
		result.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
	})
}

func catalogInspection(t *testing.T, mode string) clitest.InspectionResult {
	t.Helper()
	type config struct{ A, B bool }
	cause := errors.New("command provider failed")
	var calls int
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
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			if mode == "open" {
				provideCommands := func(context.Context, *cli.CommandBatch[config]) error { calls++; return cause }
				root.Subcommands.CommandsFrom(provideCommands)
			}
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--a", "--b"},
	}
	if mode == "limited" {
		request = cli.InspectionRequest{
			Limits: cli.AnalysisLimits{
				Diagnostics: 1,
			},
		}
	}
	if mode == "open" {
		request.Args = append(request.Args, "child")
	}
	ctx := t.Context()
	result := clitest.Inspect(ctx, app, request)
	i, err := result.Inspection()
	root, ok := i.Commands[i.Selection.Command.Root]
	if !ok {
		t.Fatal("missing root premise")
	}
	switch mode {
	case "closed":
		if err != nil {
			t.Fatal("invalid closed catalog (check 1): err is non-nil, want nil")
		}
		if i.Truncated {
			t.Fatal("invalid closed catalog (check 2): i.Truncated = true, want false")
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("invalid closed catalog (check 3): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 0 {
			t.Fatalf("invalid closed catalog (check 4): calls = %v, want %v", calls, 0)
		}

	case "limited":
		if err == nil {
			t.Fatal("invalid limited catalog (check 1): err is nil, want non-nil")
		}
		if !i.Truncated {
			t.Fatal("invalid limited catalog (check 2): i.Truncated = false, want true")
		}
		if len(i.Diagnostics) != 1 {
			t.Fatalf("invalid limited catalog (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("invalid limited catalog (check 4): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 0 {
			t.Fatalf("invalid limited catalog (check 5): calls = %v, want %v", calls, 0)
		}

	case "open":
		if !errors.Is(err, cause) {
			t.Fatal("invalid open catalog (check 1): !errors.Is(err, cause) = true, want false")
		}
		if i.Truncated {
			t.Fatal("invalid open catalog (check 2): i.Truncated = true, want false")
		}
		if root.NamespaceCompleteness == cli.CommandNamespaceComplete {
			t.Fatal("invalid open catalog (check 3): root.NamespaceCompleteness == cli.CommandNamespaceComplete = true, want false")
		}
		if calls != 1 {
			t.Fatalf("invalid open catalog (check 4): calls = %v, want %v", calls, 1)
		}

	default:
		t.Fatal("unknown catalog state")
	}
	const missing = 987654321
	if _, ok := i.ActionEntries[missing]; ok {
		t.Fatal("unexpected action entry")
	}
	if _, ok := i.Flags[missing]; ok {
		t.Fatal("unexpected flag")
	}
	if _, ok := i.CommandEntries[missing]; ok {
		t.Fatal("unexpected command entry")
	}
	if _, ok := i.ArgumentForms[missing]; ok {
		t.Fatal("unexpected argument form")
	}
	if _, ok := i.EnvironmentInputs[missing]; ok {
		t.Fatal("unexpected environment input")
	}
	return result
}

// Empty acquisition and acquisition not started are different facts.
func TestTokenAcquisitionEmptyAndEarlyRejection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		early bool
	}{
		{name: "empty", early: false},
		{name: "early", early: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := func(context.Context, *struct{}) error { return nil }
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Run: run,
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{}
			if tc.early {
				request.Limits.Diagnostics = -1
			}
			ctx := t.Context()
			result := clitest.Inspect(ctx, app, request)
			i, err := result.Inspection()
			if i.Truncated {
				t.Fatal("unexpected token premise (check 1): i.Truncated = true, want false")
			}
			if len(i.Tokens) != 0 {
				t.Fatal("unexpected token premise (check 2): len(i.Tokens) != 0 = true, want false")
			}

			if tc.early {
				if err == nil {
					t.Fatal("invalid early rejection (check 1): err is nil, want non-nil")
				}
				if len(i.Commands) != 0 {
					t.Fatalf("invalid early rejection (check 2): len(i.Commands) = %d, want %d", len(i.Commands), 0)
				}
				if len(cli.Diagnostics(err).Diagnostics) == 0 {
					t.Fatal("invalid early rejection (check 3): len(cli.Diagnostics(err).Diagnostics) == 0 = true, want false")
				}
				result.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
				return
			}
			if err != nil {
				t.Fatal("invalid completed empty acquisition (check 1): err is non-nil, want nil")
			}
			if i.Status != cli.InspectionStatusReady {
				t.Fatalf("invalid completed empty acquisition (check 2): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
			}
		})
	}
}
