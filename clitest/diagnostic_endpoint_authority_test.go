package clitest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestEndpointOverflowProvesEndpointPresence(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "endpoint",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	source, control := clitest.SignalSource(options)
	started := make(chan struct{})
	acknowledged := make(chan struct{}, 1)
	run := func(ctx context.Context, cfg *config) error {
		if cfg.Events == nil {
			return errors.New("endpoint not prepared")
		}
		close(started)
		<-ctx.Done()
		return context.Cause(ctx)
	}
	definition := cli.Definition[config]{
		Name: "endpoint-capacity",
		Declare: func(root *cli.CommandBuilder[config]) {
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			emitted := root.Signals.Source(source).Signal("endpoint")
			handle := func(_ context.Context, _ *config, _ cli.SignalEvent) error {
				acknowledged <- struct{}{}
				return nil
			}
			handler := cli.SignalHandler[config]{
				Name:   "acknowledge",
				Handle: handle,
			}
			root.Signals.Policy(root.Signals.Match.On(emitted).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(endpoint).ThenHandle(handler))
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	root := schema.Commands[schema.Root]
	if len(root.SignalPolicies) != 1 {
		t.Fatal("invalid policy premise")
	}
	policy := schema.SignalPolicies[root.SignalPolicies[0]]
	if len(policy.Actions) != 2 || policy.Actions[0].Kind != cli.SignalActionEmit {
		t.Fatal("invalid emit action premise")
	}
	endpoint := policy.Actions[0].EndpointID
	if endpoint == 0 || schema.SignalEndpoints[endpoint].Capacity != cli.SignalBacklogCapacity {
		t.Fatal("invalid endpoint premise")
	}
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-ctx.Done():
		t.Fatal("source not opened")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("handler not started")
	}
	for n := range cli.SignalBacklogCapacity + 1 {
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "endpoint",
			Origin: cli.SignalOriginRuntime,
		}); err != nil {
			t.Fatalf("notification %d: %v", n+1, err)
		}
		if n == cli.SignalBacklogCapacity {
			break
		}
		select {
		case <-acknowledged:
		case err := <-done:
			t.Fatalf("early Run failure: %v", err)
		case <-ctx.Done():
			t.Fatal("action not acknowledged")
		}
	}
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		t.Fatal("overflow did not terminate Run")
	}
	if err == nil {
		t.Fatal("expected endpoint overflow")
	}
	select {
	case <-control.Closed():
	case <-ctx.Done():
		t.Fatal("source not closed")
	}
	report := cli.Diagnostics(err)
	var found bool
	for _, d := range report.Diagnostics {
		if d.Code != cli.DiagnosticSignalOverflow {
			continue
		}
		overflow := d.SignalOverflow
		if found {
			t.Fatal("invalid endpoint overflow premise: found = true, want false")
		}
		if overflow == nil || overflow.EndpointID != endpoint {
			t.Fatal("invalid endpoint overflow premise: overflow == nil || overflow.EndpointID != endpoint = true, want false")
		}
		if overflow.Boundary != cli.SignalOverflowBoundaryEndpoint {
			t.Fatal("invalid endpoint overflow premise: overflow.Boundary != cli.SignalOverflowBoundaryEndpoint = true, want false")
		}
		if overflow.Capacity != cli.SignalBacklogCapacity {
			t.Fatal("invalid endpoint overflow premise: overflow.Capacity != cli.SignalBacklogCapacity = true, want false")
		}
		if overflow.Buffered != cli.SignalBacklogCapacity {
			t.Fatal("invalid endpoint overflow premise: overflow.Buffered != cli.SignalBacklogCapacity = true, want false")
		}

		found = true
	}
	if !found {
		t.Fatal("endpoint overflow report missing or truncated (check 1): found = false, want true")
	}
	if report.Truncated {
		t.Fatal("endpoint overflow report missing or truncated (check 2): report.Truncated = true, want false")
	}

	result := clitest.Diagnostics(err)
	overflow := clitest.Diagnostic(cli.DiagnosticSignalOverflow).SignalOverflow()
	result.Require(t, overflow.EndpointIdentityPresent(), overflow.Boundary(cli.SignalOverflowBoundaryEndpoint))
}
