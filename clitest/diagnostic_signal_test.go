package clitest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalActionStructuredFailureIdentity(t *testing.T) {
	t.Parallel()

	diagnostics, selected := diagnosticSignalActionFailure(t)
	report := diagnostics.Report()
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].SignalAction == nil {
		t.Fatalf("real Run did not produce one signal-action diagnostic: %+v", report.Diagnostics)
	}
	produced := *report.Diagnostics[0].SignalAction
	diagnostic := clitest.Diagnostic(cli.DiagnosticSignalActionFailure)
	action := diagnostic.SignalAction()

	snapshotExpected := produced
	snapshotExpected.CommandPath = append([]string(nil), produced.CommandPath...)
	snapshot := diagnostic.SignalActionFailure(snapshotExpected)
	snapshotExpected.Action.Name = "mutated-after-construction"

	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		diagnostic.Present(),
		diagnostic.SignalActionFailure(produced),
		snapshot,
		action.PolicyIdentityPresent(),
		action.Index(0),
		action.Phase(cli.SignalPhaseExecution),
		action.CommandPathExactly(),
		action.Action().Kind(cli.SignalActionHandle),
		action.Action().Name("fail-handle"),
		action.Event().Signal(selected),
		action.Event().Origin(cli.SignalOriginRuntime),
		action.Event().Phase(cli.SignalPhaseExecution),
		action.Event().BatchSize(1),
		action.Event().FirstOccurrence(1),
		action.Event().LastOccurrence(1),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)
}

func TestSignalOverflowStructuredFailure(t *testing.T) {
	t.Parallel()

	result := signalOverflowDiagnostics(t)
	diagnostic := clitest.Diagnostic(cli.DiagnosticSignalOverflow)
	expected := cli.SignalOverflowFailure{
		Boundary: cli.SignalOverflowBoundarySource,
		Capacity: 7,
		Buffered: 7,
	}
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		diagnostic.Present(),
		diagnostic.SignalOverflowFailure(expected),
		diagnostic.SignalOverflow().Boundary(cli.SignalOverflowBoundarySource),
		diagnostic.SignalOverflow().Capacity(7),
		diagnostic.SignalOverflow().Buffered(7),
		diagnostic.SignalOverflow().NoEndpoint(),
		clitest.DiagnosticsExactly(diagnostic),
	}
	result.Require(t, diagnosticReportExpectations...)
}

func TestSignalEventObservationMetadata(t *testing.T) {
	t.Parallel()

	observed := time.Unix(1700000600, 17)
	sender := cli.SignalSender{
		ProcessID: 31,
		UserID:    32,
		Code:      33,
	}
	diagnostics, _ := diagnosticSignalActionFailureWithNotification(t, cli.SignalNotification[string]{
		Signal:     "failure",
		Origin:     cli.SignalOriginRuntime,
		Sender:     &sender,
		ObservedAt: observed,
	})
	report := diagnostics.Report()
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].SignalAction == nil {
		t.Fatalf("real Run did not produce one signal-action diagnostic: %+v", report.Diagnostics)
	}
	event := report.Diagnostics[0].SignalAction.Event
	if event.Sender == nil || *event.Sender != sender {
		t.Fatal("signal-action event lost its source observation metadata: sender differs")
	}
	if !event.ObservedAt.Equal(observed) {
		t.Fatalf("signal-action event lost its source observation metadata: observed time = %v, want %v", event.ObservedAt, observed)
	}
	if !event.FirstObservedAt.Equal(observed) {
		t.Fatalf("signal-action event lost its source observation metadata: first observed time = %v, want %v", event.FirstObservedAt, observed)
	}
	if !event.LastObservedAt.Equal(observed) {
		t.Fatalf("signal-action event lost its source observation metadata: last observed time = %v, want %v", event.LastObservedAt, observed)
	}

	action := clitest.Diagnostic(cli.DiagnosticSignalActionFailure).SignalAction()
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		action.Event().Sender(sender),
		action.Event().ObservedAt(observed),
		action.Event().FirstObservedAt(observed),
		action.Event().LastObservedAt(observed),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)
}

func signalOverflowDiagnostics(t *testing.T) clitest.DiagnosticsResult {
	t.Helper()

	type configuration struct{}
	overflow := &cli.SignalSourceOverflowError{
		Capacity: 7,
		Buffered: 7,
	}
	run := func(ctx context.Context, _ *configuration) error {
		<-ctx.Done()
		return context.Cause(ctx)
	}
	definition := cli.Definition[configuration]{
		Name: "overflow",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			open := func(context.Context) (cli.SignalStream[string], error) {
				return cli.SignalStream[string]{}, overflow
			}
			source := cli.SignalSource[string]{
				Signals: []cli.SignalDescriptor[string]{{
					Signal:   "overflow",
					Fidelity: cli.SignalSourceDeliveryFidelityExact,
				}},
				Open: open,
			}
			registered := root.Signals.Source(source)
			match2 := root.Signals.Match.On(registered.Signal("overflow")).Each()
			plan := root.Signals.Action.Ignore()
			root.Signals.Policy(match2, plan)
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 2*time.Second)
	defer cancel()
	err := app.Run(ctx, cli.RunRequest{})
	if err == nil {
		t.Fatal("source open overflow unexpectedly succeeded")
	}
	return clitest.Diagnostics(err)
}

// A real signal-action failure retains its exact action kind/name, policy,
// triggering event, and phase. The fixture controls only the source; the error
// and Diagnostic come from the production Run path.
func TestDiagnosticSignalActionFailureLocators(t *testing.T) {
	t.Parallel()
	diagnostics, selected := diagnosticSignalActionFailure(t)
	report := diagnostics.Report()
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].SignalAction == nil {
		t.Fatalf("real Run did not produce one signal-action diagnostic: %+v", report.Diagnostics)
	}
	failure := report.Diagnostics[0].SignalAction
	if failure.PolicyID == 0 {
		t.Fatal("signal-action diagnostic lost its public identity (check 1): failure.PolicyID == 0 = true, want false")
	}
	if failure.Action.Kind != cli.SignalActionHandle {
		t.Fatalf("signal-action diagnostic lost its public identity (check 2): failure.Action.Kind = %v, want %v", failure.Action.Kind, cli.SignalActionHandle)
	}
	if failure.Action.Name != "fail-handle" {
		t.Fatal("signal-action diagnostic lost its public identity (check 3): failure.Action.Name != \"fail-handle\" = true, want false")
	}
	if failure.Event.Signal != selected {
		t.Fatal("signal-action diagnostic lost its public identity (check 4): failure.Event.Signal != selected = true, want false")
	}

	action := clitest.Diagnostic(cli.DiagnosticSignalActionFailure).SignalAction()
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		action.PolicyIdentityPresent(),
		action.Index(0),
		action.Phase(cli.SignalPhaseExecution),
		action.Action().Kind(cli.SignalActionHandle),
		action.Action().Name("fail-handle"),
		action.Event().Signal(selected),
		action.Event().Origin(cli.SignalOriginRuntime),
		action.Event().Phase(cli.SignalPhaseExecution),
		action.Event().BatchSize(1),
		action.Event().FirstOccurrence(1),
		action.Event().LastOccurrence(1),
		action.Event().NoSender(),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)
}

func diagnosticSignalActionFailure(t *testing.T) (clitest.DiagnosticsResult, cli.Signal) {
	t.Helper()
	return diagnosticSignalActionFailureWithNotification(t, cli.SignalNotification[string]{
		Signal: "failure",
		Origin: cli.SignalOriginRuntime,
	})
}

func diagnosticSignalActionFailureWithNotification(t *testing.T, notification cli.SignalNotification[string]) (clitest.DiagnosticsResult, cli.Signal) {
	t.Helper()
	cause := errors.New("authored action failed")
	called := make(chan struct{}, 1)
	started := make(chan struct{})
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "failure",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
	}
	source, control := clitest.SignalSource(options)
	var selected cli.Signal
	run := func(ctx context.Context, _ *struct{}) error {
		close(started)
		<-ctx.Done()
		return context.Cause(ctx)
	}
	definition := cli.Definition[struct{}]{
		Name: "action-failure",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			selected = root.Signals.Source(source).Signal("failure")
			match := root.Signals.Match.On(selected).During(cli.SignalPhaseExecution).Each()
			handle := func(context.Context, *struct{}, cli.SignalEvent) error {
				called <- struct{}{}
				return cause
			}
			handler := cli.SignalHandler[struct{}]{
				Name:   "fail-handle",
				Handle: handle,
			}
			root.Signals.Policy(match, root.Signals.Action.Handle(handler))
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	testCtx := t.Context()
	ctx, cancel := context.WithTimeout(testCtx, 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-ctx.Done():
		contextErr := ctx.Err()
		t.Fatalf("signal source never opened: %v", contextErr)
	}
	select {
	case <-started:
	case <-ctx.Done():
		contextErr := ctx.Err()
		t.Fatalf("business execution did not start: %v", contextErr)
	}
	if err := control.Notify(notification); err != nil {
		t.Fatalf("fixture notification failed: %v", err)
	}
	select {
	case <-called:
	case <-ctx.Done():
		contextErr := ctx.Err()
		t.Fatalf("authored signal action was not invoked: %v", contextErr)
	}
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		contextErr := ctx.Err()
		t.Fatalf("Run did not settle the action failure: %v", contextErr)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Run lost the action cause: %v", err)
	}
	diagnostics := clitest.Diagnostics(err)
	return diagnostics, selected
}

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
