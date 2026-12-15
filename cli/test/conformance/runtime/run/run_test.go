package conformance

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompiledApplicationRunsDeclaredHandler(t *testing.T) {
	t.Parallel()
	calls := 0
	definition := cli.Definition[struct{}]{
		Name: "compile",
		Run:  func(context.Context, *struct{}) error { calls++; return nil },
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 {
		t.Fatalf("compiled handler calls = %d, want exactly one", calls)
	}
}

func runMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type frontendActionConfig struct{}

type failingVersionWriter struct{ err error }

func (writer failingVersionWriter) Write([]byte) (int, error) { return 0, writer.err }

func TestExecuteVersionActionWritesVersionWithoutCallingHandlerAndPropagatesWriteFailure(t *testing.T) {
	t.Parallel()
	type config = frontendActionConfig
	var output strings.Builder
	called := false
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("v1.2.3", "v1.2.3"),
		Run:     func(context.Context, *config) error { called = true; return nil },
	}
	app := clitest.Compile(t, definition)
	runRequest := cli.RunRequest{
		Args:   []string{"--version"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	if output.String() != "v1.2.3\n" || called {
		t.Fatalf("output=%q called=%v", output.String(), called)
	}
	cause := errors.New("write")
	request := cli.RunRequest{
		Args: []string{"--version"},
		Stdout: failingVersionWriter{
			err: cause,
		},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, cause) {
		t.Fatalf("write error=%v", err)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticOutputWriteFailure).Present())
}

func TestExecuteVersionActionUsesUnicodeCodePointCommitBound(t *testing.T) {
	t.Parallel()
	var output strings.Builder
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.SemVer("1.2.3"),
		Version: cli.VersionConfig{
			Commit:       "αβγdelta",
			CommitLength: 3,
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:   []string{"--version"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "1.2.3 (αβγ)\n"; got != want {
		t.Fatalf("version output = %q, want %q", got, want)
	}
}

func TestRunShellCompletionIntrinsicHelpPrecedesExport(t *testing.T) {
	t.Parallel()

	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "completion help\n", nil
			},
		},
	}
	app := clitest.Compile(t, definition)
	for _, args := range [][]string{
		{"completion"},
		{"completion", "--help"},
		{"completion", "-h"},
		{"help", "completion"},
	} {
		page = cli.HelpPage{}
		var output strings.Builder
		request := cli.RunRequest{
			Args:   args,
			Stdout: &output,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run(%v) error = %v", args, err)
		}
		if output.String() != "completion help\n" {
			t.Fatalf("Run(%v) output = %q", args, output.String())
		}
		clitest.RequireHelpPresentation(t, page, clitest.HelpSelectedPathExactly("completion"))
	}
}

func TestRunShellCompletionIntrinsicMissingDestinationUsesMissingValueDiagnostic(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
	}
	app := clitest.Compile(t, definition)
	missingRequest := cli.RunRequest{
		Args:   []string{"completion"},
		Stdout: io.Discard,
	}
	err := app.Run(t.Context(), missingRequest)
	if err == nil {
		t.Fatal("Run(completion) error = nil")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticMissingValue).Present())

	unknownRequest := cli.RunRequest{
		Args:   []string{"completion", "--unknown"},
		Stdout: io.Discard,
	}
	err = app.Run(t.Context(), unknownRequest)
	if err == nil {
		t.Fatal("Run(completion --unknown) error = nil")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
}

func TestRunShellCompletionIntrinsicPreservesStaticExport(t *testing.T) {
	t.Parallel()

	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	want, err := app.ShellCompletionScript(cli.Shell.Bash)
	if err != nil {
		t.Fatalf("ShellCompletionScript(cli.Shell.Bash) error = %v", err)
	}
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"completion", "bash"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(completion bash) error = %v", err)
	}
	if output.String() != want {
		t.Fatal("Run(completion bash) changed generated Bash source")
	}
}

func runOnlyInspectionCandidate(t *testing.T, inspection cli.Inspection) cli.ValueCandidateInspection {
	t.Helper()
	if len(inspection.ValueCandidates) != 1 {
		t.Fatalf("Inspection.ValueCandidates = %#v, want exactly one candidate", inspection.ValueCandidates)
	}
	for _, candidate := range inspection.ValueCandidates {
		return candidate
	}
	panic("unreachable")
}

type invocationContextRootConfig struct{}

type invocationContextLocaleSelectionChildConfig struct {
	Locale    cli.Locale
	Selection cli.CommandSelection
}

type invocationContextConfig struct{}

type invocationContextSelectorLocaleStdinStdoutStderrConfig struct {
	Selector string
	Locale   cli.Locale
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

type invocationContextLocaleConfig struct{ Locale cli.Locale }

type invocationContextStdinStdoutStderrConfig struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func TestWithInvocationObservationContextPreservesInvocationInvariant(t *testing.T) {
	t.Parallel()
	type rootConfig = invocationContextRootConfig
	type childConfig = invocationContextLocaleSelectionChildConfig
	var first cli.CommandSelection
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
				},
				Run: func(_ context.Context, cfg *childConfig) error {
					if cfg.Locale != "en-US" {
						t.Fatalf("access locale=%q, want en-US", cfg.Locale)
					}
					first = cfg.Selection
					cfg.Selection.Path[0] = 99
					if len(cfg.Selection.Steps) != 0 && len(cfg.Selection.Steps[0].Commands) != 0 {
						cfg.Selection.Steps[0].Commands[0] = 99
					}
					return nil
				},
			})
		},
	}
	app := runMustCompilePublic(t, definition)
	request := cli.InspectionRequest{
		Args:   []string{"child"},
		Locale: "en-US",
	}
	contextProof := clitest.Inspect(t.Context(), app, request)
	contextProof.Require(
		t,
		clitest.EffectiveLocale("en-US"),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
	)
	runRequest := cli.RunRequest{
		Args:   []string{"child"},
		Locale: "en-US",
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(first.Path) != 2 || first.Root == 0 || first.Selected == 0 {
		t.Fatalf("selection=%#v", first)
	}
	var second cli.CommandSelection
	app2 := runMustCompilePublic(t, cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name:    "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) { child.Access.CommandSelection(&child.Config.Selection) },
				Run:     func(_ context.Context, cfg *childConfig) error { second = cfg.Selection; return nil },
			})
		},
	})
	if err := app2.Run(t.Context(), cli.RunRequest{
		Args: []string{"child"},
	}); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if len(second.Path) != 2 || second.Path[0] == 99 {
		t.Fatalf("selection snapshot mutation leaked: %#v", second)
	}
}

func TestRunPreservesCallerOwnedContextMetadata(t *testing.T) {
	t.Parallel()
	type config = invocationContextConfig
	type callerContextKey struct{}
	ctx := context.WithValue(t.Context(), callerContextKey{}, "original")
	app := runMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Run: func(ctx context.Context, _ *config) error {
			if got, ok := ctx.Value(callerContextKey{}).(string); !ok || got != "original" {
				t.Fatalf("caller context metadata = %q,%v", got, ok)
			}
			return nil
		},
	})
	if err := app.Run(ctx, cli.RunRequest{}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestStabilizeInvocationRuntimeContextUsesCanonicalLocalePrecedenceAndBorrowedStreams(t *testing.T) {
	t.Parallel()
	type config = invocationContextSelectorLocaleStdinStdoutStderrConfig
	stdin := bytes.NewBufferString("in")
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	var wantLocale cli.Locale
	var runs int
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Flags.ValueFor(selector).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
			root.Access.Locale(&root.Config.Locale)
			root.Access.Stdin(&root.Config.Stdin)
			root.Access.Stdout(&root.Config.Stdout)
			root.Access.Stderr(&root.Config.Stderr)
		},
		Run: func(_ context.Context, cfg *config) error {
			runs++
			if cfg.Locale != wantLocale {
				t.Fatalf("access locale=%q want=%q", cfg.Locale, wantLocale)
			}
			if cfg.Stdin != stdin || cfg.Stdout != stdout || cfg.Stderr != stderr {
				t.Fatalf("borrowed streams changed: %#v %#v %#v", cfg.Stdin, cfg.Stdout, cfg.Stderr)
			}
			return nil
		},
	}
	app := runMustCompilePublic(t, definition)
	wantLocale = "fr-CA-x-host"
	runRequest := cli.RunRequest{
		Locale: "fr-ca-x-host",
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("host locale Run: %v", err)
	}
	wantLocale = "de-DE"
	runRequestUnderTest := cli.RunRequest{
		Args:   []string{"--locale", "de-DE"},
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	if err := app.Run(t.Context(), runRequestUnderTest); err != nil {
		t.Fatalf("selector locale Run: %v", err)
	}
	wantLocale = "en"
	runRequestUnderTest2 := cli.RunRequest{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	if err := app.Run(t.Context(), runRequestUnderTest2); err != nil {
		t.Fatalf("source locale Run: %v", err)
	}
	if runs != 3 {
		t.Fatalf("runs=%d", runs)
	}
}

func TestStabilizeInvocationRuntimeContextRejectsInvalidHigherPrecedenceLocaleWithoutFallback(t *testing.T) {
	t.Parallel()
	type config = invocationContextLocaleConfig
	called := false
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[config]) { root.Access.Locale(&root.Config.Locale) },
		Run:     func(context.Context, *config) error { called = true; return nil },
	}
	app := runMustCompilePublic(t, definition)
	request := cli.RunRequest{
		Locale: "not_a_locale",
	}
	err := app.Run(t.Context(), request)
	if err == nil || called {
		t.Fatalf("invalid host locale = err %v called=%v", err, called)
	}
}

func TestInvocationRuntimeStreamHelpersHaveHarmlessNoStateBehavior(t *testing.T) {
	t.Parallel()
	type config = invocationContextStdinStdoutStderrConfig
	stdin := bytes.NewBufferString("in")
	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)
	app := runMustCompilePublic(t, cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			if cfg.Stdin != nil || cfg.Stdout != nil || cfg.Stderr != nil {
				t.Fatalf("undeclared stream access populated config: %#v", cfg)
			}
			return nil
		},
	})
	runRequest := cli.RunRequest{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

type runCountConfig struct{ count int }

type runProfileRootConfig struct {
	Profile string
}

type runProfileOptionalProfileProfileStateLocaleSelectionWorkingDirectoryStdinStdoutStderrChildConfig struct {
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

type runValueCopyConfig struct {
	Value string
	Copy  string
}

type runPrimarySecondaryDuplicateConfig struct {
	Primary   cli.Locale
	Secondary cli.Locale
}

type runProfileRootConfig2 struct{ Profile string }

type runProfileLocaleChildConfig struct {
	Profile string
	Locale  cli.Locale
}

type runLocaleConfig struct{ Locale string }

type runProfileChildConfig struct{ Profile string }

type runABConfig struct {
	A string
	B string
}

type runValueConfig struct{ Value string }

type runRootConfig struct{}

type runPairChildConfig struct{ Pair runTokenPairValue }

type runCountConfig2 struct{ Count int }

type runConfig struct{}

type runPairConfig struct{ Pair runTokenPairValue }

type runModeConfig struct{ Mode string }

func TestRunApplicationPreservesRunSemantics(t *testing.T) {
	t.Parallel()
	type config = runCountConfig
	var seen []*config
	definition := cli.Definition[config]{
		Name: "commandment",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
			cfg.count++
			seen = append(seen, cfg)
			return next(ctx)
		}},
		Run: func(_ context.Context, cfg *config) error {
			if cfg.count != 1 {
				t.Fatalf("handler config count = %d, want middleware mutation", cfg.count)
			}
			seen = append(seen, cfg)
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if len(seen) != 4 {
		t.Fatalf("observed configs = %d, want 4", len(seen))
	}
	if seen[0] != seen[1] || seen[2] != seen[3] {
		t.Fatalf(
			"middleware/handler did not share same-scope config: %p %p / %p %p",
			seen[0],
			seen[1],
			seen[2],
			seen[3],
		)
	}
	if seen[0] == seen[2] {
		t.Fatalf("distinct invocations shared configuration storage: %p", seen[0])
	}
}

func TestRunNonRunnableCommandReportsSelectedCommandWithoutExecution(t *testing.T) {
	t.Parallel()
	rootMiddlewareCalls := 0
	childMiddlewareCalls := 0
	definition := cli.Definition[struct{}]{
		Name: "commandment",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			rootMiddlewareCalls++
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
				Middleware: []cli.Middleware[struct{}]{
					func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
						childMiddlewareCalls++
						return next(ctx)
					},
				},
			})
		},
	}
	app := clitest.Compile(t, definition)

	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	inspection, inspectErr := app.Inspect(t.Context(), request)
	if inspectErr != nil {
		t.Fatalf("Inspect() error = %v", inspectErr)
	}
	if inspection.ExecutionAdmission.Status != cli.ExecutionAdmissionNotRunnable {
		t.Fatalf(
			"Inspect() execution admission status = %v, want %v",
			inspection.ExecutionAdmission.Status,
			cli.ExecutionAdmissionNotRunnable,
		)
	}

	var childID cli.CommandID
	for _, command := range app.Schema().Commands {
		if command.Name == "child" {
			childID = command.ID
			break
		}
	}
	if childID == 0 {
		t.Fatal("child command missing from Schema")
	}

	runRequest := cli.RunRequest{
		Args: []string{"child"},
	}
	err := app.Run(t.Context(), runRequest)
	if err == nil {
		t.Fatal("Run() error = nil, want not-runnable diagnostic")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("Diagnostics() count = %d, want 1: %#v", len(report.Diagnostics), report.Diagnostics)
	}
	diagnostic := report.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticNotRunnableCommand {
		t.Fatalf("Diagnostic code = %q, want %q", diagnostic.Code, cli.DiagnosticNotRunnableCommand)
	}
	if diagnostic.Command != childID {
		t.Fatalf("Diagnostic command = %v, want child %v", diagnostic.Command, childID)
	}
	if got := cli.ExitCode(err); got != 1 {
		t.Fatalf("ExitCode() = %d, want 1", got)
	}
	if rootMiddlewareCalls != 0 || childMiddlewareCalls != 0 {
		t.Fatalf(
			"non-runnable selection admitted middleware: root=%d child=%d",
			rootMiddlewareCalls,
			childMiddlewareCalls,
		)
	}
}

func TestRunFrameworkDiagnosticLocalizationUsesFrameworkOwnerAndDetachedSnapshot(t *testing.T) {
	t.Parallel()
	applicationTranslations := cli.Translations{
		"Commandment diagnostic":           "APPLICATION COLLISION TITLE",
		"message":                          "APPLICATION COLLISION LABEL",
		"selected command is not runnable": "APPLICATION COLLISION MESSAGE",
	}
	frameworkTranslations := cli.Translations{
		"Commandment diagnostic":           "Diagnostic Commandment FR",
		"message":                          "message-cadre-fr",
		"selected command is not runnable": "commande sélectionnée non exécutable",
	}
	definition := cli.Definition[struct{}]{
		Name: "commandment",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale:       "fr",
				Translations: applicationTranslations,
			}},
		},
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale:       "fr",
			Translations: frameworkTranslations,
		}},
	}
	app := clitest.Compile(t, definition)

	request := cli.RunRequest{
		Locale: "fr",
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want not-runnable diagnostic")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 {
		t.Fatalf("Diagnostics() count = %d, want 1: %#v", len(report.Diagnostics), report.Diagnostics)
	}
	if got := report.Diagnostics[0].Message; got != "commande sélectionnée non exécutable" {
		t.Fatalf("framework diagnostic message = %q", got)
	}

	// Mutating the caller-owned authoring maps after Compile must not affect a
	// delayed presentation of the already-returned diagnostic.
	applicationTranslations["selected command is not runnable"] = "MUTATED APPLICATION"
	frameworkTranslations["selected command is not runnable"] = "MUTATED FRAMEWORK"
	debug := fmt.Sprintf("%+v", err)
	for _, want := range []string{"Commandment diagnostic [not-runnable-command]", "message: commande sélectionnée non exécutable"} {
		if !strings.Contains(debug, want) {
			t.Fatalf("Diagnostic %%+v missing %q:\n%s", want, debug)
		}
	}
	var rendered strings.Builder
	if writeErr := cli.WriteError(&rendered, err); writeErr != nil {
		t.Fatalf("WriteError() error = %v", writeErr)
	}
	if got, want := rendered.String(), "commandment: commande sélectionnée non exécutable\n"; got != want {
		t.Fatalf("localized delayed WriteError() = %q, want %q", got, want)
	}
	for _, forbidden := range []string{"APPLICATION COLLISION", "MUTATED APPLICATION", "MUTATED FRAMEWORK"} {
		if strings.Contains(rendered.String(), forbidden) {
			t.Fatalf("localized delayed diagnostic crossed owner/snapshot boundary %q: %s", forbidden, rendered.String())
		}
	}
}

func TestRunGrammarDiagnosticFailurePreservesRunSemantics(t *testing.T) {
	t.Parallel()
	type config = runConfig
	middlewareCalled := false
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "commandment",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalled = true
			return next(ctx)
		}},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--definitely-unknown"},
	}
	err := app.Run(t.Context(), request)
	clitest.Diagnostics(err).Require(t, clitest.DiagnosticAt(0).Present())
	if middlewareCalled || handlerCalled {
		t.Fatalf("failed preparation admitted execution: middleware=%v handler=%v", middlewareCalled, handlerCalled)
	}
}

func TestRunDoesNotRejectResponseCapableApplicationWithoutResponseLexicalEntry(t *testing.T) {
	t.Parallel()
	type config = runConfig
	called := 0
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: func(context.Context, *config) error {
			called++
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	semanticFiles := clitest.ResponseFiles{}
	request := cli.InspectionRequest{
		Args:          nil,
		ResponseFiles: semanticFiles.Access(),
	}
	responseProof := clitest.Inspect(t.Context(), app, request)
	responseProof.Require(t, clitest.InspectionReady())
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if called != 1 {
		t.Fatalf("handler calls = %d, want 1", called)
	}
}

func TestRunResponseLiteralEscapeDoesNotLoadSource(t *testing.T) {
	t.Parallel()
	type config = runConfig
	loads := 0
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	semanticFiles := clitest.ResponseFiles{}
	request := cli.InspectionRequest{
		Args:          []string{"@@literal"},
		ResponseFiles: semanticFiles.Access(),
	}
	responseProof := clitest.Inspect(t.Context(), app, request)
	_, semanticErr := responseProof.Inspection()
	clitest.Diagnostics(semanticErr).Require(t, clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Absent())
	// No positional grammar exists, so the rewritten literal will be rejected
	// by ordinary grammar. The response layer must nevertheless not load it.
	runRequest := cli.RunRequest{
		Args: []string{"@@literal"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{}, nil
			},
		},
	}
	_ = app.Run(t.Context(), runRequest)
	if loads != 0 {
		t.Fatalf("literal response escape caused %d loads", loads)
	}
}

func TestDeclaredExecutionAccessLowersProjectsAndRealizesSelectedAncestorAndFacilities(t *testing.T) {
	t.Parallel()
	type rootConfig = runProfileRootConfig
	type childConfig = runProfileOptionalProfileProfileStateLocaleSelectionWorkingDirectoryStdinStdoutStderrChildConfig

	var childSeen *childConfig
	definition := cli.Definition[rootConfig]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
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
				Run: func(_ context.Context, config *childConfig) error {
					childSeen = config
					return nil
				},
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	schemaProof := clitest.Schema(app)
	expectedAccess := clitest.ExecutionAccess{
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
	schemaProof.Require(t, clitest.Command("child").ExecutionAccessExactly(expectedAccess))
	schema := schemaProof.Schema()
	var child cli.CommandSchema
	for _, command := range schema.Commands {
		if command.Name == "child" {
			child = command
			break
		}
	}
	if child.ID == 0 {
		t.Fatal("child command missing from Schema")
	}

	stdin := strings.NewReader("input")
	stdout := &strings.Builder{}
	stderr := &strings.Builder{}
	runRequest := cli.RunRequest{
		Args:             []string{"--profile", "prod", "child"},
		WorkingDirectory: "/workspace",
		Stdin:            stdin,
		Stdout:           stdout,
		Stderr:           stderr,
		Locale:           "en-US",
	}
	err = app.Run(t.Context(), runRequest)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if childSeen == nil {
		t.Fatal("child handler did not observe realized access")
	}
	got := childSeen
	if got.Profile != "prod" || !got.OptionalProfile.Present || got.OptionalProfile.Value != "prod" ||
		!got.ProfileState.Present {
		t.Fatalf("child value Access = %#v", got)
	}
	if got.Locale != "en-US" || got.WorkingDirectory != "/workspace" || got.Stdin != stdin || got.Stdout != stdout ||
		got.Stderr != stderr {
		t.Fatalf("child facility Access = %#v", got)
	}
	if len(got.Selection.Path) != 2 || got.Selection.Path[1] != child.ID {
		t.Fatalf("child selection Access = %#v", got.Selection)
	}
}

func TestDeclaredExecutionAccessRejectsLocalRequiredValueNilTargetAndDuplicateFacility(t *testing.T) {
	t.Parallel()
	type config = runValueCopyConfig

	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Access.Value(value, &root.Config.Copy)
		},
	}
	_, err := cli.Compile(definition)
	if err == nil {
		t.Fatal("Compile() accepted local Access.Value")
	}

	appDefinition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Access.Locale((*cli.Locale)(nil))
		},
	}
	_, err = cli.Compile(appDefinition)
	if err == nil {
		t.Fatal("Compile() accepted nil Access target")
	}

	type duplicateConfig = runPrimarySecondaryDuplicateConfig
	_, err = cli.Compile(cli.Definition[duplicateConfig]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[duplicateConfig]) {
			root.Access.Locale(&root.Config.Primary)
			root.Access.Locale(&root.Config.Secondary)
		},
	})
	if err == nil {
		t.Fatal("Compile() accepted duplicate Locale Access declarations")
	}
}

func TestRunAdmitsSupportedSelectedPathOnlyAfterAccessRealization(t *testing.T) {
	t.Parallel()
	type rootConfig = runProfileRootConfig2
	type childConfig = runProfileLocaleChildConfig
	applicationErr := errors.New("application failure")
	var order []string
	definition := cli.Definition[rootConfig]{
		Name: "commandment",
		Middleware: []cli.Middleware[rootConfig]{
			func(ctx context.Context, config *rootConfig, next cli.MiddlewareNext) error {
				order = append(order, "root:"+config.Profile)
				return next(ctx)
			},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Access.Value(profile, &child.Config.Profile)
					child.Access.Locale(&child.Config.Locale)
				},
				Middleware: []cli.Middleware[childConfig]{
					func(ctx context.Context, config *childConfig, next cli.MiddlewareNext) error {
						order = append(order, "child:"+config.Profile+":"+string(config.Locale))
						return next(ctx)
					},
				},
				Run: func(_ context.Context, config *childConfig) error {
					order = append(order, "handler:"+config.Profile+":"+string(config.Locale))
					return applicationErr
				},
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	request := cli.RunRequest{
		Args:   []string{"--profile", "prod", "child"},
		Locale: "en-US",
	}
	got := app.Run(t.Context(), request)
	if !errors.Is(got, applicationErr) {
		t.Fatalf("Run() error = %v, want preserved application error", got)
	}
	want := []string{"root:prod", "child:prod:en-US", "handler:prod:en-US"}
	if !slices.Equal(order, want) {
		t.Fatalf("execution order = %#v, want %#v", order, want)
	}
}

func TestLocaleSelectorUniqueApplicationDeclarationCompilesAndProjects(t *testing.T) {
	t.Parallel()
	type config = runLocaleConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			locale := root.Values.String(&root.Config.Locale)
			root.Values.Default(locale, "en")
			root.Values.Environment(locale, "TOOL_LOCALE")
			root.Flags.ValueFor(locale).LocaleSelector().Occurrences(cli.Count.Optional()).
				Long("locale")
		},
	}
	app := clitest.Compile(t, definition)
	locale := clitest.RootCommand().Flag("--locale")
	clitest.Schema(app).Require(t,
		clitest.RootCommand().FlagsExactly(locale),
		locale.LocaleSelector(),
	)
}

func TestProviderRuntimeCarriesStaticProofFactsThroughPublicationScope(t *testing.T) {
	t.Parallel()
	type config = runConfig

	for _, test := range []struct {
		name              string
		staticHasDefault  bool
		wantProviderState cli.CommandProviderOutcome
		wantErr           bool
	}{
		{
			name:              "proved overlap rejects",
			staticHasDefault:  true,
			wantProviderState: cli.CommandProviderOutcomeRejected,
			wantErr:           true,
		},
		{
			name:              "no overlap accepts",
			staticHasDefault:  false,
			wantProviderState: cli.CommandProviderOutcomeAccepted,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			providerCalls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					baseDefault := root.Subcommands.Command(cli.Command[config]{
						Name: "base",
					})
					if test.staticHasDefault {
						baseDefault.Default()
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
						providerCalls++
						batch.Command(cli.Command[config]{
							Name: "provider-default",
						}).Default()
						return nil
					})
				},
			}
			app := clitest.Compile(t, definition)

			provider := clitest.RootCommand().ProviderAt(0)
			providerCommand := clitest.RootCommand().Command("provider-default")
			request := cli.InspectionRequest{
				Args: []string{"provider-default"},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			if test.wantErr {
				proof.Require(t,
					clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present()),
					clitest.InspectionObservedCommandProvidersExactly(provider),
					provider.Outcome(test.wantProviderState),
					provider.EntriesExactly(),
					providerCommand.ObservedDoesNotExist(),
				)
			} else {
				proof.Require(t,
					clitest.DiagnosticsExactly(),
					clitest.InspectionObservedCommandProvidersExactly(provider),
					provider.Outcome(test.wantProviderState),
					provider.EntriesExactly(providerCommand.CanonicalEntry()),
					providerCommand.Exists(),
				)
			}
			if providerCalls != 1 {
				t.Fatalf("provider calls = %d, want 1", providerCalls)
			}
		})
	}
}

func TestRunMaterializesProviderCommandAndRealizesProviderProducedAccess(t *testing.T) {
	t.Parallel()
	type rootConfig = runProfileRootConfig2
	type childConfig = runProfileChildConfig

	providerCalls := 0
	handlerCalls := 0
	var observed string
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			profile := root.Values.String(&root.Config.Profile)
			root.Flags.ValueFor(profile).Long("profile")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				providerCalls++
				dependency, ok := batch.Dependencies.Get(profile)
				if !ok || dependency != "prod" || batch.Config.Profile != "prod" {
					return errors.New("provider dependency not resolved from owned prefix")
				}
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						child.Access.Value(profile, &child.Config.Profile)
					},
					Run: func(_ context.Context, child *childConfig) error {
						handlerCalls++
						observed = child.Profile
						return nil
					},
				})
				return nil
			}, profile)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	providerSchemaProof := clitest.Schema(app)
	providerSchemaProof.Require(
		t,
		clitest.RootCommand().ProviderAt(0).Exists(),
		clitest.CommandsExactly(clitest.RootCommand()),
	)
	request := cli.RunRequest{
		Args: []string{"--profile", "prod", "remote"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if providerCalls != 1 || handlerCalls != 1 || observed != "prod" {
		t.Fatalf("provider/handler result = provider %d handler %d profile %q", providerCalls, handlerCalls, observed)
	}
}

func TestRunVersionActionBypassesApplicationExecution(t *testing.T) {
	t.Parallel()
	type config = runConfig
	var output strings.Builder
	middlewareCalled := false
	handlerCalled := false
	definition := cli.Definition[config]{
		Name:    "commandment",
		Release: cli.Release.Ordered("v1.2.3", "v1.2.3"),
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalled = true
			return next(ctx)
		}},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return errors.New("must not execute")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	runRequest := cli.RunRequest{
		Args:   []string{"--version"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run(--version) error = %v", err)
	}
	if got := output.String(); got != "v1.2.3\n" {
		t.Fatalf("version output = %q, want %q", got, "v1.2.3\\n")
	}
	if middlewareCalled || handlerCalled {
		t.Fatalf(
			"version action executed application callbacks: middleware=%v handler=%v",
			middlewareCalled,
			handlerCalled,
		)
	}
	output.Reset()
	request := cli.RunRequest{Args: []string{"-V"}, Stdout: &output}
	err = app.Run(t.Context(), request)
	if err == nil || output.Len() != 0 || middlewareCalled || handlerCalled {
		t.Fatalf("unrecognized short version alias treated as intrinsic: err=%v stdout=%q middleware=%t handler=%t", err, output.String(), middlewareCalled, handlerCalled)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
}

func TestRunVersionActionReportsOutputWriteFailure(t *testing.T) {
	t.Parallel()
	type config = runConfig
	writeErr := errors.New("write failed")
	definition := cli.Definition[config]{
		Name:    "commandment",
		Release: cli.Release.Ordered("v1.2.3", "v1.2.3"),
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--version"},
		Stdout: failingVersionWriter{
			err: writeErr,
		},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, writeErr) {
		t.Fatalf("Run(--version) did not preserve write cause: %v", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticOutputWriteFailure)),
	)
}

func TestTokenLanguageRuntimeOwnsExactRangeAndProjectsAcceptedTypedValue(t *testing.T) {
	t.Parallel()
	var parseCalls atomic.Int32
	var formatCalls atomic.Int32
	var received []string
	tokenLanguage := cli.TokenLanguage[runTokenPairValue]{
		Name:  "pair",
		Count: cli.Count.Exactly(2),
		Parse: func(_ context.Context, tokens []string) (runTokenPairValue, error) {
			parseCalls.Add(1)
			received = append([]string(nil), tokens...)
			value := runTokenPairValue{
				Left:  tokens[0],
				Right: tokens[1],
			}
			tokens[0] = "parser-mutated"
			return value, nil
		},
		Format: func(value runTokenPairValue) []string {
			formatCalls.Add(1)
			return []string{"canon-" + value.Left, "canon-" + value.Right}
		},
	}

	type config = runPairConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			pair := root.Values.Value(&root.Config.Pair, runTokenPairCodec())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(pair, "pair", tokenLanguage)
				form.Literal("tail")
			})
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Argument("pair").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"left", "right", "tail"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.TokenAt(0).Text("left"),
		clitest.TokenAt(1).Text("right"),
		clitest.TokenAt(2).Text("tail"),
		value.CandidateAt(0).Tokens("canon-left", "canon-right"),
		value.Text("left:right"),
	)
	if got := parseCalls.Load(); got != 1 {
		t.Fatalf("Parse calls = %d, want 1", got)
	}
	if got := formatCalls.Load(); got == 0 {
		t.Fatal("TokenLanguage Format was not used for canonical token projection")
	}
	if !slices.Equal(received, []string{"left", "right"}) {
		t.Fatalf("Parse tokens = %#v, want exact owned range", received)
	}
}

func TestTokenLanguageConversionParticipatesInPositionalFormSelectionWithoutReallocation(t *testing.T) {
	t.Parallel()
	type config = runABConfig
	var callsA, callsB atomic.Int32
	var rangesA, rangesB [][]string
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			a := root.Values.String(&root.Config.A)
			b := root.Values.String(&root.Config.B)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(a, "a", cli.TokenLanguage[string]{
					Name:  "a",
					Count: cli.Count.Between(1, 2),
					Parse: func(_ context.Context, tokens []string) (string, error) {
						callsA.Add(1)
						rangesA = append(rangesA, append([]string(nil), tokens...))
						return "", cli.Rejection.Message(
							"a-reject",
							"reject fixed greedy range",
							cli.Rejection.At(0, 0, 1),
						)
					},
					Format: func(value string) []string { return []string{value} },
				}).Greedy()
				form.Literal("tail")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(b, "b", cli.TokenLanguage[string]{
					Name:  "b",
					Count: cli.Count.Exactly(2),
					Parse: func(_ context.Context, tokens []string) (string, error) {
						callsB.Add(1)
						rangesB = append(rangesB, append([]string(nil), tokens...))
						return stringsJoinForTest(tokens), nil
					},
					Format: func(value string) []string { return []string{value} },
				})
				form.Literal("tail")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := cli.InspectionRequest{
		Args: []string{"one", "two", "tail"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatalf("Inspect() error = %v; diagnostics=%#v", err, inspection.Diagnostics)
	}
	if callsA.Load() != 1 || callsB.Load() != 1 {
		t.Fatalf("Parse calls = A:%d B:%d, want one fixed evaluation each", callsA.Load(), callsB.Load())
	}
	if !slices.EqualFunc(rangesA, [][]string{{"one", "two"}}, slices.Equal) ||
		!slices.EqualFunc(rangesB, [][]string{{"one", "two"}}, slices.Equal) {
		t.Fatalf("fixed allocations changed after rejection: A=%#v B=%#v", rangesA, rangesB)
	}
	selection := inspection.Commands[inspection.Selection.Command.Selected].ArgumentFormSelection
	if selection.Outcome != cli.ArgumentFormSelectionSelected {
		t.Fatalf("selection = %#v, want selected B", selection)
	}
}

func TestTokenLanguageParserEvaluationIsIsolatedAcrossPublicOperations(t *testing.T) {
	t.Parallel()
	type config = runValueConfig
	var calls atomic.Int32
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Tokens(value, "value", cli.TokenLanguage[string]{
					Name:   "once",
					Count:  cli.Count.Exactly(1),
					Parse:  func(_ context.Context, tokens []string) (string, error) { calls.Add(1); return tokens[0], nil },
					Format: func(value string) []string { return []string{value} },
				})
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		request := cli.InspectionRequest{
			Args: []string{"same"},
		}
		inspection, err := app.Inspect(t.Context(), request)
		if err != nil || inspection.Status != cli.InspectionStatusReady {
			t.Fatalf("operation %d: Inspect() = status %v, err %v", i, inspection.Status, err)
		}
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("Parse calls = %d, want one per independent public operation", got)
	}
}

func TestTokenLanguageFlagUsesRetainedRuntimeParserAndFormatter(t *testing.T) {
	t.Parallel()
	type config = runPairConfig
	var parseCalls atomic.Int32
	var received []string
	language := cli.TokenLanguage[runTokenPairValue]{
		Name:  "flag-pair",
		Count: cli.Count.Exactly(2),
		Parse: func(_ context.Context, tokens []string) (runTokenPairValue, error) {
			parseCalls.Add(1)
			received = append([]string(nil), tokens...)
			value := runTokenPairValue{
				Left:  tokens[0],
				Right: tokens[1],
			}
			return value, nil
		},
		Format: func(value runTokenPairValue) []string { return []string{"flag-" + value.Left, "flag-" + value.Right} },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			pair := root.Values.Value(&root.Config.Pair, runTokenPairCodec())
			root.Flags.Tokens(pair, language).Long("pair")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := cli.InspectionRequest{
		Args: []string{"--pair", "left", "right"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() = status %v err %v diagnostics %#v", inspection.Status, err, inspection.Diagnostics)
	}
	if parseCalls.Load() != 1 || !slices.Equal(received, []string{"left", "right"}) {
		t.Fatalf("flag parser = calls %d tokens %#v", parseCalls.Load(), received)
	}
	candidate := runOnlyInspectionCandidate(t, inspection)
	if candidate.Representation == nil || candidate.Representation.Kind != cli.ValueRepresentationTokens ||
		!slices.Equal(candidate.Representation.Tokens, []string{"flag-left", "flag-right"}) {
		t.Fatalf("flag candidate representation = %#v", candidate.Representation)
	}
}

func TestProviderProducedTokenLanguageUsesCanonicalRuntimeCarrier(t *testing.T) {
	t.Parallel()
	type rootConfig = runRootConfig
	type childConfig = runPairChildConfig
	var parseCalls atomic.Int32
	var received []string

	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[rootConfig]) error {
				batch.Command(cli.Command[childConfig]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[childConfig]) {
						pair := child.Values.Value(&child.Config.Pair, runTokenPairCodec())
						child.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
							form.Tokens(pair, "pair", cli.TokenLanguage[runTokenPairValue]{
								Name:  "provider-pair",
								Count: cli.Count.Exactly(2),
								Parse: func(_ context.Context, tokens []string) (runTokenPairValue, error) {
									parseCalls.Add(1)
									received = append([]string(nil), tokens...)
									value := runTokenPairValue{
										Left:  tokens[0],
										Right: tokens[1],
									}
									return value, nil
								},
								Format: func(value runTokenPairValue) []string {
									return []string{"provider-" + value.Left, "provider-" + value.Right}
								},
							})
						})
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	request := cli.InspectionRequest{
		Args: []string{"remote", "left", "right"},
	}
	inspectProof := clitest.Inspect(t.Context(), app, request)
	inspectProof.Require(
		t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("remote")),
	)
	inspection, err := inspectProof.Inspection()
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() = status %v err %v diagnostics %#v", inspection.Status, err, inspection.Diagnostics)
	}
	if got := parseCalls.Load(); got != 1 {
		t.Fatalf("provider TokenLanguage Parse calls = %d, want 1", got)
	}
	if !slices.Equal(received, []string{"left", "right"}) {
		t.Fatalf("provider TokenLanguage tokens = %#v", received)
	}
	candidate := runOnlyInspectionCandidate(t, inspection)
	if candidate.Representation == nil || candidate.Representation.Kind != cli.ValueRepresentationTokens ||
		!slices.Equal(candidate.Representation.Tokens, []string{"provider-left", "provider-right"}) {
		t.Fatalf("provider candidate representation = %#v", candidate.Representation)
	}
}

func TestFinalizeRunFailuresPreservesRunSemantics(t *testing.T) {
	t.Parallel()
	type config = runConfig
	primary := errors.New("application primary")
	noticeCause := errors.New("notice delivery")
	callerCause := errors.New("caller cancellation")
	ctx, cancel := context.WithCancelCause(t.Context())
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Advisory.Always(cli.Advisory{
				Code:     "settlement",
				Severity: cli.NoticeSeverityWarning,
				Message:  "settlement",
			})
		},
		Run: func(context.Context, *config) error { cancel(callerCause); return primary },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error { return noticeCause },
	}
	got := app.Run(ctx, request)
	if got == nil || got.Error() != primary.Error() {
		t.Fatalf("Run error=%v", got)
	}
	for _, branch := range []error{primary, noticeCause, callerCause} {
		if !errors.Is(got, branch) {
			t.Fatalf("Run error lost %v: %v", branch, got)
		}
	}
}

func TestRunRejectsInvalidAnalysisLimits(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "invalid-run-limits",
		Run:  func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: -1,
		},
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want invalid invocation")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
}

func TestRunReportsMiddlewareProtocolViolation(t *testing.T) {
	t.Parallel()
	handlerCalls := 0
	handlerEffects := 0
	definition := cli.Definition[struct{}]{
		Name: "middleware-protocol",
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			if err := next(ctx); err != nil {
				return err
			}
			return next(ctx)
		}},
		Run: func(context.Context, *struct{}) error {
			handlerCalls++
			handlerEffects++
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if err == nil {
		t.Fatal("Run() error = nil, want middleware protocol violation")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticMiddlewareProtocolViolation)),
	)
	if handlerCalls != 1 || handlerEffects != 1 {
		t.Fatalf("two synchronous Next calls executed handler %d times with %d effects, want exactly one", handlerCalls, handlerEffects)
	}
}

func TestRunPreservesResponseFileLoadFailure(t *testing.T) {
	t.Parallel()
	loadErr := errors.New("response load")
	definition := cli.Definition[struct{}]{
		Name: "response-run",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Dialect.ResponseFiles(true)
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"@missing"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{}, loadErr
			},
		},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, loadErr) {
		t.Fatalf("Run() error = %v, want response load failure", err)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present())
}

func TestRunPreservesCommandProviderFailure(t *testing.T) {
	t.Parallel()
	providerErr := errors.New("command provider")
	definition := cli.Definition[struct{}]{
		Name: "provider-run",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(
				func(context.Context, *cli.CommandBatch[struct{}]) error { return providerErr },
			)
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"remote"},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, providerErr) {
		t.Fatalf("Run() error = %v, want provider failure", err)
	}
}

func TestRunPreservesProviderFailureAndIndependentCallerCancellation(t *testing.T) {
	t.Parallel()
	providerFailure := errors.New("provider failure")
	callerCancellation := errors.New("caller cancellation")
	started := make(chan struct{})
	release := make(chan struct{})
	definition := cli.Definition[struct{}]{
		Name: "provider-run",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error {
				close(started)
				<-release
				return providerFailure
			})
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithCancelCause(t.Context())
	result := make(chan error, 1)
	go func() { result <- app.Run(ctx, cli.RunRequest{}) }()
	<-started
	cancel(callerCancellation)
	<-ctx.Done()
	close(release)
	err := <-result
	if !errors.Is(err, providerFailure) {
		t.Fatalf("Run() error = %v, want provider failure", err)
	}
	if !errors.Is(err, callerCancellation) {
		t.Fatalf("Run() error = %v, want independent caller cancellation", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure)),
	)
}

func TestRunMaterializesDemandedValueDomain(t *testing.T) {
	t.Parallel()
	type config = runModeConfig
	calls := 0
	definition := cli.Definition[config]{
		Name: "domain-run",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					calls++
					builder.Value("ready", "ready")
					return nil
				},
			)
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--mode", "ready"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("dynamic domain calls = %d, want 1", calls)
	}
}

func TestRunPreservesDemandedValueDomainFailure(t *testing.T) {
	t.Parallel()
	type config = runModeConfig
	domainErr := errors.New("value domain")
	definition := cli.Definition[config]{
		Name: "domain-run-failure",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					return domainErr
				},
			)
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--mode", "ready"},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, domainErr) {
		t.Fatalf("Run() error = %v, want dynamic-domain failure", err)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure).Present())
}

func TestRunReportsValueDiagnostic(t *testing.T) {
	t.Parallel()
	type config = runCountConfig2
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "value-diagnostic",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.Count).Long("count")
		},
		Run: func(context.Context, *config) error { handlerCalled = true; return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--count", "not-an-integer"},
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want value diagnostic")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)),
	)
	if handlerCalled {
		t.Fatal("Run() executed handler after value diagnostic")
	}
}

func TestRunObservesResolutionCancellationAfterPolicyAnalysis(t *testing.T) {
	t.Parallel()
	entered := make(chan struct{})
	handlerCalled := false
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   runSignalNativeInterrupt,
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	})
	definition := cli.Definition[struct{}]{
		Name: "resolution-cancel-after-policy",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			registered := root.Signals.Source(source)
			root.Signals.Policy(
				root.Signals.Match.On(registered.Signal(runSignalNativeInterrupt)).
					During(cli.SignalPhaseResolution).
					Each(),
				root.Signals.Action.Cancel(),
			)
			root.Rule.Check(
				"wait-for-cancel",
				func(ctx context.Context, _ *struct{}, _ cli.Dependencies) (bool, error) {
					close(entered)
					<-ctx.Done()
					return true, nil
				},
			)
		},
		Run: func(context.Context, *struct{}) error {
			handlerCalled = true
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("policy analysis did not begin")
	}
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: runSignalNativeInterrupt,
		Origin: cli.SignalOriginProcess,
	}); err != nil {
		t.Fatalf("Notify() error = %v", err)
	}
	select {
	case err := <-done:
		if _, ok := errors.AsType[*cli.SignalCancellation](err); !ok {
			t.Fatalf("Run() error = %v, want SignalCancellation", err)
		}
		if handlerCalled {
			t.Fatal("resolution cancellation admitted handler")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not settle after resolution cancellation")
	}
}

const (
	runSignalNativeInterrupt        = "interrupt"
	runSignalNativeMutated          = "mutated"
	runSignalNativeDynamic          = "dynamic"
	runSignalNativeTerminate        = "terminate"
	runSignalNativeFirst            = "first"
	runSignalAlienctlName           = "alienctl"
	runSignalRunFromProcessChildEnv = "COMMANDMENT_SIGNAL_RUN_FROM_PROCESS_CHILD"
)

type runTokenPairValue struct {
	Left  string
	Right string
}

func runTokenPairCodec() cli.ValueCodec[runTokenPairValue] {
	codec := cli.ValueCodec[runTokenPairValue]{
		Name: "pair-value",
		Parse: func(text string) (runTokenPairValue, error) {
			return runTokenPairValue{}, fmt.Errorf("destination codec must not parse token-language input %q", text)
		},
		Format:   func(value runTokenPairValue) string { return value.Left + ":" + value.Right },
		Snapshot: cli.Value.Assign[runTokenPairValue](),
	}
	return codec
}

func stringsJoinForTest(tokens []string) string { return strings.Join(tokens, "/") }

func TestEscapedMiddlewareNextReturnsProtocolDiagnostic(t *testing.T) {
	t.Parallel()

	applicationErr := errors.New("application middleware failure")
	var escaped cli.MiddlewareNext
	handlerCalls := 0
	middleware := func(_ context.Context, _ *struct{}, next cli.MiddlewareNext) error {
		escaped = next
		return applicationErr
	}
	run := func(context.Context, *struct{}) error {
		handlerCalls++
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name:       "alienctl",
		Middleware: []cli.Middleware[struct{}]{middleware},
		Run:        run,
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{}

	runErr := app.Run(t.Context(), request)
	if !errors.Is(runErr, applicationErr) {
		t.Fatalf("Run() error = %v, want application middleware failure", runErr)
	}
	if escaped == nil {
		t.Fatal("middleware did not expose continuation")
	}
	lateErr := escaped(t.Context())
	if lateErr == nil {
		t.Fatal("late MiddlewareNext call succeeded")
	}
	clitest.Diagnostics(lateErr).Require(t,
		clitest.Diagnostic(cli.DiagnosticMiddlewareProtocolViolation).Present(),
	)
	if handlerCalls != 0 {
		t.Fatalf("handler calls after late continuation = %d, want 0", handlerCalls)
	}
}

func TestRunArgumentFormsPreserveIndependentParserFailures(t *testing.T) {
	t.Parallel()

	type config struct {
		First  string
		Second string
		Third  string
	}
	firstCause := errors.New("first argument parser failure")
	secondCause := errors.New("second argument parser failure")
	firstLanguage := cli.ValueCodec[string]{
		Name: "first",
		Parse: func(string) (string, error) {
			return "", firstCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	secondLanguage := cli.ValueCodec[string]{
		Name: "second",
		Parse: func(string) (string, error) {
			return "", secondCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.Value(&root.Config.First, firstLanguage)
			second := root.Values.Value(&root.Config.Second, secondLanguage)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(first, "FIRST")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(second, "SECOND")
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)

	request := cli.RunRequest{
		Args: []string{"boom"},
	}
	err := app.Run(t.Context(), request)
	if err == nil || !errors.Is(err, firstCause) || !errors.Is(err, secondCause) {
		t.Fatalf("Run() error = %v, want both parser causes", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0)),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticInputParserFailure),
	)
}

func TestRunAmbiguousCommandDefaultsPreserveIndependentConditionFailure(t *testing.T) {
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
	request := cli.RunRequest{}

	err := app.Run(t.Context(), request)
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want condition computation cause", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
		clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Present(),
		clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present(),
	)
}

func TestExecuteVersionActionWritesVersionWithoutApplicationExecutionAndPreservesWriteFailure(t *testing.T) {
	t.Parallel()
	type config = frontendActionConfig
	var output strings.Builder
	middlewareCalled := false
	handlerCalled := false
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.Ordered("v1.2.3", "v1.2.3"),
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalled = true
			return next(ctx)
		}},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return errors.New("must not execute")
		},
	}
	app := clitest.Compile(t, definition)
	runRequest := cli.RunRequest{
		Args:   []string{"--version"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run(--version) error = %v", err)
	}
	if got, want := output.String(), "v1.2.3\n"; got != want {
		t.Fatalf("version output = %q, want %q", got, want)
	}
	if middlewareCalled || handlerCalled {
		t.Fatalf(
			"version action executed application callbacks: middleware=%v handler=%v",
			middlewareCalled,
			handlerCalled,
		)
	}

	writeErr := errors.New("write failed")
	request := cli.RunRequest{
		Args: []string{"--version"},
		Stdout: failingVersionWriter{
			err: writeErr,
		},
	}
	err := app.Run(t.Context(), request)
	if !errors.Is(err, writeErr) {
		t.Fatalf("Run(--version) did not preserve write cause: %v", err)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticOutputWriteFailure)),
	)
}

func TestRunWithoutLocalizationPublishesNoEffectiveLocale(t *testing.T) {
	t.Parallel()
	type config struct{ Locale cli.Locale }
	called := false
	app := runMustCompilePublic(t, cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Access.Locale(&root.Config.Locale)
		},
		Run: func(_ context.Context, cfg *config) error {
			called = true
			if cfg.Locale != "" {
				t.Errorf("Run without localization received locale %q", cfg.Locale)
			}
			return nil
		},
	})
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("Run handler was not called")
	}
}

func TestRejectedSelectionNeverAdmitsExecutionOrOutput(t *testing.T) {
	t.Parallel()
	var middlewareCalls, handlerCalls int
	definition := cli.Definition[struct{}]{
		Name: "selection-gate",
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{Name: "known", Run: func(context.Context, *struct{}) error { handlerCalls++; return nil }})
		},
	}
	app := clitest.Compile(t, definition)
	var stdout, stderr strings.Builder
	request := cli.RunRequest{Args: []string{"unknown"}, Stdout: &stdout, Stderr: &stderr}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("unknown command admitted")
	}
	if middlewareCalls != 0 || handlerCalls != 0 || stdout.Len() != 0 {
		t.Fatalf("rejected selection ran middleware=%d handler=%d stdout=%q", middlewareCalls, handlerCalls, stdout.String())
	}
}

func TestRunPreservesPrimaryAndSignalCleanupErrors(t *testing.T) {
	t.Parallel()
	primary := errors.New("handler rejected")
	cleanup := errors.New("signal close rejected")
	var opens, closes atomic.Int32
	source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "shutdown", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opens.Add(1)
		return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
			<-ctx.Done()
			return cli.SignalNotification[string]{}, ctx.Err()
		}, Close: func() error { closes.Add(1); return cleanup }}, nil
	}}
	var handlers atomic.Int32
	definition := cli.Definition[struct{}]{Name: "signal-cleanup", Declare: func(root *cli.CommandBuilder[struct{}]) {
		id := root.Signals.Source(source).Signal("shutdown")
		root.Signals.Policy(root.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
	}, Run: func(context.Context, *struct{}) error { handlers.Add(1); return primary }}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(err, primary) || !errors.Is(err, cleanup) || opens.Load() != 1 || closes.Load() != 1 || handlers.Load() != 1 {
		t.Fatalf("primary and cleanup: err=%v open=%d close=%d handler=%d", err, opens.Load(), closes.Load(), handlers.Load())
	}
	if code := cli.ExitCode(err); code != 1 {
		t.Fatalf("cleanup aggregate exit code = %d, want 1", code)
	}
}

func TestExecutionConfigMutationCannotRewriteSettledNoticeOrSignalPlan(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	var opened, closed, handled atomic.Int32
	source := cli.SignalSource[string]{Signals: []cli.SignalDescriptor[string]{{Signal: "stable", Fidelity: cli.SignalSourceDeliveryFidelityExact}}, Open: func(context.Context) (cli.SignalStream[string], error) {
		opened.Add(1)
		return cli.SignalStream[string]{Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
			<-ctx.Done()
			return cli.SignalNotification[string]{}, ctx.Err()
		}, Close: func() error { closed.Add(1); return nil }}, nil
	}}
	definition := cli.Definition[config]{
		Name: "settled-notice-signal",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, value *config, next cli.MiddlewareNext) error {
			value.Mode = "mutated-after-analysis"
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Advisory.Always(cli.Advisory{Code: "stable", Message: "stable", Severity: cli.NoticeSeverityInformation})
			root.Notice.SuppressWhen(root.When.Resolved(mode), cli.NoticeMatch{AdvisoryCode: "stable"})
			signal := root.Signals.Source(source).Signal("stable")
			root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
		},
		Run: func(context.Context, *config) error { handled.Add(1); return nil },
	}
	app := clitest.Compile(t, definition)
	before := app.Schema().Commands[app.Schema().Root].SignalPolicies
	if len(before) != 1 || before[0] == 0 {
		t.Fatalf("missing authored signal policy: %#v", before)
	}
	var notified []cli.AdvisoryCode
	notify := func(_ context.Context, notice cli.Notice) error {
		notified = append(notified, notice.AdvisoryCode)
		return nil
	}
	request := cli.RunRequest{Args: []string{"--mode", "on"}, Notify: notify}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(notified) != 0 {
		t.Fatalf("middleware rewrote already-settled suppression: %#v", notified)
	}
	if err := app.Run(t.Context(), cli.RunRequest{Notify: notify}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(notified, []cli.AdvisoryCode{"stable"}) || handled.Load() != 2 || opened.Load() != 2 || closed.Load() != 2 {
		t.Fatalf("mutation leaked into sibling Run: notices=%#v handler=%d source=%d/%d", notified, handled.Load(), opened.Load(), closed.Load())
	}
	after := app.Schema().Commands[app.Schema().Root].SignalPolicies
	if !slices.Equal(after, before) {
		t.Fatalf("execution mutation rewrote compiled signal plan: before=%#v after=%#v", before, after)
	}
}

func TestMiddlewareCleanupErrorAfterSuccessRemainsApplicationError(t *testing.T) {
	t.Parallel()
	type config struct{}
	cleanup := errors.New("middleware cleanup failure")
	definition := cli.Definition[config]{
		Name: "cleanup-error",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			if err := next(ctx); err != nil {
				return err
			}
			return cleanup
		}},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(err, cleanup) {
		t.Fatalf("Run() error = %v, want cleanup sentinel", err)
	}
}

func TestMiddlewareCannotEraseDownstreamFailure(t *testing.T) {
	t.Parallel()
	type config struct{}
	downstream := errors.New("handler failure")
	for _, test := range []struct {
		name       string
		middleware func(context.Context, *config, cli.MiddlewareNext) error
	}{
		{name: "returns nil", middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			_ = next(ctx)
			return nil
		}},
		{name: "wraps downstream", middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			if err := next(ctx); err != nil {
				return fmt.Errorf("wrapped: %w", err)
			}
			return nil
		}},
		{name: "joins equal text", middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			_ = next(ctx)
			return errors.Join(downstream)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name:       "downstream-error",
				Middleware: []cli.Middleware[config]{test.middleware},
				Run:        func(context.Context, *config) error { return downstream },
			}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{})
			if !errors.Is(err, downstream) {
				t.Fatalf("Run() error = %v, want downstream sentinel", err)
			}
		})
	}
}

func TestMiddlewareConfigMutationIsNotRolledBackOnFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	failure := errors.New("handler failure")
	var observed config
	definition := cli.Definition[config]{
		Name: "no-rollback",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, value *config, next cli.MiddlewareNext) error {
			value.Value = "mutated"
			return next(ctx)
		}},
		Run: func(_ context.Context, value *config) error {
			observed = *value
			return failure
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); !errors.Is(err, failure) {
		t.Fatalf("Run() error = %v, want handler failure", err)
	}
	if observed.Value != "mutated" {
		t.Fatalf("handler config = %#v, want middleware mutation visible", observed)
	}
}

// cancelableChildContext derives a cancelable child outside the middleware
// literal so the literal's lifetime is not confused with the context lifetime.
func cancelableChildContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithCancel(ctx)
}

func TestChildContextCannotOutliveInvocation(t *testing.T) {
	t.Parallel()
	type config struct{}
	captured := make(chan context.Context, 1)
	definition := cli.Definition[config]{
		Name: "child-context",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			child, cancel := cancelableChildContext(ctx)
			defer cancel()
			captured <- child
			return next(child)
		}},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	select {
	case child := <-captured:
		select {
		case <-child.Done():
		default:
			t.Fatal("callback child context remained live after Run returned")
		}
	default:
		t.Fatal("middleware did not observe an invocation context")
	}
}

func TestRunDoesNotWaitForApplicationOwnedDetachedWork(t *testing.T) {
	t.Parallel()
	type config struct{}
	release := make(chan struct{})
	started := make(chan struct{})
	definition := cli.Definition[config]{
		Name: "detached-work",
		Run: func(context.Context, *config) error {
			go func() {
				close(started)
				<-release
			}()
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run waited for application-owned detached goroutine")
	}
	<-started
	close(release)
}

// TestMiddlewareOwnErrorWrappingDownstreamPreservesBothCausesWithoutSyntheticDiagnostic
// proves a middleware-owned ordinary error may wrap the downstream sentinel
// without the framework rewriting it into a Diagnostic or losing either cause.
func TestMiddlewareOwnErrorWrappingDownstreamPreservesBothCausesWithoutSyntheticDiagnostic(t *testing.T) {
	t.Parallel()
	type config struct{}
	downstream := errors.New("handler failure")
	own := errors.New("middleware own failure")
	definition := cli.Definition[config]{
		Name: "middleware-own-error",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			if err := next(ctx); err != nil {
				return fmt.Errorf("%w: %w", own, err)
			}
			return nil
		}},
		Run: func(context.Context, *config) error { return downstream },
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(err, own) || !errors.Is(err, downstream) {
		t.Fatalf("Run() error = %v, want both middleware-owned and downstream causes", err)
	}
	clitest.Diagnostics(err).Require(t, clitest.DiagnosticsExactly())
	branches := errorBranches(err)
	if len(branches) != 2 {
		t.Fatalf("middleware-owned failure direct branches = %d (%#v), want 2", len(branches), branches)
	}
	if branches[0] != own || branches[1] != downstream { //nolint:err113,errorlint // Exact direct branch identity and order is the proposition.
		t.Fatalf("middleware-owned failure branch order = %#v, want own then downstream", branches)
	}
	if countExactErrorIdentity(err, own) != 1 || countExactErrorIdentity(err, downstream) != 1 {
		t.Fatalf(
			"middleware-owned failure identities = own %d downstream %d, want exactly one each",
			countExactErrorIdentity(err, own),
			countExactErrorIdentity(err, downstream),
		)
	}
}

// TestMiddlewareDownstreamFailureIsNeitherDuplicatedNorTextDeduplicated inspects
// the error graph directly. A downstream sentinel survives exactly once through
// nil, wrapping, and join middleware returns, while an ordinary error with equal
// text remains distinct rather than being text-deduplicated.
func TestMiddlewareDownstreamFailureIsNeitherDuplicatedNorTextDeduplicated(t *testing.T) {
	t.Parallel()
	type config struct{}
	downstream := errors.New("handler failure")
	equalText := errors.New(downstream.Error())
	for _, test := range []struct {
		name         string
		middleware   func(context.Context, *config, cli.MiddlewareNext) error
		wantBranches int
		wantExact    error
		wantDistinct error
	}{
		{
			name: "nil return still preserves downstream exactly once",
			middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				_ = next(ctx)
				return nil
			},
			wantExact: downstream,
		},
		{
			name: "wrapping preserves one downstream identity",
			middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				if err := next(ctx); err != nil {
					return fmt.Errorf("wrapped: %w", err)
				}
				return nil
			},
		},
		{
			name: "joining an already-returned downstream does not duplicate it",
			middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				_ = next(ctx)
				return errors.Join(downstream)
			},
			wantBranches: 1,
			wantExact:    downstream,
		},
		{
			name: "equal text does not erase distinct identity",
			middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				_ = next(ctx)
				return equalText
			},
			wantBranches: 2,
			wantExact:    downstream,
			wantDistinct: equalText,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name:       "downstream-multiplicity",
				Middleware: []cli.Middleware[config]{test.middleware},
				Run:        func(context.Context, *config) error { return downstream },
			}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{})
			if !errors.Is(err, downstream) {
				t.Fatalf("Run() error = %v, want downstream sentinel", err)
			}
			if got := countExactErrorIdentity(err, downstream); got != 1 {
				t.Fatalf("downstream direct graph occurrences = %d, want exactly 1: %#v", got, err)
			}
			branches := errorBranches(err)
			if test.wantBranches != 0 && len(branches) != test.wantBranches {
				t.Fatalf("direct branches = %d (%#v), want %d", len(branches), branches, test.wantBranches)
			}
			if test.wantExact != nil && !slices.Contains(branches, test.wantExact) && len(branches) != 0 {
				t.Fatalf("direct branches %#v lost exact downstream identity %v", branches, test.wantExact)
			}
			if test.wantDistinct != nil {
				if !errors.Is(err, test.wantDistinct) {
					t.Fatalf("Run() error = %v, want distinct equal-text identity", err)
				}
				if countExactErrorIdentity(err, test.wantDistinct) != 1 {
					t.Fatalf("equal-text identity occurrences = %d, want 1", countExactErrorIdentity(err, test.wantDistinct))
				}
				if errors.Is(test.wantDistinct, downstream) {
					t.Fatal("equal-text control reused the downstream identity")
				}
			}
			if test.wantExact != nil && len(branches) == 0 && err != test.wantExact { //nolint:err113,errorlint // A bare aggregate must be the exact sentinel, not a wrapper.
				t.Fatalf("single downstream identity = %#v, want exact %v", err, test.wantExact)
			}
			clitest.Diagnostics(err).Require(t, clitest.DiagnosticsExactly())
		})
	}
}

// TestRunSeparatesMiddlewareCleanupFromSignalSourceCleanup composes two
// independent cleanup classes. The primary slot retains the handler and
// middleware-owned failure while the signal-source close failure remains in its
// own later cleanup slot.
func TestRunSeparatesMiddlewareCleanupFromSignalSourceCleanup(t *testing.T) {
	t.Parallel()
	type config struct{}
	primary := errors.New("handler rejected")
	middlewareCleanup := errors.New("middleware cleanup rejected")
	signalCleanup := errors.New("signal close rejected")
	var opens, closes atomic.Int32
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "shutdown", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			opens.Add(1)
			return cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
				Close: func() error { closes.Add(1); return signalCleanup },
			}, nil
		},
	}
	definition := cli.Definition[config]{
		Name: "cleanup-classes",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			if err := next(ctx); err != nil {
				return fmt.Errorf("%w: %w", err, middlewareCleanup)
			}
			return middlewareCleanup
		}},
		Declare: func(r *cli.CommandBuilder[config]) {
			id := r.Signals.Source(source).Signal("shutdown")
			r.Signals.Policy(r.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
		},
		Run: func(context.Context, *config) error { return primary },
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(err, primary) || !errors.Is(err, middlewareCleanup) || !errors.Is(err, signalCleanup) {
		t.Fatalf("Run() error = %v, want handler, middleware cleanup, and signal cleanup causes", err)
	}
	branches := errorBranches(err)
	if len(branches) != 2 {
		t.Fatalf("cleanup composition direct branches = %d (%#v), want exactly primary and cleanup slots", len(branches), branches)
	}
	if !errors.Is(branches[0], primary) || !errors.Is(branches[0], middlewareCleanup) {
		t.Fatalf("primary slot = %v, want handler and middleware cleanup causes", branches[0])
	}
	if errors.Is(branches[0], signalCleanup) {
		t.Fatalf("signal cleanup leaked into primary slot: %v", branches[0])
	}
	if !errors.Is(branches[1], signalCleanup) {
		t.Fatalf("cleanup slot = %v, want signal cleanup cause", branches[1])
	}
	if errors.Is(branches[1], primary) || errors.Is(branches[1], middlewareCleanup) {
		t.Fatalf("application failure leaked into signal cleanup slot: %v", branches[1])
	}
	if opens.Load() != 1 || closes.Load() != 1 {
		t.Fatalf("signal source open/close = %d/%d, want 1/1", opens.Load(), closes.Load())
	}
}

// TestRunFailureSlotOrderIsDeterministic proves canonical ordering inside the
// primary, Notice, and signal-cleanup aggregate slots is stable across repeated
// independent invocations.
func TestRunFailureSlotOrderIsDeterministic(t *testing.T) {
	t.Parallel()
	type config struct{}
	const iterations = 6
	for iteration := range iterations {
		primary := errors.New("handler primary")
		noticeOne := errors.New("notice one")
		noticeTwo := errors.New("notice two")
		cleanupOne := errors.New("cleanup one")
		cleanupTwo := errors.New("cleanup two")
		firstSource, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
			Signals:    []cli.SignalDescriptor[string]{{Signal: "first", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			CloseError: cleanupOne,
		})
		secondSource, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
			Signals:    []cli.SignalDescriptor[string]{{Signal: "second", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			CloseError: cleanupTwo,
		})
		definition := cli.Definition[config]{
			Name: "ordered-failure-slots",
			Declare: func(r *cli.CommandBuilder[config]) {
				r.Advisory.Always(cli.Advisory{Code: "one", Severity: cli.NoticeSeverityWarning, Message: "one"})
				r.Advisory.Always(cli.Advisory{Code: "two", Severity: cli.NoticeSeverityWarning, Message: "two"})
				first := r.Signals.Source(firstSource).Signal("first")
				second := r.Signals.Source(secondSource).Signal("second")
				r.Signals.Policy(r.Signals.Match.On(first).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
				r.Signals.Policy(r.Signals.Match.On(second).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
			},
			Run: func(context.Context, *config) error { return primary },
		}
		app := clitest.Compile(t, definition)
		notify := func(_ context.Context, notice cli.Notice) error {
			switch notice.AdvisoryCode {
			case "one":
				return noticeOne
			case "two":
				return noticeTwo
			default:
				return nil
			}
		}
		err := app.Run(t.Context(), cli.RunRequest{Notify: notify})
		branches := errorBranches(err)
		if len(branches) != 4 {
			t.Fatalf("iteration %d direct slots = %d (%#v), want primary, two notices, and cleanup", iteration, len(branches), branches)
		}
		if !errors.Is(branches[0], primary) || errors.Is(branches[0], noticeOne) || errors.Is(branches[0], noticeTwo) {
			t.Fatalf("iteration %d primary slot = %v", iteration, branches[0])
		}
		if !errors.Is(branches[1], noticeOne) || errors.Is(branches[1], noticeTwo) {
			t.Fatalf("iteration %d first Notice slot = %v", iteration, branches[1])
		}
		if !errors.Is(branches[2], noticeTwo) || errors.Is(branches[2], noticeOne) {
			t.Fatalf("iteration %d second Notice slot = %v", iteration, branches[2])
		}
		if !errors.Is(branches[3], cleanupOne) || !errors.Is(branches[3], cleanupTwo) {
			t.Fatalf("iteration %d cleanup slot = %v, want both source close failures", iteration, branches[3])
		}
		leaves := errorLeaves(branches[3])
		var cleanupOrder []error
		for _, leaf := range leaves {
			if errors.Is(leaf, cleanupOne) || errors.Is(leaf, cleanupTwo) {
				cleanupOrder = append(cleanupOrder, leaf)
			}
		}
		if len(cleanupOrder) != 2 || !errors.Is(cleanupOrder[0], cleanupOne) || !errors.Is(cleanupOrder[1], cleanupTwo) {
			t.Fatalf("iteration %d cleanup order = %#v, want source declaration order", iteration, cleanupOrder)
		}
	}
}

// TestRunCancellationIsObservedInsideApplicationCallbackContext proves caller
// cancellation reaches the invocation context observed by an application
// callback, not merely the returned aggregate error graph.
func TestRunCancellationIsObservedInsideApplicationCallbackContext(t *testing.T) {
	t.Parallel()
	type config struct{}
	entered := make(chan struct{})
	observed := make(chan error, 1)
	ctx, cancel := context.WithCancelCause(t.Context())
	cause := errors.New("caller stopped invocation")
	definition := cli.Definition[config]{
		Name: "observed-cancellation",
		Run: func(callCtx context.Context, _ *config) error {
			close(entered)
			<-callCtx.Done()
			observed <- context.Cause(callCtx)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("application callback did not start")
	}
	cancel(cause)
	select {
	case got := <-observed:
		if !errors.Is(got, cause) {
			t.Fatalf("callback observed cancellation cause = %v, want %v", got, cause)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("application callback did not observe invocation cancellation")
	}
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, cause) {
			t.Fatalf("Run() after caller cancellation = %v, want caller cause or successful observation", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after caller cancellation")
	}
}

// TestNestedMiddlewarePreservesWrappedAndCleanupFailureOrder proves a nested
// Next chain preserves which middleware produced each wrapped or cleanup
// failure, including the primary ordering.
func TestNestedMiddlewarePreservesWrappedAndCleanupFailureOrder(t *testing.T) {
	t.Parallel()
	type config struct{}
	primary := errors.New("handler primary")
	innerOwn := errors.New("inner middleware failure")
	outerOwn := errors.New("outer middleware failure")
	inner := func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
		if err := next(ctx); err != nil {
			return fmt.Errorf("%w: %w", innerOwn, err)
		}
		return innerOwn
	}
	outer := func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
		if err := next(ctx); err != nil {
			return fmt.Errorf("%w: %w", outerOwn, err)
		}
		return outerOwn
	}

	t.Run("wrapped primary chain", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name:       "nested-wrapped-primary",
			Middleware: []cli.Middleware[config]{outer, inner},
			Run:        func(context.Context, *config) error { return primary },
		}
		app := clitest.Compile(t, definition)
		err := app.Run(t.Context(), cli.RunRequest{})
		if !errors.Is(err, primary) || !errors.Is(err, innerOwn) || !errors.Is(err, outerOwn) {
			t.Fatalf("Run() error = %v, want outer, inner, and handler causes", err)
		}
		outerBranches := errorBranches(err)
		if len(outerBranches) != 2 || outerBranches[0] != outerOwn { //nolint:err113,errorlint // Exact outer branch identity and order is the proposition.
			t.Fatalf("outer middleware branches = %#v, want outer failure then inner chain", outerBranches)
		}
		innerBranches := errorBranches(outerBranches[1])
		if len(innerBranches) != 2 || innerBranches[0] != innerOwn || innerBranches[1] != primary { //nolint:err113,errorlint // Exact inner branch identity and order is the proposition.
			t.Fatalf("inner middleware branches = %#v, want inner failure then handler primary", innerBranches)
		}
		clitest.Diagnostics(err).Require(t, clitest.DiagnosticsExactly())
	})

	t.Run("nested cleanup chain", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[config]{
			Name:       "nested-cleanup",
			Middleware: []cli.Middleware[config]{outer, inner},
			Run:        func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		err := app.Run(t.Context(), cli.RunRequest{})
		if !errors.Is(err, innerOwn) || !errors.Is(err, outerOwn) {
			t.Fatalf("Run() error = %v, want both middleware cleanup causes", err)
		}
		branches := errorBranches(err)
		if len(branches) != 2 || branches[0] != outerOwn || branches[1] != innerOwn { //nolint:err113,errorlint // Exact cleanup branch identity and order is the proposition.
			t.Fatalf("nested cleanup branches = %#v, want outer then inner owner", branches)
		}
		clitest.Diagnostics(err).Require(t, clitest.DiagnosticsExactly())
	})
}

// TestRunSettlesAllAdmittedSignalResourceKindsBeforeReturn proves both ordinary
// sources and an advanced watched source are closed exactly once before Run
// returns, and no source receive loop remains active afterward.
func TestRunSettlesAllAdmittedSignalResourceKindsBeforeReturn(t *testing.T) {
	t.Parallel()
	type config struct{}
	type ordinaryFixture struct {
		source  cli.SignalSource[string]
		opens   *atomic.Int32
		closes  *atomic.Int32
		active  *atomic.Int32
		started <-chan struct{}
	}
	newOrdinary := func(signal string) ordinaryFixture {
		opens := &atomic.Int32{}
		closes := &atomic.Int32{}
		active := &atomic.Int32{}
		started := make(chan struct{}, 1)
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{{Signal: signal, Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			Open: func(context.Context) (cli.SignalStream[string], error) {
				opens.Add(1)
				return cli.SignalStream[string]{
					Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
						active.Add(1)
						defer active.Add(-1)
						select {
						case started <- struct{}{}:
						default:
						}
						<-ctx.Done()
						return cli.SignalNotification[string]{}, ctx.Err()
					},
					Close: func() error { closes.Add(1); return nil },
				}, nil
			},
		}
		return ordinaryFixture{source: source, opens: opens, closes: closes, active: active, started: started}
	}
	first := newOrdinary("first")
	second := newOrdinary("second")
	advanced, advancedControl := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "advanced", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
	})
	definition := cli.Definition[config]{
		Name: "resource-settlement",
		Declare: func(r *cli.CommandBuilder[config]) {
			for _, source := range []struct {
				source cli.SignalSource[string]
				name   string
			}{{first.source, "first"}, {second.source, "second"}} {
				id := r.Signals.Source(source.source).Signal(source.name)
				r.Signals.Policy(r.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
			}
			id := r.Signals.Source(advanced).Signal("advanced")
			r.Signals.Policy(r.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
		},
		Run: func(ctx context.Context, _ *config) error {
			for _, started := range []<-chan struct{}{first.started, second.started} {
				select {
				case <-started:
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(2 * time.Second):
					return errors.New("signal receive loop did not start")
				}
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for name, fixture := range map[string]ordinaryFixture{"first": first, "second": second} {
		if fixture.opens.Load() != 1 || fixture.closes.Load() != 1 || fixture.active.Load() != 0 {
			t.Fatalf(
				"%s source open/close/active = %d/%d/%d, want 1/1/0 after Run return",
				name,
				fixture.opens.Load(),
				fixture.closes.Load(),
				fixture.active.Load(),
			)
		}
	}
	select {
	case <-advancedControl.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("advanced watched source remained open after Run return")
	}
}

// TestRunCompletionIntrinsicBypassesApplicationExecutionAndHostCapabilities
// exercises the real completion <shell> Run intrinsic. Generated bytes are
// emitted without invoking middleware, handler, Rule, value-domain, signal, or
// Notice application work.
func TestRunCompletionIntrinsicBypassesApplicationExecutionAndHostCapabilities(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode             string
		State            cli.OptionalValue[cli.ValueState]
		WorkingDirectory string
	}
	middlewareCalls := 0
	handlerCalls := 0
	ruleCalls := 0
	domainCalls := 0
	signalOpens := 0
	noticesDelivered := 0
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			signalOpens++
			return cli.SignalStream[string]{}, errors.New("completion intrinsic opened a signal source")
		},
	}
	definition := cli.Definition[config]{
		Name: "completion-intrinsic",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalls++
			return next(ctx)
		}},
		Declare: func(r *cli.CommandBuilder[config]) {
			mode := r.Values.String(&r.Config.Mode)
			domain := r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				domainCalls++
				return nil
			})
			r.Flags.Value(&r.Config.Mode, domain).Long("mode")
			r.Access.ValueState(mode, &r.Config.State)
			r.Access.WorkingDirectory(&r.Config.WorkingDirectory)
			r.Rule.Check("bypass", func(context.Context, *config, cli.Dependencies) (bool, error) {
				ruleCalls++
				return true, nil
			})
			r.Advisory.Always(cli.Advisory{Code: "bypass", Severity: cli.NoticeSeverityInformation, Message: "bypass"})
			id := r.Signals.Source(source).Signal("reload")
			r.Signals.Policy(r.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(), r.Signals.Action.Ignore())
		},
		Run: func(context.Context, *config) error {
			handlerCalls++
			return errors.New("completion intrinsic executed the handler")
		},
	}
	app := clitest.Compile(t, definition)
	want, err := app.ShellCompletionScript(cli.Shell.Bash)
	if err != nil {
		t.Fatalf("ShellCompletionScript(Bash) error = %v", err)
	}
	if want == "" {
		t.Fatal("generated Bash completion script is empty")
	}
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"completion", "bash"},
		Stdout: &output,
		Notify: func(context.Context, cli.Notice) error {
			noticesDelivered++
			return nil
		},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(completion bash) error = %v", err)
	}
	if output.String() != want {
		t.Fatalf("Run(completion bash) output differs from generated script: got %d bytes, want %d", output.Len(), len(want))
	}
	if middlewareCalls != 0 || handlerCalls != 0 || ruleCalls != 0 || domainCalls != 0 ||
		signalOpens != 0 || noticesDelivered != 0 {
		t.Fatalf(
			"completion intrinsic executed application work: middleware=%d handler=%d rule=%d domain=%d signal=%d notices=%d",
			middlewareCalls,
			handlerCalls,
			ruleCalls,
			domainCalls,
			signalOpens,
			noticesDelivered,
		)
	}
}

// TestInProcessRunWithNonzeroExitPolicyDoesNotTerminateHost proves library Run
// returns a selected nonzero status to the caller instead of terminating the
// in-process test host. Process-level termination remains a separate adapter.
func TestInProcessRunWithNonzeroExitPolicyDoesNotTerminateHost(t *testing.T) {
	t.Parallel()
	type config struct{}
	applicationFailure := errors.New("application failed")
	definition := cli.Definition[config]{
		Name: "in-process-exit",
		Run: func(context.Context, *config) error {
			return cli.WithExitCode(applicationFailure, 23)
		},
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{})
	if !errors.Is(err, applicationFailure) {
		t.Fatalf("Run() error = %v, want application failure identity", err)
	}
	if code := cli.ExitCode(err); code != 23 {
		t.Fatalf("ExitCode() = %d, want selected policy 23", code)
	}
	// Reaching this assertion proves Run returned instead of calling os.Exit.
	hostContinued := true
	if !hostContinued {
		t.Fatal("unreachable host-continuation assertion")
	}
}

// TestRunPropagatesMiddlewarePanicPayloadExactly proves a middleware panic is
// not converted to an ordinary error or generic recovery value. The exact
// payload crosses Run unchanged both before and after Next.
func TestRunPropagatesMiddlewarePanicPayloadExactly(t *testing.T) {
	t.Parallel()
	type config struct{}
	sentinel := &struct{ marker string }{marker: "middleware panic payload"}
	for _, test := range []struct {
		name        string
		middleware  func(context.Context, *config, cli.MiddlewareNext) error
		wantHandler int
	}{
		{
			name: "before Next",
			middleware: func(context.Context, *config, cli.MiddlewareNext) error {
				panic(sentinel)
			},
			wantHandler: 0,
		},
		{
			name: "after Next",
			middleware: func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
				if err := next(ctx); err != nil {
					return err
				}
				panic(sentinel)
			},
			wantHandler: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			handlerCalls := 0
			definition := cli.Definition[config]{
				Name:       "middleware-panic",
				Middleware: []cli.Middleware[config]{test.middleware},
				Run:        func(context.Context, *config) error { handlerCalls++; return nil },
			}
			app := clitest.Compile(t, definition)
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				_ = app.Run(t.Context(), cli.RunRequest{})
			}()
			if recovered != sentinel {
				t.Fatalf("middleware panic payload = %#v, want exact sentinel %#v", recovered, sentinel)
			}
			if handlerCalls != test.wantHandler {
				t.Fatalf("handler calls = %d, want %d", handlerCalls, test.wantHandler)
			}
		})
	}
}

// TestExecutionAccessSignalCallbackSharesLiveHandoffConfiguration extends the
// bounded signal scenario: middleware, handler, and an execution-phase signal
// callback must observe the same live configuration instance, including each
// other's ordinary mutations.
func TestExecutionAccessSignalCallbackSharesLiveHandoffConfiguration(t *testing.T) {
	t.Parallel()
	type config struct{ Marker string }
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "tick", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
	})
	var middlewareConfig *config
	var handlerConfig *config
	var signalConfig *config
	entered := make(chan struct{})
	signalObserved := make(chan struct{}, 1)
	definition := cli.Definition[config]{
		Name: "signal-live-config",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
			middlewareConfig = cfg
			cfg.Marker = "middleware"
			return next(ctx)
		}},
		Declare: func(r *cli.CommandBuilder[config]) {
			id := r.Signals.Source(source).Signal("tick")
			r.Signals.Policy(
				r.Signals.Match.On(id).During(cli.SignalPhaseExecution).Each(),
				r.Signals.Action.Handle(cli.SignalHandler[config]{
					Name: "observe-live-config",
					Handle: func(_ context.Context, cfg *config, _ cli.SignalEvent) error {
						if cfg.Marker != "middleware" {
							return errors.New("signal callback did not observe middleware mutation")
						}
						signalConfig = cfg
						cfg.Marker = "signal"
						signalObserved <- struct{}{}
						return nil
					},
				}),
			)
		},
		Run: func(ctx context.Context, cfg *config) error {
			handlerConfig = cfg
			close(entered)
			select {
			case <-signalObserved:
			case <-ctx.Done():
				return ctx.Err()
			}
			if cfg.Marker != "signal" {
				return errors.New("handler did not observe signal callback mutation")
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "tick", Origin: cli.SignalOriginRuntime}); err != nil {
		t.Fatalf("Notify() error = %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not settle after signal callback")
	}
	if middlewareConfig == nil || handlerConfig == nil || signalConfig == nil {
		t.Fatalf("missing callback config observations: middleware=%p handler=%p signal=%p", middlewareConfig, handlerConfig, signalConfig)
	}
	if middlewareConfig != handlerConfig || signalConfig != handlerConfig {
		t.Fatalf(
			"callbacks did not share one live config instance: middleware=%p handler=%p signal=%p",
			middlewareConfig,
			handlerConfig,
			signalConfig,
		)
	}
}

// TestExecutionConfigMutationCannotRewriteSettledSelectionOrProvenance covers a
// selected public state channel beyond the already-covered Notice and signal
// plan. A middleware mutation after handoff is visible to the handler as an
// ordinary application mutation, but a later inspection still observes the
// canonical selected path and finalized value provenance.
func TestExecutionConfigMutationCannotRewriteSettledSelectionOrProvenance(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode      string
		Selection cli.CommandSelection
	}
	var handlerMode string
	var handlerPath []cli.CommandID
	definition := cli.Definition[config]{
		Name: "settled-selection-provenance",
		Declare: func(r *cli.CommandBuilder[config]) {
			mode := r.Values.String(&r.Config.Mode)
			r.Flags.ValueFor(mode).Long("mode")
			r.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(c *cli.CommandBuilder[config]) {
					c.Access.Value(mode, &c.Config.Mode)
					c.Access.CommandSelection(&c.Config.Selection)
				},
				Middleware: []cli.Middleware[config]{func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
					cfg.Mode = "mutated-after-handoff"
					cfg.Selection = cli.CommandSelection{}
					return next(ctx)
				}},
				Run: func(_ context.Context, cfg *config) error {
					handlerMode = cfg.Mode
					handlerPath = append([]cli.CommandID(nil), cfg.Selection.Path...)
					return nil
				},
			})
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
	args := []string{"--mode", "stable", "child"}
	before := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args})
	before.Require(t,
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
		clitest.RootCommand().ValueAt(0).Text("stable"),
	)
	if err := app.Run(t.Context(), cli.RunRequest{Args: args}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if handlerMode != "mutated-after-handoff" || len(handlerPath) != 0 {
		t.Fatalf("handler did not observe ordinary post-handoff mutation: mode=%q path=%#v", handlerMode, handlerPath)
	}
	after := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args})
	after.Require(t,
		clitest.InspectionReady(),
		clitest.DiagnosticsExactly(),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("child")),
		clitest.RootCommand().ValueAt(0).Text("stable"),
	)
	inspection, err := after.Inspection()
	if err != nil {
		t.Fatalf("Inspection() error = %v", err)
	}
	if inspection.Selection.Command.Root != rootID || inspection.Selection.Command.Selected != childID ||
		!slices.Equal(inspection.Selection.Command.Path, []cli.CommandID{rootID, childID}) {
		t.Fatalf("post-Run canonical selection = %#v, want root %v selected %v path [%v %v]", inspection.Selection.Command, rootID, childID, rootID, childID)
	}
}

// TestInvalidExplicitValueDoesNotFallBackToEnvironmentOrDefault proves an
// invalid higher-precedence explicit value leaves its destination failed. A
// valid environment or static default is a real lower fallback when the
// explicit source is absent, but neither one rescues the failed destination.
func TestInvalidExplicitValueDoesNotFallBackToEnvironmentOrDefault(t *testing.T) {
	t.Parallel()
	type config struct{ Mode int }
	var seen []int
	definition := cli.Definition[config]{
		Name: "no-fallback-on-invalid-explicit",
		Declare: func(r *cli.CommandBuilder[config]) {
			mode := r.Values.Int(&r.Config.Mode)
			r.Flags.ValueFor(mode).Long("mode")
			r.Values.Environment(mode, "TOOL_MODE")
			r.Values.Default(mode, 7)
		},
		Run: func(_ context.Context, cfg *config) error {
			seen = append(seen, cfg.Mode)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	environment := cli.EnvFromMap(map[string]string{"TOOL_MODE": "42"})
	if err := app.Run(t.Context(), cli.RunRequest{Env: environment}); err != nil {
		t.Fatalf("environment fallback Run() error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("default fallback Run() error = %v", err)
	}
	if want := []int{42, 7}; !slices.Equal(seen, want) {
		t.Fatalf("lower-precedence fallback controls = %#v, want %#v", seen, want)
	}

	handlerCalls := len(seen)
	request := cli.RunRequest{
		Args: []string{"--mode", "invalid-explicit"},
		Env:  environment,
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() accepted an invalid explicit value because a lower fallback was valid")
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidValue)),
	)
	if len(seen) != handlerCalls {
		t.Fatalf("invalid explicit value admitted handler with %#v", seen[handlerCalls:])
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "invalid-explicit"},
		Env:  environment,
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		clitest.RootCommand().ValueAt(0).Failed(),
	)
}

func errorBranches(err error) []error {
	if err == nil {
		return nil
	}
	many, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return nil
	}
	return append([]error(nil), many.Unwrap()...)
}

// errorTreeLeaves walks an error graph depth-first, preserving the order of
// ordered branches. It is used only to observe committed cause order.
func errorTreeLeaves(err error) []error {
	if err == nil {
		return nil
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		var result []error
		for _, branch := range many.Unwrap() {
			result = append(result, errorTreeLeaves(branch)...)
		}
		return result
	}
	if one := errors.Unwrap(err); one != nil {
		return errorTreeLeaves(one)
	}
	return []error{err}
}

func countExactErrorIdentity(err, target error) int {
	if err == nil {
		return 0
	}
	count := 0
	if err == target { //nolint:err113,errorlint // Counts exact graph identities, so errors.Is would over-count wrappers.
		count++
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range many.Unwrap() {
			count += countExactErrorIdentity(child, target)
		}
		return count
	}
	if one, ok := err.(interface{ Unwrap() error }); ok {
		count += countExactErrorIdentity(one.Unwrap(), target)
	}
	return count
}

func errorLeaves(err error) []error {
	if err == nil {
		return nil
	}
	if many, ok := err.(interface{ Unwrap() []error }); ok {
		var leaves []error
		for _, child := range many.Unwrap() {
			leaves = append(leaves, errorLeaves(child)...)
		}
		return leaves
	}
	if one, ok := err.(interface{ Unwrap() error }); ok {
		return errorLeaves(one.Unwrap())
	}
	return []error{err}
}

// A Run borrows caller streams; it never assumes Close ownership simply because
// a frontend Access declaration makes those streams available to the handler.
type borrowedRunStream struct {
	bytes.Buffer

	closed atomic.Int32
}

func (stream *borrowedRunStream) Close() error {
	stream.closed.Add(1)
	return nil
}

func TestRunPreservesCallerOwnershipOfBorrowedStreams(t *testing.T) {
	t.Parallel()
	type config struct {
		In  io.Reader
		Out io.Writer
		Err io.Writer
	}
	in := &borrowedRunStream{}
	_, _ = in.Write([]byte("caller-in"))
	out := &borrowedRunStream{}
	stderr := &borrowedRunStream{}
	var calls int
	definition := cli.Definition[config]{
		Name: "borrowed-streams",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Access.Stdin(&root.Config.In)
			root.Access.Stdout(&root.Config.Out)
			root.Access.Stderr(&root.Config.Err)
		},
		Run: func(_ context.Context, cfg *config) error {
			calls++
			if cfg.In != in || cfg.Out != out || cfg.Err != stderr {
				return errors.New("Run substituted a caller-owned stream")
			}
			if _, err := io.Copy(cfg.Out, cfg.In); err != nil {
				return fmt.Errorf("copy borrowed stdin: %w", err)
			}
			if _, err := io.WriteString(cfg.Err, "caller-err"); err != nil {
				return fmt.Errorf("write borrowed stderr: %w", err)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	for range 2 {
		in.Reset()
		_, _ = in.Write([]byte("caller-in"))
		request := cli.RunRequest{Stdin: in, Stdout: out, Stderr: stderr}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	}
	if calls != 2 || out.String() != "caller-incaller-in" || stderr.String() != "caller-errcaller-err" {
		t.Fatalf("borrowed streams calls=%d stdout=%q stderr=%q", calls, out.String(), stderr.String())
	}
	if in.closed.Load() != 0 || out.closed.Load() != 0 || stderr.closed.Load() != 0 {
		t.Fatalf("Run unexpectedly closed caller streams: stdin=%d stdout=%d stderr=%d", in.closed.Load(), out.closed.Load(), stderr.closed.Load())
	}
}

func TestSecondRunOfSameApplicationSeesPristineSelectionAndConfig(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	var runs []string
	definition := cli.Definition[config]{
		Name: "repeat-isolation",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Flags.String(&child.Config.Mode).Long("mode")
				},
				Run: func(_ context.Context, value *config) error {
					runs = append(runs, "child:"+value.Mode)
					value.Mode = "mutated-by-child"
					return nil
				},
			})
		},
		Run: func(_ context.Context, value *config) error {
			runs = append(runs, "root:"+value.Mode)
			value.Mode = "mutated-by-root"
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"child", "--mode", "first"}}); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if got, want := fmt.Sprint(runs), fmt.Sprint([]string{"child:first", "root:"}); got != want {
		t.Fatalf("sequential Run observations = %v, want fresh pristine second Run %v", got, want)
	}
}

type cyclicMiddlewareError struct{}

func (*cyclicMiddlewareError) Error() string { return "cyclic middleware cause" }

func (err *cyclicMiddlewareError) Unwrap() error { return err }

func TestMiddlewarePreservesExactJoinedDownstreamAfterCycle(t *testing.T) {
	t.Parallel()
	cause := errors.New("downstream")
	cycle := &cyclicMiddlewareError{}
	var returned error
	testDefinition := cli.Definition[struct{}]{
		Name: "cycle-middleware",
		Middleware: []cli.Middleware[struct{}]{func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			downstream := next(ctx)
			returned = errors.Join(cycle, downstream)
			return returned
		}},
		Run: func(context.Context, *struct{}) error { return cause },
	}
	app := clitest.Compile(t, testDefinition)
	got := app.Run(t.Context(), cli.RunRequest{})
	if got != returned { //nolint:err113,errorlint // The exact returned aggregate must not acquire a duplicate downstream branch.
		t.Fatal("Run duplicated a downstream cause already retained by middleware")
	}
}

// One argument form may establish several independent operational parser
// failures. Every independently evaluated term occurrence must survive to the
// public failure graph; an earlier failure cannot suppress a later one.
func TestRunArgumentFormRetainsIndependentParserFailuresWithinOneForm(t *testing.T) {
	t.Parallel()

	type config struct {
		First  string
		Second string
		Third  string
	}
	firstCause := errors.New("first argument parser failure")
	secondCause := errors.New("second argument parser failure")
	var firstCalls, secondCalls int
	firstLanguage := cli.ValueCodec[string]{
		Name: "first-within",
		Parse: func(string) (string, error) {
			firstCalls++
			return "", firstCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	secondLanguage := cli.ValueCodec[string]{
		Name: "second-within",
		Parse: func(string) (string, error) {
			secondCalls++
			return "", secondCause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			first := root.Values.Value(&root.Config.First, firstLanguage)
			second := root.Values.Value(&root.Config.Second, secondLanguage)
			third := root.Values.String(&root.Config.Third)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(first, "FIRST")
				form.ValueFor(second, "SECOND")
				form.ValueFor(third, "THIRD")
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{"one", "two", "three"}

	runErr := app.Run(t.Context(), cli.RunRequest{Args: slices.Clone(args)})
	if runErr == nil || !errors.Is(runErr, firstCause) || !errors.Is(runErr, secondCause) {
		t.Fatalf("Run() error = %v, want both independent parser causes", runErr)
	}
	leaves := errorTreeLeaves(runErr)
	var causes []error
	for _, leaf := range leaves {
		if errors.Is(leaf, firstCause) || errors.Is(leaf, secondCause) {
			causes = append(causes, leaf)
		}
	}
	if len(causes) != 2 || !errors.Is(causes[0], firstCause) || !errors.Is(causes[1], secondCause) {
		t.Fatalf("Run() cause order = %v, want declaration order first then second", causes)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("parser calls after Run = first %d second %d, want exactly 1/1", firstCalls, secondCalls)
	}
	inspection, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: slices.Clone(args)})
	if inspectErr == nil || !errors.Is(inspectErr, firstCause) || !errors.Is(inspectErr, secondCause) {
		t.Fatalf("Inspect() error = %v, want both independent parser causes; inspection=%#v", inspectErr, inspection)
	}
	if firstCalls != 2 || secondCalls != 2 {
		t.Fatalf("parser calls after Inspect = first %d second %d, want exactly 2/2", firstCalls, secondCalls)
	}
	request := cli.CompletionRequest{
		Args:   []string{"one", "two", ""},
		Cursor: cli.CompletionCursor{Argument: 2},
	}
	completion, completeErr := app.Complete(t.Context(), request)
	if completeErr == nil || !errors.Is(completeErr, firstCause) || !errors.Is(completeErr, secondCause) {
		t.Fatalf("Complete() error = %v, want both independent parser causes; completion=%#v", completeErr, completion)
	}
	if !completion.Partial {
		t.Fatalf("Complete() Partial = false, want true for failed completion")
	}
	if firstCalls != 3 || secondCalls != 3 {
		t.Fatalf("parser calls after Complete = first %d second %d, want exactly 3/3", firstCalls, secondCalls)
	}
	clitest.Diagnostics(runErr).Require(t,
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0)),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticInputParserFailure),
	)
}

// Two alternative forms that share one destination and token range observe the
// same frozen conversion. The failure must be published once, not twice.
func TestRunSharedFrozenConversionAcrossFormsIsPublishedOnce(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	cause := errors.New("shared parser failure")
	calls := 0
	language := cli.ValueCodec[string]{
		Name: "shared",
		Parse: func(string) (string, error) {
			calls++
			return "", cause
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.Value(&root.Config.Value, language)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(value, "VALUE")
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.ValueFor(value, "OTHER")
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"x"}})
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Run() error = %v, want shared cause", err)
	}
	count := 0
	for _, leaf := range errorTreeLeaves(err) {
		if errors.Is(leaf, cause) {
			count++
		}
	}
	if count != 1 || calls != 1 {
		t.Fatalf("shared conversion published %d causes with %d parser calls, want 1/1", count, calls)
	}
	clitest.Diagnostics(err).Require(t,
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0)),
		clitest.DiagnosticAt(0).Code(cli.DiagnosticInputParserFailure),
	)
}
