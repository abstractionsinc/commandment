package conformance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Source admission and Notice delivery are independent failures with distinct
// canonical slots; a terminal receive failure after a notice failure keeps
// both, and an open failure preserves independent caller cancellation.
func TestSignalOpenFailureComposesWithNoticeDeliveryFailure(t *testing.T) {
	t.Parallel()
	t.Run("open failure and caller cancellation", func(t *testing.T) {
		t.Parallel()
		openFailure := errors.New("source open failed")
		caller := errors.New("caller cancellation")
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		var opened, closed, runs int
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			Open: func(context.Context) (cli.SignalStream[string], error) {
				opened++
				cancel(caller)
				return cli.SignalStream[string]{}, openFailure
			},
		}
		definition := cli.Definition[struct{}]{
			Name: "open-cancellation",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				watched := root.Signals.Source(source).Signal("watched")
				root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
			},
			Run: func(context.Context, *struct{}) error { runs++; return nil },
		}
		app := clitest.Compile(t, definition)
		result := app.Run(ctx, cli.RunRequest{})
		if opened != 1 || closed != 0 || runs != 0 {
			t.Fatalf("demand opened=%d closed=%d runs=%d", opened, closed, runs)
		}
		if !errors.Is(result, openFailure) || !errors.Is(result, caller) {
			t.Fatalf("composed failure = %v", result)
		}
		aggregate, ok := result.(interface{ Unwrap() []error })
		if !ok {
			t.Fatalf("want ordered aggregate, got %T", result)
		}
		branches := aggregate.Unwrap()
		if len(branches) < 2 || !errors.Is(branches[0], openFailure) || branches[len(branches)-1] != caller { //nolint:err113,errorlint // Exact canonical caller slot.
			t.Fatalf("canonical source/caller order = %v", branches)
		}
		report := cli.Diagnostics(result)
		codes := map[cli.DiagnosticCode]int{}
		for _, diagnostic := range report.Diagnostics {
			codes[diagnostic.Code]++
		}
		if codes[cli.DiagnosticSignalSourceFailure] != 1 {
			t.Fatalf("diagnostic slots = %v", codes)
		}
	})

	t.Run("notice and receive failure", func(t *testing.T) {
		t.Parallel()
		liveFailure := errors.New("terminal receive failure")
		noticeFailure := errors.New("notice delivery failed")
		noticed := make(chan struct{})
		var opened, runs int
		source := cli.SignalSource[string]{
			Signals: []cli.SignalDescriptor[string]{{Signal: "watched", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			Open: func(context.Context) (cli.SignalStream[string], error) {
				opened++
				return cli.SignalStream[string]{Receive: func(context.Context) (cli.SignalNotification[string], error) {
					// The notice is synthetically delivered before this terminal
					// source failure, so both independent causes are present.
					<-noticed
					return cli.SignalNotification[string]{}, liveFailure
				}}, nil
			},
		}
		definition := cli.Definition[struct{}]{
			Name: "notice-receive",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Advisory.Always(cli.Advisory{Code: "warn", Severity: cli.NoticeSeverityWarning, Message: "warn"})
				watched := root.Signals.Source(source).Signal("watched")
				root.Signals.Policy(root.Signals.Match.On(watched).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Ignore())
			},
			Run: func(context.Context, *struct{}) error { runs++; return nil },
		}
		app := clitest.Compile(t, definition)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error {
			close(noticed)
			return noticeFailure
		}}
		result := app.Run(ctx, request)
		if opened != 1 || runs > 1 {
			t.Fatalf("demand opened=%d runs=%d", opened, runs)
		}
		if !errors.Is(result, liveFailure) || !errors.Is(result, noticeFailure) {
			t.Fatalf("composed failure = %v", result)
		}
		aggregate, ok := result.(interface{ Unwrap() []error })
		if !ok {
			t.Fatalf("want ordered aggregate, got %T", result)
		}
		branches := aggregate.Unwrap()
		if len(branches) < 2 || !errors.Is(branches[0], noticeFailure) || !errors.Is(branches[len(branches)-1], liveFailure) {
			t.Fatalf("canonical notice/source order = %v", branches)
		}
		report := cli.Diagnostics(result)
		codes := map[cli.DiagnosticCode]int{}
		for _, diagnostic := range report.Diagnostics {
			codes[diagnostic.Code]++
		}
		if codes[cli.DiagnosticNoticeDeliveryFailure] != 1 || codes[cli.DiagnosticSignalSourceFailure] != 1 {
			t.Fatalf("diagnostic slots = %v", codes)
		}
	})
}

// A native Reraise callback failure is a signal-action failure with exact
// action/event/phase context; source teardown remains independently observable.
func TestSignalReraiseFailureRetainsExactActionContextAndCleanup(t *testing.T) {
	t.Parallel()
	reraiseFailure := errors.New("native reraise failed")
	cleanupFailure := errors.New("source close failed")
	delivered := make(chan struct{})
	var closed int
	var nativeValue string
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "reload",
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
			Capabilities: cli.SignalSourceCapabilityReraise,
		}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			first := true
			return cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					if first {
						first = false
						<-delivered
						return cli.SignalNotification[string]{Signal: "reload", Origin: cli.SignalOriginRuntime}, nil
					}
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
				Close: func() error { closed++; return cleanupFailure },
			}, nil
		},
		Reraise: func(_ context.Context, value string) error {
			nativeValue = value
			return reraiseFailure
		},
	}
	var semantic cli.Signal
	definition := cli.Definition[struct{}]{
		Name: "reraise-failure",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			semantic = root.Signals.Source(source).Signal("reload")
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Reraise())
		},
		Run: func(ctx context.Context, _ *struct{}) error {
			close(delivered)
			<-ctx.Done()
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := app.Run(ctx, cli.RunRequest{})
	if nativeValue != "reload" || closed != 1 {
		t.Fatalf("native reraise value=%q closes=%d", nativeValue, closed)
	}
	if !errors.Is(result, reraiseFailure) || !errors.Is(result, cleanupFailure) {
		t.Fatalf("reraise/cleanup composition = %v", result)
	}
	aggregate, ok := result.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("want ordered aggregate, got %T", result)
	}
	branches := aggregate.Unwrap()
	if len(branches) < 3 {
		t.Fatalf("action/cleanup branches = %v", branches)
	}
	report := cli.Diagnostics(result)
	if len(report.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v", report.Diagnostics)
	}
	diagnostic := report.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticSignalActionFailure || diagnostic.SignalAction == nil {
		t.Fatalf("action diagnostic = %+v", diagnostic)
	}
	if report.Diagnostics[1].Code != cli.DiagnosticSignalSourceFailure {
		t.Fatalf("cleanup/source diagnostic = %+v", report.Diagnostics[1])
	}
	action := diagnostic.SignalAction
	if action.Action.Kind != cli.SignalActionReraise || action.Index != 0 || action.PolicyID == 0 ||
		action.Event.Signal != semantic || action.Phase != cli.SignalPhaseExecution {
		t.Fatalf("action context = %+v", action)
	}
}

// An accepted notification reaches one application callback; a later terminal
// Receive failure and source Close failure remain independently observable in
// canonical source-before-cleanup order.
func TestSignalAcceptedNotificationThenReceiveFailureComposesCleanup(t *testing.T) {
	t.Parallel()
	liveFailure := errors.New("terminal receive failure")
	cleanupFailure := errors.New("source close failure")
	handled := make(chan struct{})
	var callbacks, closed int
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "once", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			first := true
			return cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					if first {
						first = false
						return cli.SignalNotification[string]{Signal: "once"}, nil
					}
					select {
					case <-handled:
					case <-ctx.Done():
						return cli.SignalNotification[string]{}, ctx.Err()
					}
					return cli.SignalNotification[string]{}, liveFailure
				},
				Close: func() error { closed++; return cleanupFailure },
			}, nil
		},
	}
	definition := cli.Definition[struct{}]{
		Name: "receive-composition",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			once := root.Signals.Source(source).Signal("once")
			root.Signals.Policy(root.Signals.Match.On(once).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(cli.SignalHandler[struct{}]{
				Name: "handle-once",
				Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
					callbacks++
					close(handled)
					return nil
				},
			}))
		},
		Run: func(ctx context.Context, _ *struct{}) error {
			<-ctx.Done()
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := app.Run(ctx, cli.RunRequest{})
	if callbacks != 1 || closed != 1 {
		t.Fatalf("callbacks=%d closes=%d", callbacks, closed)
	}
	if !errors.Is(result, liveFailure) || !errors.Is(result, cleanupFailure) {
		t.Fatalf("receive/cleanup composition = %v", result)
	}
	aggregate, ok := result.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("want ordered aggregate, got %T", result)
	}
	branches := aggregate.Unwrap()
	if len(branches) < 2 || !errors.Is(branches[0], liveFailure) || !errors.Is(branches[len(branches)-1], cleanupFailure) {
		t.Fatalf("receive/cleanup order = %v", branches)
	}
	report := cli.Diagnostics(result)
	if len(report.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v", report.Diagnostics)
	}
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code != cli.DiagnosticSignalSourceFailure {
			t.Fatalf("diagnostic = %+v", diagnostic)
		}
	}
}
