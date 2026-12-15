package shelltest_test

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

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
