//go:build !windows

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

//go:embed testdata/startup_path_validation.bash
var startupPathValidationSource string

func writeNativeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o700); err != nil { //nolint:gosec // Private executable owned by the test.
		t.Fatal(err)
	}
}

// A wrapper records the exact launch spelling in both native executions. It
// invokes the real Bash runtime for the version probe and the real editor.
func TestRuntimeIdentityUsesExactLaunchSpelling(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	dir := t.TempDir()
	physical, selected := filepath.Join(dir, "runtime"), filepath.Join(dir, "selected")
	probeRecord, shellRecord := filepath.Join(dir, "probe"), filepath.Join(dir, "shell")
	writeNativeExecutable(t, physical, "if [ \"$1\" = --version ]; then printf '%s' \"$0\" > "+shellQuote(probeRecord)+"; else printf '%s' \"$0\" > "+shellQuote(shellRecord)+"; fi\nexec "+shellQuote(bash)+" \"$@\"\n")
	if err := os.Symlink(physical, selected); err != nil {
		t.Fatal(err)
	}
	target := bashTarget(t, selected, cli.Shell.Bash)
	prepare, interpret := target.Prepare, target.Interpret
	var version string
	target.Prepare = func(setup shelltest.Setup) error {
		selectedExecutable := setup.Executable()
		if selectedExecutable != selected {
			return fmt.Errorf("selected launch spelling lost: %q", selectedExecutable)
		}
		version = setup.Version()
		return prepare(setup)
	}
	target.Interpret = func(o shelltest.Observation) (string, error) {
		observedVersion := o.Version()
		if version == "" || observedVersion != version {
			return "", fmt.Errorf("runtime version changed: %q, %q", version, observedVersion)
		}
		return interpret(o)
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if !strings.Contains(got, "remote") {
		t.Fatalf("real shell lost completion: %q", got)
	}
	nativeFileText(t, probeRecord, selected)
	nativeFileText(t, shellRecord, selected)
}

// Probe-created startup paths are replaced through the actual second-phase
// environment preparation. Verify the outside canary and actual shell files.
func TestRuntimeProbeStartupPathContainment(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, change string
	}{
		{
			name:   "ordinary file",
			change: `printf 'probe history' > "$HISTFILE"`,
		},
		{
			name:   "symbolic link",
			change: `rm "$INPUTRC" && ln -s "$CANARY" "$INPUTRC"`,
		},
		{
			name:   "hard link",
			change: `rm "$INPUTRC" && ln "$CANARY" "$INPUTRC"`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			target, record := startupContainmentTarget(t, tc.change)
			app := completionApplication(t)
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			got := shelltest.Complete(t, app, target, input)
			nativeFileText(t, record, "verified")
			if !strings.Contains(got, "remote") {
				t.Fatalf("real shell completion missing: %q", got)
			}
		})
	}
}

func startupContainmentTarget(t *testing.T, change string) (shelltest.Target[string], string) {
	t.Helper()
	bash := bashRuntime(t)
	dir := t.TempDir()
	canary, path, record := filepath.Join(dir, "canary"), filepath.Join(dir, "runtime"), filepath.Join(dir, "startup")
	const text = "outside must survive"
	if err := os.WriteFile(canary, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		data, err := os.ReadFile(canary) //nolint:gosec // Test-owned canary.
		if err != nil || string(data) != text {
			t.Errorf("outside canary changed: %q, %v", data, err)
		}
	})
	writeNativeExecutable(t, path, "if [ \"$1\" = --version ]; then set -e; CANARY="+shellQuote(canary)+"; "+change+"; fi\nexec "+shellQuote(bash)+" \"$@\"\n")
	target := bashTarget(t, path, cli.Shell.Bash)
	target.Prepare = func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		quotedRecord := shellQuote(record)
		quotedIntegration := shellQuote(integration)
		boundary := bashBoundary(t)
		pairs := []string{
			"@SHELLTEST_RECORD@", quotedRecord,
			"@SHELLTEST_INTEGRATION@", quotedIntegration,
			"@SHELLTEST_BOUNDARY@", boundary,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(startupPathValidationSource)
		setup.Env("TEST_ENVIRONMENT", "override")
		gate := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		startupValue := setup.File("bashrc", script)
		setup.Args("--noprofile", "--rcfile", startupValue, "-i")
		return nil
	}
	return target, record
}
