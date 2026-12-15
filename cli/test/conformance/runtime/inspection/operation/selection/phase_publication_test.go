package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type phasePublicationConfig struct {
	Count int
}

func phasePublicationApplication[C any](t *testing.T, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

func TestInspectionActionAndFormPhasePublication(t *testing.T) {
	t.Parallel()
	noForms := phasePublicationApplication(t, cli.Definition[phasePublicationConfig]{
		Name:            "tool",
		Release:         cli.Release.SemVer("1.0.0"),
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Run:             func(context.Context, *phasePublicationConfig) error { return nil },
		Declare: func(root *cli.CommandBuilder[phasePublicationConfig]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	})
	withForms := phasePublicationApplication(t, cli.Definition[phasePublicationConfig]{
		Name:            "tool",
		Release:         cli.Release.SemVer("1.0.0"),
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Run:             func(context.Context, *phasePublicationConfig) error { return nil },
		Declare: func(root *cli.CommandBuilder[phasePublicationConfig]) {
			root.Dialect.ResponseFiles(true)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[phasePublicationConfig]) {
				form.Literal("fixed")
			})
		},
	})
	failingFiles := cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{}, errors.New("phase probe loader failure")
	}}
	cases := []struct {
		name   string
		app    cli.Application
		args   []string
		files  cli.ResponseFileAccess
		action cli.InvocationAction
		form   cli.ArgumentFormSelectionOutcome
	}{
		{name: "ready empty", app: noForms, action: cli.InvocationActionRun, form: cli.ArgumentFormSelectionNoForms},
		{name: "missing value", app: noForms, args: []string{"--count"}, action: cli.InvocationActionRun, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "unknown bare flag", app: noForms, args: []string{"--bogus"}, action: cli.InvocationActionUnknown, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "unknown assigned flag", app: noForms, args: []string{"--bogus=1"}, action: cli.InvocationActionRun, form: cli.ArgumentFormSelectionNoForms},
		{name: "response acquisition interrupted", app: noForms, args: []string{"@missing"}, files: failingFiles, action: cli.InvocationActionUnknown, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "explicit help", app: noForms, args: []string{"--help"}, action: cli.InvocationActionHelp, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "explicit version", app: noForms, args: []string{"--version"}, action: cli.InvocationActionVersion, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "action conflict", app: noForms, args: []string{"--help", "--version"}, action: cli.InvocationActionUnknown, form: cli.ArgumentFormSelectionNotEvaluated},
		{name: "form entered no match", app: withForms, args: []string{"wrong"}, action: cli.InvocationActionRun, form: cli.ArgumentFormSelectionNoMatch},
		{name: "form entered selected", app: withForms, args: []string{"fixed"}, action: cli.InvocationActionRun, form: cli.ArgumentFormSelectionSelected},
		{name: "form command explicit help", app: withForms, args: []string{"--help"}, action: cli.InvocationActionHelp, form: cli.ArgumentFormSelectionNotEvaluated},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			inspection, err := test.app.Inspect(context.Background(), cli.InspectionRequest{Args: test.args, ResponseFiles: test.files})
			if err == nil && inspection.Status != cli.InspectionStatusReady {
				t.Fatalf("Inspect() status = %v, want ready", inspection.Status)
			}
			selected := inspection.Selection.Command.Selected
			if selected == 0 {
				t.Fatalf("Inspect() selected no command: %+v", inspection.Selection)
			}
			if got := inspection.Selection.Action.Selected; got != test.action {
				t.Errorf("action = %v, want %v", got, test.action)
			}
			if got := inspection.Commands[selected].ArgumentFormSelection.Outcome; got != test.form {
				t.Errorf("form = %v, want %v", got, test.form)
			}
		})
	}
}

func TestInspectionArgumentFormNonUniqueAllocationIsRejected(t *testing.T) {
	t.Parallel()
	type config struct{ First, Second []string }
	app := phasePublicationApplication(t, cli.Definition[config]{
		Name:            "tool",
		Release:         cli.Release.SemVer("1.0.0"),
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Run:             func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&root.Config.First, "first", cli.Count.OneOrMore())
				form.Strings(&root.Config.Second, "second", cli.Count.OneOrMore())
			})
		},
	})
	proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"one", "two", "three"}})
	proof.Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAmbiguousArgumentForm).Present()),
		clitest.RootCommand().ArgumentFormSelectionOutcome(cli.ArgumentFormSelectionRejected),
		clitest.RootCommand().ArgumentFormAt(0).Outcome(cli.ArgumentFormOutcomeRejected),
	)
}
