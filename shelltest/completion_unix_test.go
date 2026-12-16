//go:build !windows

package shelltest_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestNativeOperationIsolation(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"left", "right"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name: "alienctl",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					cmd := cli.Command[struct{}]{
						Name: command,
					}
					root.Subcommands.Command(cmd)
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			bash := bashRuntime(t)
			target := bashTarget(t, bash, cli.Shell.Bash)
			prepare, interpret := target.Prepare, target.Interpret
			var retainedSetup shelltest.Setup
			var retainedObservation shelltest.Observation
			target.Prepare = func(setup shelltest.Setup) error {
				retainedSetup = setup
				return prepare(setup)
			}
			target.Interpret = func(observation shelltest.Observation) (string, error) {
				retainedObservation = observation
				version := observation.Version()
				var readers sync.WaitGroup
				read := func() {
					lines := observation.ScreenLines()
					if len(lines) == 0 {
						t.Error("concurrent observation lost its screen")
						return
					}
					screen := strings.Join(lines, "\n")
					if !strings.Contains(screen, command) {
						t.Error("concurrent observation lost its own completion")
						return
					}
					if observation.Version() != version {
						t.Error("concurrent observation lost its version")
						return
					}
					lines[0] = "mutated returned copy"
				}
				for range 4 {
					readers.Go(read)
				}
				readers.Wait()
				return interpret(observation)
			}
			input := shelltest.Input{
				BeforeCursor: "alienctl " + command[:2],
			}
			got := shelltest.Complete(t, app, target, input)
			expiredSetup := func() { retainedSetup.Executable() }
			requireCapabilityPanic(t, expiredSetup)
			expiredObservation := func() { retainedObservation.Version() }
			requireCapabilityPanic(t, expiredObservation)
			if !strings.Contains(got, command) {
				t.Fatalf("own completion lost: %q", got)
			}
			if strings.Contains(got, "mutated returned copy") {
				t.Fatalf("own completion lost: %q", got)
			}
			other := "left"
			if command == other {
				other = "right"
			}
			if strings.Contains(got, other) {
				t.Fatalf("other application's result crossed operation: %q", got)
			}
		})
	}
}

func TestNativeApplicationPanicPreservesExactValue(t *testing.T) {
	t.Parallel()
	sentinel := new(int)
	var invoked bool
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			discover := func(context.Context, *cli.CommandBatch[struct{}]) error {
				invoked = true
				panic(sentinel)
			}
			root.Subcommands.CommandsFrom(discover)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	bash := bashRuntime(t)
	target := bashTarget(t, bash, cli.Shell.Bash)
	target.Interpret = func(shelltest.Observation) (string, error) {
		t.Error("interpret reached after application panic")
		return "", nil
	}
	defer func() {
		if got := recover(); got != sentinel || !invoked {
			t.Fatalf("recovered %#v, want exact application value; invoked=%t", got, invoked)
		}
	}()
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
}
