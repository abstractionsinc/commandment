package shelltest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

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
