package conformance

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A compiled Application is not a provider-output cache. Each operation owns a
// fresh provider execution, its own accepted command entries, and a detached
// inspection snapshot. A later or concurrent publication must not append into a
// retained snapshot's command/index view or expose a command owned only by the
// other operation.
func TestProviderPublicationOperationSnapshotsStayIndependentAcrossConcurrentDemand(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	var block atomic.Bool
	entered := make(chan struct{}, 6)
	release := make(chan struct{})
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				number := calls.Add(1)
				if block.Load() {
					entered <- struct{}{}
					<-release
				}
				batch.Command(cli.Command[struct{}]{
					Name: fmt.Sprintf("dynamic-%d", number),
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	baseline, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("baseline Inspect() error = %v", err)
	}
	if command := publishedDynamicCommand(t, baseline); command != "dynamic-1" {
		t.Fatalf("baseline dynamic command = %q, want dynamic-1", command)
	}

	const workers = 6
	block.Store(true)
	results := make([]cli.Inspection, workers)
	errs := make([]error, workers)
	var group sync.WaitGroup
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	// A wrong implementation may serialize provider demand behind the first
	// blocked callback. Bound that negative case instead of relying on the
	// global Go test timeout, and always release any entered callbacks.
	defer unblock()
	for index := range workers {
		group.Go(func() {
			results[index], errs[index] = app.Inspect(t.Context(), cli.InspectionRequest{})
		})
	}
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for count := range workers {
		select {
		case <-entered:
		case <-deadline.C:
			t.Fatalf("only %d/%d provider callbacks entered concurrently; a serialized or stalled provider must not hang this test", count, workers)
		case <-t.Context().Done():
			t.Fatalf("operation context canceled while waiting for concurrent provider callbacks: %v", t.Context().Err())
		}
	}

	// All child publications are in flight. The parent snapshot observed before
	// them must retain its exact command and accepted provider record.
	if command := publishedDynamicCommand(t, baseline); command != "dynamic-1" {
		t.Fatalf("baseline dynamic command changed during concurrent publication: %q", command)
	}
	unblock()
	finished := make(chan struct{})
	go func() {
		group.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-deadline.C:
		t.Fatal("concurrent operations failed to finish after provider release")
	case <-t.Context().Done():
		t.Fatalf("operation context canceled before concurrent Inspections returned: %v", t.Context().Err())
	}

	seen := map[string]bool{"dynamic-1": true}
	for index := range workers {
		if errs[index] != nil {
			t.Fatalf("concurrent Inspect %d error = %v", index, errs[index])
		}
		command := publishedDynamicCommand(t, results[index])
		if seen[command] {
			t.Fatalf("concurrent operation %d published duplicate or foreign command %q", index, command)
		}
		seen[command] = true
	}
	if len(seen) != workers+1 {
		t.Fatalf("distinct published commands = %d, want %d", len(seen), workers+1)
	}
	if command := publishedDynamicCommand(t, baseline); command != "dynamic-1" {
		t.Fatalf("baseline dynamic command changed after concurrent publication: %q", command)
	}
}

// Successive operations model sibling and grandchild publications over one
// compiled Application. Retained snapshots must keep their own accepted command
// and provider record; a later publication must neither overwrite an earlier
// record nor leak its command into that earlier result.
func TestProviderPublicationRetainedSnapshotsKeepTheirOwnAcceptedRecords(t *testing.T) {
	t.Parallel()
	calls := 0
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls++
				batch.Command(cli.Command[struct{}]{
					Name: fmt.Sprintf("dynamic-%d", calls),
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	snapshots := make([]cli.Inspection, 3)
	for index := range snapshots {
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil {
			t.Fatalf("Inspect operation %d error = %v", index+1, err)
		}
		snapshots[index] = inspection
	}
	for index, inspection := range snapshots {
		want := fmt.Sprintf("dynamic-%d", index+1)
		if command := publishedDynamicCommand(t, inspection); command != want {
			t.Fatalf("retained snapshot %d dynamic command = %q, want %q", index, command, want)
		}
	}
	if calls != len(snapshots) {
		t.Fatalf("provider calls = %d, want %d", calls, len(snapshots))
	}
}

// publishedDynamicCommand verifies the public evidence for one operation's
// single accepted provider publication and returns its command name.
func publishedDynamicCommand(t *testing.T, inspection cli.Inspection) string {
	t.Helper()
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("inspection status = %v, want Ready", inspection.Status)
	}
	if len(inspection.Commands) != 2 {
		t.Fatalf("published command set = %#v, want only root and one dynamic command", inspection.Commands)
	}
	var root, dynamic *cli.CommandInspection
	for _, command := range inspection.Commands {
		switch command.Name {
		case "tool":
			if root != nil {
				t.Fatal("duplicate root in inspection")
			}
			root = &command
			if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
				t.Fatalf("root namespace completeness = %v, want complete", command.NamespaceCompleteness)
			}
		default:
			if dynamic != nil {
				t.Fatalf("extra or foreign command %q in inspection", command.Name)
			}
			dynamic = &command
		}
	}
	if root == nil || dynamic == nil || len(dynamic.Name) < len("dynamic-") || dynamic.Name[:len("dynamic-")] != "dynamic-" {
		t.Fatalf("command set = %#v, want root plus exactly one dynamic-N command", inspection.Commands)
	}
	if dynamic.Parent != root.ID || len(root.Children) != 1 || root.Children[0] != dynamic.ID {
		t.Fatalf("command topology root=%#v dynamic=%#v, want exactly one root-to-child edge", root, dynamic)
	}
	if len(inspection.CommandEntries) != 1 {
		t.Fatalf("published command entries = %#v, want exactly one provider entry", inspection.CommandEntries)
	}
	accepted := 0
	for _, provider := range inspection.CommandProviders {
		if provider.Outcome != cli.CommandProviderOutcomeAccepted {
			t.Fatalf("provider outcome = %v, want accepted", provider.Outcome)
		}
		accepted++
		if len(provider.CommandEntries) != 1 {
			t.Fatalf("accepted provider entries = %#v, want exactly one", provider.CommandEntries)
		}
		entry, ok := inspection.CommandEntries[provider.CommandEntries[0]]
		if !ok {
			t.Fatalf("accepted entry %v missing from inspection", provider.CommandEntries[0])
		}
		if entry.Provider != provider.ID || entry.Origin != cli.DeclarationOriginProvider ||
			entry.Name != dynamic.Name {
			t.Fatalf("accepted entry closure = %#v, provider = %#v, command = %q", entry, provider, dynamic.Name)
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted providers = %d, want exactly one", accepted)
	}
	return dynamic.Name
}

func assertProviderArtifactIdentityClosure(t *testing.T, inspection cli.Inspection) string {
	t.Helper()
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("inspection status = %v, want ready", inspection.Status)
	}
	root, ok := inspection.Commands[inspection.Selection.Command.Root]
	if !ok {
		t.Fatal("inspection selection root missing")
	}
	dynamicName := ""
	for _, childID := range root.Children {
		child, ok := inspection.Commands[childID]
		if !ok {
			t.Fatalf("root child %d missing from Commands", childID)
		}
		if child.Parent != root.ID {
			t.Fatalf("child %d parent = %d, want root %d", childID, child.Parent, root.ID)
		}
		if child.Name == root.Name {
			continue
		}
		if dynamicName != "" {
			t.Fatalf("multiple dynamic children: %q and %q", dynamicName, child.Name)
		}
		dynamicName = child.Name
	}
	if dynamicName == "" {
		t.Fatal("provider did not publish a dynamic child command")
	}
	for entryID, entry := range inspection.CommandEntries {
		if len(entry.TargetPath) == 0 {
			t.Fatalf("entry %d has no target path", entryID)
		}
		target, ok := inspection.Commands[entry.TargetPath[len(entry.TargetPath)-1]]
		if !ok {
			t.Fatalf("entry %d target command %d missing", entryID, entry.TargetPath[len(entry.TargetPath)-1])
		}
		if entry.Origin != cli.DeclarationOriginProvider {
			continue
		}
		if target.Name != dynamicName {
			t.Fatalf("provider entry %d targets %q, want operation-local %q", entryID, target.Name, dynamicName)
		}
		provider, ok := inspection.CommandProviders[entry.Provider]
		if !ok {
			t.Fatalf("provider entry %d provider %d missing", entryID, entry.Provider)
		}
		if !slices.Contains(provider.CommandEntries, entryID) {
			t.Fatalf("provider %d does not list its entry %d", entry.Provider, entryID)
		}
	}
	return dynamicName
}

func TestProviderOperationArtifactsKeepDynamicIdentityOperationLocal(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	definition := cli.Definition[struct{}]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				number := calls.Add(1)
				batch.Command(cli.Command[struct{}]{Name: fmt.Sprintf("dynamic-%d", number)})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	first, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("first Inspect() error = %v", err)
	}
	second, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("second Inspect() error = %v", err)
	}
	firstName := assertProviderArtifactIdentityClosure(t, first)
	secondName := assertProviderArtifactIdentityClosure(t, second)
	if firstName == secondName {
		t.Fatalf("two operations published the same dynamic name %q", firstName)
	}

	// Operation-local identities may coincide numerically. If they do, each
	// artifact must resolve the identity to its own operation's declaration and
	// never join the other operation's dynamic output.
	for entryID, firstEntry := range first.CommandEntries {
		secondEntry, present := second.CommandEntries[entryID]
		if !present {
			continue
		}
		firstTarget := first.Commands[firstEntry.TargetPath[len(firstEntry.TargetPath)-1]]
		secondTarget := second.Commands[secondEntry.TargetPath[len(secondEntry.TargetPath)-1]]
		if firstTarget.Name != firstName || secondTarget.Name != secondName {
			t.Fatalf("shared numeric entry identity %d resolved across operations: first=%q second=%q", entryID, firstTarget.Name, secondTarget.Name)
		}
	}
	for _, command := range first.Commands {
		if command.Name == secondName {
			t.Fatalf("first artifact contains second operation command %q", secondName)
		}
	}
	for _, command := range second.Commands {
		if command.Name == firstName {
			t.Fatalf("second artifact contains first operation command %q", firstName)
		}
	}

	// Re-read the retained first artifact. A later operation must not rejoin or
	// rewrite its dynamic identity.
	third, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil {
		t.Fatalf("third Inspect() error = %v", err)
	}
	if again := assertProviderArtifactIdentityClosure(t, first); again != firstName {
		t.Fatalf("retained first artifact dynamic name = %q, want %q", again, firstName)
	}
	if thirdName := assertProviderArtifactIdentityClosure(t, third); thirdName == firstName || thirdName == secondName {
		t.Fatalf("third operation reused dynamic name %q", thirdName)
	}
}
