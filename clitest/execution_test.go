package clitest_test

import (
	"context"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Execution admission is declarative Inspection state: the observed ready plan
// names the selected handler and effective middleware without running either.
// A rejected invocation proves a blocked admission, not an attempted execution.
func TestExecutionAdmissionReadyAndBlockedRelations(t *testing.T) {
	t.Parallel()
	app := executionAdmissionApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	ready := clitest.Inspect(ctx, app, request)
	blockedRequest := cli.InspectionRequest{
		Args: []string{"--unknown-flag"},
	}
	blocked := clitest.Inspect(ctx, app, blockedRequest)
	expectation := clitest.ExecutionAdmission().Ready()
	expectation2 := clitest.ExecutionAdmission().Handler(clitest.Command("serve"))
	admission2 := clitest.ExecutionAdmission()
	middleware2 := []clitest.MiddlewareLocator{
		clitest.ExecutionAdmission().MiddlewareAt(0),
		clitest.ExecutionAdmission().MiddlewareAt(1),
	}
	inspectionExpectations2 := []clitest.InspectionExpectation{
		expectation,
		expectation2,
		admission2.MiddlewareExactly(middleware2...),
		clitest.ExecutionAdmission().MiddlewareAt(0).Scope(cli.MiddlewareScopeApplication),
		clitest.ExecutionAdmission().MiddlewareAt(0).Command(clitest.RootCommand()),
		clitest.ExecutionAdmission().MiddlewareAt(1).Scope(cli.MiddlewareScopeCommand),
		clitest.ExecutionAdmission().MiddlewareAt(1).Command(clitest.Command("serve")),
	}
	ready.Require(t, inspectionExpectations2...)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		clitest.ExecutionAdmission().Blocked(),
	}
	blocked.Require(t, inspectionExpectations...)
}

// Execution access is a command declaration fact exposed by Schema, Reference
// and Inspection alike. The expected value locators are resolved in each
// operation's own value namespace rather than matching raw IDs.
func TestExecutionAccessMatchesRealSchemaReferenceAndInspection(t *testing.T) {
	t.Parallel()
	app := executionAccessApplication(t)
	expected := clitest.ExecutionAccess{
		Values:           []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		OptionalValues:   []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		ValueStates:      []clitest.ValueLocator{clitest.RootCommand().ValueAt(0)},
		Locale:           true,
		CommandSelection: true,
		WorkingDirectory: true,
		Stdin:            true,
		Stdout:           true,
		Stderr:           true,
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod", "child"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	schema.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
	reference.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
	inspection.Require(t, clitest.Command("child").ExecutionAccessExactly(expected))
}

func executionAdmissionApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{}
	middleware := func(ctx context.Context, _ *configuration, next cli.MiddlewareNext) error {
		return next(ctx)
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Middleware: []cli.Middleware[configuration]{
			middleware,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			run := func(context.Context, *configuration) error { return nil }
			command := cli.Command[configuration]{
				Name: "serve",
				Middleware: []cli.Middleware[configuration]{
					middleware,
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
		Run: run,
	}
	return clitest.Compile(t, definition)
}

func executionAccessApplication(t *testing.T) cli.Application {
	t.Helper()
	type childConfiguration struct {
		Profile          string
		OptionalProfile  cli.OptionalValue[string]
		ProfileState     cli.OptionalValue[cli.ValueState]
		Locale           cli.Locale
		Selection        cli.CommandSelection
		WorkingDirectory string
		Stdin            io.Reader
		Stdout           io.Writer
		Stderr           io.Writer
	}
	type rootConfiguration struct {
		Profile string
	}
	definition := cli.Definition[rootConfiguration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			run := func(context.Context, *childConfiguration) error { return nil }
			command := cli.Command[childConfiguration]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfiguration]) {
					child.Access.Value(profile, &child.Config.Profile)
					child.Access.OptionalValue(profile, &child.Config.OptionalProfile)
					child.Access.ValueState(profile, &child.Config.ProfileState)
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
					child.Access.WorkingDirectory(&child.Config.WorkingDirectory)
					child.Access.Stdin(&child.Config.Stdin)
					child.Access.Stdout(&child.Config.Stdout)
					child.Access.Stderr(&child.Config.Stderr)
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func TestExecutionAdmissionInspectionObservesPlanWithoutExecution(t *testing.T) {
	t.Parallel()

	type config struct{}
	middleware := func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection executed middleware") }
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Middleware: []cli.Middleware[config]{middleware},
		Run:        run,
		Declare: func(root *cli.CommandBuilder[config]) {
			run := func(context.Context, *config) error { panic("inspection ran handler") }
			command := cli.Command[config]{
				Name:       "serve",
				Middleware: []cli.Middleware[config]{middleware},
				Run:        run,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	rawInspection, inspectionErr := inspection.Inspection()
	if inspectionErr != nil || rawInspection.Truncated || rawInspection.ExecutionAdmission.HandlerCommand == 0 || rawInspection.ExecutionAdmission.HandlerCommand == rawInspection.Selection.Command.Root || len(rawInspection.ExecutionAdmission.Middleware) != 2 {
		t.Fatalf("execution premise %+v %v", rawInspection.ExecutionAdmission, inspectionErr)
	}
}
