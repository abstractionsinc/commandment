package conformance

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// TestAbortOutranksApplicationAndNoticeExitPolicies verifies that terminal
// Abort outranks an earlier explicit application policy and a Notice
// integration barrier's nested policy.
func TestAbortOutranksApplicationAndNoticeExitPolicies(t *testing.T) {
	t.Parallel()
	descriptors := []cli.SignalDescriptor[string]{
		{
			Signal:   "interrupt",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		},
	}
	sourceOptions := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	source, control := clitest.SignalSource(sourceOptions)
	abortDefinition := cli.Definition[struct{}]{
		Name: "exit-policy-abort-child",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			interrupt := root.Signals.Source(source).Signal("interrupt")
			matcher := root.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each()
			action := root.Signals.Action.Abort(23)
			root.Signals.Policy(matcher, action)
		},
		Run: func(ctx context.Context, _ *struct{}) error {
			<-ctx.Done()
			return ctx.Err()
		},
	}
	abortApp := clitest.Compile(t, abortDefinition)
	abortRequest := cli.RunRequest{
		Signals: cli.SignalHost{
			Abort: func(int) error {
				return nil
			},
		},
	}
	done := make(chan error, 1)
	go func() {
		done <- abortApp.Run(t.Context(), abortRequest)
	}()
	select {
	case <-control.Opened():
	case err := <-done:
		t.Fatalf("Run returned before source open: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("signal source did not open")
	}
	notification := cli.SignalNotification[string]{
		Signal: "interrupt",
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	var abortErr error
	select {
	case abortErr = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not abort")
	}

	noticeCause := errors.New("notice callback failure")
	noticeDefinition := cli.Definition[struct{}]{
		Name: "exit-policy-notice-child",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			advisory := cli.Advisory{
				Code:     "warn",
				Severity: cli.NoticeSeverityWarning,
				Message:  "warn",
			}
			root.Advisory.Always(advisory)
		},
		Run: func(context.Context, *struct{}) error {
			return nil
		},
	}
	noticeApp := clitest.Compile(t, noticeDefinition)
	noticeRequest := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error {
			return cli.WithExitCode(noticeCause, 91)
		},
	}
	noticeErr := noticeApp.Run(t.Context(), noticeRequest)
	if abortErr == nil || noticeErr == nil || !errors.Is(noticeErr, noticeCause) {
		t.Fatalf("composition premises: abort=%v notice=%v", abortErr, noticeErr)
	}

	primaryPolicy := cli.WithExitCode(errors.New("primary policy"), 31)
	composed := exitTestMultiError{primaryPolicy, noticeErr, abortErr}
	code := cli.ExitCode(composed)
	if code != 23 {
		t.Fatalf("abort with primary 31 and notice 91 gave exit code %d, want 23", code)
	}
}

// TestSealedExitFrontierDoesNotUnwrapLaterBranch verifies that a sealed
// eligibility frontier retains the in-frontier policy without expanding
// ineligible branches.
func TestSealedExitFrontierDoesNotUnwrapLaterBranch(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	spy := countingFrontierError{
		calls: &calls,
		err:   errors.New("beyond frontier"),
	}
	children := make(exitTestMultiError, 65535)
	children[0] = cli.WithExitCode(errors.New("eligible"), 29)
	for index := 1; index < len(children)-1; index++ {
		children[index] = errors.New("ordinary")
	}
	children[len(children)-1] = spy

	code := cli.ExitCode(children)
	if code != 29 || calls.Load() != 0 {
		t.Fatalf("exit code %d, later unwraps %d, want 29 and 0", code, calls.Load())
	}
}
