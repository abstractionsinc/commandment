//go:build !windows

package shelltest_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/shelltest"
)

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
