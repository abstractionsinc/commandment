package completion

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

// Bash bind -x clears the visible edit. A native Readline callback preserves it.
func bashBoundary(t testing.TB) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("Bash boundary fixture requires a C compiler: ", err)
	}
	directory := t.TempDir()
	module := filepath.Join(directory, "boundary.so")
	source := "../../../../shelltest/testdata/readline_boundary.c"
	args := []string{"-shared", "-fPIC", "-o", module, source}
	if runtime.GOOS == "darwin" {
		args = []string{"-bundle", "-undefined", "dynamic_lookup", "-o", module, source}
	}
	ctx := t.Context()
	command := exec.CommandContext(ctx, compiler, args...) //nolint:gosec // Compiler and arguments are test-owned.
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build Bash boundary fixture: %v\n%s", err, output)
	}
	path := bashQuote(module)
	return "bind -l >/dev/null\nenable -f " + path + " shelltest_boundary || exit 95\nshelltest_boundary || exit 96\n"
}

// The application owns the replacement range. The actual Readline buffer,
// not the returned semantic candidate or a screen substring, is the oracle.
func testBashEditorEffects(t *testing.T, executable, version string) {
	t.Helper()
	observer := buildReadlineObserver(t)
	type config struct {
		Value string
		Tail  []string
	}
	for _, test := range []struct {
		name       string
		before     string
		after      string
		spacing    cli.CompletionSpacing
		wantBefore string
		wantAfter  string
		native     bool
		keep       string
	}{
		{
			name:       "midword-default",
			before:     "alienctl a",
			after:      "ZZ",
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
		},
		{
			name:       "midword-no-space",
			before:     "alienctl a",
			after:      "ZZ",
			spacing:    cli.CompletionSpacingNoSpace,
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
		},
		{
			name:       "end-default",
			before:     "alienctl a",
			wantBefore: "alienctl alpha ",
		},
		{
			name:       "end-append",
			before:     "alienctl a",
			spacing:    cli.CompletionSpacingAppendSpace,
			wantBefore: "alienctl alpha ",
		},
		{
			name:       "end-no-space",
			before:     "alienctl a",
			spacing:    cli.CompletionSpacingNoSpace,
			wantBefore: "alienctl alpha",
		},
		{
			name:       "midword-file",
			before:     "alienctl a",
			after:      "ZZ",
			wantBefore: "alienctl alpha",
			wantAfter:  "ZZ",
			native:     true,
		},
		{
			name:       "range-before-point",
			before:     "alienctl aKEEP",
			after:      "TAIL",
			wantBefore: "alienctl alphaKEEP",
			wantAfter:  "TAIL",
			keep:       "KEEP",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			complete := func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				start := 0
				if strings.HasPrefix(request.Text, "'") {
					start = 1
				}
				end := request.Cursor
				end -= len(test.keep)
				if end < start || end > len(request.Text) {
					t.Errorf("invalid observed word or cursor: %q at %d", request.Text, request.Cursor)
					return cli.CompletionContribution{}, nil
				}
				contribution := cli.CompletionContribution{
					Replace: &cli.CompletionRange{
						Start: start,
						End:   end,
					},
					Spacing: test.spacing,
				}
				if test.native {
					contribution.Native = &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					}
				} else {
					candidate := cli.CompletionCandidate{
						Value:       "alpha",
						SearchTerms: []string{request.Text[:request.Cursor]},
					}
					contribution.Candidates = []cli.CompletionCandidate{candidate}
				}
				return contribution, nil
			}
			definition := cli.Definition[config]{
				Name: "alienctl",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.String(&form.Config.Value, "value").CompleteBy(complete)
						form.Strings(&form.Config.Tail, "tail", cli.Count.ZeroOrMore())
					})
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			record := filepath.Join(t.TempDir(), "editor")
			target := bashTarget(t, executable)
			target.Prepare = func(setup shelltest.Setup) error {
				integration := setup.IntegrationFile("completion.bash")
				var rc strings.Builder
				rc.WriteString("source " + bashQuote(integration) + "\n")
				if test.native {
					rc.WriteString(": > alpha\n")
				}
				rc.WriteString("bind -l >/dev/null\nenable -f " + bashQuote(observer) + " cli_editor_observation || exit 95\ncli_editor_observation || exit 96\n")
				startup := setup.File("bashrc", rc.String())
				boundary := setup.CompletionBoundary("\x1d")
				setup.Env("CLI_EDITOR_RECORD", record)
				setup.Env("SHELLTEST_BOUNDARY_HELPER", boundary)
				setup.Env("SHELL", "/bin/sh")
				setup.Env("LC_ALL", "C.UTF-8")
				setup.Args("--noprofile", "--rcfile", startup, "-i")
				return nil
			}
			input := shelltest.Input{
				BeforeCursor: test.before,
				AfterCursor:  test.after,
			}
			result := shelltest.Complete(t, app, target, input)
			requireRuntimeVersion(t, result, version)
			before := test.wantBefore
			if version == "3.2.57" && test.name == "end-no-space" {
				// This host cannot suppress its natural end-of-word separator.
				// The unrepresentable explicit effect must not be substituted.
				before = test.before
			}
			want := fmt.Sprintf("%d\n%s%s", len(before), before, test.wantAfter)
			actual, err := os.ReadFile(record) //nolint:gosec // Test-owned native record.
			if err != nil || string(actual) != want {
				t.Fatalf("actual Readline buffer and point = %q, %v; want %q", actual, err, want)
			}
		})
	}
}

func buildReadlineObserver(t *testing.T) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("native Readline observation requires a C compiler: ", err)
	}
	module := filepath.Join(t.TempDir(), "observation.so")
	args := []string{"-shared", "-fPIC", "-o", module, "testdata/readline_observation.c"}
	output, err := exec.CommandContext(t.Context(), compiler, args...).CombinedOutput() //nolint:gosec // Test-owned compiler and source.
	if err != nil {
		t.Fatalf("compile native Readline observer: %v\n%s", err, output)
	}
	return module
}

func testBash(t *testing.T, matrix []completionMatrixRow) {
	t.Helper()
	t.Run("3.2.57", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "3.2.57")
		testBashEditorEffects(t, runtimePath, "3.2.57")
		result := shelltest.Complete(t, compileShellCommandApplication(t), bashTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl ana",
		})
		requireRuntimeVersion(t, result, "3.2.57")
		requireScreenContains(t, result, "analyze")
	})

	t.Run("4.0.38", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "4.0.38")
		testBashEditorEffects(t, runtimePath, "4.0.38")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashOrdering), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl order-",
		})
		requireRuntimeVersion(t, result, "4.0.38")
		requireScreenOrder(t, result, "order-alpha", "order-zeta")
	})

	t.Run("4.4.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "4.4.0")
		testBashEditorEffects(t, runtimePath, "4.4.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashOrdering), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl order-",
		})
		requireRuntimeVersion(t, result, "4.4.0")
		requireScreenOrder(t, result, "order-zeta", "order-alpha")
	})

	t.Run("5.3.0", func(t *testing.T) {
		t.Parallel()
		runtimePath := completionRuntime(t, matrix, "bash", "5.3.0")
		testBashEditorEffects(t, runtimePath, "5.3.0")
		result := shelltest.Complete(t, compileShellValueApplication(t, completeBashSpecimens), bashTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl crop",
		})
		requireRuntimeVersion(t, result, "5.3.0")
		requireScreenContains(t, result, `crop\ circle`)

		// The client must skip an unrepresentable replacement without losing the
		// independently representable candidate from the same response.
		result = shelltest.Complete(t, compileShellValueApplication(t, completeBashReplacementDegradation), bashListingTarget(t, runtimePath), shelltest.Input{
			BeforeCursor: "alienctl pick-",
		})
		requireRuntimeVersion(t, result, "5.3.0")
		requireScreenContains(t, result, "pick-valid")
		requireScreenExcludes(t, result, "pick-invalid")
		testBashNativeFilters(t, runtimePath)
	})
}

func testBashNativeFilters(t *testing.T, executable string) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		intent  cli.CompletionNativeIntent
		want    []string
		exclude []string
	}{
		{name: "extensions", intent: cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}}, want: []string{"choice-a.yaml", "choice-b.yml", "choice-dir"}, exclude: []string{"choice-rejected.txt"}},
		{name: "root", intent: cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Directory: "configs"}, want: []string{"choice-first", "choice-second"}, exclude: []string{"choice-dir", "configs/choice-"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := compileShellValueApplication(t, func(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				return cli.CompletionContribution{Native: &tc.intent}, nil
			})
			target := bashListingTarget(t, executable)
			prepare := target.Prepare
			target.Prepare = func(setup shelltest.Setup) error {
				setup.File("choice-a.yaml", "")
				setup.File("choice-b.yml", "")
				setup.File("choice-rejected.txt", "")
				setup.File("choice-dir/keep", "")
				setup.File("configs/choice-first/keep", "")
				setup.File("configs/choice-second/keep", "")
				return prepare(setup)
			}
			result := shelltest.Complete(t, app, target, shelltest.Input{BeforeCursor: "alienctl choice-"})
			requireScreenContains(t, result, tc.want...)
			requireScreenExcludes(t, result, tc.exclude...)
		})
	}
}

func completeBashSpecimens(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:       "cow",
				Description: "bovine specimen",
				GroupID:     "lifeforms",
			},
			{
				Value:       "crop circle",
				Description: "field anomaly",
				GroupID:     "evidence",
			},
			{
				Value:       "lambda-signal",
				Description: "signal specimen",
				GroupID:     "signals",
			},
		},
		Groups: []cli.CompletionGroup{
			{
				ID:    "lifeforms",
				Label: "Lifeforms",
			},
			{
				ID:    "evidence",
				Label: "Evidence",
			},
			{
				ID:    "signals",
				Label: "Signals",
			},
		},
	}
	return contribution, nil
}

func completeBashOrdering(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:    "order-zeta",
				Priority: 100,
			},
			{
				Value:    "order-alpha",
				Priority: 1,
			},
		},
	}
	return contribution, nil
}

func bashTarget(t *testing.T, executable string) shelltest.Target[shellObservation] {
	t.Helper()
	return bashTargetWithBinding(t, executable, "")
}

func bashListingTarget(t *testing.T, executable string) shelltest.Target[shellObservation] {
	t.Helper()
	return bashTargetWithBinding(t, executable, `bind '"\C-i": possible-completions'`+"\n")
}

func bashTargetWithBinding(t *testing.T, executable, binding string) shelltest.Target[shellObservation] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		_, suffix, ok := strings.Cut(output, "version ")
		if !ok {
			return "", errors.New("Bash version marker missing")
		}
		fields := strings.Fields(suffix)
		if len(fields) == 0 {
			return "", errors.New("Bash version token missing")
		}
		return strings.TrimSuffix(fields[0], "(1)-release"), nil
	}
	runtime := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		integrationPath := bashQuote(integration)
		boundary := bashBoundary(t)
		script := "source " + integrationPath + "\n" + binding + boundary
		rc := setup.File("bashrc", script)
		setup.Env("SHELL", "/bin/sh")
		helper := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	target := shelltest.Target[shellObservation]{
		Provider:  cli.Shell.Bash,
		Runtime:   runtime,
		Prepare:   prepare,
		Interpret: interpretShellObservation,
	}
	return target
}

func bashQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func completeBashReplacementDegradation(context.Context, *specimenConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
	return cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{Value: "pick-invalid", Replacement: []string{"pick-invalid-one", "pick-invalid-two"}},
			{Value: "pick-valid", Replacement: []string{"pick-valid"}},
		},
	}, nil
}
