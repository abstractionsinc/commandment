package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRequireSubcommandRendersIntrinsicHelpAndFailsWithoutDuplicateError(t *testing.T) {
	t.Parallel()

	handlerCalled := false
	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) { return "root help\n", nil },
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			status := cli.Command[struct{}]{
				Name: "status",
				Run:  func(context.Context, *struct{}) error { handlerCalled = true; return nil },
			}
			root.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)

	var stdout strings.Builder
	request := cli.RunRequest{
		Stdout: &stdout,
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want subcommand-required failure")
	}
	if handlerCalled {
		t.Fatal("Run() executed child handler on required-subcommand failure")
	}
	if got := stdout.String(); got != "root help\n" {
		t.Fatalf("stdout = %q, want %q", got, "root help\\n")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	if got := cli.ExitCode(err); got != 1 {
		t.Fatalf("ExitCode() = %d, want 1", got)
	}
	var stderr strings.Builder
	if writeErr := cli.WriteError(&stderr, err); writeErr != nil {
		t.Fatal(writeErr)
	}
	if stderr.Len() != 0 {
		t.Fatalf("WriteError() = %q, want no duplicate error", stderr.String())
	}

	stdout.Reset()
	helpRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &stdout,
	}
	if err := app.Run(t.Context(), helpRequest); err != nil {
		t.Fatalf("explicit Help error = %v", err)
	}
	if got := stdout.String(); got != "root help\n" {
		t.Fatalf("explicit Help stdout = %q", got)
	}
	stdout.Reset()
	helpCommandRequest := cli.RunRequest{
		Args:   []string{"help"},
		Stdout: &stdout,
	}
	if err := app.Run(t.Context(), helpCommandRequest); err != nil {
		t.Fatalf("Help command error = %v", err)
	}
	if got := stdout.String(); got != "root help\n" {
		t.Fatalf("Help command stdout = %q", got)
	}
	statusRequest := cli.RunRequest{
		Args: []string{"status"},
	}
	if err := app.Run(t.Context(), statusRequest); err != nil {
		t.Fatalf("selected subcommand error = %v", err)
	}
}

func TestRequireSubcommandPreservesPresentedHelpThroughCallerCancellation(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) { return "root help\n", nil },
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			status := cli.Command[struct{}]{
				Name: "status",
				Run:  func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout strings.Builder
	request := cli.RunRequest{
		Stdout: &stdout,
	}
	err := app.Run(ctx, request)
	if err == nil {
		t.Fatal("Run() error = nil, want subcommand-required failure with caller cancellation")
	}
	if got := stdout.String(); got != "root help\n" {
		t.Fatalf("stdout = %q, want %q", got, "root help\\n")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want caller cancellation", err)
	}
	var stderr strings.Builder
	if writeErr := cli.WriteError(&stderr, err); writeErr != nil {
		t.Fatal(writeErr)
	}
	if stderr.Len() != 0 {
		t.Fatalf("WriteError() = %q, want no duplicate error", stderr.String())
	}
}

func TestRequireSubcommandAppliesToNestedCommandsAndRejectsRunContradiction(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
				return "command help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			config := cli.Command[struct{}]{
				Name:              "config",
				RequireSubcommand: true,
				Declare: func(cb *cli.CommandBuilder[struct{}]) {
					get := cli.Command[struct{}]{
						Name: "get",
						Run:  func(context.Context, *struct{}) error { return nil },
					}
					cb.Subcommands.Command(get)
				},
			}
			root.Subcommands.Command(config)
		},
	}
	app := clitest.Compile(t, definition)
	var stdout strings.Builder
	request := cli.RunRequest{
		Args:   []string{"config"},
		Stdout: &stdout,
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run(config) error = nil, want subcommand-required failure")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	getRequest := cli.RunRequest{
		Args: []string{"config", "get"},
	}
	if err := app.Run(t.Context(), getRequest); err != nil {
		t.Fatalf("Run(config get) error = %v", err)
	}

	rootContradiction := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Run:               func(context.Context, *struct{}) error { return nil },
	}
	clitest.CompileFails(t, rootContradiction).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())

	childContradiction := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			config := cli.Command[struct{}]{
				Name:              "config",
				RequireSubcommand: true,
				Run:               func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(config)
		},
	}
	clitest.CompileFails(t, childContradiction).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestRequireSubcommandIsSatisfiedByDefaultChildAndDoesNotChangeWhenEmptyHelp(t *testing.T) {
	t.Parallel()

	defaultDefinition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			child := cli.Command[struct{}]{
				Name: "status",
				Run:  func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(child).Default()
		},
	}
	defaultApp := clitest.Compile(t, defaultDefinition)
	if err := defaultApp.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("default-child Run() error = %v", err)
	}

	whenEmptyDefinition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Help: cli.HelpConfig{
			WhenEmpty: true,
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
				return "empty help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			status := cli.Command[struct{}]{
				Name: "status",
				Run:  func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(status)
		},
	}
	whenEmptyApp := clitest.Compile(t, whenEmptyDefinition)
	var stdout strings.Builder
	whenEmptyRequest := cli.RunRequest{
		Stdout: &stdout,
	}
	if err := whenEmptyApp.Run(t.Context(), whenEmptyRequest); err != nil {
		t.Fatalf("Help.WhenEmpty Run() error = %v", err)
	}
	if got := stdout.String(); got != "empty help\n" {
		t.Fatalf("Help.WhenEmpty stdout = %q", got)
	}
}

func TestRequireSubcommandWithoutHelpReturnsStructuredDiagnostic(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			status := cli.Command[struct{}]{
				Name: "status",
			}
			root.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if err == nil {
		t.Fatal("Run() error = nil, want subcommand-required failure")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Present())
	var rendered strings.Builder
	if writeErr := cli.WriteError(&rendered, err); writeErr != nil {
		t.Fatal(writeErr)
	}
	if got := rendered.String(); got != "tool: subcommand required\n" {
		t.Fatalf("WriteError() = %q", got)
	}
}

func TestRequireSubcommandPreservesHelpRenderingFailure(t *testing.T) {
	t.Parallel()

	renderFailure := errors.New("render help")
	definition := cli.Definition[struct{}]{
		Name:              "tool",
		RequireSubcommand: true,
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
				return "", renderFailure
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			status := cli.Command[struct{}]{
				Name: "status",
			}
			root.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)
	var stdout strings.Builder
	request := cli.RunRequest{
		Stdout: &stdout,
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, renderFailure) {
		t.Fatalf("Run() error = %v, want rendering cause %v", err, renderFailure)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want no partial help output", stdout.String())
	}
	clitest.Diagnostics(err).Require(t,
		clitest.Diagnostic(cli.DiagnosticSubcommandRequired).Absent(),
	)
}
