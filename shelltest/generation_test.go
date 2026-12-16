package shelltest_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestTargetedGenerationUsesRequestedTargetNotRuntimeVersion(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	const generationTarget = "audit-generation-target"
	var observed, setupVersion, observationVersion string
	var calls int
	generate := func(generation cli.ShellCompletionGeneration) (string, error) {
		calls++
		observed = generation.TargetVersion
		return bashClassGenerator(generation)
	}
	provider := cli.Shell.Custom("target-probe", generate)
	target := bashTarget(t, bash, provider)
	prepare := target.Prepare
	target.Prepare = func(setup shelltest.Setup) error {
		setupVersion = setup.Version()
		return prepare(setup)
	}
	interpret := target.Interpret
	target.Interpret = func(observation shelltest.Observation) (string, error) {
		observationVersion = observation.Version()
		return interpret(observation)
	}
	parent := t.Context()
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	//nolint:gosec,noctx // The isolated capture watchdog owns cancellation.
	versionCmd := exec.Command(bash, "--version")
	versionResult := captureBoundedOutput(ctx, versionCmd, time.Second)
	if versionResult.transport != nil {
		t.Fatalf("native version probe transport: %v %v", versionResult.exit, versionResult.transport)
	}
	if versionResult.exit != nil {
		t.Fatalf("native version probe: %v %v", versionResult.exit, versionResult.transport)
	}
	expectedVersion, err := target.Runtime.ParseVersion(string(versionResult.output))
	if err != nil {
		t.Fatal(err)
	}
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.CompleteForGenerationTarget(t, app, target, generationTarget, input)
	if calls != 1 {
		t.Fatalf("provider calls=%d observed generation target %q, want one call with %q", calls, observed, generationTarget)
	}
	if observed != generationTarget {
		t.Fatalf("provider calls=%d observed generation target %q, want one call with %q", calls, observed, generationTarget)
	}
	if setupVersion != expectedVersion {
		t.Fatalf("runtime versions = setup %q observation %q, want probe-derived %q (generation target %q)", setupVersion, observationVersion, expectedVersion, generationTarget)
	}
	if observationVersion != expectedVersion {
		t.Fatalf("runtime versions = setup %q observation %q, want probe-derived %q (generation target %q)", setupVersion, observationVersion, expectedVersion, generationTarget)
	}
	if setupVersion == generationTarget {
		t.Fatalf("generation target %q was substituted for runtime version", generationTarget)
	}
	if observationVersion == generationTarget {
		t.Fatalf("generation target %q was substituted for runtime version", generationTarget)
	}
	if !strings.Contains(got, "remote") {
		t.Fatalf("targeted generation produced no real completion: %q", got)
	}
}

func TestTargetedGenerationUsesRealElvish(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("targeted generation proof uses the repository-managed Elvish runtime")
	}
	path := filepath.Join("bin", "shells", "elvish", "0.12.0", "elvish")
	executable := managedShellExecutable(t, path)
	app := completionApplication(t)
	target := elvishTarget(t, executable)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.CompleteForGenerationTarget(t, app, target, "0.12.0", input)
	if !strings.Contains(got, "remote") {
		t.Fatalf("settled targeted Elvish screen does not contain remote: %q", got)
	}
}
