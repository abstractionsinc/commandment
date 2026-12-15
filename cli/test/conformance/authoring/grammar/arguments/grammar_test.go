package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestArgumentHyphenOwnershipUsesCurrentPositionalPrefix(t *testing.T) {
	t.Parallel()
	type config struct{ Number int }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode")
				form.Int(&form.Config.Number, "number").HyphenValues(cli.HyphenValueNegativeNumbers)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"mode", "-1"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleLiteral),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}

func TestFormLocalEndOfOptionsPreservesPerFormFlagWindow(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		Value   string
		Rest    []string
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
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode").EndOfOptions()
				form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("mode")
				form.String(&form.Config.Value, "value")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"mode", "--verbose", "payload"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
	)
}

func TestFormLocalEndOfOptionsPrunesStructurallyImpossibleOpenHistory(t *testing.T) {
	t.Parallel()
	type config struct {
		Prefix  []string
		Tail    string
		Verbose bool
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
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Prefix, "prefix", cli.Count.ZeroOrMore()).Greedy()
				form.Literal("stop").EndOfOptions()
				form.String(&form.Config.Tail, "tail")
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"stop", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}

func TestFormLocalEndOfOptionsAppliesFormLocalPreferenceBeforeLexicalAction(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		greedy     bool
		flagRole   cli.TokenRole
		secondRole cli.TokenRole
	}{
		{
			name:       "greedy",
			greedy:     true,
			flagRole:   cli.TokenRoleFlag,
			secondRole: cli.TokenRoleEndOfOptions,
		},
		{
			name:       "minimal",
			flagRole:   cli.TokenRoleRemainder,
			secondRole: cli.TokenRoleRemainder,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Prefix  []string
				Rest    []string
				Verbose bool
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
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					root.Flags.Bool(&root.Config.Verbose).Long("verbose")
					rest := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						prefix := form.Strings(&form.Config.Prefix, "prefix", cli.Count.ZeroOrMore())
						if tc.greedy {
							prefix.Greedy()
						} else {
							prefix.Minimal()
						}
						form.Literal("stop").EndOfOptions()
						form.Remainder(rest, "rest", cli.Count.ZeroOrMore())
					})
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"stop", "--verbose", "stop"},
			}
			clitest.Inspect(t.Context(), app, request).Require(t,
				clitest.TokenAt(1).Role(tc.flagRole),
				clitest.TokenAt(2).Role(tc.secondRole),
			)
		})
	}
}

func TestBareImplicitFlagOccurrenceDoesNotConsumeFollowingPositional(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode  string
		Value string
	}
	var observed config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Mode).
				Long("mode").
				ImplicitValue("auto").
				ValueForms(cli.FlagValueFormAssigned)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.Value, "value")
			})
		},
		Run: func(_ context.Context, value *config) error {
			observed = *value
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	runRequest := cli.RunRequest{
		Args: []string{"--mode", "payload"},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if observed.Mode != "auto" || observed.Value != "payload" {
		t.Fatalf("config = %#v, want mode auto and positional payload", observed)
	}
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--mode", "payload"},
	}
	clitest.Inspect(t.Context(), app, inspectionRequest).Require(t,
		clitest.TokenAt(0).Role(cli.TokenRoleFlag),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}

func TestFlagPlacementClosedAndTransferredRemainDistinct(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		First   string
		Second  string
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
			root.Dialect.FlagOrder(cli.FlagOrderBeforeArguments)
			root.Flags.Bool(&root.Config.Verbose).Long("verbose")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.First, "first")
				form.String(&form.Config.Second, "second")
			})
		},
	}
	app := clitest.Compile(t, definition)
	misplacedRequest := cli.InspectionRequest{
		Args: []string{"first", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, misplacedRequest).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticMisplacedFlag).Present()),
	)
	transferredRequest := cli.InspectionRequest{
		Args: []string{"first", "--", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, transferredRequest).Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).Role(cli.TokenRolePositional),
		clitest.TokenAt(1).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(2).Role(cli.TokenRolePositional),
	)
}

func TestGenericEndOfOptionsPersistsAcrossLaterChildSelection(t *testing.T) {
	t.Parallel()
	type childConfig struct{ Rest []string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			child := cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					rest := child.Values.Sequence(&child.Config.Rest, cli.Value.String())
					child.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
						form.PassThrough(rest, "rest", cli.Count.ZeroOrMore())
					})
				},
			}
			root.Subcommands.Command(child)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--", "child", "payload", "--verbose"},
	}
	clitest.Inspect(t.Context(), app, request).Require(t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
		clitest.TokenAt(0).Role(cli.TokenRoleEndOfOptions),
		clitest.TokenAt(1).Role(cli.TokenRoleCommand),
		clitest.TokenAt(2).Role(cli.TokenRolePassThrough),
		clitest.TokenAt(3).Role(cli.TokenRolePassThrough),
	)
}

func TestCurrentPositionalHyphenPolicyControlsUnknownHyphenOwnership(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		policy cli.HyphenValueMode
		ready  bool
	}{
		{
			name:   "disallow",
			policy: cli.HyphenValueDisallow,
		},
		{
			name:   "allow",
			policy: cli.HyphenValueAllow,
			ready:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Value string }
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.Literal("mode")
						form.String(&form.Config.Value, "value").HyphenValues(tc.policy)
					})
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"mode", "-x"},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			if tc.ready {
				proof.Require(t, clitest.InspectionReady(), clitest.TokenAt(1).Role(cli.TokenRolePositional))
				return
			}
			proof.Require(t,
				clitest.InspectionRejected(),
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
			)
		})
	}
}

// A child entry wins at the initial selection boundary. Once a genuine
// positional token has been assigned, later child-like spelling remains
// positional input in the parent scope, regardless of the matching child.
func TestChildSelectionClosesOnlyAfterFirstPositionalOwner(t *testing.T) {
	t.Parallel()
	type config struct{ Pos []string }
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "deploy"})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Pos, "arg", cli.Count.Between(1, 2))
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"deploy"},
	}).Require(t,
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("deploy")),
		clitest.TokenAt(0).Role(cli.TokenRoleCommand),
	)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"payload", "deploy"},
	}).Require(t,
		clitest.SelectionPathExactly(clitest.RootCommand()),
		clitest.TokenAt(0).Role(cli.TokenRolePositional),
		clitest.TokenAt(1).Role(cli.TokenRolePositional),
	)
}
