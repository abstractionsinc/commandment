//go:build !windows

package shelltest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/shelltest"
)

// Observe the real Elvish buffer after inserting a marker at its native dot
// at Tab dispatch. The actual generated completer still runs, and the engine
// must establish the ordinary completion boundary. The marker is not an
// input/cursor assertion supplied to the engine.
func TestNativeElvishDispatchPreservesRequestedSplit(t *testing.T) {
	t.Parallel()
	pathValue := filepath.Join("bin", "shells", "elvish", "0.12.0", "elvish")
	executable := managedShellExecutable(t, pathValue)
	directory := t.TempDir()
	record := filepath.Join(directory, "editor-record")
	socket, database := elvishDaemon(t, executable)
	target := elvishTargetWithDaemon(t, executable, socket, database)
	target.Prepare = func(setup shelltest.Setup) error {
		setup.IntegrationFile("home/.elvish/lib/completion.elv")
		gateValue := setup.CompletionBoundary("\x1b[24~")
		gate := "'" + strings.ReplaceAll(gateValue, "'", "''") + "'"
		path := "'" + strings.ReplaceAll(record, "'", "''") + "'"
		script := "use completion\nedit:insert:binding[Tab] = { edit:insert-at-dot 'MARK'; printf '%s' $edit:current-command > " + path + "; edit:completion:start }\nedit:insert:binding[F12] = { " + gate + " }\nedit:completion:binding[F12] = { " + gate + " }\n"
		setup.File("home/.elvish/rc.elv", script)
		setup.Env("SHELL", "/bin/sh")
		setup.Args("-sock", socket, "-db", database)
		return nil
	}
	target.Interpret = func(observation shelltest.Observation) (string, error) { return observation.Version(), nil }
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
		AfterCursor:  "SUFFIX",
	}
	got := shelltest.CompleteForGenerationTarget(t, app, target, "0.12.0", input)
	if got != "0.12.0" {
		t.Fatalf("verified Elvish version = %q", got)
	}
	nativeFileText(t, record, "alienctl reMARKSUFFIX")
}
