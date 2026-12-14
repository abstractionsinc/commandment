package clitest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalSourceIntegratesWithPublicSignalRuntime(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	descriptor := cli.SignalDescriptor[string]{
		Signal:   "reload",
		Fidelity: cli.SignalSourceDeliveryFidelityExact,
	}
	sourceOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(sourceOptions)
	received := make(chan cli.SignalEvent, 1)
	run := func(ctx context.Context, configuration *config) error {
		select {
		case event := <-configuration.Events:
			received <- event
			return nil
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(2 * time.Second):
			return errors.New("signal endpoint delivery timed out")
		}
	}
	declare := func(root *cli.CommandBuilder[config]) {
		registered := root.Signals.Source(source)
		endpoint := root.Signals.Endpoint(&root.Config.Events)
		match := root.Signals.Match.On(registered.Signal("reload")).During(cli.SignalPhaseExecution).Each()
		plan := root.Signals.Action.Emit(endpoint)
		root.Signals.Policy(match, plan)
	}
	definition := cli.Definition[config]{
		Name:    "signal-integration",
		Run:     run,
		Declare: declare,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	runDone := make(chan error, 1)
	testCtx := t.Context()
	go func() { runDone <- app.Run(testCtx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("clitest.SignalSource was not opened for execution")
	}
	observedAt := time.Unix(10, 0)
	value := cli.SignalNotification[string]{
		Signal:     "reload",
		Origin:     cli.SignalOriginRuntime,
		ObservedAt: observedAt,
	}
	if err := control.Notify(value); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not complete after signal endpoint delivery")
	}
	select {
	case event := <-received:
		if event.BatchSize != 1 {
			t.Fatal("emitted signal event (check 1): event.BatchSize != 1 = true, want false")
		}
		if event.FirstOccurrence != 1 {
			t.Fatal("emitted signal event (check 2): event.FirstOccurrence != 1 = true, want false")
		}
		if event.LastOccurrence != 1 {
			t.Fatal("emitted signal event (check 3): event.LastOccurrence != 1 = true, want false")
		}

	default:
		t.Fatal("Run completed without exposing the routed signal event")
	}
	select {
	case <-control.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("clitest.SignalSource did not close after Run")
	}
}

func TestSignalSourceInstancesRetainSeparateLifetimes(t *testing.T) {
	t.Parallel()
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "first",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	first, firstControl := clitest.SignalSource(options)
	secondOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "second",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	second, secondControl := clitest.SignalSource(secondOptions)
	testCtx := t.Context()
	firstStream, err := first.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := firstStream.Close(); err != nil {
			t.Error(err)
		}
	}()
	select {
	case <-firstControl.Opened():
	default:
		t.Fatal("first fixture not opened")
	}
	select {
	case <-secondControl.Opened():
		t.Fatal("second fixture opened with first")
	default:
	}
	secondStream, err := second.Open(testCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := firstControl.Notify(cli.SignalNotification[string]{
		Signal: "first",
	}); err != nil {
		t.Fatal(err)
	}
	if err := secondControl.Notify(cli.SignalNotification[string]{
		Signal: "second",
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(testCtx, time.Second)
	defer cancel()
	{
		got, err := firstStream.Receive(ctx)
		if err != nil {
			t.Fatal("first delivery (check 1): err is non-nil, want nil")
		}
		if got.Signal != "first" {
			t.Fatal("first delivery (check 2): got.Signal != \"first\" = true, want false")
		}
	}

	{
		got, err := secondStream.Receive(ctx)
		if err != nil {
			t.Fatal("second delivery (check 1): err is non-nil, want nil")
		}
		if got.Signal != "second" {
			t.Fatal("second delivery (check 2): got.Signal != \"second\" = true, want false")
		}
	}

	if err := secondStream.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-secondControl.Closed():
	default:
		t.Fatal("second fixture did not close")
	}
	select {
	case <-firstControl.Closed():
		t.Fatal("first fixture closed with second")
	default:
	}
}
