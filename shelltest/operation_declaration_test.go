package shelltest_test

import (
	"os"
	"path/filepath"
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
