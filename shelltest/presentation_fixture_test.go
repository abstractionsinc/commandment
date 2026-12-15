//go:build !windows

package shelltest_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

// terminalPrintf emits bytes literally, including control bytes, without Bash
// quoting or locale-dependent transformations.
func terminalPrintf(data string) string {
	var encoded strings.Builder
	for _, b := range []byte(data) {
		fmt.Fprintf(&encoded, "\\0%03o", b)
	}
	return "printf '%b' '" + encoded.String() + "'\n"
}

// heldScreen exercises the generated Bash integration and the real editor.
// A native Tab callback runs Readline completion and the controlled display.
// The separate gate binding preserves that display.
func heldScreen(t *testing.T, presentation string) []string {
	t.Helper()
	target := presentationTarget(t, presentation, displayAfterCompletion)
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	lines := shelltest.Complete(t, app, target, input)
	return lines
}

type presentationOrder uint8

const (
	displayAfterCompletion presentationOrder = iota
	queriesBeforeCompletion
)

// Queries run before the first application exchange so that the native
// reader cannot consume the framework's completion boundary probe.
func presentationTarget(t *testing.T, presentation string, order presentationOrder) shelltest.Target[[]string] {
	t.Helper()
	bash := bashRuntime(t)
	base := bashTarget(t, bash, cli.Shell.Bash)
	prepare := func(s shelltest.Setup) error {
		integration := s.IntegrationFile("completion.bash")
		reset := terminalPrintf("\x1bc")
		display := "stty -echo -icanon -opost\n" + reset + presentation
		path := s.File("presentation.bash", display)
		s.Env("SHELLTEST_PRESENTATION_SCRIPT", path)
		if order == queriesBeforeCompletion {
			s.Env("SHELLTEST_PRESENTATION_QUERIES", "1")
		}
		helper := s.CompletionBoundary("\x1d")
		executable := s.Executable()
		s.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		s.Env("SHELLTEST_PRESENTATION_RUNTIME", executable)
		s.Env("LANG", "C.UTF-8")
		s.Env("LC_ALL", "C.UTF-8")
		quoted := shellQuote(integration)
		binding := bashPresentation(t)
		script := "source " + quoted + "\nPS1='audit> '\n" + binding
		rc := s.File("bashrc", script)
		s.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(o shelltest.Observation) ([]string, error) {
		lines := o.ScreenLines()
		return lines, nil
	}
	target := shelltest.Target[[]string]{
		Provider:  base.Provider,
		Runtime:   base.Runtime,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}

func TestObservationCopiesNativePresentation(t *testing.T) {
	t.Parallel()

	presentation := terminalPrintf("observed")
	target := presentationTarget(t, presentation, displayAfterCompletion)
	target.Interpret = func(o shelltest.Observation) ([]string, error) {
		if input, ok := o.EditorInput(); ok || input != (shelltest.Input{}) {
			return nil, fmt.Errorf("controlled presentation is not settled editor input: %#v, %t", input, ok)
		}
		lines := o.ScreenLines()
		want := []string{"observed"}
		if !slices.Equal(lines, want) {
			return nil, fmt.Errorf("native presentation = %#v, want %#v", lines, want)
		}
		lines[0] = "changed"
		detached := o.ScreenLines()
		if !slices.Equal(detached, want) {
			return nil, errors.New("ScreenLines aliases caller mutation")
		}
		return detached, nil
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	want := []string{"observed"}
	if !slices.Equal(got, want) {
		t.Fatalf("settled presentation = %#v, want %#v", got, want)
	}
}

func assertHeldScreen(t *testing.T, sequence string, want []string) {
	t.Helper()
	presentation := terminalPrintf(sequence)
	got := heldScreen(t, presentation)
	if (got == nil) != (want == nil) {
		t.Fatalf("screen availability = %#v, want %#v", got, want)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("screen = %#v, want %#v", got, want)
	}
}
