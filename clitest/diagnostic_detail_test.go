package clitest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticDetailAbsence(t *testing.T) {
	t.Parallel()

	unknown := unknownFlagDiagnostics(t)
	unknownReport, unknownErr := unknown.Inspection()
	if unknownErr == nil {
		t.Fatal("unknown flag unexpectedly produced a successful inspection")
	}
	if len(unknownReport.Diagnostics) != 1 {
		t.Fatalf("unknown flag diagnostics = %+v, want one", unknownReport.Diagnostics)
	}
	if unknownReport.Diagnostics[0].Rule != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 1): unknownReport.Diagnostics[0].Rule is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].SignalAction != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 2): unknownReport.Diagnostics[0].SignalAction is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].SignalOverflow != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 3): unknownReport.Diagnostics[0].SignalOverflow is non-nil, want nil")
	}
	if unknownReport.Diagnostics[0].NoticeDelivery != nil {
		t.Fatal("unknown flag unexpectedly carries structured detail (check 4): unknownReport.Diagnostics[0].NoticeDelivery is non-nil, want nil")
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()),
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).SignalOverflow().DoesNotExist(),
	}
	unknown.Require(t, inspectionExpectations...)

	provider := proofBoundaryProviderApplication(t)
	ctx := t.Context()
	providerResult := clitest.Inspect(ctx, provider, cli.InspectionRequest{})
	providerReport, err := providerResult.Inspection()
	if err == nil {
		t.Fatal("failed provider unexpectedly succeeded")
	}
	var providerDiagnostic cli.Diagnostic
	for _, diagnostic := range providerReport.Diagnostics {
		if diagnostic.Code == cli.DiagnosticCommandProviderFailure {
			providerDiagnostic = diagnostic
			break
		}
	}
	if providerDiagnostic.Code == "" || providerDiagnostic.Span != nil {
		t.Fatalf("provider diagnostic premise = %+v, want a spanless diagnostic", providerDiagnostic)
	}
	providerResult.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
	diagnostics := clitest.Diagnostics(unknownErr)
	{
		report := diagnostics.Report()
		if len(report.Diagnostics) != 1 {
			t.Fatalf("unknown flag unexpectedly carries provider output, replacement, or exit code (check 1): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 1)
		}
		if report.Diagnostics[0].ProviderOutput != nil {
			t.Fatal("unknown flag unexpectedly carries provider output, replacement, or exit code (check 2): report.Diagnostics[0].ProviderOutput is non-nil, want nil")
		}
		if report.Diagnostics[0].Replacement != nil {
			t.Fatal("unknown flag unexpectedly carries provider output, replacement, or exit code (check 3): report.Diagnostics[0].Replacement is non-nil, want nil")
		}
		if report.Diagnostics[0].ExitCode != 0 {
			t.Fatalf("unknown flag unexpectedly carries provider output, replacement, or exit code (check 4): report.Diagnostics[0].ExitCode = %v, want %v", report.Diagnostics[0].ExitCode, 0)
		}
	}
}

func unknownFlagDiagnostics(t *testing.T) clitest.InspectionResult {
	t.Helper()

	type configuration struct{}
	definition := cli.Definition[configuration]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	return clitest.Inspect(ctx, app, request)
}

func TestNoticeDeliveryStructuredFailure(t *testing.T) {
	t.Parallel()

	cause := errors.New("authored notice delivery failure")
	result, delivered := noticeDeliveryDiagnostics(t, cause)
	diagnostic := clitest.Diagnostic(cli.DiagnosticNoticeDeliveryFailure)
	// A failed delivery names the delivered Notice's stable machine Code, not
	// the application AdvisoryCode that the Notice carries separately. The
	// delivered Notice supplies code and path; the producer fixes index 0 and
	// the analysis phase for this single advisory attempt.
	expected := cli.NoticeDeliveryFailure{
		Index:       0,
		Phase:       cli.NoticePhaseAnalysis,
		Code:        delivered.Code,
		CommandPath: append([]string(nil), delivered.CommandPath...),
	}
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		diagnostic.Present(),
		diagnostic.NoticeDeliveryFailure(expected),
		diagnostic.NoticeDelivery().Index(0),
		diagnostic.NoticeDelivery().Phase(cli.NoticePhaseAnalysis),
		diagnostic.NoticeDelivery().Code(cli.NoticeAdvisory),
		diagnostic.NoticeDelivery().CommandPathExactly("serve"),
		clitest.DiagnosticsExactly(diagnostic),
	}
	result.Require(t, diagnosticReportExpectations...)

	snapshotExpected := expected
	snapshotExpected.CommandPath = append([]string(nil), expected.CommandPath...)
	snapshot := diagnostic.NoticeDeliveryFailure(snapshotExpected)
	snapshotExpected.CommandPath[0] = "mutated-after-construction"
	result.Require(t, snapshot)
}

func noticeDeliveryDiagnostics(t *testing.T, cause error) (clitest.DiagnosticsResult, cli.Notice) {
	t.Helper()

	type rootConfiguration struct{}
	type childConfiguration struct{}
	definition := cli.Definition[rootConfiguration]{
		Name: "notice",
		Declare: func(root *cli.CommandBuilder[rootConfiguration]) {
			run := func(context.Context, *childConfiguration) error { return nil }
			command := cli.Command[childConfiguration]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfiguration]) {
					child.Advisory.Always(cli.Advisory{
						Code:     "warning",
						Severity: cli.NoticeSeverityWarning,
						Message:  "warning",
					})
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	var delivered cli.Notice
	ctx := t.Context()
	notify := func(_ context.Context, notice cli.Notice) error {
		delivered = notice
		return cause
	}
	request := cli.RunRequest{
		Args:   []string{"serve"},
		Notify: notify,
	}
	err := app.Run(ctx, request)
	if err == nil {
		t.Fatal("notice delivery failure unexpectedly succeeded")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("notice delivery lost the application cause: %v", err)
	}
	// Independent premise: the failed attempt delivered an advisory Notice
	// whose application classification "warning" is AdvisoryCode while Code is
	// the stable machine class NoticeAdvisory. The structured failure detail
	// must reproduce the delivered code/path, not the declaration code.
	if delivered.Code != cli.NoticeAdvisory {
		t.Fatalf("invalid notice delivery premise (check 1): delivered.Code = %v, want %v", delivered.Code, cli.NoticeAdvisory)
	}
	if delivered.AdvisoryCode != cli.AdvisoryCode("warning") {
		t.Fatal("invalid notice delivery premise (check 2): delivered.AdvisoryCode != cli.AdvisoryCode(\"warning\") = true, want false")
	}
	if len(delivered.CommandPath) != 1 {
		t.Fatalf("invalid notice delivery premise (check 3): len(delivered.CommandPath) = %d, want %d", len(delivered.CommandPath), 1)
	}
	if delivered.CommandPath[0] != "serve" {
		t.Fatal("invalid notice delivery premise (check 4): delivered.CommandPath[0] != \"serve\" = true, want false")
	}

	diagnostics := clitest.Diagnostics(err)
	return diagnostics, delivered
}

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
