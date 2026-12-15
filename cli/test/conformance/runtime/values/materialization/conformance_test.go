package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type operationPreparationValueConfig struct{ Value string }

type operationPreparationSourceDerivedConfig struct {
	Source  string
	Derived string
}

func TestRunAndInspectionPreserveDefaultSupplyFailureAfterSelection(t *testing.T) {
	t.Parallel()
	type config = operationPreparationValueConfig
	cause := errors.New("default supply")
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "default-failure",
		Run:  func(context.Context, *config) error { handlerCalled = true; return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Defaults: []cli.DefaultProvider{
			cli.DefaultsFor[config](func(context.Context, *cli.DefaultSupply[config]) error { return cause }),
		},
	}

	if err := app.Run(t.Context(), request); !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want %v", err, cause)
	}
	if handlerCalled {
		t.Fatal("Run() executed handler after default-supply failure")
	}
	inspectionRequest := cli.InspectionRequest{
		Defaults: request.Defaults,
	}
	proof := clitest.Inspect(t.Context(), app, inspectionRequest)
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticDefaultSupplyFailure).Present()),
	)
	inspection, inspectErr := proof.Inspection()
	if !errors.Is(inspectErr, cause) {
		t.Fatalf("Inspect() error = %v, want %v", inspectErr, cause)
	}
	if inspection.ExecutionAdmission.Status != cli.ExecutionAdmissionBlocked || len(inspection.ExecutionAdmission.BlockingDiagnosticIndexes) != 1 {
		t.Fatalf("Inspect() admission = %#v", inspection.ExecutionAdmission)
	}
	if handlerCalled {
		t.Fatal("Inspect() executed handler after default-supply failure")
	}
}

func TestRunAndInspectionBlockedDerivedValueRemainIncomplete(t *testing.T) {
	t.Parallel()
	type config = operationPreparationSourceDerivedConfig
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "derived-incomplete",
		Declare: func(root *cli.CommandBuilder[config]) {
			source := root.Values.String(&root.Config.Source)
			root.Values.Derive(
				&root.Config.Derived,
				cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
					value, _ := deps.Get(source)
					return value, nil
				}).From(source),
			)
		},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return nil
		},
	}
	app := clitest.Compile(t, definition)

	runErr := app.Run(t.Context(), cli.RunRequest{})
	if runErr == nil {
		t.Fatal("Run() error = nil, want incomplete invocation to fail closed")
	}
	if handlerCalled {
		t.Fatal("Run() executed handler for incomplete invocation")
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.InspectionIncomplete())
}

type valueDerivedSensitivityConfig struct {
	Secret           string
	Input            string
	Derived          string
	SensitiveDerived string
	PlainDerived     string
}

func TestDerivedValuePropagatesSensitivityFromEffectiveDependency(t *testing.T) {
	t.Parallel()

	type config = valueDerivedSensitivityConfig
	declare := func(root *cli.CommandBuilder[config]) {
		secret := root.Values.String(&root.Config.Secret).Sensitive()
		root.Flags.ValueFor(secret).Long("secret").Sensitive()
		derive := func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
			value, ok := dependencies.Get(secret)
			if !ok {
				return "", errors.New("secret dependency unavailable")
			}
			return "derived:" + value, nil
		}
		producer := cli.Value.ComputedBy(derive).From(secret)
		derived := root.Values.Derive(&root.Config.Derived, producer)
		root.Rule.Require(derived)
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	derived := clitest.RootCommand().ValueAt(1)
	request := cli.InspectionRequest{
		Args: []string{"--secret", "classified"},
	}

	clitest.Inspect(t.Context(), app, request).Require(t,
		derived.Resolved(),
		derived.Sensitive(),
		derived.Redacted(),
	)
}

func TestDerivedValueDoesNotInventSensitivityForNonsensitiveDependency(t *testing.T) {
	t.Parallel()

	type config = valueDerivedSensitivityConfig
	declare := func(root *cli.CommandBuilder[config]) {
		input := root.Values.String(&root.Config.Secret)
		root.Flags.ValueFor(input).Long("input")
		derive := func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
			value, ok := dependencies.Get(input)
			if !ok {
				return "", errors.New("input dependency unavailable")
			}
			return "derived:" + value, nil
		}
		producer := cli.Value.ComputedBy(derive).From(input)
		derived := root.Values.Derive(&root.Config.Derived, producer)
		root.Rule.Require(derived)
	}
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: declare,
	}
	app := clitest.Compile(t, definition)
	derived := clitest.RootCommand().ValueAt(1)
	request := cli.InspectionRequest{
		Args: []string{"--input", "ordinary"},
	}

	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		derived.Resolved(),
	)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) < 2 {
		t.Fatalf("root values = %#v, want derived destination", root.Values)
	}
	if inspection.Values[root.Values[1]].Sensitive {
		t.Fatal("nonsensitive dependency made derived value sensitive")
	}
}

type valueShortcutFixedDefaultRootConfig struct{}

type valueShortcutFixedDefaultChildConfig struct {
	Mode string
	Name string
}

func TestShortcutFixedInputAndFallbackDefaultKeepDistinctProvenance(t *testing.T) {
	t.Parallel()

	type rootConfig = valueShortcutFixedDefaultRootConfig
	type childConfig = valueShortcutFixedDefaultChildConfig
	var ran childConfig
	declareChild := func(command *cli.CommandBuilder[childConfig]) {
		mode := command.Values.String(&command.Config.Mode)
		name := command.Values.String(&command.Config.Name)
		command.Flags.ValueFor(mode).Long("mode")
		command.Flags.ValueFor(name).Long("name")
		shortcut := cli.CommandShortcut{
			Name: "quick",
			Args: []string{"--mode", "fixed"},
		}
		command.Shortcut(shortcut).Default(name, "fallback")
	}
	runChild := func(_ context.Context, config *childConfig) error {
		ran = *config
		return nil
	}
	child := cli.Command[childConfig]{
		Name:    "serve",
		Declare: declareChild,
		Run:     runChild,
	}
	declareRoot := func(root *cli.CommandBuilder[rootConfig]) {
		root.Subcommands.Command(child)
	}
	definition := cli.Definition[rootConfig]{
		Name:    "alienctl",
		Declare: declareRoot,
	}
	app := clitest.Compile(t, definition)
	command := clitest.Command("serve")
	mode := command.Flag("--mode").Value()
	name := command.Flag("--name").Value()
	shortcutDefaultProducer := name.ProducerAt(1)
	shortcutDefault := name.CandidateAt(1)
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"quick", "--name", "explicit"},
	}
	runRequest := cli.RunRequest{
		Args: inspectionRequest.Args,
	}

	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t,
		clitest.InspectionReady(),
		mode.Resolved(),
		mode.Text("fixed"),
		name.Resolved(),
		name.Text("explicit"),
		shortcutDefaultProducer.Kind(cli.ValueProducerKindShortcutDefault),
		shortcutDefault.Disposition(cli.ValueCandidateDispositionSuppressed),
		shortcutDefault.ProducedBy(shortcutDefaultProducer),
	)
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if ran.Mode != "fixed" || ran.Name != "explicit" {
		t.Fatalf("Run config = %#v, want fixed mode and explicit name", ran)
	}
}

func TestShortcutFixedSelectionOutranksDefaultAndRejectsNoncanonicalFixedTargets(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type serveConfig struct{ Mode string }
	type leafConfig struct{ Name string }

	build := func(shortcut cli.CommandShortcut, shortcutDefault string, matching cli.NameMatching) cli.Application {
		serve := cli.Command[serveConfig]{
			Name: "serve",
			Declare: func(serve *cli.CommandBuilder[serveConfig]) {
				serve.Dialect.CommandMatching(matching)
				mode := serve.Values.String(&serve.Config.Mode)
				serve.Flags.ValueFor(mode).Long("mode")
				declaration := serve.Shortcut(shortcut)
				if shortcutDefault != "" {
					declaration.Default(mode, shortcutDefault)
				}
				fast := serve.Subcommands.Command(cli.Command[leafConfig]{
					Name:    "fast",
					Aliases: cli.Aliases("f"),
					Declare: func(leaf *cli.CommandBuilder[leafConfig]) {
						name := leaf.Values.String(&leaf.Config.Name)
						leaf.Flags.ValueFor(name).Long("name")
						leaf.Shortcut(cli.CommandShortcut{Name: "fq", Args: []string{"--name", "x"}})
					},
				})
				fast.DefaultWhen(serve.When.Equal(mode, "fast"))
				safe := serve.Subcommands.Command(cli.Command[leafConfig]{Name: "safe"})
				safe.DefaultWhen(serve.When.Equal(mode, "safe"))
			},
		}
		definition := cli.Definition[rootConfig]{
			Name: "alienctl", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[rootConfig]) {
				root.Subcommands.Command(serve)
			},
		}
		return clitest.Compile(t, definition)
	}

	t.Run("fixed_input_satisfying_selection_dependency_outranks_fallback_default", func(t *testing.T) {
		t.Parallel()
		app := build(cli.CommandShortcut{Name: "quick", Args: []string{"--mode", "fast"}}, "safe", cli.NameMatchingExact)
		serve := clitest.Command("serve")
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"quick"}}).Require(t,
			clitest.InspectionReady(),
			clitest.Command("serve").Selected(),
			clitest.Command("serve", "fast").Selected(),
			clitest.Command("serve", "safe").NotSelected(),
			serve.Flag("--mode").Value().Resolved(),
			serve.Flag("--mode").Value().Text("fast"),
		)
	})

	t.Run("fallback_default_does_not_select_a_command", func(t *testing.T) {
		t.Parallel()
		app := build(cli.CommandShortcut{Name: "lazy"}, "safe", cli.NameMatchingExact)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"lazy"}}).Require(t,
			clitest.InspectionReady(),
			clitest.Command("serve").Selected(),
			clitest.Command("serve", "fast").NotSelected(),
			clitest.Command("serve", "safe").NotSelected(),
		)
	})

	t.Run("canonical_fixed_descendant_projects", func(t *testing.T) {
		t.Parallel()
		app := build(cli.CommandShortcut{Name: "quick", Args: []string{"fast"}}, "", cli.NameMatchingExact)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"quick"}}).Require(t,
			clitest.InspectionReady(),
			clitest.Command("serve", "fast").Selected(),
		)
	})

	t.Run("residual_alias_input_remains_legal", func(t *testing.T) {
		t.Parallel()
		app := build(cli.CommandShortcut{Name: "quick", Args: []string{"--mode", "fast"}}, "safe", cli.NameMatchingExact)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"quick", "f"}}).Require(t,
			clitest.InspectionReady(),
			clitest.Command("serve", "fast").Selected(),
		)
	})

	for _, test := range []struct {
		name     string
		shortcut cli.CommandShortcut
		matching cli.NameMatching
	}{
		{
			name:     "alias_fixed_target_is_not_canonical",
			shortcut: cli.CommandShortcut{Name: "quick", Args: []string{"f"}},
			matching: cli.NameMatchingExact,
		},
		{
			name:     "shortcut_fixed_target_is_not_canonical",
			shortcut: cli.CommandShortcut{Name: "quick", Args: []string{"fq"}},
			matching: cli.NameMatchingExact,
		},
		{
			name:     "prefix_fixed_target_is_not_canonical",
			shortcut: cli.CommandShortcut{Name: "quick", Args: []string{"fas"}},
			matching: cli.NameMatchingUniquePrefix,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			app := build(test.shortcut, "", test.matching)
			proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"quick"}})
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownCommand).Present()),
			)
			// A rejected grammar has only an accepted selection prefix. Verify
			// that the forbidden fixed token did not commit its target; a
			// NotSelected expectation requires a complete grammar decision.
			inspection, _ := proof.Inspection()
			for _, commandID := range inspection.Selection.Command.Path {
				command := inspection.Commands[commandID]
				if len(command.Path) == 2 && command.Path[0] == "serve" && command.Path[1] == "fast" {
					t.Fatalf("noncanonical fixed command selected fast: %#v", inspection.Selection)
				}
			}
		})
	}
}

func TestRunPreservesTypedShortcutDefaultValuesWithoutDetachedRepresentation(t *testing.T) {
	t.Parallel()
	type opaque struct {
		N int
	}
	type childConfig struct {
		Items  []string
		Labels map[string]int
		Opaque opaque
	}
	var ran childConfig
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					items := child.Values.Sequence(&child.Config.Items, cli.Value.String())
					labels := child.Values.Keyed(
						&child.Config.Labels,
						cli.Value.Keyed(cli.Value.String(), cli.Value.Int()),
					)
					opaqueValue := child.Values.Destination(&child.Config.Opaque, cli.Value.Assign[opaque]())
					shortcut := child.Shortcut(cli.CommandShortcut{
						Name: "quick",
					})
					shortcut.Default(items, []string{"two", "one"})
					shortcut.Default(labels, map[string]int{"z": 2, "a": 1})
					shortcut.Default(opaqueValue, opaque{
						N: 1,
					})
				},
				Run: func(_ context.Context, config *childConfig) error {
					ran = *config
					return nil
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"quick"},
	}

	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(ran.Items) != 2 || ran.Items[0] != "two" || ran.Items[1] != "one" {
		t.Fatalf("Run() items = %#v, want [two one]", ran.Items)
	}
	if len(ran.Labels) != 2 || ran.Labels["a"] != 1 || ran.Labels["z"] != 2 {
		t.Fatalf("Run() labels = %#v, want map[a:1 z:2]", ran.Labels)
	}
	if ran.Opaque.N != 1 {
		t.Fatalf("Run() opaque = %#v, want N=1", ran.Opaque)
	}
}

func TestFlagAssignedEmptyRemainsPresentInput(t *testing.T) {
	t.Parallel()
	type config = struct{ Value string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).Long("value").ValueForms(cli.FlagValueFormAssigned)
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--value").Value()
	candidate := value.CandidateAt(0)
	request := cli.InspectionRequest{
		Args: []string{"--value="},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if len(inspection.Tokens) != 1 {
		t.Fatalf("tokens = %d, want 1", len(inspection.Tokens))
	}
	origin := clitest.InputOriginByID(inspection.Tokens[0].Origin)
	proof.Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).FlagValueForm(cli.FlagValueFormAssigned),
		value.Resolved(),
		value.Text(""),
		candidate.InputText(""),
		candidate.Text(""),
		candidate.OriginsExactly(origin),
		origin.Present(),
	)
}

func TestFlagDelimitedByMaterializesSequenceAndKeyedContributions(t *testing.T) {
	t.Parallel()
	t.Run("sequence", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Items []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
				root.Flags.Sequence(items).DelimitedBy(",").Long("item").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("--item").Value().CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--item=a,,b"},
		}).Require(t,
			clitest.InspectionReady(),
			candidate.ElementCount(3),
			candidate.ElementAt(0).Text("a"),
			candidate.ElementAt(1).Text(""),
			candidate.ElementAt(2).Text("b"),
		)
	})
	t.Run("keyed", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Labels map[string]string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
				root.Flags.Keyed(labels).DelimitedBy(",").Long("label").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Flag("--label").Value()
		first := value.CandidateAt(0)
		second := value.CandidateAt(1)
		request := cli.InspectionRequest{
			Args: []string{"--label=a=1,b=2"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		inspection, err := proof.Inspection()
		if err != nil {
			t.Fatalf("Inspect() error = %v", err)
		}
		if len(inspection.Tokens) != 1 {
			t.Fatalf("tokens = %d, want 1", len(inspection.Tokens))
		}
		origin := clitest.InputOriginByID(inspection.Tokens[0].Origin)
		proof.Require(t,
			clitest.InspectionReady(),
			value.CandidatesExactly(first, second),
			first.EntryCount(1),
			first.EntryAt(0).Key().Text("a"),
			first.EntryAt(0).Key().OriginsExactly(origin),
			first.EntryAt(0).Value().Text("1"),
			first.EntryAt(0).Value().OriginsExactly(origin),
			second.EntryCount(1),
			second.EntryAt(0).Key().Text("b"),
			second.EntryAt(0).Key().OriginsExactly(origin),
			second.EntryAt(0).Value().Text("2"),
			second.EntryAt(0).Value().OriginsExactly(origin),
		)
	})
	t.Run("exact-empty", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Items []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
				root.Flags.Sequence(items).DelimitedBy(",").Long("item").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("--item").Value().CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--item="},
		}).Require(t,
			clitest.InspectionReady(),
			candidate.ElementCount(1),
			candidate.ElementAt(0).InputText(""),
			candidate.ElementAt(0).Text(""),
		)
	})
}

func TestAttachedFlagValueStartsMultiChildOccurrence(t *testing.T) {
	t.Parallel()
	t.Run("assigned-sequence", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Items []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
				root.Flags.Sequence(items).ValuesPerOccurrence(cli.Count.Exactly(2)).Long("item").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("--item").Value().CandidateAt(0)
		request := cli.InspectionRequest{
			Args: []string{"--item=a", "b"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		inspection, err := proof.Inspection()
		if err != nil {
			t.Fatalf("Inspect() error = %v", err)
		}
		if len(inspection.Tokens) != 2 {
			t.Fatalf("tokens = %d, want 2", len(inspection.Tokens))
		}
		firstOrigin := clitest.InputOriginByID(inspection.Tokens[0].Origin)
		secondOrigin := clitest.InputOriginByID(inspection.Tokens[1].Origin)
		proof.Require(t,
			clitest.InspectionReady(),
			candidate.ElementCount(2),
			candidate.ElementAt(0).InputText("a"),
			candidate.ElementAt(0).OriginsExactly(firstOrigin),
			candidate.ElementAt(1).InputText("b"),
			candidate.ElementAt(1).OriginsExactly(secondOrigin),
		)
	})
	t.Run("joined-sequence", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Items []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
				root.Flags.Sequence(items).ValuesPerOccurrence(cli.Count.Exactly(2)).Short('I').ValueForms(cli.FlagValueFormJoined)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("-I").Value().CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"-Ia", "b"},
		}).Require(t,
			clitest.InspectionReady(),
			candidate.ElementCount(2),
			candidate.ElementAt(0).Text("a"),
			candidate.ElementAt(1).Text("b"),
		)
	})
	t.Run("assigned-keyed", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Labels map[string]string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
				root.Flags.Keyed(labels).ValuesPerOccurrence(cli.Count.Exactly(2)).Long("label").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Flag("--label").Value()
		first := value.CandidateAt(0)
		second := value.CandidateAt(1)
		request := cli.InspectionRequest{
			Args: []string{"--label=a=1", "b=2"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		inspection, err := proof.Inspection()
		if err != nil {
			t.Fatalf("Inspect() error = %v", err)
		}
		if len(inspection.Tokens) != 2 {
			t.Fatalf("tokens = %d, want 2", len(inspection.Tokens))
		}
		firstOrigin := clitest.InputOriginByID(inspection.Tokens[0].Origin)
		secondOrigin := clitest.InputOriginByID(inspection.Tokens[1].Origin)
		proof.Require(t,
			clitest.InspectionReady(),
			value.CandidatesExactly(first, second),
			first.EntryCount(1),
			first.EntryAt(0).Key().Text("a"),
			first.EntryAt(0).Key().OriginsExactly(firstOrigin),
			first.EntryAt(0).Value().Text("1"),
			first.EntryAt(0).Value().OriginsExactly(firstOrigin),
			second.EntryCount(1),
			second.EntryAt(0).Key().Text("b"),
			second.EntryAt(0).Key().OriginsExactly(secondOrigin),
			second.EntryAt(0).Value().Text("2"),
			second.EntryAt(0).Value().OriginsExactly(secondOrigin),
		)
	})
	t.Run("assigned-token-language", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Pair string }
		language := cli.TokenLanguage[string]{
			Name:   "pair",
			Count:  cli.Count.Exactly(2),
			Parse:  func(_ context.Context, tokens []string) (string, error) { return strings.Join(tokens, ":"), nil },
			Format: func(value string) []string { return strings.Split(value, ":") },
		}
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				pair := root.Values.String(&root.Config.Pair)
				root.Flags.Tokens(pair, language).Long("pair").ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("--pair").Value().CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--pair=a", "b"},
		}).Require(t,
			clitest.InspectionReady(),
			candidate.Tokens("a", "b"),
		)
	})
	t.Run("terminator-and-hyphen-policy", func(t *testing.T) {
		t.Parallel()
		type config = struct{ Items []string }
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
				root.Flags.Sequence(items).
					ValuesPerOccurrence(cli.Count.Between(1, 3)).
					TerminatedBy(";").
					HyphenValues(cli.HyphenValueAllow).
					Long("item").
					ValueForms(cli.FlagValueFormAssigned)
			},
		}
		app := clitest.Compile(t, definition)
		candidate := clitest.RootCommand().Flag("--item").Value().CandidateAt(0)
		clitest.Inspect(t.Context(), app, cli.InspectionRequest{
			Args: []string{"--item=a", "-b", ";"},
		}).Require(t,
			clitest.InspectionReady(),
			candidate.ElementCount(2),
			candidate.ElementAt(0).Text("a"),
			candidate.ElementAt(1).Text("-b"),
			clitest.TokenAt(2).Text(";"),
			clitest.TokenAt(2).OwnedBy(clitest.RootCommand().Flag("--item").Spelling("--item")),
		)
	})
}

func TestDelimitedMultiChildSplitsEachOwnedRawChildIndependently(t *testing.T) {
	t.Parallel()
	type config = struct{ Items []string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Flags.Sequence(items).
				ValuesPerOccurrence(cli.Count.Exactly(2)).
				DelimitedBy(",").
				Long("item").
				ValueForms(cli.FlagValueFormAssigned)
		},
	}
	app := clitest.Compile(t, definition)
	candidate := clitest.RootCommand().Flag("--item").Value().CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--item=a,b", "c,d"},
	}).Require(t,
		clitest.InspectionReady(),
		candidate.ElementCount(4),
		candidate.ElementAt(0).Text("a"),
		candidate.ElementAt(1).Text("b"),
		candidate.ElementAt(2).Text("c"),
		candidate.ElementAt(3).Text("d"),
	)
}

func TestClusterJoinedFlagValueStartsMultiChildOccurrence(t *testing.T) {
	t.Parallel()
	type config = struct {
		Verbose bool
		Items   []string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Flags.Bool(&root.Config.Verbose).Short('v')
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Flags.Sequence(items).
				ValuesPerOccurrence(cli.Count.Exactly(2)).
				Short('I').
				ValueForms(cli.FlagValueFormJoined)
		},
	}
	app := clitest.Compile(t, definition)
	candidate := clitest.RootCommand().Flag("-I").Value().CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"-vIa", "b"},
	}).Require(t,
		clitest.InspectionReady(),
		candidate.ElementCount(2),
		candidate.ElementAt(0).Text("a"),
		candidate.ElementAt(1).Text("b"),
	)
}

func TestDerivedValueSensitivityFollowsEffectiveDependencies(t *testing.T) {
	t.Parallel()

	type config = valueDerivedSensitivityConfig
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
			secretProducer := cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
				value, ok := dependencies.Get(secret)
				if !ok {
					return "", errors.New("secret dependency unavailable")
				}
				return "derived:" + value, nil
			}).From(secret)
			sensitiveDerived := root.Values.Derive(&root.Config.SensitiveDerived, secretProducer)
			root.Rule.Require(sensitiveDerived)

			input := root.Values.String(&root.Config.Input)
			root.Flags.ValueFor(input).Long("input")
			inputProducer := cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
				value, ok := dependencies.Get(input)
				if !ok {
					return "", errors.New("input dependency unavailable")
				}
				return "derived:" + value, nil
			}).From(input)
			plainDerived := root.Values.Derive(&root.Config.PlainDerived, inputProducer)
			root.Rule.Require(plainDerived)
		},
	}
	app := clitest.Compile(t, definition)
	sensitiveDerived := clitest.RootCommand().ValueAt(1)
	plainDerived := clitest.RootCommand().ValueAt(3)
	request := cli.InspectionRequest{
		Args: []string{"--secret", "classified", "--input", "ordinary"},
	}
	proof := clitest.Inspect(t.Context(), app, request)
	proof.Require(t,
		sensitiveDerived.Resolved(),
		sensitiveDerived.Sensitive(),
		sensitiveDerived.Redacted(),
		plainDerived.Resolved(),
	)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) < 4 {
		t.Fatalf("root values = %#v, want both derived destinations", root.Values)
	}
	if inspection.Values[root.Values[3]].Sensitive {
		t.Fatal("nonsensitive dependency made derived value sensitive")
	}
}

func TestBuiltinValueLanguagesExactSignedUnsignedAndFormatter(t *testing.T) {
	t.Parallel()
	type config struct {
		Signed   int
		Unsigned uint
	}
	var executed []config
	definition := cli.Definition[config]{
		Name: "builtin", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.Signed).Long("signed")
			root.Flags.Uint(&root.Config.Unsigned).Long("unsigned")
		},
		Run: func(_ context.Context, c *config) error { executed = append(executed, *c); return nil },
	}
	app := clitest.Compile(t, definition)
	req := cli.InspectionRequest{Args: []string{"--signed=-17", "--unsigned=23"}}
	clitest.Inspect(t.Context(), app, req).Require(t,
		clitest.InspectionReady(), clitest.DiagnosticsExactly(),
		clitest.RootCommand().Flag("--signed").Value().Text("-17"),
		clitest.RootCommand().Flag("--unsigned").Value().Text("23"),
	)
	if err := app.Run(t.Context(), cli.RunRequest{Args: req.Args}); err != nil {
		t.Fatalf("typed Run: %v", err)
	}
	if len(executed) != 1 || executed[0] != (config{Signed: -17, Unsigned: 23}) {
		t.Fatalf("typed builtin configuration=%#v", executed)
	}
	for _, args := range [][]string{{"--unsigned=-1"}, {"--signed", "unparseable"}} {
		if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err == nil {
			t.Fatalf("invalid builtin input accepted: %#v", args)
		}
	}
	if len(executed) != 1 {
		t.Fatalf("failed value conversion executed handler: %#v", executed)
	}
}

func TestEmptyAndAbsentSuppliedValuesRemainDistinct(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	definition := cli.Definition[config]{
		Name: "empty", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Name).Long("name").ValueForms(cli.FlagValueFormAssigned)
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--name").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), value.State(cli.ResolutionStateAbsent), value.CandidatesExactly(),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--name="}}).Require(t,
		clitest.InspectionReady(), value.Resolved(), value.Text(""),
		value.CandidatesExactly(value.CandidateAt(0)), value.CandidateAt(0).InputText(""),
	)
}

func TestLazyValueMaterializationSkipsIndependentFailedUndemandedPeer(t *testing.T) {
	t.Parallel()
	type config struct{ Good, Bad string }
	failure := errors.New("independent computed failure")
	goodCalls, badCalls, runCalls := 0, 0, 0
	definition := cli.Definition[config]{
		Name: "lazy-independent", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			good := root.Values.String(&root.Config.Good)
			root.Values.ComputedDefault(good, cli.Value.ComputedBy(func(_ context.Context, _ *config, _ cli.Dependencies) (string, error) {
				goodCalls++
				return "good", nil
			}))
			bad := root.Values.String(&root.Config.Bad)
			root.Flags.ValueFor(bad).Long("bad")
			root.Values.ComputedDefault(bad, cli.Value.ComputedBy(func(_ context.Context, _ *config, _ cli.Dependencies) (string, error) {
				badCalls++
				return "", failure
			}))
			root.Values.Default(bad, "fallback")
		},
		Run: func(_ context.Context, c *config) error {
			runCalls++
			if *c != (config{Good: "good", Bad: "explicit"}) {
				t.Fatalf("typed config=%#v", *c)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--bad", "explicit"}}); err != nil {
		t.Fatalf("independent valid Run: %v", err)
	}
	if goodCalls != 1 || badCalls != 0 || runCalls != 1 {
		t.Fatalf("valid calls good=%d bad=%d run=%d want (1,0,1)", goodCalls, badCalls, runCalls)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); !errors.Is(err, failure) {
		t.Fatalf("demanded failure=%v want original cause", err)
	}
	if goodCalls != 2 || badCalls != 1 || runCalls != 1 {
		t.Fatalf("failed calls good=%d bad=%d run=%d want (2,1,1)", goodCalls, badCalls, runCalls)
	}
}
