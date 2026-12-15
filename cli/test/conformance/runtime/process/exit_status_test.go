package conformance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestExitCodePreservesErrorsAndSelectsApplicationPolicy(t *testing.T) {
	t.Parallel()
	cause := errors.New("application failure")
	wrapped := cli.WithExitCode(cause, 23)
	if wrapped == cause { //nolint:errorlint,err113 // The test proves that withExitCode creates a distinct wrapper.
		t.Fatal("WithExitCode did not retain explicit policy wrapper")
	}
	if !errors.Is(wrapped, cause) {
		t.Fatal("WithExitCode did not preserve application error identity")
	}
	if got := cli.ExitCode(wrapped); got != 23 {
		t.Fatalf("ExitCode(WithExitCode(...)) = %d, want 23", got)
	}
	if got := cli.ExitCode(cause); got != 1 {
		t.Fatalf("ExitCode(ordinary failure) = %d, want %d", got, 1)
	}
	if got := cli.ExitCode(nil); got != 0 {
		t.Fatalf("ExitCode(nil) = %d, want 0", got)
	}
	if got := cli.WithExitCode(nil, 17); got != nil {
		t.Fatalf("WithExitCode(nil, ...) = %v, want nil", got)
	}
}

type coincidentalExitCodeError struct {
	err  error
	code int
}

func (err coincidentalExitCodeError) Error() string { return err.err.Error() }

func (err coincidentalExitCodeError) Unwrap() error { return err.err }

func (err coincidentalExitCodeError) ExitCode() int { return err.code }

func TestExitCodeRequiresExplicitApplicationPolicy(t *testing.T) {
	t.Parallel()
	cause := errors.New("application failure")
	ordinary := coincidentalExitCodeError{
		err:  cause,
		code: 91,
	}

	if got := cli.ExitCode(ordinary); got != 1 {
		t.Fatalf("ExitCode(error with coincidental ExitCode method) = %d, want 1", got)
	}
	explicit := cli.WithExitCode(cause, 23)
	outer := coincidentalExitCodeError{
		err:  explicit,
		code: 91,
	}
	if got := cli.ExitCode(outer); got != 23 {
		t.Fatalf("ExitCode(error wrapping explicit policy) = %d, want 23", got)
	}
}

func TestExitCodeRespectsCommandmentIntegrationBarriers(t *testing.T) {
	t.Parallel()

	cause := errors.New("nested application failure")
	application := cli.WithExitCode(cause, 41)
	definition := cli.Definition[struct{}]{
		Name: "integration-barrier",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Advisory.Always(cli.Advisory{
				Code:     "notice",
				Severity: cli.NoticeSeverityWarning,
				Message:  "notice",
			})
		},
		Run: func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Notify: func(context.Context, cli.Notice) error {
			return fmt.Errorf("application notice: %w", application)
		},
	}
	notice := app.Run(t.Context(), request)
	if !errors.Is(notice, cause) {
		t.Fatal("notice integration failure did not preserve nested cause")
	}
	if got := cli.ExitCode(notice); got != 1 {
		t.Fatalf("ExitCode(notice integration failure) = %d, want %d", got, 1)
	}
}

func TestExitCodeUsesCanonicalAggregateOrderWithoutDiscardingCauses(t *testing.T) {
	t.Parallel()
	firstCause := errors.New("first")
	secondCause := errors.New("second")
	first := cli.WithExitCode(firstCause, 31)
	second := cli.WithExitCode(secondCause, 47)
	aggregate := exitStatusTestOrderedErrors{first, second}

	if got := cli.ExitCode(aggregate); got != 31 {
		t.Fatalf("ExitCode(aggregate) = %d, want 31", got)
	}
	if !errors.Is(aggregate, firstCause) || !errors.Is(aggregate, secondCause) {
		t.Fatal("aggregate lost a preserved application cause")
	}
}

type exitStatusTestOrderedErrors []error

func (errs exitStatusTestOrderedErrors) Error() string { return "ordered failures" }

func (errs exitStatusTestOrderedErrors) Unwrap() []error { return append([]error(nil), errs...) }

type cyclicExitStatusError struct{}

func (*cyclicExitStatusError) Error() string { return "cyclic exit-status failure" }

func (err *cyclicExitStatusError) Unwrap() error { return err }

func TestExitCodeTerminatesOnCyclicErrorGraphs(t *testing.T) {
	t.Parallel()
	cycle := &cyclicExitStatusError{}
	if got := cli.ExitCode(cycle); got != 1 {
		t.Fatalf("ExitCode(cycle) = %d, want 1", got)
	}
	// A cyclic sibling must not hide an independent reachable application exit
	// policy. The old generic-status oracle accepted a truncated traversal.
	if got := cli.ExitCode(exitStatusTestOrderedErrors{cycle, cli.WithExitCode(errors.New("later"), 47)}); got != 47 {
		t.Fatalf("ExitCode(cycle before coded branch) = %d, want 47", got)
	}
	if got := cli.ExitCode(exitStatusTestOrderedErrors{cli.WithExitCode(errors.New("first"), 31), cycle}); got != 31 {
		t.Fatalf("ExitCode(coded branch before cycle) = %d, want 31", got)
	}
}

func TestExitCodePreservesWideFiniteAggregatePolicy(t *testing.T) {
	t.Parallel()
	children := make([]error, 5000)
	for index := range children {
		children[index] = errors.New("ordinary")
	}
	children[len(children)-1] = cli.WithExitCode(errors.New("late policy"), 47)
	if got := cli.ExitCode(errors.Join(children...)); got != 47 {
		t.Fatalf("ExitCode(wide finite graph) = %d, want 47", got)
	}
}

func TestExitCodeFrontierExhaustionIsDeterministic(t *testing.T) {
	t.Parallel()
	const frontier = 1 << 16
	children := make([]error, frontier+1)
	for index := range children {
		children[index] = errors.New("ordinary")
	}
	children[len(children)-1] = cli.WithExitCode(errors.New("beyond frontier"), 47)
	if got := cli.ExitCode(errors.Join(children...)); got != 1 {
		t.Fatalf("ExitCode(policy beyond frontier) = %d, want 1", got)
	}
	children[0] = cli.WithExitCode(errors.New("eligible first policy"), 29)
	if got := cli.ExitCode(errors.Join(children...)); got != 29 {
		t.Fatalf("ExitCode(eligible policy before exhausted frontier) = %d, want 29", got)
	}
}

type nonComparableCyclicError []error

func (nonComparableCyclicError) Error() string { return "noncomparable cycle" }

func (err nonComparableCyclicError) Unwrap() []error { return []error(err) }

func TestExitCodeTerminatesOnNoncomparableCyclicError(t *testing.T) {
	t.Parallel()
	cycle := make(nonComparableCyclicError, 1)
	cycle[0] = cycle
	if got := cli.ExitCode(cycle); got != 1 {
		t.Fatalf("ExitCode(noncomparable cycle) = %d, want 1", got)
	}
	policy := cli.WithExitCode(errors.New("eligible sibling"), 47)
	if got := cli.ExitCode(errors.Join(cycle, policy)); got != 47 {
		t.Fatalf("ExitCode(cycle with eligible sibling) = %d, want 47", got)
	}
}

func TestAbortErrorErrorPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   exitStatusSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
	})
	definition := cli.Definition[struct{}]{
		Name: "abort-error",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal(exitStatusSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Abort(7),
			)
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{
			Signals: cli.SignalHost{
				Abort: func(int) error { return nil },
			},
		})
	}()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	_ = control.Notify(cli.SignalNotification[string]{
		Signal: exitStatusSignalNativeInterrupt,
	})
	select {
	case err := <-done:
		if err == nil || err.Error() != "execution aborted with exit code 7" {
			t.Fatalf("error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not abort")
	}
}

func TestAbortErrorExitCodePreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   exitStatusSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
	})
	definition := cli.Definition[struct{}]{
		Name: "abort-code",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal(exitStatusSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Abort(13),
			)
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{
			Signals: cli.SignalHost{
				Abort: func(int) error { return nil },
			},
		})
	}()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	_ = control.Notify(cli.SignalNotification[string]{
		Signal: exitStatusSignalNativeInterrupt,
	})
	var err error
	select {
	case err = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not abort")
	}
	if cli.ExitCode(err) != 13 {
		t.Fatalf("ExitCode = %d err=%v", cli.ExitCode(err), err)
	}
}

type countingUnwrapError struct {
	calls *atomic.Int32
	err   error
}

func (err countingUnwrapError) Error() string { return "counted later branch" }

func (err countingUnwrapError) Unwrap() error {
	err.calls.Add(1)
	return err.err
}

func TestExitCodeAbortDecisionSkipsLaterCanonicalBranches(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: exitStatusSignalNativeInterrupt, Fidelity: cli.SignalSourceDeliveryFidelityExact}},
	})
	definition := cli.Definition[struct{}]{
		Name: "abort-frontier",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal(exitStatusSignalNativeInterrupt)
			root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Abort(29))
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{Signals: cli.SignalHost{Abort: func(int) error { return nil }}})
	}()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	_ = control.Notify(cli.SignalNotification[string]{Signal: exitStatusSignalNativeInterrupt})
	var abortErr error
	select {
	case abortErr = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not abort")
	}
	if abortErr == nil || cli.ExitCode(abortErr) != 29 {
		t.Fatalf("abort error = %v, ExitCode = %d", abortErr, cli.ExitCode(abortErr))
	}

	var calls atomic.Int32
	later := countingUnwrapError{calls: &calls, err: errors.New("later canonical branch")}
	aggregate := exitStatusTestOrderedErrors{errors.New("ordinary terminal leaf"), abortErr, later}
	if got := cli.ExitCode(aggregate); got != 29 {
		t.Fatalf("ExitCode after settled prefix = %d, want 29", got)
	}
	if calls.Load() != 0 {
		t.Fatalf("later canonical branch examined %d times after decisive Abort", calls.Load())
	}

	calls.Store(0)
	withNilAndRepeat := exitStatusTestOrderedErrors{nil, errors.New("ordinary terminal leaf"), abortErr, abortErr, later}
	if got := cli.ExitCode(withNilAndRepeat); got != 29 {
		t.Fatalf("ExitCode with nil and repeated Abort = %d, want 29", got)
	}
	if calls.Load() != 0 {
		t.Fatalf("later canonical branch examined %d times with nil/repeated Abort", calls.Load())
	}

	calls.Store(0)
	unresolvedFirst := exitStatusTestOrderedErrors{later, abortErr}
	if got := cli.ExitCode(unresolvedFirst); got != 29 {
		t.Fatalf("ExitCode with earlier unresolved branch = %d, want 29", got)
	}
	if calls.Load() == 0 {
		t.Fatal("earlier unresolved canonical branch was not examined")
	}
}

type exitTestUnaryError struct{ err error }

func (err exitTestUnaryError) Error() string { return "unary" }

func (err exitTestUnaryError) Unwrap() error { return err.err }

type exitTestMultiError []error

func (errs exitTestMultiError) Error() string { return "multi" }

func (errs exitTestMultiError) Unwrap() []error { return append([]error(nil), errs...) }

func terminalAbortCarrier(err error) error {
	if err == nil {
		return nil
	}
	type multiUnwrap interface {
		error
		Unwrap() []error
	}
	type singleUnwrap interface {
		error
		Unwrap() error
	}
	children, many := err.(multiUnwrap) //nolint:errorlint // Immediate carrier shape is classified directly; errors.As would search wrapped children.
	child, one := err.(singleUnwrap)    //nolint:errorlint // Immediate carrier shape is classified directly; errors.As would search wrapped children.
	if !many && !one && strings.HasPrefix(err.Error(), "execution aborted with exit code ") {
		return err
	}
	if many {
		for _, nested := range children.Unwrap() {
			if carrier := terminalAbortCarrier(nested); carrier != nil {
				return carrier
			}
		}
	}
	if one {
		return terminalAbortCarrier(child.Unwrap())
	}
	return nil
}

func runExitAbortError(t *testing.T, code int) error {
	t.Helper()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: exitStatusSignalNativeInterrupt, Fidelity: cli.SignalSourceDeliveryFidelityExact}},
	})
	definition := cli.Definition[struct{}]{
		Name: "abort-boundary",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal(exitStatusSignalNativeInterrupt)
			root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Abort(code))
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{Signals: cli.SignalHost{Abort: func(int) error { return nil }}})
	}()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	_ = control.Notify(cli.SignalNotification[string]{Signal: exitStatusSignalNativeInterrupt})
	select {
	case err := <-done:
		carrier := terminalAbortCarrier(err)
		if err == nil || carrier == nil || cli.ExitCode(carrier) != code {
			t.Fatalf("abort(%d) error = %v carrier = %v", code, err, carrier)
		}
		return carrier
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not abort")
		return nil
	}
}

// Canonical selection must consume breadth-first enrollment, never admit an
// occurrence. The graph places a canonically earlier Abort just outside the
// eligible frontier while a later Abort remains eligible.
func TestExitCodeBFSEligibilityIsNotMutatedByCanonicalAbort(t *testing.T) {
	t.Parallel()
	earlier := runExitAbortError(t, 31)
	later := runExitAbortError(t, 47)
	ordinary := errors.New("ordinary wide leaf")
	for _, test := range []struct {
		wide int
		want int
	}{
		{65529, 31},
		{65530, 31},
		{65531, 47},
		{65532, 47},
	} {
		wide := make(exitTestMultiError, test.wide)
		for index := range wide {
			wide[index] = ordinary
		}
		graph := exitTestMultiError{
			exitTestUnaryError{err: exitTestUnaryError{err: earlier}},
			later,
			wide,
		}
		if got := cli.ExitCode(graph); got != test.want {
			t.Fatalf("wide=%d earlier Abort occurrence beyond frontier: ExitCode=%d, want %d", test.wide, got, test.want)
		}
	}
}

type countingFrontierError struct {
	calls *atomic.Int32
	err   error
}

func (err countingFrontierError) Error() string { return "counting frontier branch" }

func (err countingFrontierError) Unwrap() error {
	err.calls.Add(1)
	return err.err
}

func TestExitCodeSealedFrontierDoesNotUnwrap(t *testing.T) {
	t.Parallel()
	cause := errors.New("ordinary")
	policy := cli.WithExitCode(cause, 29)
	var calls atomic.Int32
	spy := countingFrontierError{calls: &calls, err: errors.New("late")}
	children := make([]error, 65535)
	children[0] = policy
	for index := 1; index < len(children)-1; index++ {
		children[index] = cause
	}
	children[len(children)-1] = spy
	if got := cli.ExitCode(exitTestMultiError(children)); got != 29 {
		t.Fatalf("ExitCode=%d, want 29", got)
	}
	if calls.Load() != 0 {
		t.Fatalf("sealed frontier examined later branch %d times", calls.Load())
	}
}

func TestExitCodeEarlierAbortInDeepBranchWins(t *testing.T) {
	t.Parallel()
	earlier := runExitAbortError(t, 41)
	later := runExitAbortError(t, 42)
	for depth := range 6 {
		branch := earlier
		for range depth {
			branch = exitTestUnaryError{err: branch}
		}
		graph := exitTestMultiError{branch, later, errors.New("ordinary terminal")}
		if got := cli.ExitCode(graph); got != 41 {
			t.Fatalf("depth=%d ExitCode=%d, want earlier canonical Abort 41", depth, got)
		}
	}
}

func TestExitCodeErrorErrorPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("sentinel")
	if got := cli.WithExitCode(sentinel, 4).Error(); got != "sentinel" {
		t.Fatalf("Error = %q", got)
	}
}

func TestExitCodeErrorUnwrapPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("sentinel")
	if !errors.Is(cli.WithExitCode(sentinel, 4), sentinel) {
		t.Fatal("cause not preserved")
	}
}

func TestExitCodeErrorExitCodePreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	if got := cli.ExitCode(cli.WithExitCode(errors.New("x"), 29)); got != 29 {
		t.Fatalf("ExitCode = %d", got)
	}
}

func TestFindExitCodePreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("outer: %w", cli.WithExitCode(errors.New("inner"), 31))
	if got := cli.ExitCode(err); got != 31 {
		t.Fatalf("ExitCode = %d", got)
	}
	joined := errors.Join(errors.New("plain"), cli.WithExitCode(errors.New("coded"), 37))
	if got := cli.ExitCode(joined); got != 37 {
		t.Fatalf("joined ExitCode = %d", got)
	}
}

func TestAbortErrorTextPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	err := cli.WithExitCode(errors.New("application"), 17)
	if cli.ExitCode(err) != 17 {
		t.Fatalf("ExitCode = %d", cli.ExitCode(err))
	}
}

func TestSignalCancellationErrorTextPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	var err *cli.SignalCancellation
	if err.Error() != "signal canceled primary execution" {
		t.Fatalf("text = %q", err.Error())
	}
}

func TestSignalTerminationErrorTextPreservesExitStatusSemantics(t *testing.T) {
	t.Parallel()
	var nilErr *cli.SignalTermination
	if nilErr.Error() != "execution terminated by signal" {
		t.Fatalf("nil text = %q", nilErr.Error())
	}
	err := cli.TerminatedBy(cli.Signal{})
	if err.Error() != "execution terminated by signal" {
		t.Fatalf("text = %q", err.Error())
	}
}

const (
	exitStatusSignalNativeInterrupt        = "interrupt"
	exitStatusSignalNativeMutated          = "mutated"
	exitStatusSignalNativeDynamic          = "dynamic"
	exitStatusSignalNativeTerminate        = "terminate"
	exitStatusSignalNativeFirst            = "first"
	exitStatusSignalAlienctlName           = "alienctl"
	exitStatusSignalRunFromProcessChildEnv = "COMMANDMENT_SIGNAL_RUN_FROM_PROCESS_CHILD"
)

type countedExitStatusError struct{ calls int }

func (*countedExitStatusError) Error() string     { return "cyclic error" }
func (err *countedExitStatusError) Unwrap() error { err.calls++; return err }

func TestAbortErrorCarriesTextAndExitCode(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{
			{
				Signal:   exitStatusSignalNativeInterrupt,
				Fidelity: cli.SignalSourceDeliveryFidelityExact,
			},
		},
	})
	definition := cli.Definition[struct{}]{
		Name: "abort-error",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal(exitStatusSignalNativeInterrupt)
			root.Signals.Policy(
				root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Abort(13),
			)
		},
		Run: func(ctx context.Context, _ *struct{}) error { <-ctx.Done(); return ctx.Err() },
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(t.Context(), cli.RunRequest{
			Signals: cli.SignalHost{
				Abort: func(int) error { return nil },
			},
		})
	}()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("signal source did not open")
	}
	_ = control.Notify(cli.SignalNotification[string]{
		Signal: exitStatusSignalNativeInterrupt,
	})
	select {
	case err := <-done:
		if err == nil || err.Error() != "execution aborted with exit code 13" {
			t.Fatalf("error = %v", err)
		}
		if got := cli.ExitCode(err); got != 13 {
			t.Fatalf("ExitCode(error) = %d, want 13", got)
		}
		for depth, first := range []error{err, fmt.Errorf("wrapped abort: %w", err)} {
			cycle := &countedExitStatusError{}
			aggregate := exitStatusTestOrderedErrors{nil, first, cycle}
			if got := cli.ExitCode(aggregate); got != 13 || cycle.calls > depth {
				t.Fatalf("decisive Abort status=%d unrelated Unwrap calls=%d", got, cycle.calls)
			}
		}
		// The first canonical branch is not yet decided. A later shallow
		// Abort must not prevent discovery of an eligible earlier policy.
		cycle := &countedExitStatusError{}
		aggregate := exitStatusTestOrderedErrors{cycle, err}
		if got := cli.ExitCode(aggregate); got != 13 || cycle.calls == 0 {
			t.Fatalf("undecided prefix status=%d Unwrap calls=%d", got, cycle.calls)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not abort")
	}
}

func TestNoticeIntegrationExitCodeBarrierAndIndependentCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("notice callback failure")
	calls := 0
	ran := 0
	definition := cli.Definition[struct{}]{Name: "notice-barrier", Declare: func(root *cli.CommandBuilder[struct{}]) {
		root.Advisory.Always(cli.Advisory{Code: "warn", Severity: cli.NoticeSeverityWarning, Message: "warn"})
	}, Run: func(context.Context, *struct{}) error { ran++; return nil }}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{Notify: func(context.Context, cli.Notice) error {
		calls++
		return cli.WithExitCode(cause, 57)
	}}
	err := app.Run(t.Context(), request)
	if calls != 1 || ran != 1 || !errors.Is(err, cause) {
		t.Fatalf("notice integration: calls=%d run=%d err=%v", calls, ran, err)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticNoticeDeliveryFailure).Present())
	if code := cli.ExitCode(err); code != 1 {
		t.Fatalf("integration exit code = %d, want 1", code)
	}
}

func TestDiagnosticsPreservesIndependentCyclicSiblings(t *testing.T) {
	t.Parallel()
	testDefinition := cli.Definition[struct{}]{
		Name: "diagnostics",
		Run:  func(context.Context, *struct{}) error { return nil },
	}
	app := clitest.Compile(t, testDefinition)
	_, first := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--unknown"}})
	_, second := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"unexpected"}})
	if first == nil || second == nil {
		t.Fatal("expected independent inspection failures")
	}
	cycle := &cyclicExitStatusError{}
	report := cli.Diagnostics(errors.Join(cycle, first, second, first))
	if !report.Truncated || len(report.Diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v, want two distinct diagnostics and truncation", report)
	}
	if report.Diagnostics[0].Code != cli.DiagnosticUnknownFlag || report.Diagnostics[1].Code != cli.DiagnosticUnexpectedArgument {
		t.Fatalf("diagnostic order = %+v", report.Diagnostics)
	}
	report = cli.Diagnostics(errors.Join(first, second, first))
	if report.Truncated || len(report.Diagnostics) != 2 {
		t.Fatalf("finite duplicate-wrapper control = %+v", report)
	}
}
