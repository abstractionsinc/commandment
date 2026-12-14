package clitest_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The testdata/api_contract fixtures encode the closed public API boundary.
// They must remain failing compiles; a change that opens a closed marker,
// generic constraint, pointer method set or applicability split must fail this
// durable gate rather than pass silently. The oracle binds the exact fixture
// path and compiler reason on one diagnostic row; a matching reason from an
// unrelated error in the same invocation is not acceptance.
func TestAPIContractNegativeFixtures(t *testing.T) {
	t.Parallel()
	working, err := os.Getwd()
	if err != nil {
		t.Fatalf("locate clitest working directory: %v", err)
	}
	moduleRoot := filepath.Dir(working)
	for _, fixture := range []struct {
		name   string
		reason string
	}{
		{
			name:   "closed_marker",
			reason: "does not implement clitest.SchemaExpectation",
		},
		{
			name:   "generic_constraint",
			reason: "does not satisfy comparable",
		},
		{
			name:   "generic_constraint_locator",
			reason: "does not satisfy clitest.DeclarationIdentityLocator",
		},
		{
			name:   "pointer_method_set",
			reason: "does not implement",
		},
		{
			name:   "prohibited_assignment",
			reason: "does not implement clitest.InspectionExpectation",
		},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			t.Parallel()
			output, exit := buildAPIContractFixture(t, moduleRoot, fixture.name)
			if exit != 1 {
				t.Fatalf("API contract fixture %q exited %d, want 1:\n%s", fixture.name, exit, output)
			}
			if !compilerDiagnosticBinds(output, "clitest/testdata/api_contract/"+fixture.name+"/", fixture.reason) {
				t.Fatalf("API contract fixture %q failed without fixture-bound %q:\n%s", fixture.name, fixture.reason, output)
			}
			if strings.Contains(output, fixture.name+"/../") {
				t.Fatalf("API contract fixture %q matched an unrelated neighboring path:\n%s", fixture.name, output)
			}
		})
	}
}

// TestAPIContractPositiveControl is the compile control for the gate above. The
// same toolchain, module and package graph must accept the lawful forms so the
// negative fixtures prove a deliberate contract rather than a broken build.
func TestAPIContractPositiveControl(t *testing.T) {
	t.Parallel()
	working, err := os.Getwd()
	if err != nil {
		t.Fatalf("locate clitest working directory: %v", err)
	}
	moduleRoot := filepath.Dir(working)
	output, exit := buildAPIContractFixture(t, moduleRoot, "positive_control")
	if exit != 0 {
		t.Fatalf("API contract positive control exited %d, want 0:\n%s", exit, output)
	}
}

func buildAPIContractFixture(t *testing.T, moduleRoot, name string) (string, int) {
	t.Helper()
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 120*time.Second)
	defer cancel()
	tempDir := t.TempDir()
	outputPath := filepath.Join(tempDir, "fixture")
	//nolint:gosec // The test intentionally invokes the local Go toolchain to prove a fixture compile outcome.
	command := exec.CommandContext(ctx, "go", "build", "-o", outputPath, "./clitest/testdata/api_contract/"+name)
	command.Dir = moduleRoot
	environment := os.Environ()
	command.Env = append(environment, "GOPROXY=off", "GOWORK=off") //nolint:gocritic // os.Environ is staged before the command receives its appended environment.
	output, buildErr := command.CombinedOutput()
	if ctx.Err() != nil {
		contextErr := ctx.Err()
		t.Fatalf("API contract fixture %q exceeded the compiler watchdog: %v\n%s", name, contextErr, output)
	}
	if buildErr == nil {
		return string(output), 0
	}
	exited, ok := errors.AsType[*exec.ExitError](buildErr)
	if !ok {
		t.Fatalf("API contract fixture %q did not complete through the compiler: %v\n%s", name, buildErr, output)
	}
	exitCode := exited.ExitCode()
	return string(output), exitCode
}

// compilerDiagnosticBinds requires one output row to name both the fixture
// whose source is being diagnosed and the intended compiler relationship.
// Independent matching across unrelated rows does not satisfy the gate.
func compilerDiagnosticBinds(output, fixturePath, reason string) bool {
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(line, fixturePath) && strings.Contains(line, reason) {
			return true
		}
	}
	return false
}
