package shelltest_test

import (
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

func TestSetupStagesExactFilesAndArguments(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	var generated string
	var generationCalls int
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		generationCalls++
		if g.TargetVersion != "" {
			return "", fmt.Errorf("default operation requested generation target %q", g.TargetVersion)
		}
		var err error
		generated, err = bashClassGenerator(g)
		return generated, err
	}
	provider := cli.Shell.Custom("setup-proof", generate)
	target := bashTarget(t, bash, provider)
	var setupVersion, integration, fixture string
	var retained shelltest.Setup
	var observation shelltest.Observation
	dir := t.TempDir()
	record := filepath.Join(dir, "actual-shell-environment")
	target.Prepare = func(s shelltest.Setup) error {
		retained = s
		setupVersion = s.Version()
		executable := s.Executable()
		if executable != bash {
			return fmt.Errorf("resolved executable = %q, want %q", executable, bash)
		}
		integration = s.IntegrationFile("completion/integration.sh")
		fixture = s.File("config/fixture", "fixture")
		s.Env("SHELLTEST_VALUE", "one")
		s.Env("SHELLTEST_VALUE", "one")
		s.Env("SHELLTEST_CASE", "upper")
		s.Env("shelltest_case", "lower")
		gate := s.CompletionBoundary("\x1d")
		s.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		quotedIntegration := shellQuote(integration)
		quotedRecord := shellQuote(record)
		boundary := bashBoundary(t)
		script := "source " + quotedIntegration + "\n" +
			`printf '%s/%s/%s' "$SHELLTEST_VALUE" "$SHELLTEST_CASE" "$shelltest_case" > ` + quotedRecord + "\n" + boundary
		rc := s.File("bashrc", script)
		args := []string{"--noprofile", "--rcfile", rc, "-i"}
		s.Args(args...)
		args[2] = "must-not-be-used"
		for _, path := range []string{integration, fixture, rc} {
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("declared file already materialized in Prepare: %q: %w", path, err)
			}
		}
		return nil
	}
	target.Interpret = func(o shelltest.Observation) (string, error) {
		observation = o
		version := o.Version()
		if version != setupVersion || setupVersion == "" {
			return "", fmt.Errorf("version = %q, Prepare version = %q", version, setupVersion)
		}
		lines := o.ScreenLines()
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if !strings.Contains(got, "remote") {
		t.Fatalf("completion = %q, generator calls = %d; want remote and exactly one production generation", got, generationCalls)
	}
	if generationCalls != 1 {
		t.Fatalf("completion = %q, generator calls = %d; want remote and exactly one production generation", got, generationCalls)
	}
	checks := []struct{ path, want string }{
		{
			path: integration,
			want: generated,
		},
		{
			path: fixture,
			want: "fixture",
		},
		{
			path: record,
			want: "one/upper/lower",
		},
	}
	for _, check := range checks {
		data, err := os.ReadFile(check.path)
		if err != nil {
			t.Fatalf("file %q unreadable: %v", check.path, err)
		}
		if string(data) != check.want {
			t.Fatalf("file %q = %q, %v; want %q", check.path, data, err, check.want)
		}
	}
	requireExpiredSetup(t, retained)
	requireExpiredObservation(t, observation)
}

// The active Observation crossing is a deterministic source invariant:
// observationState.acquire increments activeUses under the same mutex that
// expire uses to mark the capability inactive and report a nonzero count.
// No legitimate external control can hold a pure accessor across the boundary
// without adding a test-only seam. These tests establish the external
// obligations instead: zero and expired admission, concurrent detached reads
// and the exact callback return/panic outcomes. The crossing itself is
// source-reviewed, not externally forced.
func TestZeroSetupAndObservationAreInvalid(t *testing.T) {
	t.Parallel()
	requireExpiredSetup(t, shelltest.Setup{})
	requireExpiredObservation(t, shelltest.Observation{})
}

func requireCapabilityPanic(t *testing.T, use func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("invalid or expired capability did not panic")
		}
	}()
	use()
}

func requireExpiredSetup(t *testing.T, s shelltest.Setup) {
	t.Helper()
	requireCapabilityPanic(t, func() { s.Executable() })
	requireCapabilityPanic(t, func() { s.Version() })
	requireCapabilityPanic(t, func() { s.IntegrationFile("integration") })
	requireCapabilityPanic(t, func() { s.File("file", "contents") })
	requireCapabilityPanic(t, func() { s.Env("A", "value") })
	requireCapabilityPanic(t, func() { s.Args("arg") })
	requireCapabilityPanic(t, func() { s.CompletionBoundary("p") })
}

func requireExpiredObservation(t *testing.T, o shelltest.Observation) {
	t.Helper()
	requireCapabilityPanic(t, func() { o.Version() })
	requireCapabilityPanic(t, func() { o.EditorInput() })
	requireCapabilityPanic(t, func() { o.ScreenLines() })
}

func TestInterpretSuccessReturnsResultAndExpiresObservation(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	var retained shelltest.Observation
	var calls int
	target.Interpret = func(o shelltest.Observation) (string, error) {
		retained = o
		calls++
		if o.Version() == "" {
			return "", errors.New("actual completed observation absent")
		}
		lines := o.ScreenLines()
		text := strings.Join(lines, "\n")
		if !strings.Contains(text, "remote") {
			return "", errors.New("actual completed observation absent")
		}
		return "selected result", nil
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if calls != 1 {
		t.Fatalf("actual interpretation entry absent: %d", calls)
	}
	if got != "selected result" {
		t.Fatalf("interpretation result = %q, want %q", got, "selected result")
	}
	requireExpiredObservation(t, retained)
}

func TestInterpretPanicPreservesIdentityAndExpiresObservation(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	var retained shelltest.Observation
	var calls int
	sentinel := errors.New("selected interpretation panic")
	target.Interpret = func(o shelltest.Observation) (string, error) {
		retained = o
		calls++
		if o.Version() == "" {
			return "", errors.New("actual completed observation absent")
		}
		lines := o.ScreenLines()
		text := strings.Join(lines, "\n")
		if !strings.Contains(text, "remote") {
			return "", errors.New("actual completed observation absent")
		}
		panic(sentinel)
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	var recovered any
	var returned bool
	func() {
		defer func() { recovered = recover() }()
		_ = shelltest.Complete(t, app, target, input)
		returned = true
	}()
	if returned {
		t.Fatal("panicking interpretation returned")
	}
	if calls != 1 {
		t.Fatalf("actual interpretation entry absent: %d", calls)
	}
	if recovered != any(sentinel) {
		t.Fatalf("interpretation panic = %v, want original sentinel", recovered)
	}
	requireExpiredObservation(t, retained)
}
