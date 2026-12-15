package completion

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func testElvish(t *testing.T, matrix []completionMatrixRow) {
	t.Helper()
	t.Run("0.11.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "elvish", "0.11.0")
		t.Run("completion", func(t *testing.T) {
			result := shelltest.CompleteForGenerationTarget(t, compileShellCommandApplication(t), elvishTarget(t, runtimePath, prepareElvish), "0.11.0", shelltest.Input{
				BeforeCursor: "alienctl ana",
			})
			requireRuntimeVersion(t, result, "0.11.0")
			requireScreenContains(t, result, "analyze")
		})
		t.Run("replacement", func(t *testing.T) {
			result := shelltest.CompleteForGenerationTarget(t, compileShellValueApplication(t, completeReplacementDegradation), elvishTarget(t, runtimePath, prepareElvish), "0.11.0", shelltest.Input{
				BeforeCursor: "alienctl pick-",
			})
			requireReplacementDegradation(t, result, "0.11.0")
		})
		testElvishActivation(t, runtimePath)
	})

	t.Run("0.12.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "elvish", "0.12.0")
		t.Run("completion", func(t *testing.T) {
			result := shelltest.CompleteForGenerationTarget(t, compileShellValueApplication(t, completeElvishSpecimens), elvishTarget(t, runtimePath, prepareElvish), "0.12.0", shelltest.Input{
				BeforeCursor: "alienctl elvish-c",
			})
			requireRuntimeVersion(t, result, "0.12.0")
			requireScreenContains(t, result, "elvish-cow")
		})
		t.Run("replacement", func(t *testing.T) {
			result := shelltest.CompleteForGenerationTarget(t, compileShellValueApplication(t, completeReplacementDegradation), elvishTarget(t, runtimePath, prepareElvish), "0.12.0", shelltest.Input{
				BeforeCursor: "alienctl pick-",
			})
			requireReplacementDegradation(t, result, "0.12.0")
		})
	})
}

func completeElvishSpecimens(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:       "elvish-cow",
				Description: "bovine specimen",
			},
		},
	}
	return contribution, nil
}

func elvishTarget(t *testing.T, executable string, prepare shelltest.PrepareFunc) shelltest.Target[shellObservation] {
	t.Helper()
	socket, database := elvishDaemon(t, executable)
	runtime := shelltest.Runtime{
		Executable:  executable,
		VersionArgs: []string{"-version"},
		ParseVersion: func(output string) (string, error) {
			fields := strings.Fields(strings.TrimSpace(output))
			if len(fields) == 0 {
				return "", errors.New("Elvish version token missing")
			}
			for _, field := range fields {
				candidate := strings.TrimPrefix(field, "v")
				if len(candidate) > 0 && strings.Count(candidate, ".") >= 2 && candidate[0] >= '0' && candidate[0] <= '9' {
					return candidate, nil
				}
			}
			return "", errors.New("Elvish semantic version missing")
		},
	}
	target := shelltest.Target[shellObservation]{
		Provider: cli.Shell.Elvish,
		Runtime:  runtime,
		Prepare: func(setup shelltest.Setup) error {
			setup.Env("SHELL", "/bin/sh")
			setup.Args("-sock", socket, "-db", database)
			return prepare(setup)
		},
		Interpret: interpretShellObservation,
	}
	return target
}

func prepareElvish(setup shelltest.Setup) error {
	setup.IntegrationFile("home/.elvish/lib/completion.elv")
	observer := setup.CompletionBoundary("\x1b[24~")
	command := elvishQuote(observer)
	contents := "use completion\nedit:insert:binding[F12] = { " + command + " }\nedit:completion:binding[F12] = { " + command + " }\n"
	setup.File("home/.elvish/rc.elv", contents)
	return nil
}

// The editor boundary records the actual child environment after completion.
// Its printenv oracle is independent of the adapter's POSIX parameter probe.
func testElvishActivation(t *testing.T, executable string) {
	t.Helper()
	for _, tc := range []struct {
		name  string
		prior *string
		want  string
	}{
		{name: "absent", want: "absent"},
		{name: "empty", prior: new(""), want: "\npresent"},
		{name: "present", prior: new("previous"), want: "previous\npresent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := compileShellValueApplication(t, completeElvishSpecimens)
			const targetVersion = "0.11.99"
			var activation string
			observer := cli.Shell.Custom("activation-observer", func(generation cli.ShellCompletionGeneration) (string, error) {
				activation = generation.ActivationEnvironment
				return "", nil
			})
			if _, err := app.ShellCompletionScriptForVersion(observer, targetVersion); err != nil || activation == "" {
				t.Fatalf("observe generation: %q, %v", activation, err)
			}
			record := filepath.Join(t.TempDir(), "activation")
			prepare := func(setup shelltest.Setup) error {
				setup.IntegrationFile("home/.elvish/lib/completion.elv")
				boundary := setup.CompletionBoundary("\x1b[24~")
				// Start each case with exactly its own prior presence, regardless of
				// the test driver's environment. Do not change the editor presentation.
				rc := "try { del E:" + activation + " } except _ { }\n"
				if tc.prior != nil {
					rc += "E:" + activation + " = " + elvishQuote(*tc.prior) + "\n"
				}
				rc += "use completion\n"
				probe := `printenv "$1"; case $? in 0) printf present;; 1) printf absent;; *) exit 2;; esac`
				binding := "{ (external sh) -c " + elvishQuote(probe) + " sh " + elvishQuote(activation) + " > " + elvishQuote(record) + "; " + elvishQuote(boundary) + " }\n"
				rc += "edit:insert:binding[F12] = " + binding
				rc += "edit:completion:binding[F12] = " + binding
				setup.File("home/.elvish/rc.elv", rc)
				return nil
			}
			target := elvishTarget(t, executable, prepare)
			result := shelltest.CompleteForGenerationTarget(t, app, target, targetVersion, shelltest.Input{BeforeCursor: "alienctl elvish-c"})
			requireRuntimeVersion(t, result, "0.11.0")
			requireScreenContains(t, result, "elvish-cow")
			got, err := os.ReadFile(record)
			if err != nil || string(got) != tc.want {
				t.Fatalf("restored activation = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func elvishQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
