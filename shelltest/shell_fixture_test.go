package shelltest_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func elvishTarget(t *testing.T, executable string) shelltest.Target[string] {
	t.Helper()
	socket, database := elvishDaemon(t, executable)
	return elvishTargetWithDaemon(t, executable, socket, database)
}

func elvishTargetWithDaemon(t *testing.T, executable, socket, database string) shelltest.Target[string] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		trimmed := strings.TrimSpace(output)
		fields := strings.FieldsSeq(trimmed)
		for field := range fields {
			candidate := strings.TrimPrefix(field, "v")
			if len(candidate) > 0 && candidate[0] >= '0' && candidate[0] <= '9' && strings.Count(candidate, ".") >= 2 {
				return candidate, nil
			}
		}
		return "", errors.New("Elvish semantic version missing")
	}
	runtimeSpec := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"-version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		setup.IntegrationFile("home/.elvish/lib/completion.elv")
		gate := setup.CompletionBoundary("\x1b[24~")
		command := "'" + strings.ReplaceAll(gate, "'", "''") + "'"
		setup.File("home/.elvish/rc.elv", "use completion\nedit:insert:binding[F12] = { "+command+" }\nedit:completion:binding[F12] = { "+command+" }\n")
		setup.Env("SHELL", "/bin/sh")
		setup.Args("-sock", socket, "-db", database)
		return nil
	}
	interpret := func(observation shelltest.Observation) (string, error) {
		if observation.Version() == "" {
			return "", errors.New("missing verified Elvish runtime version")
		}
		lines := observation.ScreenLines()
		if lines == nil {
			return "", errors.New("settled Elvish screen unavailable")
		}
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	target := shelltest.Target[string]{
		Provider:  cli.Shell.Elvish,
		Runtime:   runtimeSpec,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}

// A configured managed runtime root is a supplied qualification premise.
// Missing executables there are fixture failures, not optional host skips.
func managedShellExecutable(t *testing.T, relative string) string {
	t.Helper()
	root := os.Getenv("COMMANDMENT_SHELL_RUNTIME_ROOT")
	supplied := root != ""
	if !supplied {
		root = ".."
	}
	path := filepath.Join(root, relative)
	executable, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	path, err = exec.LookPath(executable)
	if err != nil {
		if supplied {
			t.Fatalf("configured managed runtime unavailable: %v", err)
		}
		t.Skipf("repository-managed runtime unavailable: %v", err)
	}
	return path
}

func bashRuntime(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("portable package-external shell adapter proof requires Bash")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash unavailable: %v", err)
	}
	return bash
}

func completionApplication(t *testing.T) cli.Application {
	t.Helper()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "remote",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func bashTarget(t *testing.T, executable string, provider cli.ShellCompletionProvider) shelltest.Target[string] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		_, suffix, ok := strings.Cut(output, "version ")
		if !ok {
			return "", errors.New("Bash version marker missing")
		}
		for version := range strings.FieldsSeq(suffix) {
			return version, nil
		}
		return "", errors.New("Bash version token missing")
	}
	runtimeSpec := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		path := shellQuote(integration)
		boundary := bashBoundary(t)
		script := "source " + path + "\n" + boundary
		rc := setup.File("bashrc", script)
		setup.Env("SHELL", "/bin/sh")
		helper := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(observation shelltest.Observation) (string, error) {
		if observation.Version() == "" {
			return "", errors.New("missing verified Bash runtime version")
		}
		lines := observation.ScreenLines()
		if lines == nil {
			return "", errors.New("settled Bash screen unavailable")
		}
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	target := shelltest.Target[string]{
		Provider:  provider,
		Runtime:   runtimeSpec,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
