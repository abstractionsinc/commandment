package conformance

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// This is a public Go type-check, not a runtime interpretation of the fluent API.
// A valid and invalid client are compiled from separate external-package files.
func TestSignalFluentTypeStateCompilerBoundary(t *testing.T) {
	t.Parallel()
	// A child Go build can use the same module as this test without editing go.mod.
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	moduleRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../.."))
	if _, err := os.Stat(filepath.Join(moduleRoot, "go.mod")); err != nil {
		t.Fatalf("module root: %v", err)
	}
	const preamble = `package main
import (
 "time"
 "github.com/abstractionsinc/commandment/cli"
)
func chains(root *cli.CommandBuilder[struct{}]) {
`
	valid := preamble + `
 root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Each().Deferred(), root.Signals.Action.Cancel().ThenAbort(17))
 root.Signals.Policy(root.Signals.Match.Terminate().Each(), root.Signals.Action.Cancel().After(time.Second).Abort(19))
}
func main() {}
`
	invalid := preamble + `
 _ = root.Signals.Match.Interrupt().Each().At(1)
 _ = root.Signals.Match.Interrupt().At(1).At(2)
 _ = root.Signals.Match.Interrupt().At(1).Each().Each()
 _ = root.Signals.Action.Ignore().ThenCancel()
 _ = root.Signals.Action.Cancel().After(time.Second).ThenHandle(cli.SignalHandler[struct{}]{})
 _ = root.Signals.Action.Abort(1).ThenAbort(2)
}
func main() {}
`
	compile := func(src string) (string, error) {
		t.Helper()
		dir := t.TempDir()
		file := filepath.Join(dir, "client.go")
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", "build", "-p=1", "-o", filepath.Join(dir, "client"), file) // #nosec G204 -- fixed go build of a test-owned generated client.
		cmd.Dir = moduleRoot
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "GOMAXPROCS=2")
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	if output, err := compile(valid); err != nil {
		t.Fatalf("valid fluent chain did not compile: %v\n%s", err, output)
	}
	output, err := compile(invalid)
	if err == nil {
		t.Fatal("invalid fluent chains unexpectedly compiled")
	}
	// Separate source lines are necessary: a generic compile failure cannot prove
	// that the intended state transition is missing from the public API.
	for _, method := range []string{"At", "Each", "ThenCancel", "ThenHandle", "ThenAbort"} {
		if !strings.Contains(output, "has no field or method "+method) {
			t.Errorf("compiler did not reject invalid method %s at its type-state boundary:\n%s", method, output)
		}
	}
	if got := strings.Count(output, "has no field or method At"); got != 2 {
		t.Errorf("compiler At-state rejection count = %d, want 2:\n%s", got, output)
	}
}
