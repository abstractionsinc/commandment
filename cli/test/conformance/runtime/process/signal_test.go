package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringSignalDelayConfig struct{ Delay time.Duration }

type authoringSignalEventsConfig struct{ Events <-chan cli.SignalEvent }

type authoringSignalGateConfig struct{ Gate string }

type authoringSignalSignalConfig struct{ Signal cli.Signal }

func authoringSignalPassiveSource() cli.SignalSource[string] {
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "sent",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(_ context.Context) (cli.SignalStream[string], error) {
			stream := cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
			}
			return stream, nil
		},
	}
	return source
}

func declareAuthoringSignalFixture(root *cli.CommandBuilder[authoringSignalEventsConfig]) {
	root.Signals.Policy(
		root.Signals.Match.Interrupt().During(cli.SignalPhaseExecution).Each().Hint("interrupt"),
		root.Signals.Action.Ignore(),
	)
	root.Signals.Policy(
		root.Signals.Match.Terminate().During(cli.SignalPhaseCleanup).Coalesce(),
		root.Signals.Action.Abort(17),
	)
	events := root.Signals.Endpoint(&root.Config.Events)
	root.Signals.Policy(
		root.Signals.Match.Shutdown().During(cli.SignalPhaseExecution).Latest(),
		root.Signals.Action.Emit(events),
	)
}

func TestAuthoringSignalSignalMatchPreservesSignalAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringSignalEventsConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareAuthoringSignalFixture,
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	first := root.SignalPolicyAt(0)
	second := root.SignalPolicyAt(1)
	third := root.SignalPolicyAt(2)
	clitest.Schema(app).Require(t,
		first.Hint("interrupt"),
		first.ActionAt(0).Kind(cli.SignalActionIgnore),
		second.Aggregation(cli.SignalAggregationCoalesced),
		second.ActionAt(0).Kind(cli.SignalActionAbort),
		second.ActionAt(0).ExitCode(17),
		third.Aggregation(cli.SignalAggregationLatest),
		third.ActionAt(0).Kind(cli.SignalActionEmit),
	)
}

func TestWhenPublishesSignalCondition(t *testing.T) {
	t.Parallel()
	type config = authoringSignalGateConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().When(root.When.Resolved(gate)).Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.Activation().Kind(cli.ConditionExpressionResolved),
		policy.Activation().Destination(clitest.RootCommand().ValueAt(0)),
	)
}

func TestUnlessPublishesNegatedSignalCondition(t *testing.T) {
	t.Parallel()
	type config = authoringSignalGateConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Unless(root.When.Resolved(gate)).Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	activation := clitest.RootCommand().SignalPolicyAt(0).Activation()
	clitest.Schema(app).Require(t,
		activation.Kind(cli.ConditionExpressionNot),
		activation.ChildCount(1),
		activation.ChildAt(0).Kind(cli.ConditionExpressionResolved),
		activation.ChildAt(0).Destination(clitest.RootCommand().ValueAt(0)),
	)
}

func TestExceptOriginExcludesSignalOrigin(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().ExceptOrigin(cli.SignalOriginKernel).Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).
		Require(t, clitest.RootCommand().SignalPolicyAt(0).Selector().ExcludedOriginsExactly(cli.SignalOriginKernel))
}

func TestAtPublishesExactOccurrence(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().At(2).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Occurrence(cli.SignalOccurrenceRange{
		Minimum: 2,
		Maximum: 2,
	}))
}

func TestAtMostPublishesOccurrenceRange(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().AtMost(2).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Occurrence(cli.SignalOccurrenceRange{
		Minimum: 1,
		Maximum: 2,
	}))
}

func TestAtLeastPublishesOccurrenceRange(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(2).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Occurrence(cli.SignalOccurrenceRange{
		Minimum: 2,
		Maximum: 0,
	}))
}

func TestBetweenPublishesOccurrenceRange(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Between(2, 4).Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Occurrence(cli.SignalOccurrenceRange{
		Minimum: 2,
		Maximum: 4,
	}))
}

func TestContinueMatchingPublishesContinuation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().ContinueMatching().Each(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).ContinuesMatching())
}

func TestHintPublishesSignalHint(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Hint("interrupt hint").Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Hint("interrupt hint"))
}

func TestCoalescePublishesCoalescedAggregation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Coalesce(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Aggregation(cli.SignalAggregationCoalesced))
}

func TestLatestPublishesLatestAggregation(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Latest(), root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Aggregation(cli.SignalAggregationLatest))
}

func TestDeferredPublishesDeferredPolicy(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().AtLeast(1).Deferred().Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).Deferred())
}

func TestSendPublishesSignalAction(t *testing.T) {
	t.Parallel()
	target := cli.SignalTarget[struct{}]{
		Name:    "target",
		Deliver: func(context.Context, *struct{}, cli.SignalDelivery) error { return nil },
	}
	var sent cli.Signal
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			sent = root.Signals.Source(authoringSignalPassiveSource()).Signal("sent")
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Send(target, sent))
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(1),
		policy.ActionAt(0).Kind(cli.SignalActionSend),
		policy.ActionAt(0).Name("target"),
		policy.ActionAt(0).Signal(sent),
	)

	t.Run("runtime sends authored signal rather than trigger", func(t *testing.T) {
		t.Parallel()
		source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{
			exactStringSignal("trigger", 0),
			exactStringSignal("sent", 0),
		}})
		started := make(chan struct{})
		delivered := make(chan cli.SignalDelivery, 1)
		var trigger, authored cli.Signal
		definition := cli.Definition[struct{}]{
			Name: "runtime-send",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				scope := root.Signals.Source(source)
				trigger = scope.Signal("trigger")
				authored = scope.Signal("sent")
				target := cli.SignalTarget[struct{}]{Name: "delivered", Deliver: func(_ context.Context, _ *struct{}, delivery cli.SignalDelivery) error {
					delivered <- delivery
					return nil
				}}
				root.Signals.Policy(root.Signals.Match.On(trigger).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Send(target, authored))
			},
			Run: func(ctx context.Context, _ *struct{}) error { close(started); <-ctx.Done(); return ctx.Err() },
		}
		runtime := clitest.Compile(t, definition)
		if trigger == (cli.Signal{}) || authored == (cli.Signal{}) || trigger == authored {
			t.Fatalf("signal identities = trigger %v authored %v, want distinct nonzero", trigger, authored)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		done := make(chan error, 1)
		go func() { done <- runtime.Run(ctx, cli.RunRequest{}) }()
		select {
		case <-control.Opened():
		case <-ctx.Done():
			t.Fatal("source did not open")
		}
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("Run did not enter execution")
		}
		if err := control.Notify(cli.SignalNotification[string]{Signal: "trigger", Origin: cli.SignalOriginRuntime}); err != nil {
			t.Fatal(err)
		}
		select {
		case delivery := <-delivered:
			if delivery.Signal != authored || delivery.Event.Signal != trigger || delivery.Event.Phase != cli.SignalPhaseExecution || delivery.Event.BatchSize != 1 {
				t.Fatalf("Send delivered %#v; want authored %v, triggering %v, Execution singleton", delivery, authored, trigger)
			}
		case err := <-done:
			t.Fatalf("Run returned without Send delivery: %v", err)
		case <-ctx.Done():
			t.Fatal("Send target not called")
		}
		cancel()
		settle := time.NewTimer(2 * time.Second)
		defer settle.Stop()
		select {
		case <-done:
		case <-settle.C:
			t.Fatal("Run did not terminate after cancellation")
		}
		select {
		case <-control.Closed():
		case <-settle.C:
			t.Fatal("source not closed")
		}
	})
}

func TestSendFromPublishesDynamicSignalAction(t *testing.T) {
	t.Parallel()
	type config = authoringSignalSignalConfig
	target := cli.SignalTarget[config]{
		Name:    "target",
		Deliver: func(context.Context, *config, cli.SignalDelivery) error { return nil },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			signal := root.Values.Destination(&root.Config.Signal, cli.Value.Assign[cli.Signal]())
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.SendFrom(target, signal),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(1),
		policy.ActionAt(0).Kind(cli.SignalActionSend),
		policy.ActionAt(0).Name("target"),
		policy.ActionAt(0).SignalValue(clitest.RootCommand().ValueAt(0)),
	)
}

func TestReraisePublishesSignalAction(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Reraise())
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).Require(t, clitest.RootCommand().SignalPolicyAt(0).ActionAt(0).Kind(cli.SignalActionReraise))
}

// assertSignalAppendedAction checks the shared structural contract while
// each caller declares its distinct Handler or Target action semantics.
func assertSignalAppendedAction(t *testing.T, app cli.Application, kind cli.SignalActionKind, name string, delayed bool) {
	t.Helper()
	policy := clitest.RootCommand().SignalPolicyAt(0)
	if delayed {
		clitest.Schema(app).Require(t,
			policy.ActionCount(2), policy.ActionAt(0).Kind(cli.SignalActionCancel),
			policy.ActionAt(1).Kind(kind), policy.ActionAt(1).Name(name),
			policy.ActionAt(1).Delayed(), policy.ActionAt(1).Delay(time.Second))
		return
	}
	clitest.Schema(app).Require(t,
		policy.ActionCount(2), policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(kind), policy.ActionAt(1).Name(name))
}

func TestThenHandleAppendsSignalAction(t *testing.T) {
	t.Parallel()
	handler := cli.SignalHandler[struct{}]{
		Name:   "handle",
		Handle: func(context.Context, *struct{}, cli.SignalEvent) error { return nil },
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Cancel().ThenHandle(handler))
		},
	}
	app := clitest.Compile(t, definition)
	assertSignalAppendedAction(t, app, cli.SignalActionHandle, "handle", false)
}

func TestThenForwardAppendsSignalAction(t *testing.T) {
	t.Parallel()
	target := cli.SignalTarget[struct{}]{
		Name:    "target",
		Deliver: func(context.Context, *struct{}, cli.SignalDelivery) error { return nil },
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Cancel().ThenForward(target))
		},
	}
	app := clitest.Compile(t, definition)
	assertSignalAppendedAction(t, app, cli.SignalActionForward, "target", false)
}

func TestThenSendAppendsSignalAction(t *testing.T) {
	t.Parallel()
	target := cli.SignalTarget[struct{}]{
		Name:    "target",
		Deliver: func(context.Context, *struct{}, cli.SignalDelivery) error { return nil },
	}
	var sent cli.Signal
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			sent = root.Signals.Source(authoringSignalPassiveSource()).Signal("sent")
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().ThenSend(target, sent),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(cli.SignalActionSend),
		policy.ActionAt(1).Name("target"),
		policy.ActionAt(1).Signal(sent),
	)
}

func TestThenSendFromAppendsDynamicSignalAction(t *testing.T) {
	t.Parallel()
	type config = authoringSignalSignalConfig
	target := cli.SignalTarget[config]{
		Name:    "target",
		Deliver: func(context.Context, *config, cli.SignalDelivery) error { return nil },
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			signal := root.Values.Destination(&root.Config.Signal, cli.Value.Assign[cli.Signal]())
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().ThenSendFrom(target, signal),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(cli.SignalActionSend),
		policy.ActionAt(1).Name("target"),
		policy.ActionAt(1).SignalValue(clitest.RootCommand().ValueAt(0)),
	)
}

func TestThenReraiseAppendsSignalAction(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(root.Signals.Match.Interrupt().Each(), root.Signals.Action.Cancel().ThenReraise())
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(cli.SignalActionReraise),
	)
}

func TestAfterAppliesDelayToFollowingSignalAction(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().After(time.Second).Abort(2),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(0).Immediate(),
		policy.ActionAt(1).Kind(cli.SignalActionAbort),
		policy.ActionAt(1).Delayed(),
		policy.ActionAt(1).Delay(time.Second),
		policy.ActionAt(1).ExitCode(2),
	)
}

func TestAfterFromAppliesDynamicDelayToFollowingSignalAction(t *testing.T) {
	t.Parallel()
	type config = authoringSignalDelayConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			delay := root.Values.Destination(&root.Config.Delay, cli.Value.Assign[time.Duration]())
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().AfterFrom(delay).Abort(2),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(cli.SignalActionAbort),
		policy.ActionAt(1).Delayed(),
		policy.ActionAt(1).DelayValue(clitest.RootCommand().ValueAt(0)),
		policy.ActionAt(1).ExitCode(2),
	)
}

func TestCancelPublishesSignalAction(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().After(time.Second).Cancel(),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(0).Immediate(),
		policy.ActionAt(1).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Delayed(),
		policy.ActionAt(1).Delay(time.Second),
	)
}

func TestHandlePublishesSignalAction(t *testing.T) {
	t.Parallel()
	handler := cli.SignalHandler[struct{}]{
		Name:   "handle",
		Handle: func(context.Context, *struct{}, cli.SignalEvent) error { return nil },
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().After(time.Second).Handle(handler),
			)
		},
	}
	app := clitest.Compile(t, definition)
	assertSignalAppendedAction(t, app, cli.SignalActionHandle, "handle", true)
}

func TestForwardPublishesSignalAction(t *testing.T) {
	t.Parallel()
	target := cli.SignalTarget[struct{}]{
		Name:    "target",
		Deliver: func(context.Context, *struct{}, cli.SignalDelivery) error { return nil },
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().After(time.Second).Forward(target),
			)
		},
	}
	app := clitest.Compile(t, definition)
	assertSignalAppendedAction(t, app, cli.SignalActionForward, "target", true)
}

func TestAbortPublishesSignalAction(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Each(),
				root.Signals.Action.Cancel().After(time.Second).Abort(7),
			)
		},
	}
	app := clitest.Compile(t, definition)
	policy := clitest.RootCommand().SignalPolicyAt(0)
	clitest.Schema(app).Require(t,
		policy.ActionCount(2),
		policy.ActionAt(0).Kind(cli.SignalActionCancel),
		policy.ActionAt(1).Kind(cli.SignalActionAbort),
		policy.ActionAt(1).Delayed(),
		policy.ActionAt(1).Delay(time.Second),
		policy.ActionAt(1).ExitCode(7),
	)
}

type signalConcurrencyConfig struct{}

func TestProviderSignalPolicyInspectionDetachesAcrossOperations(t *testing.T) {
	t.Parallel()
	type config = signalConcurrencyConfig
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   signalSignalNativeInterrupt,
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			panic("provider signal source opened during Inspect")
		},
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			interrupt := root.Signals.Source(source).Signal(signalSignalNativeInterrupt)
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Signals.Policy(
							child.Signals.Match.On(interrupt).During(cli.SignalPhaseExecution).Each(),
							child.Signals.Action.Ignore(),
						)
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	first, err := func() (cli.Inspection, error) {
		request := cli.InspectionRequest{
			Args: []string{"remote"},
		}
		proof := clitest.Inspect(t.Context(), app, request)
		proof.Require(t, clitest.InspectionReady())
		return proof.Inspection()
	}()
	if err != nil || len(first.ExecutionAdmission.SignalPolicies) != 1 {
		t.Fatalf("first provider signal policy = %#v err=%v", first.ExecutionAdmission, err)
	}
	id := first.ExecutionAdmission.SignalPolicies[0]
	delete(first.SignalPolicies, id)
	first.ExecutionAdmission.SignalPolicies[0] = 0
	request := cli.InspectionRequest{
		Args: []string{"remote"},
	}
	second, err := app.Inspect(t.Context(), request)
	if err != nil || len(second.ExecutionAdmission.SignalPolicies) != 1 {
		t.Fatalf("second provider signal policy = %#v err=%v", second.ExecutionAdmission, err)
	}
	if _, ok := second.SignalPolicies[second.ExecutionAdmission.SignalPolicies[0]]; !ok {
		t.Fatalf("second provider signal policy is dangling: %#v", second.SignalPolicies)
	}
}

type declarativeSignalConfig struct{}

const (
	signalSignalNativeInterrupt = "interrupt"
	signalSignalNativeMutated   = "mutated"
	signalSignalNativeDynamic   = "dynamic"
	signalSignalNativeTerminate = "terminate"
	signalSignalNativeFirst     = "first"
	signalSignalAlienctlName    = "alienctl"
)

func TestAlienctlDeclarativeSignalSourceEmitRunsFromProcessWithoutBinding(t *testing.T) {
	t.Parallel()
	executable := buildProcessFixture(t, "./testdata/processhost", "processhost")
	data := runProcessHost(t, executable, "", "alienctl-signal")
	var got struct {
		Opened                bool   `json:"opened"`
		Closed                bool   `json:"closed"`
		Delivered             bool   `json:"delivered"`
		DeliveredMatchesAlarm bool   `json:"delivered_matches_alarm"`
		RunHasError           bool   `json:"run_has_error"`
		RunErrorText          string `json:"run_error_text"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode alienctl-signal fact: %v", err)
	}
	if !got.Opened {
		t.Fatal("Definition-owned source was not activated by RunFromProcess")
	}
	if got.RunHasError {
		t.Fatalf("RunFromProcess() = %s", got.RunErrorText)
	}
	if !got.Delivered {
		t.Fatal("RunFromProcess did not deliver the declarative Signal endpoint")
	}
	if !got.DeliveredMatchesAlarm {
		t.Fatal("alienctl received the wrong semantic signal")
	}
	if !got.Closed {
		t.Fatal("Definition-owned source was not closed after RunFromProcess")
	}
}

type signalConfig struct{}

func TestSignalPolicyPreparationIgnoresUnrelatedCommandPolicies(t *testing.T) {
	t.Parallel()
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "signal",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			panic("signal source opened during Inspect")
		},
	}
	definition := cli.Definition[signalConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[signalConfig]) {
			sig := root.Signals.Source(source).Signal("signal")
			root.Signals.Policy(
				root.Signals.Match.On(sig).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Subcommands.Command(cli.Command[signalConfig]{
				Name: "target",
				Declare: func(target *cli.CommandBuilder[signalConfig]) {
					target.Signals.ClearInherited()
					target.Signals.Policy(
						target.Signals.Match.On(sig).During(cli.SignalPhaseExecution).Each(),
						target.Signals.Action.Ignore(),
					)
				},
			})
			root.Subcommands.Command(cli.Command[signalConfig]{
				Name: "bulk",
				Declare: func(bulk *cli.CommandBuilder[signalConfig]) {
					for range 64 {
						bulk.Signals.Policy(
							bulk.Signals.Match.On(sig).During(cli.SignalPhaseExecution).Each(),
							bulk.Signals.Action.Ignore(),
						)
					}
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	target := clitest.RootCommand().Command("target")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"target"},
	}).Require(
		t,
		clitest.InspectionReady(),
		clitest.SelectionPathExactly(clitest.RootCommand(), target),
		clitest.ExecutionAdmission().SignalPoliciesExactly(target.SignalPolicyAt(0)),
	)
}

func TestDeferredSignalWindowsRemainSeparateAcrossExecutionAndCleanup(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sourceOptions := clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("reload", 0)},
		}
		source, control := clitest.SignalSource(sourceOptions)
		executionEntered := make(chan struct{})
		allowHandlerReturn := make(chan struct{})
		cleanupEntered := make(chan struct{})
		allowRelease := make(chan struct{})
		acknowledged := make(chan cli.SignalEvent, 2)
		deferred := make(chan cli.SignalEvent, 2)
		middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			release := cli.DeferSignalActions(ctx)
			err := next(ctx)
			close(cleanupEntered)
			<-allowRelease
			release()
			return err
		}
		acknowledge := func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			acknowledged <- event
			return nil
		}
		recordDeferred := func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			deferred <- event
			return nil
		}
		declare := func(root *cli.CommandBuilder[struct{}]) {
			registered := root.Signals.Source(source)
			signal := registered.Signal("reload")
			ack := cli.SignalHandler[struct{}]{
				Name:   "acknowledge",
				Handle: acknowledge,
			}
			record := cli.SignalHandler[struct{}]{
				Name:   "record-deferred",
				Handle: recordDeferred,
			}
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution, cli.SignalPhaseCleanup).
					Each().
					ContinueMatching(),
				root.Signals.Action.Handle(ack),
			)
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution, cli.SignalPhaseCleanup).
					Deferred().
					Each(),
				root.Signals.Action.Handle(record),
			)
		}
		run := func(context.Context, *struct{}) error {
			close(executionEntered)
			<-allowHandlerReturn
			return nil
		}
		definition := cli.Definition[struct{}]{
			Name:       "alienctl",
			Middleware: []cli.Middleware[struct{}]{middleware},
			Declare:    declare,
			Run:        run,
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{}
		done := make(chan error, 1)

		go func() {
			done <- app.Run(t.Context(), request)
		}()
		<-control.Opened()
		<-executionEntered
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "reload",
		}); err != nil {
			t.Fatalf("Execution Notify() error = %v", err)
		}
		firstAck := <-acknowledged
		if firstAck.Phase != cli.SignalPhaseExecution {
			t.Fatalf("first acknowledged phase = %v, want Execution", firstAck.Phase)
		}
		close(allowHandlerReturn)
		<-cleanupEntered
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "reload",
		}); err != nil {
			t.Fatalf("Cleanup Notify() error = %v", err)
		}
		secondAck := <-acknowledged
		if secondAck.Phase != cli.SignalPhaseCleanup {
			t.Fatalf("second acknowledged phase = %v, want Cleanup", secondAck.Phase)
		}
		close(allowRelease)

		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		first := <-deferred
		second := <-deferred
		if first.Phase != cli.SignalPhaseExecution || first.BatchSize != 1 {
			t.Fatalf("first deferred event = %#v, want Execution singleton", first)
		}
		if second.Phase != cli.SignalPhaseCleanup || second.BatchSize != 1 {
			t.Fatalf("second deferred event = %#v, want Cleanup singleton", second)
		}
		synctest.Wait()
		select {
		case extra := <-deferred:
			t.Fatalf("unexpected third deferred event = %#v", extra)
		default:
		}
	})
}

func TestUnreleasedDeferredSignalWindowIsDiscardedAtShutdown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sourceOptions := clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("reload", 0)},
		}
		source, control := clitest.SignalSource(sourceOptions)
		executionEntered := make(chan struct{})
		allowHandlerReturn := make(chan struct{})
		acknowledged := make(chan cli.SignalEvent, 1)
		deferred := make(chan cli.SignalEvent, 1)
		middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
			_ = cli.DeferSignalActions(ctx)
			return next(ctx)
		}
		acknowledge := func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			acknowledged <- event
			return nil
		}
		recordDeferred := func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			deferred <- event
			return nil
		}
		declare := func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal("reload")
			ack := cli.SignalHandler[struct{}]{
				Name:   "acknowledge",
				Handle: acknowledge,
			}
			record := cli.SignalHandler[struct{}]{
				Name:   "record-deferred",
				Handle: recordDeferred,
			}
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution).
					Each().
					ContinueMatching(),
				root.Signals.Action.Handle(ack),
			)
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution).
					Deferred().
					Each(),
				root.Signals.Action.Handle(record),
			)
		}
		run := func(context.Context, *struct{}) error {
			close(executionEntered)
			<-allowHandlerReturn
			return nil
		}
		definition := cli.Definition[struct{}]{
			Name:       "alienctl",
			Middleware: []cli.Middleware[struct{}]{middleware},
			Declare:    declare,
			Run:        run,
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{}
		done := make(chan error, 1)

		go func() {
			done <- app.Run(t.Context(), request)
		}()
		<-control.Opened()
		<-executionEntered
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "reload",
		}); err != nil {
			t.Fatalf("Notify() error = %v", err)
		}
		ack := <-acknowledged
		if ack.Phase != cli.SignalPhaseExecution {
			t.Fatalf("acknowledged phase = %v, want Execution", ack.Phase)
		}
		close(allowHandlerReturn)
		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		synctest.Wait()
		select {
		case event := <-deferred:
			t.Fatalf("unreleased deferred event dispatched = %#v", event)
		default:
		}
	})
}

func TestUnadmittedDelayedSignalActionIsDiscardedAtShutdown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sourceOptions := clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("reload", 0)},
		}
		source, control := clitest.SignalSource(sourceOptions)
		executionEntered := make(chan struct{})
		allowHandlerReturn := make(chan struct{})
		acknowledged := make(chan cli.SignalEvent, 1)
		var delayedCalls atomic.Int32
		acknowledge := func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			acknowledged <- event
			return nil
		}
		immediate := func(context.Context, *struct{}, cli.SignalEvent) error {
			return nil
		}
		delayed := func(context.Context, *struct{}, cli.SignalEvent) error { //nolint:unparam // A successful delayed action must satisfy the public error-returning handler signature.
			delayedCalls.Add(1)
			return nil
		}
		declare := func(root *cli.CommandBuilder[struct{}]) {
			signal := root.Signals.Source(source).Signal("reload")
			ack := cli.SignalHandler[struct{}]{
				Name:   "acknowledge",
				Handle: acknowledge,
			}
			immediateHandler := cli.SignalHandler[struct{}]{
				Name:   "immediate",
				Handle: immediate,
			}
			delayedHandler := cli.SignalHandler[struct{}]{
				Name:   "delayed",
				Handle: delayed,
			}
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution).
					Each().
					ContinueMatching(),
				root.Signals.Action.Handle(ack),
			)
			root.Signals.Policy(
				root.Signals.Match.On(signal).
					During(cli.SignalPhaseExecution).
					Each(),
				root.Signals.Action.Handle(immediateHandler).
					After(time.Hour).
					Handle(delayedHandler),
			)
		}
		run := func(context.Context, *struct{}) error {
			close(executionEntered)
			<-allowHandlerReturn
			return nil
		}
		definition := cli.Definition[struct{}]{
			Name:    "alienctl",
			Declare: declare,
			Run:     run,
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{}
		done := make(chan error, 1)

		go func() {
			done <- app.Run(t.Context(), request)
		}()
		<-control.Opened()
		<-executionEntered
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "reload",
		}); err != nil {
			t.Fatalf("Notify() error = %v", err)
		}
		<-acknowledged
		close(allowHandlerReturn)
		if err := <-done; err != nil {
			t.Fatalf("Run() error = %v", err)
		}
		synctest.Wait()
		if got := delayedCalls.Load(); got != 0 {
			t.Fatalf("delayed calls after shutdown = %d, want 0", got)
		}
	})
}

func TestResolutionCancelStopsPostRuleAdvisoryAnalysis(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		sourceOptions := clitest.SignalSourceOptions[string]{
			Signals: []cli.SignalDescriptor[string]{exactStringSignal("interrupt", 0)},
		}
		source, control := clitest.SignalSource(sourceOptions)
		ruleEntered := make(chan struct{})
		var advisoryCalls atomic.Int32
		var handlerCalls atomic.Int32
		checkRule := func(ctx context.Context, _ *struct{}, _ cli.Dependencies) (bool, error) { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			close(ruleEntered)
			<-ctx.Done()
			return true, nil
		}
		detectAdvisory := func(context.Context, *struct{}, cli.Dependencies) (bool, error) { //nolint:unparam // Required callback signature; this test intentionally exercises successful callbacks.
			advisoryCalls.Add(1)
			return true, nil
		}
		advisory := cli.Advisory{
			Code:     "post-cancel",
			Severity: cli.NoticeSeverityInformation,
			Message:  "must remain cold",
		}
		declare := func(root *cli.CommandBuilder[struct{}]) {
			registered := root.Signals.Source(source)
			root.Signals.Policy(
				root.Signals.Match.On(registered.Signal("interrupt")).
					During(cli.SignalPhaseResolution).
					Each(),
				root.Signals.Action.Cancel(),
			)
			root.Rule.Check("wait-for-cancel", checkRule)
			root.Advisory.Detect(detectAdvisory, advisory)
		}
		run := func(context.Context, *struct{}) error {
			handlerCalls.Add(1)
			return nil
		}
		definition := cli.Definition[struct{}]{
			Name:    "alienctl",
			Declare: declare,
			Run:     run,
		}
		app := clitest.Compile(t, definition)
		request := cli.RunRequest{}
		done := make(chan error, 1)

		go func() {
			done <- app.Run(t.Context(), request)
		}()
		<-control.Opened()
		<-ruleEntered
		if err := control.Notify(cli.SignalNotification[string]{
			Signal: "interrupt",
		}); err != nil {
			t.Fatalf("Notify() error = %v", err)
		}
		err := <-done
		if _, ok := errors.AsType[*cli.SignalCancellation](err); !ok {
			t.Fatalf("Run() error = %v, want SignalCancellation", err)
		}
		if got := advisoryCalls.Load(); got != 0 {
			t.Fatalf("Advisory calls after Resolution cancellation = %d, want 0", got)
		}
		if got := handlerCalls.Load(); got != 0 {
			t.Fatalf("Run handler calls after Resolution cancellation = %d, want 0", got)
		}
	})
}

type authoringSignalPolicyConfig struct {
	Delay  time.Duration
	Gate   string
	Signal cli.Signal
}

func TestSignalPolicyAuthoringProjectsMatchSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringSignalPolicyConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().When(root.When.Resolved(gate)).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Unless(root.When.Resolved(gate)).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Signals.Policy(
				root.Signals.Match.Interrupt().ExceptOrigin(cli.SignalOriginKernel).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Signals.Policy(root.Signals.Match.Interrupt().At(2).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().AtMost(2).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(2).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().Between(2, 4).Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().ContinueMatching().Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().Hint("interrupt hint").Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Coalesce(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Latest(), root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.Interrupt().AtLeast(1).Deferred().Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(
				root.Signals.Match.Interrupt().Origin(
					cli.SignalOriginTerminal, cli.SignalOriginKernel, cli.SignalOriginChild, cli.SignalOriginRuntime,
				).Each(),
				root.Signals.Action.Ignore(),
			)
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	when := root.SignalPolicyAt(0).Activation()
	unless := root.SignalPolicyAt(1).Activation()
	clitest.Schema(app).Require(t,
		root.SignalPoliciesExactly(
			root.SignalPolicyAt(0), root.SignalPolicyAt(1), root.SignalPolicyAt(2), root.SignalPolicyAt(3),
			root.SignalPolicyAt(4), root.SignalPolicyAt(5), root.SignalPolicyAt(6), root.SignalPolicyAt(7),
			root.SignalPolicyAt(8), root.SignalPolicyAt(9), root.SignalPolicyAt(10), root.SignalPolicyAt(11),
			root.SignalPolicyAt(12),
		),
		when.Kind(cli.ConditionExpressionResolved),
		when.Destination(root.ValueAt(0)),
		unless.Kind(cli.ConditionExpressionNot),
		unless.ChildCount(1),
		unless.ChildAt(0).Kind(cli.ConditionExpressionResolved),
		unless.ChildAt(0).Destination(root.ValueAt(0)),
		root.SignalPolicyAt(2).Selector().ExcludedOriginsExactly(cli.SignalOriginKernel),
		root.SignalPolicyAt(3).Occurrence(cli.SignalOccurrenceRange{
			Minimum: 2,
			Maximum: 2,
		}),
		root.SignalPolicyAt(4).Occurrence(cli.SignalOccurrenceRange{
			Minimum: 1,
			Maximum: 2,
		}),
		root.SignalPolicyAt(5).Occurrence(cli.SignalOccurrenceRange{
			Minimum: 2,
		}),
		root.SignalPolicyAt(6).Occurrence(cli.SignalOccurrenceRange{
			Minimum: 2,
			Maximum: 4,
		}),
		root.SignalPolicyAt(7).ContinuesMatching(),
		root.SignalPolicyAt(8).Hint("interrupt hint"),
		root.SignalPolicyAt(9).Aggregation(cli.SignalAggregationCoalesced),
		root.SignalPolicyAt(10).Aggregation(cli.SignalAggregationLatest),
		root.SignalPolicyAt(11).Deferred(),
		root.SignalPolicyAt(12).Selector().OriginsExactly(
			cli.SignalOriginTerminal, cli.SignalOriginKernel, cli.SignalOriginChild, cli.SignalOriginRuntime,
		),
	)
}

func TestSignalActionAuthoringProjectsSequencesAndDynamicOperands(t *testing.T) {
	t.Parallel()
	type config = authoringSignalPolicyConfig
	target := cli.SignalTarget[config]{
		Name:    "target",
		Deliver: func(context.Context, *config, cli.SignalDelivery) error { return nil },
	}
	handler := cli.SignalHandler[config]{
		Name:   "handle",
		Handle: func(context.Context, *config, cli.SignalEvent) error { return nil },
	}
	var sent cli.Signal
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			sent = root.Signals.Source(authoringSignalPassiveSource()).Signal("sent")
			signal := root.Values.Destination(&root.Config.Signal, cli.Value.Assign[cli.Signal]()).Sensitive()
			delay := root.Values.Destination(&root.Config.Delay, cli.Value.Assign[time.Duration]()).Sensitive()
			match := func() cli.SignalMatch[config] { return root.Signals.Match.Interrupt().Each() }

			root.Signals.Policy(match(), root.Signals.Action.Send(target, sent))
			root.Signals.Policy(match(), root.Signals.Action.SendFrom(target, signal))
			root.Signals.Policy(match(), root.Signals.Action.Reraise())
			root.Signals.Policy(
				match(),
				root.Signals.Action.Cancel().
					ThenHandle(handler).
					ThenForward(target).
					ThenSend(target, sent).
					ThenSendFrom(target, signal).
					ThenReraise(),
			)
			root.Signals.Policy(match(), root.Signals.Action.Cancel().After(time.Second).Abort(2))
			root.Signals.Policy(match(), root.Signals.Action.Cancel().AfterFrom(delay).Handle(handler))
			root.Signals.Policy(match(), root.Signals.Action.Cancel())
			root.Signals.Policy(match(), root.Signals.Action.Handle(handler))
			root.Signals.Policy(match(), root.Signals.Action.Forward(target))
			root.Signals.Policy(match(), root.Signals.Action.Abort(7))
		},
	}
	app := clitest.Compile(t, definition)

	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.SignalPolicyAt(0).ActionCount(1),
		root.SignalPolicyAt(0).ActionAt(0).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(0).ActionAt(0).Name("target"),
		root.SignalPolicyAt(0).ActionAt(0).Signal(sent),
		root.SignalPolicyAt(1).ActionAt(0).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(1).ActionAt(0).Name("target"),
		root.SignalPolicyAt(1).ActionAt(0).SignalValue(root.ValueAt(0)),
		root.SignalPolicyAt(1).ActionAt(0).Sensitive(),
		root.SignalPolicyAt(1).ActionAt(0).SignalRedacted(),
		root.SignalPolicyAt(2).ActionAt(0).Kind(cli.SignalActionReraise),

		root.SignalPolicyAt(3).ActionCount(6),
		root.SignalPolicyAt(3).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(3).ActionAt(1).Kind(cli.SignalActionHandle),
		root.SignalPolicyAt(3).ActionAt(1).Name("handle"),
		root.SignalPolicyAt(3).ActionAt(2).Kind(cli.SignalActionForward),
		root.SignalPolicyAt(3).ActionAt(2).Name("target"),
		root.SignalPolicyAt(3).ActionAt(3).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(3).ActionAt(3).Signal(sent),
		root.SignalPolicyAt(3).ActionAt(4).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(3).ActionAt(4).SignalValue(root.ValueAt(0)),
		root.SignalPolicyAt(3).ActionAt(5).Kind(cli.SignalActionReraise),

		root.SignalPolicyAt(4).ActionCount(2),
		root.SignalPolicyAt(4).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(4).ActionAt(0).Immediate(),
		root.SignalPolicyAt(4).ActionAt(1).Kind(cli.SignalActionAbort),
		root.SignalPolicyAt(4).ActionAt(1).Delayed(),
		root.SignalPolicyAt(4).ActionAt(1).Delay(time.Second),
		root.SignalPolicyAt(4).ActionAt(1).ExitCode(2),

		root.SignalPolicyAt(5).ActionCount(2),
		root.SignalPolicyAt(5).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(5).ActionAt(1).Kind(cli.SignalActionHandle),
		root.SignalPolicyAt(5).ActionAt(1).Name("handle"),
		root.SignalPolicyAt(5).ActionAt(1).Delayed(),
		root.SignalPolicyAt(5).ActionAt(1).DelayValue(root.ValueAt(1)),
		root.SignalPolicyAt(5).ActionAt(1).Sensitive(),
		root.SignalPolicyAt(5).ActionAt(1).DelayRedacted(),

		root.SignalPolicyAt(6).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(7).ActionAt(0).Kind(cli.SignalActionHandle),
		root.SignalPolicyAt(7).ActionAt(0).Name("handle"),
		root.SignalPolicyAt(8).ActionAt(0).Kind(cli.SignalActionForward),
		root.SignalPolicyAt(8).ActionAt(0).Name("target"),
		root.SignalPolicyAt(9).ActionAt(0).Kind(cli.SignalActionAbort),
		root.SignalPolicyAt(9).ActionAt(0).ExitCode(7),
	)
}

// A failed user action must retain its exact public kind and source identity,
// even though all action failures share one diagnostic code.
func TestSignalActionFailureProjectsExactAuthoredKind(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		kind cli.SignalActionKind
	}{
		{"handle", cli.SignalActionHandle},
		{"forward", cli.SignalActionForward},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cause := errors.New("authored action failed")
			called := make(chan struct{}, 1)
			started := make(chan struct{})
			source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("failure", 0)}})
			var selected cli.Signal
			definition := cli.Definition[struct{}]{Name: "action-failure", Declare: func(root *cli.CommandBuilder[struct{}]) {
				selected = root.Signals.Source(source).Signal("failure")
				match := root.Signals.Match.On(selected).During(cli.SignalPhaseExecution).Each()
				if tc.kind == cli.SignalActionHandle {
					root.Signals.Policy(match, root.Signals.Action.Handle(cli.SignalHandler[struct{}]{Name: "fail-handle", Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
						called <- struct{}{}
						return cause
					}}))
				} else {
					root.Signals.Policy(match, root.Signals.Action.Forward(cli.SignalTarget[struct{}]{Name: "fail-forward", Deliver: func(context.Context, *struct{}, cli.SignalDelivery) error {
						called <- struct{}{}
						return cause
					}}))
				}
			}, Run: func(ctx context.Context, _ *struct{}) error { close(started); <-ctx.Done(); return context.Cause(ctx) }}
			app := clitest.Compile(t, definition)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
			select {
			case <-control.Opened():
			case <-ctx.Done():
				t.Fatal("signal source never opened")
			}
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("business execution did not start")
			}
			if err := control.Notify(cli.SignalNotification[string]{Signal: "failure", Origin: cli.SignalOriginRuntime}); err != nil {
				t.Fatal(err)
			}
			select {
			case <-called:
			case <-ctx.Done():
				t.Fatal("authored signal action not invoked")
			}
			var err error
			select {
			case err = <-done:
			case <-ctx.Done():
				t.Fatal("Run did not settle action failure")
			}
			if !errors.Is(err, cause) {
				t.Fatalf("Run lost action cause: %v", err)
			}
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticSignalActionFailure || report.Diagnostics[0].SignalAction == nil {
				t.Fatalf("wrong action failure classification: %#v", report.Diagnostics)
			}
			action := report.Diagnostics[0].SignalAction
			if action.Action.Kind != tc.kind || action.Index != 0 || action.PolicyID == 0 || action.Event.Signal != selected || action.Phase != cli.SignalPhaseExecution {
				t.Fatalf("wrong authored action identity: %#v; want %v signal %v", action, tc.kind, selected)
			}
		})
	}
}

func TestPositiveDelayedSignalActionFiresOnceAfterImmediate(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("escalate", 0)}})
	started := make(chan struct{})
	immediateCalled := make(chan struct{}, 1)
	delayedCalled := make(chan struct{}, 1)
	var delayedCalls atomic.Int32
	definition := cli.Definition[struct{}]{Name: "delayed-escalation", Declare: func(root *cli.CommandBuilder[struct{}]) {
		signal := root.Signals.Source(source).Signal("escalate")
		immediate := cli.SignalHandler[struct{}]{Name: "immediate", Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
			immediateCalled <- struct{}{}
			return nil
		}}
		delayed := cli.SignalHandler[struct{}]{Name: "delayed", Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
			delayedCalls.Add(1)
			delayedCalled <- struct{}{}
			return nil
		}}
		root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
			root.Signals.Action.Handle(immediate).After(20*time.Millisecond).Handle(delayed))
	}, Run: func(ctx context.Context, _ *struct{}) error {
		close(started)
		<-ctx.Done()
		return nil
	}}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-ctx.Done():
		t.Fatal("source did not open")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("business execution not admitted")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "escalate"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-immediateCalled:
	case <-ctx.Done():
		t.Fatal("immediate action not dispatched")
	}
	select {
	case <-delayedCalled:
	case <-ctx.Done():
		t.Fatal("delayed escalation did not fire")
	}
	if got := delayedCalls.Load(); got != 1 {
		t.Fatalf("delayed action calls = %d, want 1", got)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("Run() after delayed escalation = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not settle after delayed escalation")
	}
	select {
	case <-delayedCalled:
		t.Fatal("delayed escalation fired more than once")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestSignalActionFailureStopsLaterActionsAndDelays(t *testing.T) {
	t.Parallel()
	cause := errors.New("first action failed")
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("stop", 0)}})
	called := make(chan struct{}, 1)
	started := make(chan struct{})
	var late atomic.Int32
	definition := cli.Definition[struct{}]{Name: "action-sequence", Declare: func(root *cli.CommandBuilder[struct{}]) {
		signal := root.Signals.Source(source).Signal("stop")
		first := cli.SignalHandler[struct{}]{Name: "first", Handle: func(context.Context, *struct{}, cli.SignalEvent) error {
			called <- struct{}{}
			return cause
		}}
		second := cli.SignalHandler[struct{}]{Name: "second", Handle: func(context.Context, *struct{}, cli.SignalEvent) error { late.Add(1); return nil }}
		third := cli.SignalHandler[struct{}]{Name: "delayed", Handle: func(context.Context, *struct{}, cli.SignalEvent) error { late.Add(1); return nil }}
		root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(),
			root.Signals.Action.Handle(first).ThenHandle(second).After(10*time.Millisecond).Handle(third))
	}, Run: func(ctx context.Context, _ *struct{}) error { close(started); <-ctx.Done(); return context.Cause(ctx) }}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-ctx.Done():
		t.Fatal("source did not open")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("business execution not admitted")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "stop"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
	case <-ctx.Done():
		t.Fatal("first action not dispatched")
	}
	select {
	case err := <-done:
		if !errors.Is(err, cause) || late.Load() != 0 {
			t.Fatalf("Run err=%v later actions=%d", err, late.Load())
		}
	case <-ctx.Done():
		t.Fatal("failed action did not settle Run")
	}
	select {
	case <-time.After(35 * time.Millisecond):
		if late.Load() != 0 {
			t.Fatalf("failed action admitted deferred work after Run: %d callbacks", late.Load())
		}
	case <-ctx.Done():
		t.Fatalf("unrelated timeout during post-failure deferral check: %v", ctx.Err())
	}
}

func TestSignalSelectorExceptExcludesOnlyAuthoredSignalAndFreezesList(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("include", 0), exactStringSignal("exclude", 0)}})
	primary, independent := make(chan cli.Signal, 2), make(chan cli.Signal, 2)
	started := make(chan struct{})
	var excluded []cli.Signal
	var included, excludedSignal cli.Signal
	definition := cli.Definition[struct{}]{Name: "signal-except", Declare: func(root *cli.CommandBuilder[struct{}]) {
		registered := root.Signals.Source(source)
		include, exclude := registered.Signal("include"), registered.Signal("exclude")
		included, excludedSignal = include, exclude
		excluded = []cli.Signal{exclude}
		selector := root.Signals.Match.On(include, exclude).Except(excluded...).During(cli.SignalPhaseExecution).Each().ContinueMatching()
		root.Signals.Policy(selector, root.Signals.Action.Handle(cli.SignalHandler[struct{}]{Name: "selected", Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error { primary <- event.Signal; return nil }}))
		root.Signals.Policy(root.Signals.Match.On(exclude).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Handle(cli.SignalHandler[struct{}]{Name: "other", Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
			independent <- event.Signal
			return nil
		}}))
	}, Run: func(ctx context.Context, _ *struct{}) error { close(started); <-ctx.Done(); return nil }}
	app := clitest.Compile(t, definition)
	excluded[0] = included // Compile must not retain the mutable author's variadic operand storage.
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("source never opened")
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("business execution did not start")
	}
	for _, native := range []string{"include", "exclude"} {
		if err := control.Notify(cli.SignalNotification[string]{Signal: native}); err != nil {
			cancel()
			t.Fatal(err)
		}
	}
	select {
	case got := <-primary:
		if got != included {
			t.Fatalf("included signal identity = %v, want %v", got, included)
		}
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("included signal not handled")
	}
	select {
	case got := <-independent:
		if got != excludedSignal {
			t.Fatalf("independent excluded identity = %v, want %v", got, excludedSignal)
		}
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("excluded signal lost independent matching policy")
	}
	select {
	case unwanted := <-primary:
		cancel()
		t.Fatalf("excluded signal reached primary policy: %v", unwanted)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not terminate")
	}
}

func TestRetainedExecutionConfigDoesNotExtendSignalEndpointLifetime(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	var retained *config
	definition := cli.Definition[config]{Name: "retained-signal-endpoint", Declare: func(root *cli.CommandBuilder[config]) {
		endpoint := root.Signals.Endpoint(&root.Config.Events)
		signal := root.Signals.Source(authoringSignalPassiveSource()).Signal("sent")
		root.Signals.Policy(root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(endpoint))
	}, Run: func(_ context.Context, value *config) error {
		retained = value
		if value.Events == nil {
			t.Fatal("declared endpoint was not prepared before handler")
		}
		return nil
	}}
	app := clitest.Compile(t, definition)
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatal(err)
	}
	if retained == nil || retained.Events == nil {
		t.Fatal("Run did not pass prepared endpoint to retained configuration")
	}
	select {
	case _, open := <-retained.Events:
		if open {
			t.Fatal("signal endpoint remained open beyond Run")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("retained configuration kept endpoint alive")
	}
}

func TestSignalEmitActionTargetsExactDeclaredEndpoint(t *testing.T) {
	t.Parallel()
	type config struct {
		Decoy    <-chan cli.SignalEvent
		Selected <-chan cli.SignalEvent
	}
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("emit", 0)}})
	observed := make(chan cli.SignalEvent, 1)
	started := make(chan struct{})
	var semantic cli.Signal
	definition := cli.Definition[config]{Name: "emit-target", Declare: func(root *cli.CommandBuilder[config]) {
		_ = root.Signals.Endpoint(&root.Config.Decoy)
		selected := root.Signals.Endpoint(&root.Config.Selected)
		semantic = root.Signals.Source(source).Signal("emit")
		root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(selected))
	}, Run: func(ctx context.Context, cfg *config) error {
		// Endpoint routing is bound before Run. Replacing the public config
		// fields after handoff must not redirect the private runtime owner.
		selectedStream, decoyStream := cfg.Selected, cfg.Decoy
		if selectedStream == nil {
			return errors.New("selected endpoint was not prepared before Run")
		}
		cfg.Selected = nil
		cfg.Decoy = selectedStream
		close(started)
		select {
		case event, ok := <-selectedStream:
			if !ok {
				return errors.New("selected endpoint closed before emission")
			}
			observed <- event
		case <-ctx.Done():
			return ctx.Err()
		}
		select {
		case event, ok := <-decoyStream:
			if ok {
				t.Fatalf("original decoy endpoint received event %#v", event)
			}
		default:
		}
		return nil
	}}
	app := clitest.Compile(t, definition)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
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
		t.Fatal("business execution did not start")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "emit"}); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-observed:
		if event.Signal != semantic || event.Phase != cli.SignalPhaseExecution || event.BatchSize != 1 {
			t.Fatalf("emission = %#v, want exact selected signal", event)
		}
	case <-ctx.Done():
		t.Fatal("selected endpoint received no event")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run after selected endpoint delivery: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("Run did not return")
	}
}

// DeferSignalActions holds one policy ineligible while an independently
// dispatchable policy acknowledges the exact same accepted occurrences. This
// fixes the aggregation window by public runtime state, not by elapsed time or
// by how rapidly the test producer sends notifications.
func TestDeferredSignalAggregationPreservesFixedWindowRanges(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		mode          cli.SignalAggregation
		wantBatches   int
		notifications int
	}{
		{name: "each", mode: cli.SignalAggregationEach, wantBatches: 3, notifications: 3},
		{name: "coalesced", mode: cli.SignalAggregationCoalesced, wantBatches: 1, notifications: 3},
		{name: "latest", mode: cli.SignalAggregationLatest, wantBatches: 1, notifications: 3},
		{name: "each with no notification", mode: cli.SignalAggregationEach, wantBatches: 0},
		{name: "coalesced with no notification", mode: cli.SignalAggregationCoalesced, wantBatches: 0},
		{name: "latest with no notification", mode: cli.SignalAggregationLatest, wantBatches: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
					Signals: []cli.SignalDescriptor[string]{exactStringSignal("reload", 0)},
				})
				executionEntered := make(chan struct{})
				finishExecution := make(chan struct{})
				cleanupEntered := make(chan struct{})
				releaseDeferred := make(chan struct{})
				acknowledged := make(chan cli.SignalEvent, 3)
				collected := make(chan cli.SignalEvent, 3)
				middleware := func(ctx context.Context, _ *struct{}, next cli.MiddlewareNext) error {
					release := cli.DeferSignalActions(ctx)
					err := next(ctx)
					close(cleanupEntered)
					<-releaseDeferred
					release()
					return err
				}
				ack := cli.SignalHandler[struct{}]{Name: "ack", Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
					acknowledged <- event
					return nil
				}}
				record := cli.SignalHandler[struct{}]{Name: "deferred", Handle: func(_ context.Context, _ *struct{}, event cli.SignalEvent) error {
					collected <- event
					return nil
				}}
				definition := cli.Definition[struct{}]{
					Name: "aggregation-window", Help: cli.HelpConfig{Disabled: true},
					Middleware: []cli.Middleware[struct{}]{middleware},
					Declare: func(root *cli.CommandBuilder[struct{}]) {
						signal := root.Signals.Source(source).Signal("reload")
						root.Signals.Policy(
							root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Each().ContinueMatching(),
							root.Signals.Action.Handle(ack),
						)
						selector := root.Signals.Match.On(signal).During(cli.SignalPhaseExecution).Deferred()
						switch test.mode {
						case cli.SignalAggregationEach:
							root.Signals.Policy(selector.Each(), root.Signals.Action.Handle(record))
						case cli.SignalAggregationCoalesced:
							root.Signals.Policy(selector.Coalesce(), root.Signals.Action.Handle(record))
						case cli.SignalAggregationLatest:
							root.Signals.Policy(selector.Latest(), root.Signals.Action.Handle(record))
						default:
							t.Fatalf("unsupported aggregation mode %v", test.mode)
						}
					},
					Run: func(context.Context, *struct{}) error {
						close(executionEntered)
						<-finishExecution
						return nil
					},
				}
				app := clitest.Compile(t, definition)
				done := make(chan error, 1)
				go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
				<-control.Opened()
				<-executionEntered
				times := []time.Time{time.Unix(10, 0), time.Unix(20, 0), time.Unix(30, 0)}
				for i, observedAt := range times[:test.notifications] {
					if err := control.Notify(cli.SignalNotification[string]{
						Signal: "reload", Origin: cli.SignalOriginRuntime, ObservedAt: observedAt,
					}); err != nil {
						t.Fatal(err)
					}
					acknowledgedEvent := <-acknowledged
					if acknowledgedEvent.Phase != cli.SignalPhaseExecution ||
						acknowledgedEvent.BatchSize != 1 || acknowledgedEvent.FirstOccurrence != i+1 ||
						!acknowledgedEvent.ObservedAt.Equal(observedAt) {
						t.Fatalf("accepted event %d = %#v, want execution singleton at %v", i, acknowledgedEvent, observedAt)
					}
				}
				// Every accepted event has crossed the nondeferred policy. Let
				// the canonical runtime reach quiescence with the token held.
				synctest.Wait()
				select {
				case early := <-collected:
					t.Fatalf("deferred action dispatched before token release: %#v", early)
				default:
				}
				close(finishExecution)
				<-cleanupEntered
				synctest.Wait()
				close(releaseDeferred)
				if err := <-done; err != nil {
					t.Fatalf("Run failed: %v", err)
				}
				synctest.Wait()
				if len(collected) != test.wantBatches {
					t.Fatalf("%v aggregation emitted %d batches, want %d", test.mode, len(collected), test.wantBatches)
				}
				for batch := range test.wantBatches {
					event := <-collected
					first, last, representative := 1, 3, 0
					switch test.mode {
					case cli.SignalAggregationEach:
						first, last, representative = batch+1, batch+1, batch
					case cli.SignalAggregationLatest:
						representative = 2
					case cli.SignalAggregationCoalesced, cli.SignalAggregationUnknown:
					}
					if event.Phase != cli.SignalPhaseExecution || event.FirstOccurrence != first ||
						event.LastOccurrence != last || event.BatchSize != last-first+1 ||
						!event.FirstObservedAt.Equal(times[first-1]) || !event.LastObservedAt.Equal(times[last-1]) ||
						!event.ObservedAt.Equal(times[representative]) || event.Origin != cli.SignalOriginRuntime {
						t.Fatalf("%v batch %d = %#v, want range [%d,%d], representative %v", test.mode, batch, event, first, last, times[representative])
					}
				}
			})
		})
	}
}

// Pending endpoint deliveries have a separate capacity from source intake and
// routing. Acknowledging each preceding action prevents accidental source
// bursts from satisfying the endpoint-overflow assertion instead.
func TestSignalEndpointOverflowRetainsEndpointIdentityAndStopsActions(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{Signals: []cli.SignalDescriptor[string]{exactStringSignal("endpoint", 0)}})
	started := make(chan struct{})
	acknowledged := make(chan struct{}, 1)
	var emitted cli.Signal
	definition := cli.Definition[config]{
		Name: "endpoint-capacity",
		Declare: func(root *cli.CommandBuilder[config]) {
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			emitted = root.Signals.Source(source).Signal("endpoint")
			handler := cli.SignalHandler[config]{Name: "acknowledge", Handle: func(_ context.Context, _ *config, _ cli.SignalEvent) error {
				acknowledged <- struct{}{}
				return nil
			}}
			root.Signals.Policy(root.Signals.Match.On(emitted).During(cli.SignalPhaseExecution).Each(), root.Signals.Action.Emit(endpoint).ThenHandle(handler))
		},
		Run: func(ctx context.Context, cfg *config) error {
			if cfg.Events == nil {
				return errors.New("endpoint was not prepared before Run")
			}
			close(started)
			<-ctx.Done()
			return context.Cause(ctx)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	root := schema.Commands[schema.Root]
	if len(root.SignalPolicies) != 1 {
		t.Fatalf("signal policies = %v, want one", root.SignalPolicies)
	}
	policy := schema.SignalPolicies[root.SignalPolicies[0]]
	if len(policy.Actions) != 2 || policy.Actions[0].Kind != cli.SignalActionEmit {
		t.Fatalf("signal policy actions = %#v", policy.Actions)
	}
	endpointID := policy.Actions[0].EndpointID
	endpoint, present := schema.SignalEndpoints[endpointID]
	if !present || endpointID == 0 || endpoint.Capacity != cli.SignalBacklogCapacity {
		t.Fatalf("declared endpoint = id %v %#v", endpointID, endpoint)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-ctx.Done():
		t.Fatal("endpoint source never opened")
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("business execution never began")
	}
	for n := range cli.SignalBacklogCapacity + 1 {
		if err := control.Notify(cli.SignalNotification[string]{Signal: "endpoint", Origin: cli.SignalOriginRuntime}); err != nil {
			t.Fatalf("notification %d failed before its action: %v", n+1, err)
		}
		if n == cli.SignalBacklogCapacity {
			break
		}
		select {
		case <-acknowledged:
		case early := <-done:
			t.Fatalf("Run terminated after only %d acknowledged endpoint events: %v", n, early)
		case <-ctx.Done():
			t.Fatalf("endpoint action %d did not complete", n+1)
		}
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run accepted an event beyond the endpoint capacity")
		}
		found := false
		for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
			if diagnostic.Code != cli.DiagnosticSignalOverflow {
				continue
			}
			overflow := diagnostic.SignalOverflow
			if overflow == nil || overflow.Boundary != cli.SignalOverflowBoundaryEndpoint || overflow.EndpointID != endpointID ||
				overflow.Capacity != cli.SignalBacklogCapacity || overflow.Buffered != cli.SignalBacklogCapacity ||
				diagnostic.SignalAction == nil || diagnostic.SignalAction.Action.Kind != cli.SignalActionEmit || diagnostic.SignalAction.Index != 0 ||
				diagnostic.SignalAction.PolicyID != root.SignalPolicies[0] || diagnostic.SignalAction.Event.Signal != emitted ||
				diagnostic.SignalAction.Phase != cli.SignalPhaseExecution {
				t.Fatalf("endpoint overflow lost boundary, endpoint or authored action: %#v", diagnostic)
			}
			found = true
		}
		if !found {
			t.Fatalf("endpoint overflow not reported: %#v", cli.Diagnostics(err).Diagnostics)
		}
	case <-ctx.Done():
		t.Fatal("overflow did not terminate Run")
	}
	select {
	case <-acknowledged:
		t.Fatal("overflowed endpoint permitted a later signal action")
	default:
	}
	select {
	case <-control.Closed():
	case <-ctx.Done():
		t.Fatal("overflow did not close the source")
	}
}

func TestSignalResolutionPhaseRejectsNonResolutionActions(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	for _, test := range []struct {
		name   string
		action func(*cli.CommandBuilder[config]) cli.SignalActionPlan[config]
	}{
		{name: "abort", action: func(root *cli.CommandBuilder[config]) cli.SignalActionPlan[config] {
			return root.Signals.Action.Abort(7)
		}},
		{name: "reraise", action: func(root *cli.CommandBuilder[config]) cli.SignalActionPlan[config] {
			return root.Signals.Action.Reraise()
		}},
		{name: "emit", action: func(root *cli.CommandBuilder[config]) cli.SignalActionPlan[config] {
			events := root.Signals.Endpoint(&root.Config.Events)
			return root.Signals.Action.Emit(events)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			source, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
				Signals: []cli.SignalDescriptor[string]{{Signal: "resolution", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
			})
			clitest.CompileFails(t, cli.Definition[config]{
				Name: "resolution-actions",
				Declare: func(root *cli.CommandBuilder[config]) {
					registered := root.Signals.Source(source)
					root.Signals.Policy(
						root.Signals.Match.On(registered.Signal("resolution")).During(cli.SignalPhaseResolution).Each(),
						test.action(root),
					)
				},
			}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		})
	}
	// Ignore and Cancel remain the only permitted Resolution effects.
	source, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{Signal: "resolution", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
	})
	definition := cli.Definition[config]{
		Name: "resolution-valid",
		Declare: func(root *cli.CommandBuilder[config]) {
			registered := root.Signals.Source(source)
			root.Signals.Policy(
				root.Signals.Match.On(registered.Signal("resolution")).During(cli.SignalPhaseResolution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Signals.Policy(
				root.Signals.Match.On(registered.Signal("resolution")).During(cli.SignalPhaseResolution).Each(),
				root.Signals.Action.Cancel(),
			)
		},
	}
	clitest.Compile(t, definition)
}

func TestSignalPolicyAndActionFluentVariantsProjectExactSchema(t *testing.T) {
	t.Parallel()
	type config struct {
		Events <-chan cli.SignalEvent
		Sent   cli.Signal
	}
	var semantic cli.Signal
	source, _ := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:       "reload",
			Fidelity:     cli.SignalSourceDeliveryFidelityExact,
			Capabilities: cli.SignalSourceCapabilityReraise,
		}},
	})
	definition := cli.Definition[config]{
		Name: "signal-fluent-variants",
		Declare: func(root *cli.CommandBuilder[config]) {
			registered := root.Signals.Source(source)
			semantic = registered.Signal("reload")
			events := root.Signals.Endpoint(&root.Config.Events)
			sentValue := root.Values.Destination(&root.Config.Sent, cli.Value.Assign[cli.Signal]())
			target := cli.SignalTarget[config]{
				Name: "delivered",
				Deliver: func(context.Context, *config, cli.SignalDelivery) error {
					return nil
				},
			}
			root.Signals.Policy(root.Signals.Match.Asynchronous().Each(), root.Signals.Action.Ignore())
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).ContinueMatching().Hint("hint").Deferred().Each(),
				root.Signals.Action.Send(target, semantic).ThenCancel().ThenEmit(events).ThenAbort(5),
			)
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Reraise(),
			)
			// Delayed escalation terminal variants have distinct public
			// declaration payloads, not just forwarding equivalence.
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Cancel().After(time.Second).Send(target, semantic))
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Cancel().After(time.Second).SendFrom(target, sentValue))
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Cancel().After(time.Second).Reraise())
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Hint("qualified").ContinueMatching().Each(),
				root.Signals.Action.Ignore())
			root.Signals.Policy(root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each().Deferred(),
				root.Signals.Action.Ignore())
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	second := root.SignalPolicyAt(1)
	clitest.Schema(app).Require(t,
		root.SignalPolicyAt(0).Exists(),
		second.Hint("hint"),
		second.Deferred(),
		second.ActionAt(0).Kind(cli.SignalActionSend),
		second.ActionAt(1).Kind(cli.SignalActionCancel),
		second.ActionAt(2).Kind(cli.SignalActionEmit),
		second.ActionAt(3).Kind(cli.SignalActionAbort),
		second.ActionAt(3).ExitCode(5),
		root.SignalPolicyAt(2).ActionAt(0).Kind(cli.SignalActionReraise),
		root.SignalPolicyAt(3).ActionCount(2),
		root.SignalPolicyAt(3).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(3).ActionAt(1).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(3).ActionAt(1).Name("delivered"),
		root.SignalPolicyAt(3).ActionAt(1).Signal(semantic),
		root.SignalPolicyAt(3).ActionAt(1).Delayed(),
		root.SignalPolicyAt(3).ActionAt(1).Delay(time.Second),
		root.SignalPolicyAt(4).ActionCount(2),
		root.SignalPolicyAt(4).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(4).ActionAt(1).Kind(cli.SignalActionSend),
		root.SignalPolicyAt(4).ActionAt(1).Name("delivered"),
		root.SignalPolicyAt(4).ActionAt(1).SignalValue(root.ValueAt(0)),
		root.SignalPolicyAt(4).ActionAt(1).Delayed(),
		root.SignalPolicyAt(4).ActionAt(1).Delay(time.Second),
		root.SignalPolicyAt(5).ActionCount(2),
		root.SignalPolicyAt(5).ActionAt(0).Kind(cli.SignalActionCancel),
		root.SignalPolicyAt(5).ActionAt(1).Kind(cli.SignalActionReraise),
		root.SignalPolicyAt(5).ActionAt(1).Delayed(),
		root.SignalPolicyAt(5).ActionAt(1).Delay(time.Second),
		root.SignalPolicyAt(6).Hint("qualified"),
		root.SignalPolicyAt(6).ContinuesMatching(),
		root.SignalPolicyAt(6).ActionCount(1),
		root.SignalPolicyAt(6).ActionAt(0).Kind(cli.SignalActionIgnore),
		root.SignalPolicyAt(7).Deferred(),
		root.SignalPolicyAt(7).ActionCount(1),
		root.SignalPolicyAt(7).ActionAt(0).Kind(cli.SignalActionIgnore),
	)
}

// Action/policy selection follows semantic declaration order even when a
// later-declared callback's release gate is opened before the earlier one.
// Completion readiness cannot reorder selected actions.
func TestSignalActionSelectionFollowsDeclarationOrderDespiteReverseRelease(t *testing.T) {
	t.Parallel()
	type config = declarativeSignalConfig
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal("ordered", 0)},
	})
	releaseFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	entered := make(chan string, 8)
	completed := make(chan string, 8)
	handler := func(name string, release <-chan struct{}) cli.SignalHandler[config] {
		return cli.SignalHandler[config]{
			Name: name,
			Handle: func(_ context.Context, _ *config, event cli.SignalEvent) error {
				if event.Phase != cli.SignalPhaseExecution || event.BatchSize != 1 {
					t.Errorf("%s event = %#v, want execution singleton", name, event)
				}
				label := fmt.Sprintf("%s:%d", name, event.FirstOccurrence)
				entered <- label
				<-release
				completed <- label
				return nil
			},
		}
	}
	var semantic cli.Signal
	runEntered := make(chan struct{})
	releaseRun := make(chan struct{})
	definition := cli.Definition[config]{
		Name: "declaration-order",
		Declare: func(root *cli.CommandBuilder[config]) {
			semantic = root.Signals.Source(source).Signal("ordered")
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each().ContinueMatching(),
				root.Signals.Action.Handle(handler("first", releaseFirst)),
			)
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Handle(handler("second", releaseSecond)),
			)
		},
		Run: func(context.Context, *config) error {
			close(runEntered)
			<-releaseRun
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("ordered source did not open")
	}
	<-runEntered
	if err := control.Notify(cli.SignalNotification[string]{Signal: "ordered"}); err != nil {
		t.Fatal(err)
	}
	var enteredOrder []string
	select {
	case label := <-entered:
		if label != "first:1" {
			t.Fatalf("first selected action = %q, want first:1", label)
		}
		enteredOrder = append(enteredOrder, label)
	case <-time.After(2 * time.Second):
		t.Fatal("first action did not enter")
	}
	if err := control.Notify(cli.SignalNotification[string]{Signal: "ordered"}); err != nil {
		t.Fatal(err)
	}
	// Release the later-declared action first. It is not yet running, so this
	// cannot promote it ahead of the earlier selected action.
	close(releaseSecond)
	close(releaseFirst)
	var completedOrder []string
	for range 3 {
		select {
		case label := <-entered:
			enteredOrder = append(enteredOrder, label)
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d actions entered of four: %v", len(enteredOrder), enteredOrder)
		}
	}
	for range 4 {
		select {
		case label := <-completed:
			completedOrder = append(completedOrder, label)
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d actions completed of four: %v", len(completedOrder), completedOrder)
		}
	}
	want := []string{"first:1", "second:1", "first:2", "second:2"}
	if !slices.Equal(enteredOrder, want) {
		t.Fatalf("entered action order = %v, want semantic declaration order %v", enteredOrder, want)
	}
	if !slices.Equal(completedOrder, want) {
		t.Fatalf("completed action order = %v, want semantic declaration order %v", completedOrder, want)
	}
	close(releaseRun)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
}

// An execution-phase notification accepted before outer middleware mutates the
// handed-off configuration reaches the prepared endpoint with its accepted
// phase/occurrence semantics. Replacing the public configuration field does not
// redirect or extend the private endpoint.
func TestAcceptedExecutionSignalReachesPreparedEndpointBeforeMiddlewareMutation(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	source, control := clitest.SignalSource(clitest.SignalSourceOptions[string]{
		Signals: []cli.SignalDescriptor[string]{exactStringSignal("early", 0)},
	})
	preparedStreams := make(chan (<-chan cli.SignalEvent), 2)
	allowMutation := make(chan struct{})
	mutationDone := make(chan struct{})
	handlerEvent := make(chan cli.SignalEvent, 1)
	decoyStorage := make(chan cli.SignalEvent, 1)
	var decoy <-chan cli.SignalEvent = decoyStorage
	var semantic cli.Signal
	definition := cli.Definition[config]{
		Name: "endpoint-early",
		Middleware: []cli.Middleware[config]{func(ctx context.Context, cfg *config, next cli.MiddlewareNext) error {
			prepared := cfg.Events
			preparedStreams <- prepared
			preparedStreams <- prepared
			<-allowMutation
			cfg.Events = decoy
			close(mutationDone)
			return next(ctx)
		}},
		Declare: func(root *cli.CommandBuilder[config]) {
			semantic = root.Signals.Source(source).Signal("early")
			endpoint := root.Signals.Endpoint(&root.Config.Events)
			root.Signals.Policy(
				root.Signals.Match.On(semantic).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Emit(endpoint),
			)
		},
		Run: func(ctx context.Context, cfg *config) error {
			prepared := <-preparedStreams
			if cfg.Events != decoy {
				return fmt.Errorf("handler config did not observe middleware mutation: %w", errors.ErrUnsupported)
			}
			select {
			case event, ok := <-prepared:
				if !ok {
					return errors.New("prepared endpoint closed before accepted event")
				}
				handlerEvent <- event
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	app := clitest.Compile(t, definition)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context(), cli.RunRequest{}) }()
	select {
	case <-control.Opened():
	case <-time.After(2 * time.Second):
		t.Fatal("early source did not open")
	}
	prepared := <-preparedStreams
	if err := control.Notify(cli.SignalNotification[string]{Signal: "early"}); err != nil {
		t.Fatal(err)
	}
	var first cli.SignalEvent
	select {
	case first = <-prepared:
	case <-time.After(2 * time.Second):
		t.Fatal("accepted execution event did not reach the prepared endpoint before mutation")
	}
	if first.Signal != semantic || first.Phase != cli.SignalPhaseExecution ||
		first.BatchSize != 1 || first.FirstOccurrence != 1 {
		t.Fatalf("pre-mutation endpoint event = %#v, want execution occurrence 1", first)
	}
	select {
	case <-mutationDone:
		t.Fatal("middleware mutated the handed-off config before the accepted event reached the endpoint")
	default:
	}
	close(allowMutation)
	<-mutationDone
	if err := control.Notify(cli.SignalNotification[string]{Signal: "early"}); err != nil {
		t.Fatal(err)
	}
	var second cli.SignalEvent
	select {
	case second = <-handlerEvent:
	case <-time.After(2 * time.Second):
		t.Fatal("accepted event after config mutation did not reach the prepared endpoint")
	}
	if second.Signal != semantic || second.Phase != cli.SignalPhaseExecution ||
		second.BatchSize != 1 || second.FirstOccurrence != 2 {
		t.Fatalf("post-mutation endpoint event = %#v, want execution occurrence 2", second)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return")
	}
	select {
	case event := <-decoyStorage:
		t.Fatalf("mutated configuration endpoint received %#v", event)
	default:
	}
}
