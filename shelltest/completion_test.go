package shelltest_test

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestEmptyEditorInputPermitsNativeStart(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	record := filepath.Join(directory, "actual-shell-start")
	bash := bashRuntime(t)
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		path := shellQuote(record)
		activation := shellQuote(g.ActivationValue)
		application := shellQuote(g.ApplicationName)
		script := "__empty_input_complete() {\n" +
			`  printf 'started:%s:%s' "${READLINE_LINE}" "${READLINE_POINT}" > ` + path + "\n" +
			`  printf 'records\nshell\tbash\t5.2\ninput\texact\t1\t0\t2\targument-bytes\nword\t0\tre\texact\nend\n' | env ` + g.ActivationEnvironment + "=" + activation + " " + application + " >/dev/null\n}\n" +
			`bind -x '"\t": __empty_input_complete'` + "\n"
		return script, nil
	}
	provider := cli.Shell.Custom("empty-input", generate)
	target := bashTarget(t, bash, provider)
	prepare, interpret := target.Prepare, target.Interpret
	var prepared bool
	target.Prepare = func(setup shelltest.Setup) error {
		prepared = true
		return prepare(setup)
	}
	var interpreted bool
	target.Interpret = func(observation shelltest.Observation) (string, error) {
		interpreted = true
		return interpret(observation)
	}
	app := completionApplication(t)
	var input shelltest.Input
	got := shelltest.Complete(t, app, target, input)
	if !prepared || !interpreted || got == "" {
		t.Fatalf("empty input startup incomplete: prepared=%t interpreted=%t screen=%q", prepared, interpreted, got)
	}
	nativeFileText(t, record, "started::0")
}

func nativeFileText(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // Test-owned invocation record.
	if err != nil || string(data) != want {
		t.Fatalf("invocation record %q = %q, %v; want %q", path, data, err, want)
	}
}

//go:embed testdata/application_panic.bash
var applicationPanicSource string

type panicConfig struct {
	Value string
}

func panicApplication(t *testing.T, complete func(context.Context, *panicConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error)) cli.Application {
	t.Helper()
	definition := cli.Definition[panicConfig]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[panicConfig]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func panicTarget(t *testing.T, startup string) shelltest.Target[string] {
	t.Helper()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	prepare := func(s shelltest.Setup) error {
		source := s.IntegrationFile("completion.bash")
		path := shellQuote(source)
		boundary := bashBoundary(t)
		helper := s.CompletionBoundary("\x1d")
		pairs := []string{
			"@SHELLTEST_QUOTED_INTEGRATION@", path,
			"@SHELLTEST_STARTUP@", startup,
			"@SHELLTEST_BOUNDARY@", boundary,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(applicationPanicSource)
		rc := s.File("bashrc", script)
		s.Env("LANG", "C.UTF-8")
		s.Env("LC_ALL", "C.UTF-8")
		s.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		s.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(shelltest.Observation) (string, error) {
		t.Error("failed operation interpreted")
		return "", nil
	}
	target.Prepare = prepare
	target.Interpret = interpret
	return target
}

func TestApplicationPanicPreservesIdentity(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("independent application panic sentinel")
	complete := func(context.Context, *panicConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		panic(sentinel)
	}
	app := panicApplication(t, complete)
	target := panicTarget(t, "")
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		shelltest.Complete(t, app, target, input)
	}()
	if recovered != any(sentinel) {
		t.Fatalf("application panic %v, want original sentinel", recovered)
	}
}
