package shelltest_test

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/boundary_admission.bash
var boundaryAdmissionSource string

func TestCompletionBoundaryAdmission(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	directory := t.TempDir()
	completed := filepath.Join(directory, "real-completion")
	provider := cli.Shell.Custom("external-bash", bashClassGenerator)
	target := bashTarget(t, bash, provider)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		quotedIntegration := shellQuote(integration)
		binding := bashBoundary(t)
		pairs := []string{
			"@SHELLTEST_INTEGRATION@", quotedIntegration,
			"@SHELLTEST_BINDING@", binding,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(boundaryAdmissionSource)
		gate := setup.CompletionBoundary("\x1d")
		if !filepath.IsAbs(gate) {
			return fmt.Errorf("boundary path is not absolute: %q", gate)
		}
		if _, err := os.Stat(gate); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("boundary file exists during Prepare: %q: %w", gate, err)
		}
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.Env("SHELLTEST_BOUNDARY_COMPLETED", completed)
		setup.Env("LANG", "C.UTF-8")
		setup.Env("LC_ALL", "C.UTF-8")
		startup := setup.File("bashrc", script)
		setup.Args("--noprofile", "--rcfile", startup, "-i")
		return nil
	}
	var interpreted bool
	target.Interpret = func(o shelltest.Observation) (string, error) {
		interpreted = true
		lines := o.ScreenLines()
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	data, readErr := os.ReadFile(completed) //nolint:gosec // Test-owned completion marker.
	if readErr != nil || string(data) != "completed" {
		t.Fatalf("real completion did not finish: %q %v", data, readErr)
	}
	if !interpreted {
		t.Fatal("custom positive boundary was not interpreted")
	}
	if !strings.Contains(got, "remote") {
		t.Fatalf("unexpected screen %q", got)
	}
}
