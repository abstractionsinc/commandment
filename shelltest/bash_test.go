package shelltest_test

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func bashPresentation(t testing.TB) string {
	t.Helper()
	return bashBoundary(t, "-DSHELLTEST_PRESENTATION")
}

// Bash bind -x clears the visible edit. A native Readline callback preserves it.
func bashBoundary(t testing.TB, flags ...string) string {
	t.Helper()
	compiler, err := exec.LookPath("cc")
	if err != nil {
		t.Fatal("Bash boundary fixture requires a C compiler: ", err)
	}
	directory := t.TempDir()
	module := filepath.Join(directory, "boundary.so")
	source := "testdata/readline_boundary.c"
	args := []string{"-shared", "-fPIC", "-o", module, source}
	if runtime.GOOS == "darwin" {
		args = []string{"-bundle", "-undefined", "dynamic_lookup", "-o", module, source}
	}
	args = append(args, flags...)
	ctx := t.Context()
	command := exec.CommandContext(ctx, compiler, args...) //nolint:gosec // Compiler and arguments are test-owned.
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build Bash boundary fixture: %v\n%s", err, output)
	}
	path := shellQuote(module)
	return "bind -l >/dev/null\nenable -f " + path + " shelltest_boundary || exit 95\nshelltest_boundary || exit 96\n"
}

//go:embed testdata/delayed_presentation.bash
var delayedPresentationSource string

//go:embed testdata/margin_presentation.bash
var marginPresentationSource string

// Actual generated integration, real Bash editor, and acknowledged application
// exchange must not turn unsupported graphics into available ASCII evidence.
func TestBashPresentationAvailability(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	for _, tc := range []struct {
		name, designation string
		available         bool
	}{
		{
			name:        "ASCII",
			designation: "B",
			available:   true,
		}, {
			name:        "DEC graphics",
			designation: "0",
			available:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			generate := func(g cli.ShellCompletionGeneration) (string, error) {
				source, err := bashClassGenerator(g)
				return strings.Replace(source, "    COMPREPLY=()\n", "    printf '\\033("+tc.designation+"qqq\\033(B'\n    COMPREPLY=()\n", 1), err
			}
			provider := cli.Shell.Custom("external-bash", generate)
			target := bashTarget(t, bash, provider)
			target.Interpret = func(observation shelltest.Observation) (string, error) {
				lines := observation.ScreenLines()
				if (lines != nil) != tc.available {
					return "", fmt.Errorf("screen availability=%t want %t: %q", lines != nil, tc.available, lines)
				}
				text := strings.Join(lines, "\n")
				return text, nil
			}
			app, err := cli.Compile(cli.Definition[struct{}]{
				Name: "alienctl",
			})
			if err != nil {
				t.Fatal(err)
			}
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			result := shelltest.Complete(t, app, target, input)
			if tc.available && !strings.Contains(result, "qqq") {
				t.Fatalf("ASCII marker absent: %q", result)
			}
		})
	}
}

func TestBashHeldBoundaryPreservesDelayedPresentation(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		path := shellQuote(integration)
		boundary := bashBoundary(t)
		pairs := []string{
			"@SHELLTEST_QUOTED_INTEGRATION@", path,
			"@SHELLTEST_BOUNDARY@", boundary,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(delayedPresentationSource)
		rc := setup.File("bashrc", script)
		setup.Env("SHELL", "/bin/sh")
		setup.Env("LANG", "C.UTF-8")
		setup.Env("LC_ALL", "C.UTF-8")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	target.Interpret = func(observation shelltest.Observation) (string, error) {
		lines := observation.ScreenLines()
		if lines == nil {
			return "unavailable", nil
		}
		text := strings.Join(lines, "\n")
		return text, nil
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if got != "unavailable" && (!strings.Contains(got, "PART1") || !strings.Contains(got, "PART2")) {
		t.Fatalf("slow completion published a partial settled screen: %q", got)
	}
}

// Observe the real editor and actual generated integration before emitting a
// terminal marker. The independently established xterm row is the oracle.
func TestBashMarginPresentation(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	for _, test := range []struct {
		name, controls string
		row            int
	}{
		{
			name:     "default",
			controls: `\033[4;7H\033[20B`,
			row:      24,
		},
		{
			name:     "margin",
			controls: `\033[3;5r\033[4;7H\033[20B`,
			row:      5,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			directory := t.TempDir()
			marker := filepath.Join(directory, "editor")
			target := bashTarget(t, bash, cli.Shell.Bash)
			target.Prepare = func(setup shelltest.Setup) error {
				integration := setup.IntegrationFile("completion.bash")
				// complete -p may spell options such as -o fullquote before -F.
				quotedIntegration := shellQuote(integration)
				quotedMarker := shellQuote(marker)
				boundary := bashBoundary(t)
				pairs := []string{
					"@SHELLTEST_INTEGRATION@", quotedIntegration,
					"@SHELLTEST_MARKER@", quotedMarker,
					"@SHELLTEST_CONTROLS@", test.controls,
					"@SHELLTEST_BOUNDARY@", boundary,
				}
				replacer := strings.NewReplacer(pairs...)
				script := replacer.Replace(marginPresentationSource)
				rc := setup.File("bashrc", script)
				setup.Env("LANG", "C.UTF-8")
				setup.Env("LC_ALL", "C.UTF-8")
				gate := setup.CompletionBoundary("\x1d")
				setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
				setup.Args("--noprofile", "--rcfile", rc, "-i")
				return nil
			}
			target.Interpret = func(observation shelltest.Observation) (string, error) {
				lines := observation.ScreenLines()
				if lines == nil && test.name == "margin" {
					return "unavailable", nil
				}
				var rows []int
				for index, line := range lines {
					if strings.Contains(line, "AUDIT-MARGIN") {
						rows = append(rows, index+1)
					}
				}
				if len(rows) != 1 || rows[0] != test.row {
					return "", fmt.Errorf("false available geometry: marker rows %v, want %d", rows, test.row)
				}
				return "observed", nil
			}
			app := completionApplication(t)
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			shelltest.Complete(t, app, target, input)
			data, err := os.ReadFile(marker) //nolint:gosec // Test-owned editor record.
			if err != nil || string(data) != "alienctl re\x0011" {
				t.Fatalf("real editor = %q, %v", data, err)
			}
		})
	}
}

// The input is projectable but its mandatory wrap checkpoints alone require
// more than the old 60-second operation allowance. This uses real generated
// Bash code and observes the actual application request, not a canned adapter.
func TestBashLongCompletion(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	const prompt = "audit> "
	const command = "alienctl "
	const columns = 160
	const wraps = 40
	const marker = "-done"
	payload := strings.Repeat("x", columns-len(prompt)-len(command)-1) + "\u732b" + strings.Repeat(strings.Repeat("x", columns-3)+"\u732b", wraps-1) + "end"
	type config struct{ Value string }
	var calls atomic.Int32
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				calls.Add(1)
				if request.Text != payload || request.Cursor != len(payload) {
					return cli.CompletionContribution{}, errors.New("long completion did not reach the application with the declared text and byte cursor")
				}
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: payload + marker,
					}},
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	target := bashTarget(t, bash, cli.Shell.Bash)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		integrationPath := shellQuote(integration)
		boundary := bashBoundary(t)
		rc := setup.File("bashrc", "source "+integrationPath+"\nPS1='"+prompt+"'\n"+boundary)
		setup.Env("SHELL", "/bin/sh")
		setup.Env("LANG", "C.UTF-8")
		setup.Env("LC_ALL", "C.UTF-8")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	input := shelltest.Input{
		BeforeCursor: command + payload,
	}
	got := shelltest.Complete(t, app, target, input)
	count := calls.Load()
	if count == 0 {
		t.Fatalf("long public completion did not observe application candidate: calls=%d", calls.Load())
	}
	compact := strings.ReplaceAll(got, "\n", "")
	if !strings.Contains(compact, "end"+marker) {
		t.Fatalf("long public completion did not observe application candidate: calls=%d", calls.Load())
	}
}

// ASCII startup presentation admits the application callback and interpretation.
func TestBashStartupPresentationProof(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	type config struct{ Value string }
	var called atomic.Bool
	var interpreted bool
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(_ context.Context, _ *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				called.Store(true)
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "remote",
					}},
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	target := bashTarget(t, bash, cli.Shell.Bash)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		integrationPath := shellQuote(integration)
		boundary := bashBoundary(t)
		rc := setup.File("bashrc", "source "+integrationPath+"\nprintf '\\033(Bq\\033(B\\n'\nPS1='audit> '\n"+boundary)
		setup.Env("SHELL", "/bin/sh")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := target.Interpret
	target.Interpret = func(observation shelltest.Observation) (string, error) {
		interpreted = true
		return interpret(observation)
	}
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if !called.Load() {
		t.Fatalf("ordinary startup lost completion: %q", got)
	}
	if !interpreted {
		t.Fatalf("ordinary startup lost completion: %q", got)
	}
	if !strings.Contains(got, "remote") {
		t.Fatalf("ordinary startup lost completion: %q", got)
	}
}

func TestBashCursorSplitIsTruthfulWhenUnrendered(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	app := completionApplication(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	target.Interpret = func(observation shelltest.Observation) (string, error) {
		lines := observation.ScreenLines()
		if lines == nil {
			return "unavailable", nil
		}
		text := strings.Join(lines, "\n")
		return text, nil
	}
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
		AfterCursor:  "XYZ",
	}
	got := shelltest.Complete(t, app, target, input)
	if got != "unavailable" && !strings.Contains(got, "XYZ") {
		t.Fatalf("cursor-split screen was neither truthful-unavailable nor suffix-preserving: %q", got)
	}
}

// TestBashWrapBoundary exercises the actual generated integration,
// not the private cursor fixture's Readline observation callback.
func TestBashWrapBoundary(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	const edge = 160 - len("audit> ")
	for _, test := range []struct {
		name   string
		length int
		suffix string
	}{
		{
			name:   "before",
			length: edge - 1,
		},
		{
			name:   "exact",
			length: edge,
		},
		{
			name:   "after",
			length: edge + 1,
		},
		{
			name:   "exact-with-suffix",
			length: edge,
			suffix: "XYZ",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			target := bashTarget(t, bash, cli.Shell.Bash)
			target.Prepare = func(setup shelltest.Setup) error {
				integration := setup.IntegrationFile("completion.bash")
				integrationPath := shellQuote(integration)
				boundary := bashBoundary(t)
				rc := setup.File("bashrc", "source "+integrationPath+"\nPS1='audit> '\n"+boundary)
				setup.Env("SHELL", "/bin/sh")
				gate := setup.CompletionBoundary("\x1d")
				setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
				setup.Args("--noprofile", "--rcfile", rc, "-i")
				return nil
			}
			before := "alienctl " + strings.Repeat("x", test.length-len("alienctl "))
			app := completionApplication(t)
			input := shelltest.Input{
				BeforeCursor: before,
				AfterCursor:  test.suffix,
			}
			got := shelltest.Complete(t, app, target, input)
			updated := strings.ReplaceAll(got, "\n", "")
			if !strings.Contains(updated, before+test.suffix) {
				t.Fatalf("settled screen lost the declared input: %q", got)
			}
		})
	}
}

func TestBashPreservesUnchangedEditorInput(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl z",
	}
	target := bashTarget(t, bash, cli.Shell.Bash)
	got := shelltest.Complete(t, app, target, input)
	if !strings.Contains(got, "alienctl z") {
		t.Fatalf("normal editor input did not reach completion: %q", got)
	}
	if strings.Contains(got, "alienctl remote") {
		t.Fatalf("normal editor input did not reach completion: %q", got)
	}
}
