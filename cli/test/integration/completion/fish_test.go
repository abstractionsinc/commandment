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

func testFish(t *testing.T, matrix []completionMatrixRow) {
	t.Helper()
	t.Run("3.0.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "fish", "3.0.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeFishSpecimens), fishTarget(runtimePath), shelltest.Input{
			BeforeCursor: `alienctl "$SHELLTEST_FISH"`,
		})
		requireRuntimeVersion(t, result, "3.0.0")
		requireScreenContains(t, result, "lexical current token")
		requireScreenExcludes(t, result, "expanded current token")
		testFishCursorOwnership(t, runtimePath, "3.0.0")
	})

	t.Run("4.0.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "fish", "4.0.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeFishSpecimens), fishTarget(runtimePath), shelltest.Input{
			BeforeCursor: `alienctl "$SHELLTEST_FISH"`,
		})
		requireRuntimeVersion(t, result, "4.0.0")
		requireScreenContains(t, result, "$SHELLTEST_FISH-one")

		result = shelltest.Complete(t, compileShellValueApplication(t, completeFishReplacementDegradation), fishTarget(runtimePath), shelltest.Input{
			BeforeCursor: "alienctl pick-",
		})
		requireRuntimeVersion(t, result, "4.0.0")
		requireScreenContains(t, result, "pick-valid")
		requireScreenExcludes(t, result, "pick-invalid")
		testFishCursorOwnership(t, runtimePath, "4.0.0")
	})
}

func completeFishSpecimens(_ context.Context, _ *specimenConfig, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	if strings.Contains(request.Text, "SHELLTEST_FISH") {
		contribution := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{
				{
					Value:       request.Text + "one",
					Description: "lexical current token",
				},
				{
					Value:       request.Text + "two",
					Description: "lexical current token",
				},
			},
		}
		return contribution, nil
	}
	if request.Text == "fish-c" {
		// Fish 4 reports the expanded value to Commandment but still matches
		// dynamic candidates against the lexical source token. One source-
		// compatible sentinel makes that branch observable through the editor.
		contribution := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{
				{
					Value:       "$SHELLTEST_FISH-one",
					Description: "expanded current token",
				},
			},
		}
		return contribution, nil
	}
	return cli.CompletionContribution{}, nil
}

func fishTarget(executable string) shelltest.Target[shellObservation] {
	runtime := shelltest.Runtime{
		Executable:  executable,
		VersionArgs: []string{"--version"},
		ParseVersion: func(output string) (string, error) {
			_, suffix, ok := strings.Cut(output, "fish, version ")
			if !ok {
				return "", errors.New("fish version marker missing")
			}
			fields := strings.Fields(suffix)
			if len(fields) == 0 {
				return "", errors.New("fish version token missing")
			}
			return fields[0], nil
		},
	}
	target := shelltest.Target[shellObservation]{
		Provider: cli.Shell.Fish,
		Runtime:  runtime,
		Prepare: func(setup shelltest.Setup) error {
			integration := setup.IntegrationFile("completion.fish")
			setup.File("xdg-config/fish/config.fish", "source "+fishQuote(integration)+"\n"+`function __shelltest_boundary
    command $SHELLTEST_BOUNDARY_HELPER
end
bind \e\[24~ __shelltest_boundary
`)
			setup.Env("SHELLTEST_BOUNDARY_HELPER", setup.CompletionBoundary("\x1b[24~"))
			setup.Env("LANG", "C")
			setup.Env("LC_ALL", "C")
			setup.Env("SHELLTEST_FISH", "fish-c")
			setup.Args("-i")
			return nil
		},
		Interpret: interpretShellObservation,
	}
	return target
}

func fishQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "\\'") + "'"
}

func completeFishReplacementDegradation(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	return cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{Value: "pick-invalid", Replacement: []string{"pick-invalid-one", "pick-invalid-two"}},
			{Value: "pick-valid", Replacement: []string{"pick-valid"}},
		},
	}, nil
}

func testFishCursorOwnership(t *testing.T, executable, version string) {
	t.Helper()
	type config struct{ Value, Later string }
	definition := cli.Definition[config]{
		Name: "proof",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
				f.String(&f.Config.Value, "value").CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "alpha"}}}, nil
				})
				f.String(&f.Config.Later, "later")
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, tail, want3, want4 string }{
		{"later-list", " $MANY", "proof alpha  $MANY\n12\n", "proof alpha $MANY\n12\n"},
		{"later-newline", " $MULTI", "proof alpha  $MULTI\n12\n", "proof alpha $MULTI\n12\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			record := filepath.Join(t.TempDir(), "editor")
			target := fishTarget(executable)
			target.Prepare = func(setup shelltest.Setup) error {
				integration := setup.IntegrationFile("completion.fish")
				setup.File("xdg-config/fish/config.fish", "source "+fishQuote(integration)+"\n"+`set -g MANY x y
set -g fish_autosuggestion_enabled 0
# Suppress ghost suggestions in the presentation, not completion.
bind '' self-insert suppress-autosuggestion
set -g fish_greeting
function fish_prompt; printf "Q> "; end
function __shelltest_boundary
    begin
        commandline -b
        commandline -C
    end > "$SHELLTEST_EDITOR_RECORD"
    command $SHELLTEST_BOUNDARY_HELPER
end
bind \e\[24~ __shelltest_boundary
`)
				setup.Env("SHELLTEST_EDITOR_RECORD", record)
				setup.Env("SHELLTEST_BOUNDARY_HELPER", setup.CompletionBoundary("\x1b[24~"))
				setup.Env("MULTI", "x\ny")
				setup.Env("LC_ALL", "C.UTF-8")
				setup.Env("LANG", "C.UTF-8")
				setup.Args("-i")
				return nil
			}
			result := shelltest.Complete(t, app, target, shelltest.Input{BeforeCursor: "proof a", AfterCursor: tc.tail})
			requireRuntimeVersion(t, result, version)
			expected := tc.want4
			if version == "3.0.0" {
				expected = tc.want3
			}
			actual, err := os.ReadFile(record)
			if err != nil || string(actual) != expected {
				t.Fatalf("actual buffer and point %q, %v; want %q", actual, err, expected)
			}
		})
	}
}
