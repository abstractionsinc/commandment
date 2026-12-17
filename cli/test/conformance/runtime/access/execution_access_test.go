package conformance

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type (
	authoringAccessAccessKind int
	authoringAccessRelation   int
)

type authoringAccessProfileRootConfig struct{ Profile string }

type authoringAccessProfileChildConfig struct{ Profile string }

type authoringAccessProfileChildConfig2 struct{ Profile cli.OptionalValue[string] }

type authoringAccessProfileChildConfig3 struct {
	Profile cli.OptionalValue[cli.ValueState]
}

type authoringAccessProfileLocaleSelectionWorkingDirectoryStdinStdoutStderrChildConfig struct {
	Profile          string
	Locale           cli.Locale
	Selection        cli.CommandSelection
	WorkingDirectory string
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
}

type authoringAccessSourceValueOptionalStateConfig struct {
	Source   string
	Value    string
	Optional cli.OptionalValue[string]
	State    cli.OptionalValue[cli.ValueState]
}

func TestAccessCapabilityValuePreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = authoringAccessProfileRootConfig
	type childConfig = authoringAccessProfileChildConfig
	var seen string

	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Value(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *childConfig) error {
					seen = config.Profile
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	expectedAccess := clitest.ExecutionAccess{
		Values: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
	}
	clitest.Schema(app).Require(t, clitest.Command("child").ExecutionAccessExactly(expectedAccess))
	request := cli.RunRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if seen != "prod" {
		t.Fatalf("accessed value = %q, want %q", seen, "prod")
	}
}

func TestAccessCapabilityOptionalValuePreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = authoringAccessProfileRootConfig
	type childConfig = authoringAccessProfileChildConfig2

	var seen cli.OptionalValue[string]
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.OptionalValue(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *childConfig) error {
					seen = config.Profile
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	expectedAccess := clitest.ExecutionAccess{
		OptionalValues: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
	}
	clitest.Schema(app).Require(t, clitest.Command("child").ExecutionAccessExactly(expectedAccess))

	request := cli.RunRequest{
		Args: []string{"child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() without value error = %v", err)
	}
	if seen.Present {
		t.Fatalf("optional access without value = %#v, want absent", seen)
	}
	runRequest := cli.RunRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() with value error = %v", err)
	}
	if !seen.Present || seen.Value != "prod" {
		t.Fatalf("optional access with value = %#v, want present prod", seen)
	}
}

func TestAccessCapabilityValueStatePreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = authoringAccessProfileRootConfig
	type childConfig = authoringAccessProfileChildConfig3
	var seen cli.OptionalValue[cli.ValueState]

	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.ValueState(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *childConfig) error {
					seen = config.Profile
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	expectedAccess := clitest.ExecutionAccess{
		ValueStates: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
	}
	clitest.Schema(app).Require(t, clitest.Command("child").ExecutionAccessExactly(expectedAccess))
	request := cli.RunRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !seen.Present || seen.Value.State() == cli.ResolutionStateAbsent || len(seen.Value.Candidates()) == 0 {
		t.Fatalf("value-state access = %#v, want present resolved provenance", seen)
	}
}

func TestAccessSelectedAncestorPolarity(t *testing.T) {
	t.Parallel()

	type config = authoringAccessSourceValueOptionalStateConfig
	type accessKind = authoringAccessAccessKind
	const (
		accessValue accessKind = iota
		accessOptionalValue
		accessValueState
	)
	type relation = authoringAccessRelation
	const (
		relationSame relation = iota
		relationAncestor
		relationSibling
		relationDescendant
	)

	apply := func(command *cli.CommandBuilder[config], source cli.Destination[config, string], kind accessKind) {
		switch kind {
		case accessValue:
			command.Access.Value(source, &command.Config.Value)
		case accessOptionalValue:
			command.Access.OptionalValue(source, &command.Config.Optional)
		case accessValueState:
			command.Access.ValueState(source, &command.Config.State)
		}
	}
	definition := func(kind accessKind, relationship relation) cli.Definition[config] {
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				switch relationship {
				case relationSame:
					source := root.Values.String(&root.Config.Source)
					apply(root, source, kind)
				case relationAncestor:
					source := root.Values.String(&root.Config.Source)
					root.Subcommands.Command(cli.Command[config]{
						Name: "child",
						Declare: func(child *cli.CommandBuilder[config]) {
							apply(child, source, kind)
						},
					})
				case relationSibling:
					var source cli.Destination[config, string]
					root.Subcommands.Command(cli.Command[config]{
						Name: "source",
						Declare: func(command *cli.CommandBuilder[config]) {
							source = command.Values.String(&command.Config.Source)
						},
					})
					root.Subcommands.Command(cli.Command[config]{
						Name: "target",
						Declare: func(command *cli.CommandBuilder[config]) {
							apply(command, source, kind)
						},
					})
				case relationDescendant:
					root.Subcommands.Command(cli.Command[config]{
						Name: "parent",
						Declare: func(parent *cli.CommandBuilder[config]) {
							var source cli.Destination[config, string]
							parent.Subcommands.Command(cli.Command[config]{
								Name: "source",
								Declare: func(command *cli.CommandBuilder[config]) {
									source = command.Values.String(&command.Config.Source)
								},
							})
							apply(parent, source, kind)
						},
					})
				}
			},
		}
		return definition
	}

	tests := []struct {
		name         string
		kind         accessKind
		relationship relation
		valid        bool
	}{
		{
			name:         "value same command",
			kind:         accessValue,
			relationship: relationSame,
			valid:        false,
		},
		{
			name:         "value ancestor",
			kind:         accessValue,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "value sibling",
			kind:         accessValue,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "value descendant",
			kind:         accessValue,
			relationship: relationDescendant,
			valid:        false,
		},
		{
			name:         "optional value same command",
			kind:         accessOptionalValue,
			relationship: relationSame,
			valid:        false,
		},
		{
			name:         "optional value ancestor",
			kind:         accessOptionalValue,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "optional value sibling",
			kind:         accessOptionalValue,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "optional value descendant",
			kind:         accessOptionalValue,
			relationship: relationDescendant,
			valid:        false,
		},
		{
			name:         "value state same command",
			kind:         accessValueState,
			relationship: relationSame,
			valid:        true,
		},
		{
			name:         "value state ancestor",
			kind:         accessValueState,
			relationship: relationAncestor,
			valid:        true,
		},
		{
			name:         "value state sibling",
			kind:         accessValueState,
			relationship: relationSibling,
			valid:        false,
		},
		{
			name:         "value state descendant",
			kind:         accessValueState,
			relationship: relationDescendant,
			valid:        false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			candidate := definition(test.kind, test.relationship)
			if test.valid {
				clitest.Compile(t, candidate)
				return
			}
			clitest.CompileFails(t, candidate).
				Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		})
	}
}

type executionAccessProfileRootConfig struct{ Profile string }

type executionAccessProfileSelectionStdoutChildConfig struct {
	Profile   string
	Selection cli.CommandSelection
	Stdout    *strings.Builder
}

type executionAccessRootConfig struct{}

type executionAccessWorkingDirectoryChildConfig struct{ WorkingDirectory string }

type executionAccessLocaleNoiseRootConfig struct {
	Locale string
	Noise  [64]string
}

type executionAccessLocaleChildConfig struct{ Locale cli.Locale }

type executionAccessLocaleRootConfig struct{ Locale cli.Locale }

func TestRealizeExecutionAccessPreservesExecutionSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = executionAccessProfileRootConfig
	type childConfig = executionAccessProfileSelectionStdoutChildConfig
	var seen *childConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Value(profile, &child.Config.Profile)
					child.Access.CommandSelection(&child.Config.Selection)
				},
				Run: func(_ context.Context, cfg *childConfig) error { seen = cfg; return nil },
			})
		},
	}
	app := clitest.Compile(t, definition)
	out := &strings.Builder{}
	request := cli.RunRequest{
		Args:   []string{"--profile", "prod", "child"},
		Stdout: out,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if seen == nil || seen.Profile != "prod" || len(seen.Selection.Path) != 2 {
		t.Fatalf("realized access = %#v", seen)
	}
}

func TestSelectedPathNeedsWorkingDirectoryPreservesExecutionSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = executionAccessRootConfig
	type childConfig = executionAccessWorkingDirectoryChildConfig
	var got string
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.WorkingDirectory(&child.Config.WorkingDirectory)
				},
				Run: func(_ context.Context, cfg *childConfig) error { got = cfg.WorkingDirectory; return nil },
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:             []string{"child"},
		WorkingDirectory: "/workspace",
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got != "/workspace" {
		t.Fatalf("working directory = %q", got)
	}
}

func TestResolvedLocaleSelectorPreservesExecutionSemantics(t *testing.T) {
	t.Parallel()
	type rootConfig = executionAccessLocaleNoiseRootConfig
	type childConfig = executionAccessLocaleChildConfig
	var got cli.Locale
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			locale := root.Values.String(&root.Config.Locale)
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name:    "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) { child.Access.Locale(&child.Config.Locale) },
				Run:     func(_ context.Context, cfg *childConfig) error { got = cfg.Locale; return nil },
			})
			root.Subcommands.Command(cli.Command[rootConfig]{
				Name: "bulk",
				Declare: func(bulk *cli.CommandBuilder[rootConfig]) {
					for index := range 64 {
						bulk.Flags.String(&bulk.Config.Noise[index]).Long("noise-" + strconv.Itoa(index))
					}
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--locale", "fr", "child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got != "fr" {
		t.Fatalf("locale = %q", got)
	}
}

func TestRealizeExecutionAccessPreservesEmptyWorkingDirectory(t *testing.T) {
	t.Parallel()
	type rootConfig = executionAccessRootConfig
	type childConfig = executionAccessWorkingDirectoryChildConfig
	var got string
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.WorkingDirectory(&child.Config.WorkingDirectory)
				},
				Run: func(_ context.Context, cfg *childConfig) error {
					got = cfg.WorkingDirectory
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got != "" {
		t.Fatalf("working directory = %q, want empty", got)
	}
}

func TestResolvedLocaleSelectorAcceptsLocaleValues(t *testing.T) {
	t.Parallel()
	type rootConfig = executionAccessLocaleRootConfig
	type childConfig = executionAccessLocaleChildConfig
	var got cli.Locale
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			locale := root.Values.Value(&root.Config.Locale, cli.ValueCodec[cli.Locale]{
				Name:     "locale",
				Parse:    func(text string) (cli.Locale, error) { return cli.Locale(text), nil },
				Format:   func(value cli.Locale) string { return string(value) },
				Snapshot: cli.Value.Assign[cli.Locale](),
			})
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Locale(&child.Config.Locale)
				},
				Run: func(_ context.Context, cfg *childConfig) error {
					got = cfg.Locale
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--locale", "fr", "child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got != "fr" {
		t.Fatalf("locale = %q, want fr", got)
	}
}

type (
	executionAccessStdinConfig  struct{ Stdin io.Reader }
	executionAccessStdoutConfig struct{ Stdout io.Writer }
	executionAccessStderrConfig struct{ Stderr io.Writer }
)

func assertAbsentProcessStream[T any](t *testing.T, declare func(*cli.CommandBuilder[T]), check func(*testing.T, *T)) {
	t.Helper()
	called := false
	definition := cli.Definition[T]{
		Name:    "alienctl",
		Declare: declare,
		Run:     func(_ context.Context, config *T) error { called = true; check(t, config); return nil },
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !called {
		t.Fatal("Run handler was not called")
	}
}

func TestAbsentStdinRemainsValidExecutionAccess(t *testing.T) {
	t.Parallel()
	assertAbsentProcessStream(t,
		func(root *cli.CommandBuilder[executionAccessStdinConfig]) { root.Access.Stdin(&root.Config.Stdin) },
		func(t *testing.T, config *executionAccessStdinConfig) {
			t.Helper()
			if config.Stdin != nil {
				t.Fatalf("stdin = %#v, want nil", config.Stdin)
			}
		},
	)
}

func TestAbsentStdoutRemainsValidExecutionAccess(t *testing.T) {
	t.Parallel()
	assertAbsentProcessStream(t,
		func(root *cli.CommandBuilder[executionAccessStdoutConfig]) { root.Access.Stdout(&root.Config.Stdout) },
		func(t *testing.T, config *executionAccessStdoutConfig) {
			t.Helper()
			if config.Stdout != nil {
				t.Fatalf("stdout = %#v, want nil", config.Stdout)
			}
		},
	)
}

func TestAbsentStderrRemainsValidExecutionAccess(t *testing.T) {
	t.Parallel()
	assertAbsentProcessStream(t,
		func(root *cli.CommandBuilder[executionAccessStderrConfig]) { root.Access.Stderr(&root.Config.Stderr) },
		func(t *testing.T, config *executionAccessStderrConfig) {
			t.Helper()
			if config.Stderr != nil {
				t.Fatalf("stderr = %#v, want nil", config.Stderr)
			}
		},
	)
}

func TestExecutionAccessProjectsAndRealizesRequiredOptionalAndStateValues(t *testing.T) {
	t.Parallel()
	type rootConfig = authoringAccessProfileRootConfig
	type valueConfig = authoringAccessProfileChildConfig
	type optionalConfig = authoringAccessProfileChildConfig2
	type stateConfig = authoringAccessProfileChildConfig3

	var valueSeen string
	var optionalSeen cli.OptionalValue[string]
	var stateSeen cli.OptionalValue[cli.ValueState]
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[valueConfig]{
				Name: "value",
				Declare: func(child *cli.CommandBuilder[valueConfig]) {
					child.Access.Value(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *valueConfig) error { valueSeen = config.Profile; return nil },
			})
			root.Subcommands.Command(cli.Command[optionalConfig]{
				Name: "optional",
				Declare: func(child *cli.CommandBuilder[optionalConfig]) {
					child.Access.OptionalValue(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *optionalConfig) error { optionalSeen = config.Profile; return nil },
			})
			root.Subcommands.Command(cli.Command[stateConfig]{
				Name: "state",
				Declare: func(child *cli.CommandBuilder[stateConfig]) {
					child.Access.ValueState(profile, &child.Config.Profile)
				},
				Run: func(_ context.Context, config *stateConfig) error { stateSeen = config.Profile; return nil },
			})
		},
	}
	app := clitest.Compile(t, definition)
	profile := clitest.RootCommand().ValueAt(0)
	clitest.Schema(app).Require(t,
		clitest.Command("value").ExecutionAccessExactly(clitest.ExecutionAccess{
			Values: []clitest.ValueLocator{profile},
		}),
		clitest.Command("optional").ExecutionAccessExactly(clitest.ExecutionAccess{
			OptionalValues: []clitest.ValueLocator{profile},
		}),
		clitest.Command("state").ExecutionAccessExactly(clitest.ExecutionAccess{
			ValueStates: []clitest.ValueLocator{profile},
		}),
	)

	request := cli.RunRequest{
		Args: []string{"--profile", "prod", "value"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("required value Run() error = %v", err)
	}
	if valueSeen != "prod" {
		t.Fatalf("required access = %q, want prod", valueSeen)
	}
	runRequest := cli.RunRequest{
		Args: []string{"optional"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("optional absent Run() error = %v", err)
	}
	if optionalSeen.Present {
		t.Fatalf("optional access without value = %#v, want absent", optionalSeen)
	}
	if err := app.Run(t.Context(), cli.RunRequest{
		Args: []string{"--profile", "prod", "optional"},
	}); err != nil {
		t.Fatalf("optional present Run() error = %v", err)
	}
	if !optionalSeen.Present || optionalSeen.Value != "prod" {
		t.Fatalf("optional access with value = %#v, want present prod", optionalSeen)
	}
	if err := app.Run(t.Context(), cli.RunRequest{
		Args: []string{"--profile", "prod", "state"},
	}); err != nil {
		t.Fatalf("state Run() error = %v", err)
	}
	if !stateSeen.Present || stateSeen.Value.State() == cli.ResolutionStateAbsent || len(stateSeen.Value.Candidates()) == 0 {
		t.Fatalf("value-state access = %#v, want present resolved provenance", stateSeen)
	}
}

func TestExecutionAccessProjectsAndRealizesHostAndSemanticInputs(t *testing.T) {
	t.Parallel()
	type rootConfig = authoringAccessProfileRootConfig
	type childConfig = authoringAccessProfileLocaleSelectionWorkingDirectoryStdinStdoutStderrChildConfig

	var seen *childConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Value(profile, &child.Config.Profile)
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
					child.Access.WorkingDirectory(&child.Config.WorkingDirectory)
					child.Access.Stdin(&child.Config.Stdin)
					child.Access.Stdout(&child.Config.Stdout)
					child.Access.Stderr(&child.Config.Stderr)
				},
				Run: func(_ context.Context, config *childConfig) error {
					seen = config
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	expectedAccess := clitest.ExecutionAccess{
		Values:           []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		Locale:           true,
		CommandSelection: true,
		WorkingDirectory: true,
		Stdin:            true,
		Stdout:           true,
		Stderr:           true,
	}
	clitest.Schema(app).Require(t, clitest.Command("child").ExecutionAccessExactly(expectedAccess))

	stdin := strings.NewReader("input")
	stdout := &strings.Builder{}
	stderr := &strings.Builder{}
	runRequest := cli.RunRequest{
		Args:             []string{"--profile", "prod", "child"},
		Locale:           "en-US",
		WorkingDirectory: "/workspace",
		Stdin:            stdin,
		Stdout:           stdout,
		Stderr:           stderr,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if seen == nil || seen.Profile != "prod" || seen.Locale != "en-US" || seen.WorkingDirectory != "/workspace" ||
		seen.Stdin != stdin ||
		seen.Stdout != stdout ||
		seen.Stderr != stderr {
		t.Fatalf("realized access = %#v", seen)
	}
	if len(seen.Selection.Path) != 2 {
		t.Fatalf("command selection = %#v, want root and child", seen.Selection)
	}

	seen = nil
	request := cli.RunRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() with absent host integrations error = %v", err)
	}
	if seen == nil || seen.WorkingDirectory != "" || seen.Stdin != nil || seen.Stdout != nil || seen.Stderr != nil {
		t.Fatalf("absent host integrations = %#v, want zero/nil values", seen)
	}

	clitest.CompileFails(t, cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Access.Value(profile, &root.Config.Profile)
		},
	})
}

func TestAbsentStreamsRemainValidExecutionAccess(t *testing.T) {
	t.Parallel()

	type config struct {
		Stdin  io.Reader
		Stdout io.Writer
		Stderr io.Writer
	}
	called := false
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Access.Stdin(&root.Config.Stdin)
			root.Access.Stdout(&root.Config.Stdout)
			root.Access.Stderr(&root.Config.Stderr)
		},
		Run: func(_ context.Context, config *config) error {
			called = true
			if config.Stdin != nil || config.Stdout != nil || config.Stderr != nil {
				t.Fatalf("absent streams = stdin:%#v stdout:%#v stderr:%#v, want nil", config.Stdin, config.Stdout, config.Stderr)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !called {
		t.Fatal("Run handler was not called")
	}
}

func TestExecutionAccessDuplicatePopulationRejectsAtomically(t *testing.T) {
	t.Parallel()
	type config struct {
		Locale cli.Locale
		Output io.Writer
	}
	for _, tc := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
	}{
		{"duplicate locale", func(root *cli.CommandBuilder[config]) {
			root.Access.Locale(&root.Config.Locale)
			root.Access.Locale(&root.Config.Locale)
		}},
		{"duplicate output", func(root *cli.CommandBuilder[config]) {
			root.Access.Stdout(&root.Config.Output)
			root.Access.Stdout(&root.Config.Output)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			proof := clitest.CompileFails(t, cli.Definition[config]{
				Name: "duplicate-access", Declare: tc.declare,
				Run: func(context.Context, *config) error { calls++; return nil },
			})
			proof.Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
			if calls != 0 {
				t.Fatalf("compile executed handler %d times", calls)
			}
		})
	}
}

func TestExecutionAccessValueStateObservesLocalResolvedValue(t *testing.T) {
	t.Parallel()
	type parent struct{ Parent string }
	type child struct {
		Local       string
		ParentState cli.OptionalValue[cli.ValueState]
		LocalState  cli.OptionalValue[cli.ValueState]
	}
	var seen child
	definition := cli.Definition[parent]{Name: "value-state-local", Declare: func(root *cli.CommandBuilder[parent]) {
		parentValue := root.Values.String(&root.Config.Parent)
		root.Flags.ValueFor(parentValue).Long("parent")
		root.Subcommands.Command(cli.Command[child]{Name: "child", Declare: func(command *cli.CommandBuilder[child]) {
			localValue := command.Values.String(&command.Config.Local)
			command.Flags.ValueFor(localValue).Long("local")
			command.Access.ValueState(parentValue, &command.Config.ParentState)
			command.Access.ValueState(localValue, &command.Config.LocalState)
		}, Run: func(_ context.Context, value *child) error { seen = *value; return nil }})
	}}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--parent", "parent-only", "child", "--local", "child-only"}}); err != nil {
		t.Fatal(err)
	}
	if seen.Local != "child-only" || !seen.ParentState.Present || !seen.LocalState.Present {
		t.Fatalf("Run missed local or ancestor access: %#v", seen)
	}
	for _, tc := range []struct {
		name  string
		state cli.ValueState
		want  string
	}{
		{"parent", seen.ParentState.Value, "parent-only"},
		{"child", seen.LocalState.Value, "child-only"},
	} {
		if tc.state.State() != cli.ResolutionStateResolved || len(tc.state.Contributors()) != 1 {
			t.Fatalf("%s state did not resolve independently: state=%v contributors=%d", tc.name, tc.state.State(), len(tc.state.Contributors()))
		}
		representation, present := tc.state.Representation()
		if !present || representation.Redacted || representation.Text != tc.want {
			t.Fatalf("%s state leaked neighboring destination: representation=%#v present=%t, want %q", tc.name, representation, present, tc.want)
		}
	}
}

// TestRunRejectsRequiredAccessFailureBeforeMiddlewareOrHandler proves that a
// required Access.Value that cannot be realized at runtime fails before either
// middleware or the handler observes configuration. The declaration is legal at
// Compile time; only Run-time realization rejects it. The exact primary failure
// is retained without a fabricated Diagnostic, and no partial configuration is
// published to application callbacks.
func TestRunRejectsRequiredAccessFailureBeforeMiddlewareOrHandler(t *testing.T) {
	t.Parallel()
	type root struct{ Source string }
	type child struct {
		Target           string
		WorkingDirectory string
	}
	rootMiddlewareCalls := 0
	childMiddlewareCalls := 0
	handlerCalls := 0
	var stdout strings.Builder
	definition := cli.Definition[root]{
		Name: "runtime-access-failure",
		Middleware: []cli.Middleware[root]{func(ctx context.Context, _ *root, next cli.MiddlewareNext) error {
			rootMiddlewareCalls++
			return next(ctx)
		}},
		Declare: func(r *cli.CommandBuilder[root]) {
			source := r.Values.String(&r.Config.Source)
			r.Subcommands.Command(cli.Command[child]{
				Name: "child",
				Declare: func(c *cli.CommandBuilder[child]) {
					c.Access.Value(source, &c.Config.Target)
					c.Access.WorkingDirectory(&c.Config.WorkingDirectory)
				},
				Middleware: []cli.Middleware[child]{func(ctx context.Context, _ *child, next cli.MiddlewareNext) error {
					childMiddlewareCalls++
					return next(ctx)
				}},
				Run: func(context.Context, *child) error {
					handlerCalls++
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.Command("child").ExecutionAccessExactly(clitest.ExecutionAccess{
			Values:           []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
			WorkingDirectory: true,
		}),
	)
	request := cli.RunRequest{
		Args:   []string{"child"},
		Stdout: &stdout,
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() admitted a required Access source that was never resolved")
	}
	if got, want := err.Error(), "cli: execution access preparation failed"; got != want {
		t.Fatalf("primary Access preparation failure = %q, want %q", got, want)
	}
	if report := cli.Diagnostics(err); len(report.Diagnostics) != 0 {
		t.Fatalf("Access preparation failure fabricated diagnostics: %#v", report.Diagnostics)
	}
	if rootMiddlewareCalls != 0 || childMiddlewareCalls != 0 || handlerCalls != 0 {
		t.Fatalf(
			"failed required Access realization admitted execution: root middleware=%d child middleware=%d handler=%d",
			rootMiddlewareCalls,
			childMiddlewareCalls,
			handlerCalls,
		)
	}
	if stdout.Len() != 0 {
		t.Fatalf("failed required Access realization wrote output %q", stdout.String())
	}
	if code := cli.ExitCode(err); code != 1 {
		t.Fatalf("Access preparation exit code = %d, want 1", code)
	}
}

// TestRequiredAccessFailedSourcePreventsAdmissionWithoutZeroInjection proves
// that a failed required Access source is an admission failure, not a silent
// absent value. The destination is never populated with its Go zero value and
// no middleware or handler executes.
func TestRequiredAccessFailedSourcePreventsAdmissionWithoutZeroInjection(t *testing.T) {
	t.Parallel()
	type root struct{ Source string }
	type child struct{ Target string }
	sourceFailure := errors.New("required Access source computation failed")
	rootMiddlewareCalls := 0
	childMiddlewareCalls := 0
	handlerCalls := 0
	definition := cli.Definition[root]{
		Name: "failed-required-access",
		Middleware: []cli.Middleware[root]{func(ctx context.Context, _ *root, next cli.MiddlewareNext) error {
			rootMiddlewareCalls++
			return next(ctx)
		}},
		Declare: func(r *cli.CommandBuilder[root]) {
			source := r.Values.String(&r.Config.Source)
			r.Values.ComputedDefault(source, cli.Value.ComputedBy(func(context.Context, *root, cli.Dependencies) (string, error) {
				return "", sourceFailure
			}))
			r.Subcommands.Command(cli.Command[child]{
				Name: "child",
				Declare: func(c *cli.CommandBuilder[child]) {
					c.Access.Value(source, &c.Config.Target)
				},
				Middleware: []cli.Middleware[child]{func(ctx context.Context, _ *child, next cli.MiddlewareNext) error {
					childMiddlewareCalls++
					return next(ctx)
				}},
				Run: func(context.Context, *child) error {
					handlerCalls++
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.Command("child").ExecutionAccessExactly(clitest.ExecutionAccess{
			Values: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		}),
	)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"child"}})
	if err == nil {
		t.Fatal("Run() admitted a failed required Access source")
	}
	if !errors.Is(err, sourceFailure) {
		t.Fatalf("Run() error = %v, want failed required Access source identity", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticValueComputationFailure)),
	)
	if rootMiddlewareCalls != 0 || childMiddlewareCalls != 0 || handlerCalls != 0 {
		t.Fatalf(
			"failed required Access source injected a zero value and executed: root middleware=%d child middleware=%d handler=%d",
			rootMiddlewareCalls,
			childMiddlewareCalls,
			handlerCalls,
		)
	}
}

// TestValueStateAccessDoesNotDemandColdDomainProducer proves ValueState is
// observational: observing an inactive destination does not materialize the
// dynamic domain producer that Value would demand. An explicit value still
// demonstrates that the same destination can demand its producer when Value
// semantics require it.
func TestValueStateAccessDoesNotDemandColdDomainProducer(t *testing.T) {
	t.Parallel()
	type root struct{ Mode string }
	type child struct {
		State cli.OptionalValue[cli.ValueState]
	}
	domainProvisions := 0
	var seen cli.OptionalValue[cli.ValueState]
	definition := cli.Definition[root]{
		Name: "value-state-observational",
		Declare: func(r *cli.CommandBuilder[root]) {
			domain := r.Values.Domain(func(_ context.Context, _ *root, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				domainProvisions++
				builder.Value("x", "x")
				return nil
			})
			mode := r.Values.Value(&r.Config.Mode, domain)
			r.Flags.ValueFor(mode).Long("mode")
			r.Subcommands.Command(cli.Command[child]{
				Name: "child",
				Declare: func(c *cli.CommandBuilder[child]) {
					c.Access.ValueState(mode, &c.Config.State)
				},
				Run: func(_ context.Context, cfg *child) error {
					seen = cfg.State
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t,
		clitest.Command("child").ExecutionAccessExactly(clitest.ExecutionAccess{
			ValueStates: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		}),
	)

	seen = cli.OptionalValue[cli.ValueState]{}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"child"}}); err != nil {
		t.Fatalf("cold ValueState Run() error = %v", err)
	}
	if domainProvisions != 0 {
		t.Fatalf("cold ValueState demanded domain producer %d times", domainProvisions)
	}
	if state := seen.Value.State(); !seen.Present ||
		(state != cli.ResolutionStateInactive && state != cli.ResolutionStateAbsent) {
		t.Fatalf("cold ValueState = %#v state=%v, want present inactive or absent observational state", seen, state)
	}
	if candidates := seen.Value.Candidates(); len(candidates) != 0 {
		t.Fatalf("cold ValueState exposed %d candidates, want none", len(candidates))
	}
	if contributors := seen.Value.Contributors(); len(contributors) != 0 {
		t.Fatalf("cold ValueState exposed %d contributors, want none", len(contributors))
	}

	seen = cli.OptionalValue[cli.ValueState]{}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--mode", "x", "child"}}); err != nil {
		t.Fatalf("demanded ValueState Run() error = %v", err)
	}
	if domainProvisions != 1 {
		t.Fatalf("demanded value provisioned domain %d times, want exactly 1", domainProvisions)
	}
	if !seen.Present || seen.Value.State() != cli.ResolutionStateResolved {
		t.Fatalf("demanded ValueState = %#v, want present resolved state", seen)
	}
	if len(seen.Value.Candidates()) != 1 || len(seen.Value.Contributors()) != 1 {
		t.Fatalf(
			"demanded ValueState candidates/contributors = %d/%d, want 1/1",
			len(seen.Value.Candidates()),
			len(seen.Value.Contributors()),
		)
	}
}

// TestExecutionAccessSelectionUsesCanonicalPathForAliasShortcutAndDefault
// proves execution observes canonical CommandIDs, not the lexical spelling that
// selected the command. Alias, shortcut, and default selection all converge on
// the same canonical root/child path members.
//
//nolint:tparallel // Subtests share the captured selection slot written by the application's Run callback; parallel execution would race.
func TestExecutionAccessSelectionUsesCanonicalPathForAliasShortcutAndDefault(t *testing.T) {
	t.Parallel()
	type config struct {
		Selection cli.CommandSelection
		Tag       string
	}
	var seen cli.CommandSelection
	definition := cli.Definition[config]{
		Name: "canonical-selection",
		Declare: func(r *cli.CommandBuilder[config]) {
			r.Subcommands.Command(cli.Command[config]{
				Name:    "child",
				Aliases: cli.Aliases("alias"),
				Declare: func(c *cli.CommandBuilder[config]) {
					c.Flags.String(&c.Config.Tag).Long("tag")
					c.Access.CommandSelection(&c.Config.Selection)
					c.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Args: []string{"--tag", "fast"},
					})
				},
				Run: func(_ context.Context, cfg *config) error {
					seen = cfg.Selection
					return nil
				},
			}).Default()
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	rootID := schema.Root
	var childID cli.CommandID
	for _, command := range schema.Commands {
		if command.Name == "child" {
			childID = command.ID
			break
		}
	}
	if childID == 0 {
		t.Fatal("child command missing from Schema")
	}
	wantPath := []cli.CommandID{rootID, childID}
	for _, test := range []struct { //nolint:paralleltest // Subtests share the captured selection slot; serial execution observes each Run's own selection.
		name     string
		args     []string
		stepKind cli.CommandSelectionStepKind
	}{
		{name: "alias", args: []string{"alias"}, stepKind: cli.CommandSelectionStepEntry},
		{name: "shortcut", args: []string{"quick"}, stepKind: cli.CommandSelectionStepEntry},
		{name: "default", args: nil, stepKind: cli.CommandSelectionStepDefault},
	} {
		t.Run(test.name, func(t *testing.T) {
			seen = cli.CommandSelection{}
			if err := app.Run(t.Context(), cli.RunRequest{Args: test.args}); err != nil {
				t.Fatalf("Run(%v) error = %v", test.args, err)
			}
			if seen.Root != rootID || seen.Selected != childID || !slices.Equal(seen.Path, wantPath) {
				t.Fatalf(
					"%s selection = root %v selected %v path %#v, want canonical root %v selected %v path %#v",
					test.name,
					seen.Root,
					seen.Selected,
					seen.Path,
					rootID,
					childID,
					wantPath,
				)
			}
			if len(seen.Steps) == 0 || seen.Steps[len(seen.Steps)-1].Kind != test.stepKind {
				t.Fatalf("%s selection steps = %#v, want final step kind %v", test.name, seen.Steps, test.stepKind)
			}
		})
	}
}

// TestExecutionAccessWorkingDirectoryIsStableSnapshot proves Access observes
// the exact accepted request value rather than the process working directory or
// any later caller mutation of a different request.
func TestExecutionAccessWorkingDirectoryIsStableSnapshot(t *testing.T) {
	t.Parallel()
	type config struct{ WorkingDirectory string }
	var seen []string
	definition := cli.Definition[config]{
		Name: "working-directory-snapshot",
		Declare: func(r *cli.CommandBuilder[config]) {
			r.Access.WorkingDirectory(&r.Config.WorkingDirectory)
		},
		Run: func(_ context.Context, cfg *config) error {
			seen = append(seen, cfg.WorkingDirectory)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	const accepted = "/accepted/./snapshot/../working"
	if err := app.Run(t.Context(), cli.RunRequest{WorkingDirectory: accepted}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{WorkingDirectory: "/second-request"}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("empty Run() error = %v", err)
	}
	want := []string{accepted, "/second-request", ""}
	if !slices.Equal(seen, want) {
		t.Fatalf("WorkingDirectory snapshots = %#v, want exact request snapshots %#v", seen, want)
	}
}

// TestInspectionReportsAccessReadinessAndBlockedWithoutRealizingHostResources
// proves Inspection describes Access declarations and execution admission
// without realizing Access, snapshotting a declaration value, provisioning a
// cold domain, or entering middleware or the handler. The same declarations in
// a policy-blocked invocation remain equally unrealized.
func TestInspectionReportsAccessReadinessAndBlockedWithoutRealizingHostResources(t *testing.T) {
	t.Parallel()
	type root struct{ Parent string }
	type child struct {
		Copied string
		State  cli.OptionalValue[cli.ValueState]
		Stdin  io.Reader
	}
	newAccessConfig := func(declaresRule bool) (cli.Application, *int, *int) {
		domainProvisions := 0
		snapshots := 0
		definition := cli.Definition[root]{
			Name: "inspection-access",
			Declare: func(r *cli.CommandBuilder[root]) {
				parent := r.Values.Destination(&r.Config.Parent, func(value string) string {
					snapshots++
					return value
				})
				r.Values.Domain(func(context.Context, *root, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					domainProvisions++
					return nil
				})
				if declaresRule {
					r.Rule.Check("deny", func(context.Context, *root, cli.Dependencies) (bool, error) {
						return false, nil
					})
				}
				r.Subcommands.Command(cli.Command[child]{
					Name: "child",
					Declare: func(c *cli.CommandBuilder[child]) {
						c.Access.Value(parent, &c.Config.Copied)
						c.Access.ValueState(parent, &c.Config.State)
						c.Access.Stdin(&c.Config.Stdin)
					},
					Run: func(context.Context, *child) error {
						t.Fatal("Inspection executed the Access handler")
						return nil
					},
				})
			},
		}
		app := clitest.Compile(t, definition)
		return app, &domainProvisions, &snapshots
	}

	t.Run("ready", func(t *testing.T) {
		t.Parallel()
		app, domainProvisions, snapshots := newAccessConfig(false)
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"child"}})
		proof.Require(t,
			clitest.InspectionReady(),
			clitest.DiagnosticsExactly(),
			clitest.ExecutionAdmission().Ready(),
			clitest.Command("child").ExecutionAccessExactly(clitest.ExecutionAccess{
				Values:      []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
				ValueStates: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
				Stdin:       true,
			}),
		)
		if *domainProvisions != 0 || *snapshots != 0 {
			t.Fatalf("ready Inspection realized host resources: domain=%d snapshots=%d", *domainProvisions, *snapshots)
		}
	})

	t.Run("blocked", func(t *testing.T) {
		t.Parallel()
		app, domainProvisions, snapshots := newAccessConfig(true)
		proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"child"}})
		proof.Require(t,
			clitest.InspectionRejected(),
			clitest.ExecutionAdmission().Blocked(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticRuleViolation).Present()),
			clitest.Command("child").ExecutionAccessExactly(clitest.ExecutionAccess{
				Values:      []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
				ValueStates: []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
				Stdin:       true,
			}),
		)
		if *domainProvisions != 0 || *snapshots != 0 {
			t.Fatalf("blocked Inspection realized host resources: domain=%d snapshots=%d", *domainProvisions, *snapshots)
		}
	})
}

func TestOptionalAccessFailureIsNotTreatedAsAbsent(t *testing.T) {
	t.Parallel()
	type config struct {
		Source   string
		Optional cli.OptionalValue[string]
	}
	cause := errors.New("optional access source failure")
	var source cli.Destination[config, string]
	handlerCalls := 0
	definition := cli.Definition[config]{
		Name: "optional-access-failure",
		Declare: func(root *cli.CommandBuilder[config]) {
			source = root.Values.String(&root.Config.Source)
			root.Values.OptionalComputedDefault(source, cli.Value.OptionallyComputedBy(
				func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[string], error) {
					return cli.OmitValue[string](), cause
				},
			))
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Access.OptionalValue(source, &child.Config.Optional)
				},
				Run: func(context.Context, *config) error { handlerCalls++; return nil },
			})
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"child"}})
	if !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want optional source failure", err)
	}
	if handlerCalls != 0 {
		t.Fatalf("handler ran after failed optional Access source")
	}
}

func TestAccessValuePreservesNamedTypedDestination(t *testing.T) {
	t.Parallel()
	type mode string
	type config struct{ Mode, Seen mode }
	var observed mode
	definition := cli.Definition[config]{
		Name: "typed-access",
		Declare: func(root *cli.CommandBuilder[config]) {
			codec := cli.ValueCodec[mode]{
				Name:     "mode",
				Parse:    func(text string) (mode, error) { return mode(text), nil },
				Format:   func(value mode) string { return string(value) },
				Snapshot: cli.Value.Assign[mode](),
			}
			source := root.Values.Value(&root.Config.Mode, codec)
			root.Flags.ValueFor(source).Long("mode")
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Access.Value(source, &child.Config.Seen)
				},
				Run: func(_ context.Context, value *config) error {
					observed = value.Seen
					return nil
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--mode", "fast", "child"}}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if observed != mode("fast") {
		t.Fatalf("typed Access value = %q, want fast", observed)
	}
}

func TestAccessCommandPathUsesCanonicalDynamicSelection(t *testing.T) {
	t.Parallel()
	type config struct{ Path []string }
	var paths [][]string
	var childPath []string
	capture := func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
		paths = append(paths, cfg.Path)
		return next(ctx)
	}
	list := cli.Command[config]{
		Name: "list", Aliases: cli.Aliases("ls"),
		Declare: func(cb *cli.CommandBuilder[config]) { cb.Access.CommandPath(&cb.Config.Path) },
		Run: func(_ context.Context, cfg *config) error {
			childPath = slices.Clone(cfg.Path)
			cfg.Path[0] = "changed"
			return nil
		},
	}
	definition := cli.Definition[config]{
		Name: "tool", Middleware: []cli.Middleware[config]{capture},
		Declare: func(cb *cli.CommandBuilder[config]) {
			cb.Access.CommandPath(&cb.Config.Path)
			cb.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(list)
				return nil
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().ExecutionAccessExactly(clitest.ExecutionAccess{CommandPath: true}))
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"ls"}}); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || !slices.Equal(paths[0], []string{"tool", "list"}) || !slices.Equal(paths[1], []string{"tool"}) || !slices.Equal(childPath, []string{"tool", "list"}) {
		t.Fatalf("root paths=%q, child path=%q; want [[tool list] [tool]], [tool list]", paths, childPath)
	}
}
