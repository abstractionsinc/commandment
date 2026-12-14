package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func signalDescriptor[K comparable](signal K, capabilities cli.SignalSourceCapabilities) cli.SignalDescriptor[K] {
	descriptor := cli.SignalDescriptor[K]{
		Signal:       signal,
		Capabilities: capabilities,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	return descriptor
}

// Both constructors retain the declared source domain rather than aliasing the
// caller's slice, and native Reraise availability follows the retained
// capability declaration instead of being manufactured.
func TestSignalFixturesSnapshotDescriptorDomainAndNativeCapability(t *testing.T) {
	t.Parallel()
	want := cli.SignalDescriptor[string]{
		Signal:       "interrupt",
		Classes:      cli.SignalClassInterrupt,
		Reserved:     true,
		Capabilities: cli.SignalSourceCapabilityReraise | cli.SignalSourceCapabilitySender,
		Fidelity:     cli.SignalSourceDeliveryFidelityExact,
	}
	descriptors := []cli.SignalDescriptor[string]{want}
	ordinaryOptions := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	advancedOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	ordinary, _ := clitest.SignalSource(ordinaryOptions)
	advanced, _ := clitest.SignalWatchSource(advancedOptions)
	descriptors[0] = cli.SignalDescriptor[string]{
		Signal:   "mutated",
		Fidelity: cli.SignalSourceDeliveryFidelityCoalesced,
	}
	if len(ordinary.Signals) != 1 || ordinary.Signals[0] != want {
		t.Fatalf("ordinary Signals = %#v, want %#v", ordinary.Signals, []cli.SignalDescriptor[string]{want})
	}
	if len(advanced.Signals) != 1 || advanced.Signals[0] != want {
		t.Fatalf("advanced Signals = %#v, want %#v", advanced.Signals, []cli.SignalDescriptor[string]{want})
	}
	if ordinary.Reraise == nil {
		t.Fatal("ordinary fixture omitted declared native Reraise capability")
	}
	if advanced.Reraise == nil {
		t.Fatal("advanced fixture omitted declared native Reraise capability")
	}
	nonCapable := []cli.SignalDescriptor[string]{signalDescriptor("plain", 0)}
	options := clitest.SignalSourceOptions[string]{
		Signals: nonCapable,
	}
	ordinaryPlain, _ := clitest.SignalSource(options)
	advancedPlainOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: nonCapable,
	}
	advancedPlain, _ := clitest.SignalWatchSource(advancedPlainOptions)
	nonCapable[0].Capabilities = cli.SignalSourceCapabilityReraise
	if ordinaryPlain.Reraise != nil {
		t.Fatal("ordinary fixture exported Reraise without a retained capability")
	}
	if advancedPlain.Reraise != nil {
		t.Fatal("advanced fixture exported Reraise without a retained capability")
	}
}

// An injected Open failure is the caller's exact error and is not a partially
// established source: Opened remains unpublished while a successful Open
// publishes it before returning.
func TestSignalSourceOpenFailureIsExactAndDoesNotPublishOpened(t *testing.T) {
	t.Parallel()
	openFailure := fmt.Errorf("fixture open failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	failingOptions := clitest.SignalSourceOptions[string]{
		Signals:   []cli.SignalDescriptor[string]{descriptor},
		OpenError: openFailure,
	}
	failing, failingControl := clitest.SignalSource(failingOptions)
	ctx := t.Context()
	stream, err := failing.Open(ctx)
	if !errors.Is(err, openFailure) {
		t.Fatalf("failed Open() error = %v, want %v", err, openFailure)
	}
	if stream.Receive != nil || stream.Close != nil {
		t.Fatalf("failed Open() returned stream %#v, want zero stream", stream)
	}
	select {
	case <-failingControl.Opened():
		t.Fatal("failed Open() published Opened")
	default:
	}
	successfulOptions := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	successful, successfulControl := clitest.SignalSource(successfulOptions)
	successfulStream, err := successful.Open(ctx)
	if err != nil {
		t.Fatalf("successful Open() error = %v", err)
	}
	select {
	case <-successfulControl.Opened():
	default:
		t.Fatal("successful Open() did not publish Opened")
	}
	if err := successfulStream.Close(); err != nil {
		t.Fatalf("successful Close() error = %v", err)
	}
}

// Notify is meaningful only for an established ordinary stream. The nil
// terminal failure is rejected without ending the stream, and accepted
// notifications detach the caller's sender metadata.
func TestSignalSourceNotifyRequiresEstablishedStreamAndSnapshotsNotification(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(options)
	earlyNotification := cli.SignalNotification[string]{
		Signal: "interrupt",
	}
	if err := control.Notify(earlyNotification); err == nil {
		t.Fatal("Notify before Open succeeded")
	}
	failure := errors.New("early terminal failure")
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail before Open succeeded")
	}
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := control.Fail(nil); err == nil {
		t.Fatal("Fail(nil) succeeded")
	}
	observedAt := time.Unix(100, 0)
	sender := &cli.SignalSender{
		ProcessID: 41,
	}
	notification := cli.SignalNotification[string]{
		Signal:     "interrupt",
		Origin:     cli.SignalOriginProcess,
		Sender:     sender,
		ObservedAt: observedAt,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatalf("Notify after Open error = %v", err)
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	sender.ProcessID = 99
	got, err := stream.Receive(ctx)
	if err != nil {
		t.Fatalf("Receive() error = %v", err)
	}
	if got.Signal != "interrupt" {
		t.Fatal("Receive() (check 1): got.Signal != \"interrupt\" = true, want false")
	}
	if got.Origin != cli.SignalOriginProcess {
		t.Fatal("Receive() (check 2): got.Origin != cli.SignalOriginProcess = true, want false")
	}

	if !got.ObservedAt.Equal(observedAt) {
		t.Fatalf("Receive() observed time = %v, want %v", got.ObservedAt, observedAt)
	}
	if got.Sender == nil || got.Sender.ProcessID != 41 {
		t.Fatalf("Receive() sender = %#v, want snapshot ProcessID 41", got.Sender)
	}
	got.Sender.ProcessID = -1
	next, err := stream.Receive(ctx)
	if err != nil {
		t.Fatal("second notification: operation returned an error")
	}
	if next.Sender == nil || next.Sender.ProcessID != 41 {
		t.Fatal("second notification: expected sender process ID 41")
	}

	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// Opened reports only successful establishment and Closed reports only the
// Close callback, each observable synchronously at its public boundary.
func TestSignalSourceOpenedAndClosedTrackEstablishmentAndTeardown(t *testing.T) {
	t.Parallel()
	closeFailure := fmt.Errorf("fixture close failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalSource(options)
	select {
	case <-control.Opened():
		t.Fatal("Opened published before Open")
	default:
	}
	select {
	case <-control.Closed():
		t.Fatal("Closed published before Open")
	default:
	}
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	select {
	case <-control.Opened():
	default:
		t.Fatal("successful Open() did not publish Opened")
	}
	select {
	case <-control.Closed():
		t.Fatal("Open() published Closed")
	default:
	}
	if err := stream.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
}

// A terminal failure is delivered after every previously accepted queued
// notification, preserves the exact failure identity once, and rejects later
// stimulus with an error distinct from the failure itself.
func TestSignalSourceFailureOrdersQueueBeforeExactTerminalError(t *testing.T) {
	t.Parallel()
	failure := fmt.Errorf("terminal source failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalSource(options)
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		notification := cli.SignalNotification[string]{
			Signal: signal,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatalf("Notify(%q) error = %v", signal, err)
		}
	}
	if err := control.Fail(failure); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "late",
	}); err == nil {
		t.Fatal("Notify after terminal failure succeeded")
	}
	if err := control.Fail(failure); err == nil {
		t.Fatal("second Fail after terminal failure succeeded")
	}
	for _, want := range []string{"first", "second"} {
		ctx := t.Context()
		got, err := stream.Receive(ctx)
		if err != nil {
			t.Fatal("queued Receive() (check 1): err is non-nil, want nil")
		}
		if got.Signal != want {
			t.Fatal("queued Receive() (check 2): got.Signal != want = true, want false")
		}
	}
	got, err := stream.Receive(ctx)
	if got.Signal != "" {
		t.Fatal("terminal Receive() (check 1): got.Signal != \"\" = true, want false")
	}
	if !errors.Is(err, failure) {
		t.Fatal("terminal Receive() (check 2): !errors.Is(err, failure) = true, want false")
	}

	if _, err := stream.Receive(ctx); err == nil || errors.Is(err, failure) {
		t.Fatalf("post-terminal Receive() error = %v, want a distinct terminal error", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}

// Close is not a failure: it preserves already queued delivery and then ends
// the ordinary stream with cancellation rather than repeating an injected error.
func TestSignalSourceClosePreservesQueuedDeliveryAndEndsWithCancellation(t *testing.T) {
	t.Parallel()
	closeFailure := fmt.Errorf("close fixture failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalSource(options)
	ctx := t.Context()
	stream, err := source.Open(ctx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		notification := cli.SignalNotification[string]{
			Signal: signal,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatalf("Notify(%q) error = %v", signal, err)
		}
	}
	if err := stream.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "late",
	}); err == nil {
		t.Fatal("Notify after Close succeeded")
	}
	for _, want := range []string{"first", "second"} {
		ctx := t.Context()
		got, err := stream.Receive(ctx)
		if err != nil {
			t.Fatal("queued Receive() (check 1): err is non-nil, want nil")
		}
		if got.Signal != want {
			t.Fatal("queued Receive() (check 2): got.Signal != want = true, want false")
		}
	}
	if _, err := stream.Receive(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("post-drain Receive() error = %v, want context.Canceled", err)
	}
}

// A capable ordinary source retains every native callback, including callbacks
// after Close, while Close does not exhaust the future native observation.
func TestSignalSourceNativeReraiseHistorySurvivesClose(t *testing.T) {
	t.Parallel()
	callbackFailure := fmt.Errorf("native callback failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", cli.SignalSourceCapabilityReraise)
	options := clitest.SignalSourceOptions[string]{
		Signals:      []cli.SignalDescriptor[string]{descriptor},
		ReraiseError: callbackFailure,
	}
	source, control := clitest.SignalSource(options)
	testCtx := t.Context()
	stream, err := source.Open(testCtx)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	for _, signal := range []string{"first", "second"} {
		testCtx := t.Context()
		if err := source.Reraise(testCtx, signal); !errors.Is(err, callbackFailure) {
			t.Fatalf("Reraise(%q) error = %v, want %v", signal, err, callbackFailure)
		}
	}
	for index, want := range []string{"first", "second"} {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, index)
		if err != nil {
			t.Fatal("Reraises( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("Reraises( (check 2): ok = false, want true")
		}
		if got != want {
			t.Fatal("Reraises( (check 3): got != want = true, want false")
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := source.Reraise(testCtx, "late"); !errors.Is(err, callbackFailure) {
		t.Fatalf("late Reraise() error = %v, want %v", err, callbackFailure)
	}
	for range 2 {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, 2)
		if err != nil {
			t.Fatal("retained late Reraises(2) (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("retained late Reraises(2) (check 2): ok = false, want true")
		}
		if got != "late" {
			t.Fatal("retained late Reraises(2) (check 3): got != \"late\" = true, want false")
		}
	}
	cause := errors.New("future native callback never occurred")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.Reraises(ctx, 3)
		if ok {
			t.Fatal("future Reraises after Close (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("future Reraises after Close (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	if _, ok, err := control.Reraises(testCtx, -1); ok || err == nil {
		t.Fatalf("negative Reraises index = %t, %v; want an error", ok, err)
	}
}

// The advanced source applies the same post-Close native callback law after its
// subscription is torn down.
func TestSignalWatchSourceNativeReraiseHistorySurvivesClose(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("terminate", cli.SignalSourceCapabilityReraise)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	testCtx := t.Context()
	subscription, err := source.Subscribe(testCtx, 1, []string{"terminate"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := source.Reraise(testCtx, "before"); err != nil {
		t.Fatalf("Reraise(before) error = %v", err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := source.Reraise(testCtx, "after"); err != nil {
		t.Fatalf("Reraise(after) error = %v", err)
	}
	want := []string{"before", "after"}
	for index, signal := range want {
		testCtx := t.Context()
		got, ok, err := control.Reraises(testCtx, index)
		if err != nil {
			t.Fatal("Reraises( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("Reraises( (check 2): ok = false, want true")
		}
		if got != signal {
			t.Fatal("Reraises( (check 3): got != signal = true, want false")
		}
	}
	cause := errors.New("future advanced native callback never occurred")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.Reraises(ctx, len(want))
		if ok {
			t.Fatal("future Reraises after Close (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("future Reraises after Close (check 2): !errors.Is(err, cause) = true, want false")
		}
	}
}

// Without a declared native capability there is no producer that could ever
// supply history, so indexed observation is a definite synchronous absence.
func TestSignalFixturesWithoutNativeCapabilityReportDefiniteAbsence(t *testing.T) {
	t.Parallel()
	descriptors := []cli.SignalDescriptor[string]{signalDescriptor("plain", 0)}
	options := clitest.SignalSourceOptions[string]{
		Signals: descriptors,
	}
	ordinary, ordinaryControl := clitest.SignalSource(options)
	advancedOptions := clitest.SignalWatchSourceOptions[string]{
		Signals: descriptors,
	}
	advanced, advancedControl := clitest.SignalWatchSource(advancedOptions)
	if ordinary.Reraise != nil || advanced.Reraise != nil {
		t.Fatal("fixture exported Reraise for a source with no declared capability")
	}
	for _, observation := range []struct {
		name    string
		observe func(context.Context, int) (string, bool, error)
	}{
		{
			name:    "ordinary",
			observe: ordinaryControl.Reraises,
		},
		{
			name:    "advanced",
			observe: advancedControl.Reraises,
		},
	} {
		t.Run(observation.name, func(t *testing.T) {
			t.Parallel()
			testCtx := t.Context()
			ctx, cancel := context.WithCancelCause(testCtx)
			failure := errors.New("no native callback can occur")
			cancel(failure)
			for _, index := range []int{0, 7} {
				got, ok, err := observation.observe(ctx, index)
				if got != "" {
					t.Fatal("Reraises( (check 1): got != \"\" = true, want false")
				}
				if ok {
					t.Fatal("Reraises( (check 2): ok = true, want false")
				}
				if err != nil {
					t.Fatal("Reraises( (check 3): err is non-nil, want nil")
				}
			}
		})
	}
}

// WatchStates retains only successfully accepted revisions: zero, equal and
// older revisions are rejected without entering history, and both accepted and
// returned signal slices are detached.
func TestSignalWatchSourceWatchStatesTrackMonotonicAcceptedRevisions(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []string{"interrupt"}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 2, initial)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	initial[0] = "caller-mutated"
	if err := subscription.SetWatch(ctx, 0, []string{"interrupt"}); err == nil {
		t.Fatal("SetWatch accepted revision zero")
	}
	if err := subscription.SetWatch(ctx, 2, []string{"interrupt"}); err == nil {
		t.Fatal("SetWatch accepted an equal revision")
	}
	next := []string{"terminate", "reload"}
	if err := subscription.SetWatch(ctx, 4, next); err != nil {
		t.Fatalf("SetWatch(revision 4) error = %v", err)
	}
	next[0] = "caller-mutated"
	first, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) (check 2): ok = false, want true")
	}
	if first.Revision != 2 {
		t.Fatalf("WatchStates(0) (check 3): first.Revision = %v, want %v", first.Revision, 2)
	}
	if !slices.Equal(first.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) (check 4): !slices.Equal(first.Signals, []string{\"interrupt\"}) = true, want false")
	}

	second, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(1) (check 2): ok = false, want true")
	}
	if second.Revision != 4 {
		t.Fatalf("WatchStates(1) (check 3): second.Revision = %v, want %v", second.Revision, 4)
	}
	if !slices.Equal(second.Signals, []string{"terminate", "reload"}) {
		t.Fatal("WatchStates(1) (check 4): !slices.Equal(second.Signals, []string{\"terminate\", \"reload\"}) = true, want false")
	}

	second.Signals[0] = "caller-mutated"
	again, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("replayed WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("replayed WatchStates(1) (check 2): ok = false, want true")
	}
	if again.Revision != 4 {
		t.Fatalf("replayed WatchStates(1) (check 3): again.Revision = %v, want %v", again.Revision, 4)
	}
	if !slices.Equal(again.Signals, []string{"terminate", "reload"}) {
		t.Fatal("replayed WatchStates(1) (check 4): !slices.Equal(again.Signals, []string{\"terminate\", \"reload\"}) = true, want false")
	}

	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	{
		_, ok, err := control.WatchStates(ctx, 2)
		if err != nil {
			t.Fatal("WatchStates(2) after Close (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("WatchStates(2) after Close (check 2): ok = true, want false")
		}
	}
}

// An injected SetWatch failure accepts no revision, so the failed transition is
// absent from retained history even though the initial revision is retained.
func TestSignalWatchSourceFailedUpdateDoesNotEnterWatchHistory(t *testing.T) {
	t.Parallel()
	setWatchFailure := fmt.Errorf("set watch failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:       []cli.SignalDescriptor[string]{descriptor},
		SetWatchError: setWatchFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []string{"interrupt"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := subscription.SetWatch(ctx, 2, []string{"terminate"}); !errors.Is(err, setWatchFailure) {
		t.Fatalf("SetWatch() error = %v, want %v", err, setWatchFailure)
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	initial, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) (check 2): ok = false, want true")
	}
	if initial.Revision != 1 {
		t.Fatalf("WatchStates(0) (check 3): initial.Revision = %v, want %v", initial.Revision, 1)
	}
	if !slices.Equal(initial.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) (check 4): !slices.Equal(initial.Signals, []string{\"interrupt\"}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, 1)
		if err != nil {
			t.Fatal("failed update retained at WatchStates(1) (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("failed update retained at WatchStates(1) (check 2): ok = true, want false")
		}
	}
}

// An injected Subscribe failure establishes no stream and no watch history, so
// stimulus is rejected and an unavailable index remains pending, not absent.
func TestSignalWatchSourceSubscribeFailureEstablishesNoHistory(t *testing.T) {
	t.Parallel()
	subscribeFailure := fmt.Errorf("subscribe failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:        []cli.SignalDescriptor[string]{descriptor},
		SubscribeError: subscribeFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	testCtx := t.Context()
	_, err := source.Subscribe(testCtx, 1, []string{"interrupt"})
	if !errors.Is(err, subscribeFailure) {
		t.Fatalf("Subscribe() error = %v, want %v", err, subscribeFailure)
	}
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "interrupt",
	}); err == nil {
		t.Fatal("Notify succeeded after failed Subscribe")
	}
	failure := errors.New("terminal failure")
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail succeeded after failed Subscribe")
	}
	cause := errors.New("failed subscription has no watch history")
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := control.WatchStates(ctx, 0)
		if ok {
			t.Fatal("WatchStates(0) after failed Subscribe (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("WatchStates(0) after failed Subscribe (check 2): !errors.Is(err, cause) = true, want false")
		}
	}
}

// Every revision accepted before Close remains readable in increasing revision
// order after Close, even with no earlier observation, and returned state is
// detached from both the caller's slices and later reads.
func TestSignalWatchSourceRetainedHistorySurvivesCloseInOrder(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor(0, 0)
	options := clitest.SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	source, control := clitest.SignalWatchSource(options)
	initial := []int{1, 2}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, initial)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	initial[0] = -1
	for revision := cli.SignalWatchRevision(2); revision <= 4; revision++ {
		watch := []int{int(revision), int(revision) + 10}
		ctx := t.Context()
		if err := subscription.SetWatch(ctx, revision, watch); err != nil {
			t.Fatalf("SetWatch(%d) error = %v", revision, err)
		}
		watch[0] = -1
	}
	if err := subscription.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	want := []clitest.SignalWatchState[int]{
		{
			Revision: 1,
			Signals:  []int{1, 2},
		},
		{
			Revision: 2,
			Signals:  []int{2, 12},
		},
		{
			Revision: 3,
			Signals:  []int{3, 13},
		},
		{
			Revision: 4,
			Signals:  []int{4, 14},
		},
	}
	for index, expected := range want {
		ctx := t.Context()
		got, ok, err := control.WatchStates(ctx, index)
		if err != nil {
			t.Fatal("WatchStates( (check 1): err is non-nil, want nil")
		}
		if !ok {
			t.Fatal("WatchStates( (check 2): ok = false, want true")
		}
		if got.Revision != expected.Revision {
			t.Fatal("WatchStates( (check 3): got.Revision != expected.Revision = true, want false")
		}
		if !slices.Equal(got.Signals, expected.Signals) {
			t.Fatal("WatchStates( (check 4): !slices.Equal(got.Signals, expected.Signals) = true, want false")
		}

		got.Signals[0] = -99
	}
	replayed, ok, err := control.WatchStates(ctx, 1)
	if err != nil {
		t.Fatal("replayed WatchStates(1) (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("replayed WatchStates(1) (check 2): ok = false, want true")
	}
	if replayed.Revision != 2 {
		t.Fatalf("replayed WatchStates(1) (check 3): replayed.Revision = %v, want %v", replayed.Revision, 2)
	}
	if !slices.Equal(replayed.Signals, []int{2, 12}) {
		t.Fatal("replayed WatchStates(1) (check 4): !slices.Equal(replayed.Signals, []int{2, 12}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, len(want))
		if err != nil {
			t.Fatal("WatchStates( (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("WatchStates( (check 2): ok = true, want false")
		}
	}
}

// A canceled caller waiting for an unavailable indexed record receives its own
// cause, while an already retained record remains observable and negative
// indexes are rejected.
func TestSignalIndexedObservationCancellationPreservesCauseAndRecords(t *testing.T) {
	t.Parallel()
	descriptor := signalDescriptor(17, cli.SignalSourceCapabilityReraise)
	options := clitest.SignalSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	_, ordinaryControl := clitest.SignalSource(options)
	advancedOptions := clitest.SignalWatchSourceOptions[int]{
		Signals: []cli.SignalDescriptor[int]{descriptor},
	}
	advanced, advancedControl := clitest.SignalWatchSource(advancedOptions)
	cause := errors.New("caller canceled a pending indexed observation")
	testCtx := t.Context()
	ctx, cancel := context.WithCancelCause(testCtx)
	cancel(cause)
	{
		_, ok, err := ordinaryControl.Reraises(ctx, 0)
		if ok {
			t.Fatal("pending ordinary Reraises (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("pending ordinary Reraises (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	{
		_, ok, err := advancedControl.WatchStates(ctx, 0)
		if ok {
			t.Fatal("pending WatchStates (check 1): ok = true, want false")
		}
		if !errors.Is(err, cause) {
			t.Fatal("pending WatchStates (check 2): !errors.Is(err, cause) = true, want false")
		}
	}

	if _, err := advanced.Subscribe(testCtx, 1, []int{17}); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	watch, ok, err := advancedControl.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("retained WatchStates(0) with canceled context (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("retained WatchStates(0) with canceled context (check 2): ok = false, want true")
	}
	if watch.Revision != 1 {
		t.Fatalf("retained WatchStates(0) with canceled context (check 3): watch.Revision = %v, want %v", watch.Revision, 1)
	}
	if !slices.Equal(watch.Signals, []int{17}) {
		t.Fatal("retained WatchStates(0) with canceled context (check 4): !slices.Equal(watch.Signals, []int{17}) = true, want false")
	}

	if _, ok, err := advancedControl.WatchStates(testCtx, -1); ok || err == nil {
		t.Fatalf("negative WatchStates index = %t, %v; want an error", ok, err)
	}
}

// The advanced event feed carries the accepted revision and terminal failure
// identity, ends on that failure, and still requires an explicit Close that
// publishes Closed and retains watch history.
func TestSignalWatchSourceEventsCarryRevisionTerminalFailureAndClose(t *testing.T) {
	t.Parallel()
	failure := fmt.Errorf("terminal watch failure: %w", errors.ErrUnsupported)
	closeFailure := fmt.Errorf("watch close failure: %w", errors.ErrUnsupported)
	descriptor := signalDescriptor("interrupt", 0)
	options := clitest.SignalWatchSourceOptions[string]{
		Signals:    []cli.SignalDescriptor[string]{descriptor},
		CloseError: closeFailure,
	}
	source, control := clitest.SignalWatchSource(options)
	if err := control.Notify(cli.SignalNotification[string]{
		Signal: "interrupt",
	}); err == nil {
		t.Fatal("Notify before Subscribe succeeded")
	}
	if err := control.Fail(failure); err == nil {
		t.Fatal("Fail before Subscribe succeeded")
	}
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 3, []string{"interrupt"})
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	if err := control.Fail(nil); err == nil {
		t.Fatal("Fail(nil) succeeded")
	}
	sender := &cli.SignalSender{
		ProcessID: 17,
		UserID:    18,
		Code:      19,
	}
	observedAt := time.Unix(100, 42)
	notification := cli.SignalNotification[string]{
		Signal:     "interrupt",
		Origin:     cli.SignalOriginProcess,
		Sender:     sender,
		ObservedAt: observedAt,
	}
	if err := control.Notify(notification); err != nil {
		t.Fatalf("Notify() error = %v", err)
	}
	if err := control.Notify(notification); err != nil {
		t.Fatal(err)
	}
	sender.ProcessID = 99
	if err := control.Fail(failure); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if err := control.Notify(notification); err == nil {
		t.Fatal("Notify after terminal failure succeeded")
	}
	if err := subscription.SetWatch(ctx, 4, []string{"terminate"}); err == nil {
		t.Fatal("SetWatch after terminal failure succeeded")
	}
	for range 2 {
		select {
		case event, open := <-subscription.Events:
			got := event.Notification
			if !open {
				t.Fatal("notification event: open = false, want true")
			}
			if event.Kind != cli.SignalSubscriptionEventNotification {
				t.Fatalf("notification event: event.Kind = %v, want %v", event.Kind, cli.SignalSubscriptionEventNotification)
			}
			if event.Revision != 3 {
				t.Fatalf("notification event: event.Revision = %v, want %v", event.Revision, 3)
			}
			if got.Signal != "interrupt" {
				t.Fatal("notification event: got.Signal != \"interrupt\" = true, want false")
			}
			if got.Origin != cli.SignalOriginProcess {
				t.Fatal("notification event: got.Origin != cli.SignalOriginProcess = true, want false")
			}
			if !got.ObservedAt.Equal(observedAt) {
				t.Fatal("notification event: !got.ObservedAt.Equal(observedAt) = true, want false")
			}
			wantSender := cli.SignalSender{
				ProcessID: 17,
				UserID:    18,
				Code:      19,
			}
			if got.Sender == nil || *got.Sender != wantSender {
				t.Fatal("notification event: sender differs from expected sender")
			}

			got.Sender.ProcessID = -1
		case <-time.After(2 * time.Second):
			t.Fatal("advanced notification event did not arrive")
		}
	}
	select {
	case event, open := <-subscription.Events:
		if !open {
			t.Fatal("terminal event (check 1): open = false, want true")
		}
		if event.Kind != cli.SignalSubscriptionEventFailure {
			t.Fatalf("terminal event (check 2): event.Kind = %v, want %v", event.Kind, cli.SignalSubscriptionEventFailure)
		}
		if event.Revision != 3 {
			t.Fatalf("terminal event (check 3): event.Revision = %v, want %v", event.Revision, 3)
		}
		if !errors.Is(event.Err, failure) {
			t.Fatal("terminal event (check 4): !errors.Is(event.Err, failure) = true, want false")
		}

	case <-time.After(2 * time.Second):
		t.Fatal("advanced terminal event did not arrive")
	}
	select {
	case event, open := <-subscription.Events:
		if open {
			t.Fatalf("event after terminal failure = %#v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("advanced event feed did not end after terminal failure")
	}
	select {
	case <-control.Closed():
		t.Fatal("terminal failure published Closed without Close")
	default:
	}
	if err := subscription.Close(); !errors.Is(err, closeFailure) {
		t.Fatalf("Close() error = %v, want %v", err, closeFailure)
	}
	select {
	case <-control.Closed():
	default:
		t.Fatal("Close() did not publish Closed")
	}
	watch, ok, err := control.WatchStates(ctx, 0)
	if err != nil {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 1): err is non-nil, want nil")
	}
	if !ok {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 2): ok = false, want true")
	}
	if watch.Revision != 3 {
		t.Fatalf("WatchStates(0) after terminal failure and Close (check 3): watch.Revision = %v, want %v", watch.Revision, 3)
	}
	if !slices.Equal(watch.Signals, []string{"interrupt"}) {
		t.Fatal("WatchStates(0) after terminal failure and Close (check 4): !slices.Equal(watch.Signals, []string{\"interrupt\"}) = true, want false")
	}

	{
		_, ok, err := control.WatchStates(ctx, 1)
		if err != nil {
			t.Fatal("failed post-terminal revision entered history (check 1): err is non-nil, want nil")
		}
		if ok {
			t.Fatal("failed post-terminal revision entered history (check 2): ok = true, want false")
		}
	}
}
