package conformance

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

type cancellationOperationKey struct{}

type cancellationResult struct {
	inspection cli.Inspection
	err        error
}

// TestCanceledProviderOperationDoesNotPublishOrPoisonConcurrentSibling
// checks a cross-operation cancellation/publication boundary. The operation
// identity is furnished by the host context, not a test-private CLI hook.
func TestCanceledProviderOperationDoesNotPublishOrPoisonConcurrentSibling(t *testing.T) {
	t.Parallel()
	enteredA := make(chan struct{})
	var mu sync.Mutex
	calls := map[string]int{}

	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[struct{}]) error {
				name, ok := ctx.Value(cancellationOperationKey{}).(string)
				if !ok {
					return errors.New("missing operation tag")
				}
				mu.Lock()
				calls[name]++
				mu.Unlock()
				batch.Command(cli.Command[struct{}]{Name: name})
				if name == "cancelled" {
					close(enteredA)
					<-ctx.Done()
					return ctx.Err()
				}
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}

	ctxA, cancelA := context.WithCancel(context.WithValue(t.Context(), cancellationOperationKey{}, "cancelled"))
	defer cancelA()
	aResult := make(chan cancellationResult, 1)
	go func() {
		inspection, err := app.Inspect(ctxA, cli.InspectionRequest{})
		aResult <- cancellationResult{inspection, err}
	}()
	select {
	case <-enteredA:
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled operation did not enter provider")
	}

	ctxB := context.WithValue(t.Context(), cancellationOperationKey{}, "sibling")
	bResult := make(chan cancellationResult, 1)
	go func() {
		inspection, err := app.Inspect(ctxB, cli.InspectionRequest{})
		bResult <- cancellationResult{inspection, err}
	}()
	// Scheduling may serialize provider callbacks. B must not need to
	// enter its provider before the first operation is canceled.
	cancelA()
	var bInspection cli.Inspection
	select {
	case result := <-aResult:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("A error = %v, want context.Canceled", result.err)
		}
		if cancellationEntry(result.inspection, "cancelled") {
			t.Fatal("cancelled provider staged entry was published")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("A cancellation did not finish")
	}
	select {
	case result := <-bResult:
		bInspection = result.inspection
		if result.err != nil || result.inspection.Status != cli.InspectionStatusReady {
			t.Fatalf("B = %#v, err = %v", result.inspection.Status, result.err)
		}
		if !cancellationNamespaceComplete(result.inspection) {
			t.Fatal("sibling namespace not complete; absence would be inconclusive")
		}
		if !cancellationEntry(result.inspection, "sibling") {
			t.Fatal("sibling provider entry missing")
		}
		if cancellationEntry(result.inspection, "cancelled") {
			t.Fatal("cancelled entry contaminated sibling")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("B did not finish")
	}

	ctxC := context.WithValue(t.Context(), cancellationOperationKey{}, "later")
	c, err := app.Inspect(ctxC, cli.InspectionRequest{})
	if err != nil || c.Status != cli.InspectionStatusReady {
		t.Fatalf("C = %v err %v", c.Status, err)
	}
	if !cancellationNamespaceComplete(c) {
		t.Fatal("later namespace not complete; absence would be inconclusive")
	}
	if !cancellationEntry(c, "later") {
		t.Fatal("later provider entry missing")
	}
	if cancellationEntry(c, "sibling") {
		t.Fatal("later operation reused sibling entry")
	}
	if !cancellationEntry(bInspection, "sibling") {
		t.Fatal("later materialization invalidated prior detached sibling artifact")
	}
	if cancellationEntry(bInspection, "later") {
		t.Fatal("later provider entry was published into prior sibling artifact")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 3 || calls["cancelled"] != 1 || calls["sibling"] != 1 || calls["later"] != 1 {
		t.Fatalf("provider calls = %#v, want one for A, B, C", calls)
	}
}

func cancellationEntry(inspection cli.Inspection, name string) bool {
	for _, entry := range inspection.CommandEntries {
		if entry.Name == name {
			return true
		}
	}
	return false
}

func cancellationNamespaceComplete(inspection cli.Inspection) bool {
	command, present := inspection.Commands[inspection.Selection.Command.Selected]
	return present && command.NamespaceCompleteness == cli.CommandNamespaceComplete
}
