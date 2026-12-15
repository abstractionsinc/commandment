package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func completionDiagnosticsContainCode(diagnostics []cli.Diagnostic, code cli.DiagnosticCode) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}

func TestCompletionPreservesLateDefaultSelectionFailure(t *testing.T) {
	t.Parallel()
	type config struct {
		Selector string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Flags.ValueFor(selector).Long("selector")
			firstCommand := cli.Command[struct{}]{
				Name: "first",
			}
			root.Subcommands.Command(firstCommand).
				DefaultWhen(root.When.Matches(selector, "a"))
			secondCommand := cli.Command[struct{}]{
				Name: "second",
			}
			root.Subcommands.Command(secondCommand).
				DefaultWhen(root.When.Matches(selector, ".*"))
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--selector", "a", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
	}

	result, err := app.Complete(t.Context(), request)
	if err == nil {
		t.Fatal("Complete() error = nil, want ambiguous default failure")
	}
	diagnostics := cli.Diagnostics(err).Diagnostics
	if len(diagnostics) == 0 || diagnostics[0].Code != cli.DiagnosticAmbiguousCommandDefault {
		t.Fatalf("Complete() diagnostics = %#v, want ambiguous command default", diagnostics)
	}
	if !result.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
}

func TestCompletionPreservesIndependentLateFailures(t *testing.T) {
	t.Parallel()
	type config struct {
		Selector string
		Late     string
		Visible  bool
	}
	cause := errors.New("late default supply failure")
	var late cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Flags.ValueFor(selector).Long("selector")

			firstCommand := cli.Command[struct{}]{
				Name: "first",
			}
			root.Subcommands.Command(firstCommand).
				DefaultWhen(root.When.Matches(selector, "a"))
			secondCommand := cli.Command[struct{}]{
				Name: "second",
			}
			root.Subcommands.Command(secondCommand).
				DefaultWhen(root.When.Matches(selector, ".*"))

			late = root.Values.String(&root.Config.Late)
			visible := root.Flags.Bool(&root.Config.Visible)
			visible.Long("visible")
			visible.VisibleWhen(root.When.Resolved(late))
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--selector", "a", ""}
	cursor := cli.CompletionCursor{
		Argument: 2,
	}
	controlDefaults := []cli.DefaultProvider{
		cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
			supply.Set(late, "ready")
			return nil
		}),
	}
	controlRequest := cli.CompletionRequest{
		Args:     args,
		Cursor:   cursor,
		Defaults: controlDefaults,
	}

	controlResult, controlErr := app.Complete(t.Context(), controlRequest)
	if controlErr == nil {
		t.Fatal("control Complete() error = nil, want ambiguous default failure")
	}
	controlDiagnostics := cli.Diagnostics(controlErr).Diagnostics
	if !completionDiagnosticsContainCode(controlDiagnostics, cli.DiagnosticAmbiguousCommandDefault) {
		t.Fatalf("control Complete() diagnostics = %#v, want ambiguous command default", controlDiagnostics)
	}
	if !controlResult.Partial {
		t.Fatal("control Completion.Partial = false, want true")
	}

	failingDefaults := []cli.DefaultProvider{
		cli.DefaultsFor[config](func(context.Context, *cli.DefaultSupply[config]) error {
			return cause
		}),
	}
	request := cli.CompletionRequest{
		Args:     args,
		Cursor:   cursor,
		Defaults: failingDefaults,
	}
	result, err := app.Complete(t.Context(), request)
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want default supply cause", err)
	}
	diagnostics := cli.Diagnostics(err).Diagnostics
	if !completionDiagnosticsContainCode(diagnostics, cli.DiagnosticAmbiguousCommandDefault) {
		t.Fatalf("Complete() diagnostics = %#v, want ambiguous command default", diagnostics)
	}
	if !completionDiagnosticsContainCode(diagnostics, cli.DiagnosticDefaultSupplyFailure) {
		t.Fatalf("Complete() diagnostics = %#v, want default supply failure", diagnostics)
	}
	if !result.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
}

func TestCompletionPreservesDefaultSelectionAndLaterFactFailures(t *testing.T) {
	t.Parallel()
	type config struct {
		Selector string
		Fact     string
	}
	cause := errors.New("late fact supply failure")
	var fact cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Flags.ValueFor(selector).Long("selector")

			firstCommand := cli.Command[struct{}]{
				Name: "first",
			}
			root.Subcommands.Command(firstCommand).
				DefaultWhen(root.When.Matches(selector, "a"))
			secondCommand := cli.Command[struct{}]{
				Name: "second",
			}
			root.Subcommands.Command(secondCommand).
				DefaultWhen(root.When.Matches(selector, ".*"))

			fact = root.Facts.Require(&root.Config.Fact)
			thirdCommand := cli.Command[struct{}]{
				Name: "third",
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.VisibleWhen(root.When.Resolved(fact))
				},
			}
			root.Subcommands.Command(thirdCommand)
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--selector", "a", ""}
	cursor := cli.CompletionCursor{
		Argument: 2,
	}
	controlFacts := []cli.FactProvider{
		cli.FactsFor[config](func(_ context.Context, supply *cli.FactSupply[config]) error {
			supply.Set(fact, "ready")
			return nil
		}),
	}
	controlRequest := cli.CompletionRequest{
		Args:   args,
		Cursor: cursor,
		Facts:  controlFacts,
	}
	controlResult, controlErr := app.Complete(t.Context(), controlRequest)
	if controlErr == nil {
		t.Fatal("control Complete() error = nil, want ambiguous default failure")
	}
	controlDiagnostics := cli.Diagnostics(controlErr).Diagnostics
	if !completionDiagnosticsContainCode(controlDiagnostics, cli.DiagnosticAmbiguousCommandDefault) {
		t.Fatalf("control Complete() diagnostics = %#v, want ambiguous command default", controlDiagnostics)
	}
	if !controlResult.Partial {
		t.Fatal("control Completion.Partial = false, want true")
	}

	failingFacts := []cli.FactProvider{
		cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error {
			return cause
		}),
	}
	request := cli.CompletionRequest{
		Args:   args,
		Cursor: cursor,
		Facts:  failingFacts,
	}
	result, err := app.Complete(t.Context(), request)
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want fact supply cause", err)
	}
	diagnostics := cli.Diagnostics(err).Diagnostics
	ambiguousDefaults := 0
	factSupplyFailures := 0
	for _, diagnostic := range diagnostics {
		switch diagnostic.Code {
		case cli.DiagnosticAmbiguousCommandDefault:
			ambiguousDefaults++
		case cli.DiagnosticFactSupplyFailure:
			factSupplyFailures++
		default:
			// Other diagnostic codes are not counted by this assertion.
		}
	}
	if ambiguousDefaults != 1 || factSupplyFailures != 1 {
		t.Fatalf(
			"Complete() diagnostics = %#v, want one ambiguous command default and one fact supply failure",
			diagnostics,
		)
	}
	if !result.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
}

func TestCompletionCarriesGrammarDiagnosticsAndTruncation(t *testing.T) {
	t.Parallel()

	type config struct {
		Output  string
		Verbose bool
	}
	declare := func(root *cli.CommandBuilder[config]) {
		root.Flags.String(&root.Config.Output).
			Long("output").
			ValueForms(cli.FlagValueFormSeparate)
		root.Flags.Bool(&root.Config.Verbose).Long("verbose")
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--output", "--verbose", ""},
		Cursor: cli.CompletionCursor{
			Argument: 2,
		},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}

	proof := clitest.Complete(t.Context(), app, request)
	completion, err := proof.Completion()
	if err == nil {
		t.Fatal("Complete() error = nil, want missing-value failure")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticAt(0).Code(cli.DiagnosticMissingValue),
		clitest.DiagnosticsTruncated(),
	)
	if len(completion.Diagnostics) != 1 || completion.Diagnostics[0].Code != cli.DiagnosticMissingValue {
		t.Fatalf("Completion.Diagnostics = %#v", completion.Diagnostics)
	}
	diagnostic := completion.Diagnostics[0]
	for _, origin := range diagnostic.Origins {
		if _, ok := completion.Origins[origin]; !ok {
			t.Fatalf("Completion Diagnostic origin %v is absent from detached origin graph", origin)
		}
	}
	if diagnostic.Span != nil {
		if _, ok := completion.Sources[diagnostic.Span.Source]; !ok {
			t.Fatalf("Completion Diagnostic source %v is absent from detached source graph", diagnostic.Span.Source)
		}
	}
	if !completion.DiagnosticsTruncated {
		t.Fatal("Completion.DiagnosticsTruncated = false, want true")
	}
	if !completion.Partial {
		t.Fatal("Completion.Partial = false, want true")
	}
	if completion.Truncated {
		t.Fatal("Completion.Truncated = true, diagnostic truncation must remain independent")
	}
	// Remove only the diagnostic budget. The one caused diagnostic remains
	// attached without the budget-exhaustion flag; item truncation is separate.
	unlimited := request
	unlimited.Limits.Diagnostics = 0
	full, fullErr := app.Complete(t.Context(), unlimited)
	if fullErr == nil || len(full.Diagnostics) == 0 || full.DiagnosticsTruncated || !full.Partial || full.Truncated {
		t.Fatalf("unbounded diagnostic control: error=%v diagnostics=%#v diagnostic-truncated=%v partial=%v item-truncated=%v", fullErr, full.Diagnostics, full.DiagnosticsTruncated, full.Partial, full.Truncated)
	}
	missing := 0
	for _, item := range full.Diagnostics {
		if item.Code == cli.DiagnosticMissingValue {
			missing++
		}
		for _, origin := range item.Origins {
			if _, ok := full.Origins[origin]; !ok {
				t.Fatalf("unbounded diagnostic origin %v absent from detached graph", origin)
			}
		}
		if item.Span != nil {
			if _, ok := full.Sources[item.Span.Source]; !ok {
				t.Fatalf("unbounded diagnostic source %v absent from detached graph", item.Span.Source)
			}
		}
	}
	if missing == 0 {
		t.Fatalf("missing-value diagnostic lost on unbounded rerun: %#v", full.Diagnostics)
	}
}

func TestCompletionConservesAvailabilityConditionState(t *testing.T) {
	t.Parallel()

	type config struct {
		Gate string
		Name string
	}
	cause := errors.New("availability dependency failure")
	gateLanguage := cli.ValueCodec[string]{
		Name: "gate",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", cause
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	declareChild := func(root *cli.CommandBuilder[config], condition cli.Condition) {
		command := cli.Command[config]{
			Name:    "child",
			Aliases: cli.Aliases("alias"),
			Declare: func(child *cli.CommandBuilder[config]) {
				child.AvailableWhen(condition)
				child.Arguments.String(&child.Config.Name, "name").Optional()
				shortcut := cli.CommandShortcut{
					Name: "quick",
					Args: []string{"fixed"},
				}
				child.Shortcut(shortcut)
			},
		}
		root.Subcommands.Command(command)
	}

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.Value(&root.Config.Gate, gateLanguage)
				root.Flags.ValueFor(gate).Long("gate")
				declareChild(root, root.When.Equal(gate, "on"))
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"--gate", "boom", "ch"},
			Cursor: cli.CompletionCursor{
				Argument: 2,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if !errors.Is(err, cause) {
			t.Fatalf("Complete() error = %v, want availability dependency cause", err)
		}
		assertCompletionOmitsAvailabilityEntries(t, result)
	})

	t.Run("unsatisfied", func(t *testing.T) {
		t.Parallel()

		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.String(&root.Config.Gate)
				root.Values.Default(gate, "off")
				declareChild(root, root.When.Equal(gate, "on"))
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args: []string{"ch"},
			Cursor: cli.CompletionCursor{
				Argument: 0,
				Byte:     2,
			},
		}
		result, err := app.Complete(t.Context(), request)
		if err != nil {
			t.Fatalf("Complete() error = %v", err)
		}
		assertCompletionOmitsAvailabilityEntries(t, result)
	})
}

func assertCompletionOmitsAvailabilityEntries(t *testing.T, result cli.Completion) {
	t.Helper()
	for _, item := range result.Items {
		switch item.Value {
		case "child", "alias", "quick":
			t.Fatalf("Completion exposed unavailable entry %q: %#v", item.Value, result)
		}
	}
}

func TestCompletionAmbiguousCommandDefaultsPreserveIndependentConditionFailure(t *testing.T) {
	t.Parallel()

	type config struct {
		Selector string
		Gate     string
	}
	cause := errors.New("default condition computation failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			gate := root.Values.Derive(
				&root.Config.Gate,
				cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					return "", cause
				}).From(selector),
			)
			first := cli.Command[struct{}]{
				Name: "first",
			}
			root.Subcommands.Command(first).DefaultWhen(root.When.Matches(selector, "a"))
			second := cli.Command[struct{}]{
				Name: "second",
			}
			root.Subcommands.Command(second).DefaultWhen(root.When.Matches(selector, ".*"))
			third := cli.Command[struct{}]{
				Name: "third",
			}
			root.Subcommands.Command(third).DefaultWhen(root.When.Resolved(gate))
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}

	proof := clitest.Complete(t.Context(), app, request)
	_, err := proof.Completion()
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want condition computation cause", err)
	}
	proof.Require(t,
		clitest.FailsWith(
			clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
			clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Present(),
			clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present(),
		),
		clitest.CompletionPartial(),
	)
}
