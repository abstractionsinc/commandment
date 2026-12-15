package main

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestBashCompletesScanThroughARealShell(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("real Bash completion example requires a Unix-like host")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash unavailable: %v", err)
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	input := shelltest.Input{
		BeforeCursor: "alienctl sc",
	}
	target := bashTarget(t, bash)
	screen := shelltest.Complete(t, app, target, input)
	if !strings.Contains(screen, "scan") {
		t.Fatalf("settled Bash screen does not contain scan: %q", screen)
	}
}

func parseBashVersion(output string) (string, error) {
	_, suffix, ok := strings.Cut(output, "version ")
	if !ok {
		return "", errors.New("Bash version marker missing")
	}
	fields := strings.Fields(suffix)
	if len(fields) == 0 {
		return "", errors.New("Bash version token missing")
	}
	return fields[0], nil
}

func prepareBash(t *testing.T, s shelltest.Setup) error {
	t.Helper()
	integration := s.IntegrationFile("completion.bash")
	path := shellQuote(integration)
	binding := bashBoundary(t)
	script := "source " + path + "\n" + binding
	rc := s.File("bashrc", script)
	helper := s.CompletionBoundary("\x1d")
	s.Env("SHELL", "/bin/sh")
	s.Env("SHELLTEST_BOUNDARY_HELPER", helper)
	s.Args("--noprofile", "--rcfile", rc, "-i")
	return nil
}

func interpretBash(o shelltest.Observation) (string, error) {
	if o.Version() == "" {
		return "", errors.New("missing verified Bash runtime version")
	}
	lines := o.ScreenLines()
	if lines == nil {
		return "", errors.New("settled Bash screen unavailable")
	}
	screen := strings.Join(lines, "\n")
	return screen, nil
}

func bashTarget(t *testing.T, executable string) shelltest.Target[string] {
	t.Helper()
	runtimeConfig := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseBashVersion,
	}
	prepare := func(s shelltest.Setup) error {
		return prepareBash(t, s)
	}
	target := shelltest.Target[string]{
		Provider:  cli.Shell.Bash,
		Runtime:   runtimeConfig,
		Prepare:   prepare,
		Interpret: interpretBash,
	}
	return target
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
