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

// A real accepted literal argument form is positively selected in the public
// Inspection. The aggregate ArgumentFormSelection outcome is not sufficient:
// the form's own Outcome and its identity as the selected form are separately
// observable and must be proved.
func TestLiteralArgumentFormSelectionIsDefinite(t *testing.T) {
	t.Parallel()

	type config struct{}
	definition := cli.Definition[config]{
		Name: "literal-selection",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("fixed")
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	form := root.ArgumentFormAt(0)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"fixed"},
	}
	proof := clitest.Inspect(ctx, app, request)

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		root.ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionSelected),
		root.MatchingArgumentFormsExactly(form),
		form.Outcome(cli.ArgumentFormOutcomeSelected),
		form.Selected(),
	}
	proof.Require(t, inspectionExpectations...)
}

func TestArgumentFormProfileIdentity(t *testing.T) {
	t.Parallel()
	app := profiledArgumentApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	s := schema.Schema()
	r, err := reference.Reference()
	root := s.Commands[s.Root]
	if err != nil {
		t.Fatal("invalid form-profile premise: err is non-nil, want nil")
	}
	if root.Profiles == nil || len(root.Profiles.Cases) != 1 {
		t.Fatal("invalid form-profile premise: root.Profiles == nil || len(root.Profiles.Cases) != 1 = true, want false")
	}
	if len(root.ArgumentForms) != 1 {
		t.Fatalf("invalid form-profile premise: len(root.ArgumentForms) = %d, want %d", len(root.ArgumentForms), 1)
	}

	formID := root.ArgumentForms[0]
	active, fallback := root.Profiles.Cases[0], root.Profiles.Default
	if active == 0 || fallback == 0 || active == fallback || s.ArgumentForms[formID].Profile != fallback || r.ArgumentForms[formID].Profile != fallback {
		t.Fatal("invalid form-profile relation")
	}
	form := clitest.RootCommand().ArgumentFormAt(0)
	correct := form.GrammarProfile(clitest.RootCommand().GrammarProfile(""))
	schema.Require(t, correct)
	reference.Require(t, correct)
}

// Both profile proofs use the same declared fallback argument form.
func profiledArgumentApplication(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Profile, Value string }
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("active", "active")
	})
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
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "active")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("active", func(*cli.CommandBuilder[config]) {})
				cases.Default(func(inactive *cli.CommandBuilder[config]) {
					inactive.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(&form.Config.Value, "value")
					})
				})
			})
		},
	}
	return clitest.Compile(t, definition)
}

func TestDeclarationArgumentFormsTermsAndDomains(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	deployID := declarationCommandID(t, schema, "deploy")
	formID := schema.Commands[deployID].ArgumentForms[0]
	formSchema := schema.ArgumentForms[formID]
	if len(formSchema.Terms) != 5 {
		t.Fatalf("compiled argument-form oracle (check 1): len(formSchema.Terms) = %d, want %d", len(formSchema.Terms), 5)
	}
	if formSchema.LifecycleState != cli.LifecycleStateDeprecated {
		t.Fatal("compiled argument-form oracle (check 2): formSchema.LifecycleState != cli.LifecycleStateDeprecated = true, want false")
	}

	deploy := clitest.Command("deploy")
	form := deploy.ArgumentFormAt(0)
	literal := deploy.ArgumentLiteral("to")
	target := deploy.Argument("target")
	secret := deploy.Argument("secret")
	code := deploy.Argument("code")
	tags := deploy.Argument("tags")
	targetDomain := target.Value().Domain(cli.ValueDomainUseDestination)
	schemaExpectations := []clitest.SchemaExpectation{
		deploy.ArgumentFormsExactly(form),
		form.Exists(),
		form.Origin(cli.DeclarationOriginApplication),
		form.Lifecycle(cli.LifecycleStateDeprecated),
		form.Reachability(cli.ReachabilityReachable),
		form.TermsExactly(literal, target, secret, code, tags),
		form.TermAt(0).Kind(cli.ArgumentTermLiteral),
		literal.Kind(cli.ArgumentTermLiteral),
		literal.Lifecycle(cli.LifecycleStateCurrent),
		literal.NotReplaced(),
		target.Kind(cli.ArgumentTermValue),
		target.Description("target service"),
		target.Lifecycle(cli.LifecycleStateCurrent),
		target.NotReplaced(),
		target.Value().Type(cli.ValueType{
			Kind: cli.ValueKindCustom,
		}),
		targetDomain.EntriesExactly(targetDomain.Entry("api"), targetDomain.Entry("web")),
		targetDomain.Entry("api").Origin(cli.DeclarationOriginApplication),
		secret.Kind(cli.ArgumentTermValue),
		secret.SourceSensitive(),
		code.Kind(cli.ArgumentTermTokens),
		code.HasTokenLanguage(),
		code.TokenLanguageFragmentsExactly("<owner>", "<repo>"),
		tags.Kind(cli.ArgumentTermSequence),
		tags.Minimal(),
	}
	schemaResult.Require(t, schemaExpectations...)
	reference2 := clitest.Reference(app, cli.ReferenceOptions{})
	referenceExpectations := []clitest.ReferenceExpectation{
		target.Kind(cli.ArgumentTermValue),
		code.HasTokenLanguage(),
		code.TokenLanguageFragmentsExactly("<owner>", "<repo>"),
		secret.SourceSensitive(),
	}
	reference2.Require(t, referenceExpectations...)
}
