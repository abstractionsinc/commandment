package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An implicit term locator may use the command's only argument form, but
// cannot choose between forms even when the requested name is unique.
func TestArgumentTermConvenienceRequiresOneForm(t *testing.T) {
	t.Parallel()
	type config struct {
		Environment, Other string
		A, B               bool
	}
	for _, forms := range []int{0, 1, 2} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Run: run,
			Declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
				root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
				if forms > 0 {
					v := root.Values.String(&root.Config.Environment)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("fixed"); form.ValueFor(v, "environment") })
				}
				if forms > 1 {
					v := root.Values.String(&root.Config.Other)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("other"); form.ValueFor(v, "other") })
				}
			},
		}
		app := clitest.Compile(t, definition)
		schema := clitest.Schema(app)
		observedSchema := schema.Schema()
		if len(observedSchema.Commands[observedSchema.Root].ArgumentForms) != forms {
			t.Fatalf("declared form count %d not published", forms)
		}
		ref := clitest.Reference(app, cli.ReferenceOptions{})
		args := []string{"--a", "--b"}
		if forms > 0 {
			args = append(args, "fixed", "earth")
		}
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: args,
		}
		inspected := clitest.Inspect(ctx, app, request)
		observed, err := inspected.Inspection()
		if err != nil {
			t.Fatal("invalid argument premise: forms (check 1): err is non-nil, want nil")
		}
		if observed.Truncated {
			t.Fatal("invalid argument premise: forms (check 2): observed.Truncated = true, want false")
		}
		if observed.Status != cli.InspectionStatusReady {
			t.Fatalf("invalid argument premise: forms (check 3): observed.Status = %v, want %v", observed.Status, cli.InspectionStatusReady)
		}

		root := clitest.RootCommand()
		name, literal := root.Argument("environment"), root.ArgumentLiteral("fixed")
		var positives []clitest.DeclarationExpectation
		switch forms {
		case 0:
			positives = []clitest.DeclarationExpectation{name.DoesNotExist(), literal.DoesNotExist()}
		case 1:
			positives = []clitest.DeclarationExpectation{name.Exists(), literal.Exists(), root.Argument("missing").DoesNotExist(), root.ArgumentLiteral("missing").DoesNotExist()}
		case 2:
			positives = []clitest.DeclarationExpectation{root.ArgumentFormAt(0).Term("environment").Exists(), root.ArgumentFormAt(0).Literal("fixed").Exists(), root.ArgumentFormAt(1).Term("other").Exists()}
		}
		for _, e := range positives {
			schema.Require(t, e)
			ref.Require(t, e)
			inspected.Require(t, e)
		}
		if forms == 1 {
			ctx := t.Context()
			request := cli.InspectionRequest{
				Args: []string{"fixed", "earth"},
				Limits: cli.AnalysisLimits{
					Diagnostics: 1,
				},
			}
			limited := clitest.Inspect(ctx, app, request)
			partial, err := limited.Inspection()
			if err == nil {
				t.Fatal("invalid truncated argument premise (check 1): err is nil, want non-nil")
			}
			if !partial.Truncated {
				t.Fatal("invalid truncated argument premise (check 2): partial.Truncated = false, want true")
			}
			if len(partial.Diagnostics) != 1 {
				t.Fatalf("invalid truncated argument premise (check 3): len(partial.Diagnostics) = %d, want %d", len(partial.Diagnostics), 1)
			}

			failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
			expectations := []clitest.InspectionExpectation{
				failure,
				clitest.InspectionTruncated(),
				name.Exists(),
				root.Argument("missing").Value().StateIfObserved(cli.ResolutionStateResolved),
				clitest.CommandByID(999999).DefaultAt(0).DoesNotExist(),
			}
			limited.Require(t, expectations...)
		}
	}
}
