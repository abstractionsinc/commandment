//go:build linux

package shelltest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestPreparePanicPreservesIdentityAndExpiresSetup(t *testing.T) {
	t.Parallel()
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	const panicValue = "original Prepare panic sentinel"
	var retained shelltest.Setup
	target.Prepare = func(s shelltest.Setup) error {
		retained = s
		panic(panicValue)
	}
	target.Interpret = func(shelltest.Observation) (string, error) {
		t.Error("unexpected interpretation")
		return "", nil
	}
	app := completionApplication(t)
	var recovered any
	var returned bool
	func() {
		defer func() { recovered = recover() }()
		_ = shelltest.Complete(t, app, target, shelltest.Input{})
		returned = true
	}()
	if returned {
		t.Fatal("panicking Prepare returned")
	}
	if recovered != panicValue {
		t.Fatalf("Prepare panic = %v, want original sentinel", recovered)
	}
	requireExpiredSetup(t, retained)
}
