package shelltest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

// Target binds one production completion provider to its runtime and adapter behavior. Its zero
// value is invalid: Provider, Prepare and Interpret must be non-nil. Operations snapshot
// mutable Runtime inputs they retain so later caller mutation cannot change an in-flight proof.
type Target[R any] struct {
	Provider  cli.ShellCompletionProvider
	Runtime   Runtime
	Prepare   PrepareFunc
	Interpret InterpretFunc[R]
}

// Input is editor text split at the completion cursor. Its zero value is valid empty editor input with the cursor at the start.
type Input struct {
	BeforeCursor string
	AfterCursor  string
}

const (
	completionStartupAllowance  = 60 * time.Second
	completionSettlementTimeout = 60 * time.Second
	terminalWriteTimeout        = 10 * time.Second
	bridgeCleanupTimeout        = 5 * time.Second
)

func checkpointBound(input Input) int {
	const limit = terminalRows * terminalColumns
	before := min(len(input.BeforeCursor), limit)
	after := min(len(input.AfterCursor), limit)
	n := min(limit, before+after)
	if n == 0 {
		return 1
	}
	wraps := min(terminalRows-1, 1+(n-1)/(terminalColumns-1))
	const boundaryCheckpoints = 3 // Start, penultimate, and end.
	return min(n+1, 2*wraps+boundaryCheckpoints)
}

func completionAllowance(input Input) time.Duration {
	const extraFrames = 4 // Startup, typed extent, past end, and split restoration.
	const extraWrites = 4 // Full text, left-to-start, split restoration, and Tab.
	checkpoints := checkpointBound(input)
	proof := time.Duration(checkpoints+extraFrames) * terminalStepTimeout
	writes := time.Duration(checkpoints+extraWrites) * terminalWriteTimeout
	return completionStartupAllowance + completionSettlementTimeout + proof + writes
}

// Complete proves default production completion generation through the real target shell/editor and
// returns the provider-owned semantic result. Infrastructure, runtime, preparation, bridge, causal,
// settlement, and interpretation failures are reported through t; only success returns R.
func Complete[R any](t testing.TB, app cli.Application, target Target[R], input Input) R {
	t.Helper()
	return complete(t, app, target, input, "")
}

// CompleteForGenerationTarget proves targeted production completion generation through the real
// target shell/editor and returns the provider-owned semantic result. generationTarget must be
// nonempty and is generation compatibility input rather than runtime-version truth. Infrastructure,
// runtime, preparation, bridge, causal, settlement, and interpretation failures are reported
// through t; only success returns R.
func CompleteForGenerationTarget[R any](t testing.TB, app cli.Application, target Target[R], generationTarget string, input Input) R {
	t.Helper()
	if generationTarget == "" {
		t.Fatalf("invalid operation declaration: generation target is required")
	}
	return complete(t, app, target, input, generationTarget)
}

func complete[R any](t testing.TB, app cli.Application, target Target[R], input Input, generationTarget string) R {
	t.Helper()
	if err := target.validate(); err != nil {
		t.Fatalf("invalid operation declaration: %v", err)
	}
	if err := input.validate(); err != nil {
		t.Fatalf("invalid operation declaration: %v", err)
	}
	target.Runtime.VersionArgs = slices.Clone(target.Runtime.VersionArgs)
	workspace := t.TempDir()
	if err := prepareWorkspace(workspace); err != nil {
		t.Fatalf("operation workspace: %v", err)
	}
	parent := t.Context()
	verified, err := target.Runtime.verify(parent, workspace)
	if err != nil {
		t.Fatalf("runtime verification: %v", err)
	}
	generated, err := generateIntegration(app, target.Provider, generationTarget, workspace)
	if err != nil {
		t.Fatalf("%v", err)
	}
	plan, err := runSetup(target.Prepare, workspace, verified, generated)
	if err != nil {
		t.Fatalf("invalid setup declaration: %v", err)
	}
	if err := plan.materialize(workspace); err != nil {
		t.Fatalf("materialize setup: %v", err)
	}

	allowance := completionAllowance(input)
	ctx, cancel := context.WithTimeout(parent, allowance)
	defer cancel()
	b, err := startBridge(ctx, app, generated.generation)
	if err != nil {
		t.Fatalf("application bridge: %v", err)
	}

	// Native release belongs to this controller, not proof cancellation or
	// the exit observer. Partial acquisition transfers the same ownership.
	term, operationErr := startShell(ctx, b, workspace, plan, verified, generated)
	var screenLines []string
	if operationErr == nil {
		c := completion{
			bridge:   b,
			terminal: term,
		}
		screenLines, operationErr = c.run(ctx, input)
	}
	var selected failureSelection
	if source, ok := errors.AsType[failureSource](operationErr); ok {
		selected = source.selection()
	}
	// End the proof, then close local bridge sockets before destroying the
	// helper or its session. No native action occurs at the proof transition.
	if term != nil {
		term.beginCleanup()
	}
	b.beginCleanup()
	cancel()
	cleanup := context.WithoutCancel(parent)
	var terminalResult terminalOutcome
	if term != nil {
		operationFailed := operationErr != nil
		terminalResult = term.cleanup(cleanup, selected.terminal, operationFailed)
	}
	bridgeCtx, cancelBridge := context.WithTimeout(cleanup, bridgeCleanupTimeout)
	bridgeResult := b.finishCleanup(bridgeCtx, selected.bridge)
	cancelBridge()
	terminalCleanupErr := terminalResult.failure()
	bridgeCleanupErr := bridgeResult.failure()

	if recovered, panicked := b.recovered(); panicked {
		if operationErr != nil && !errors.Is(operationErr, errApplicationCompletionPanic) {
			t.Errorf("shelltest: operation failure before application panic: %v", operationErr)
		}
		if terminalCleanupErr != nil {
			t.Errorf("shelltest: terminal cleanup after application panic: %v", terminalCleanupErr)
		}
		if bridgeCleanupErr != nil {
			t.Errorf("shelltest: bridge cleanup after application panic: %v", bridgeCleanupErr)
		}
		panic(recovered)
	}
	if operationErr != nil {
		if terminalCleanupErr != nil {
			t.Errorf("shelltest: terminal cleanup after operation failure: %v", terminalCleanupErr)
		}
		if bridgeCleanupErr != nil {
			t.Errorf("shelltest: bridge cleanup after operation failure: %v", bridgeCleanupErr)
		}
		t.Fatalf("%v", operationErr)
	}
	if terminalCleanupErr != nil {
		if bridgeCleanupErr != nil {
			t.Errorf("shelltest: bridge cleanup after terminal cleanup failure: %v", bridgeCleanupErr)
		}
		t.Fatalf("terminal cleanup: %v", terminalCleanupErr)
	}
	if bridgeCleanupErr != nil {
		t.Fatalf("bridge cleanup: %v", bridgeCleanupErr)
	}

	result := interpret(t, target.Interpret, verified.version, screenLines)
	return result
}

// startShell acquires the terminal or returns an owned startup failure.
// The caller already owns the bridge and releases it on either outcome.
func startShell(ctx context.Context, b *bridge, workspace string, plan setupPlan, verified verifiedRuntime, generated generatedIntegration) (*terminal, error) {
	if err := b.materializeHelper(workspace, generated); err != nil {
		failure := shellStartupError{
			operation: startupApplicationHelper,
			cause:     err,
		}
		return nil, failure
	}
	if err := b.materializeBoundary(plan.boundary.marker); err != nil {
		failure := shellStartupError{
			operation: startupBoundaryHelper,
			cause:     err,
		}
		return nil, failure
	}
	environment, err := shellEnvironment(workspace, plan)
	if err != nil {
		failure := shellStartupError{
			operation: startupEnvironment,
			cause:     err,
		}
		return nil, failure
	}
	if err := verified.verifyExecutable(); err != nil {
		failure := shellStartupError{
			operation: startupRuntimeVerification,
			cause:     err,
		}
		return nil, failure
	}
	return startTerminal(ctx, verified.executable, plan.args, workspace, environment, plan.boundary)
}

// failureSelection identifies owner facts already represented by the selected
// operation failure. The actual error remains with the operation.
type failureSelection struct {
	terminal terminalSelection
	bridge   *bridgeError
}

func (t Target[R]) validate() error {
	if t.Provider == nil {
		return errProviderRequired
	}
	if t.Runtime.Executable == "" {
		return errExecutableRequired
	}
	if len(t.Runtime.VersionArgs) == 0 {
		return errVersionArgsRequired
	}
	if t.Runtime.ParseVersion == nil {
		return errVersionParserRequired
	}
	if t.Prepare == nil {
		return errPrepareRequired
	}
	if t.Interpret == nil {
		return errInterpretRequired
	}
	return nil
}

func (i Input) validate() error {
	if !utf8.ValidString(i.BeforeCursor) {
		return errInvalidEditorInput
	}
	if !utf8.ValidString(i.AfterCursor) {
		return errInvalidEditorInput
	}
	return nil
}

var (
	errProviderRequired      = errors.New("shelltest: target Provider is required")
	errExecutableRequired    = errors.New("shelltest: runtime Executable is required")
	errVersionArgsRequired   = errors.New("shelltest: runtime VersionArgs is required")
	errVersionParserRequired = errors.New("shelltest: runtime ParseVersion is required")
	errPrepareRequired       = errors.New("shelltest: target Prepare is required")
	errInterpretRequired     = errors.New("shelltest: target Interpret is required")
	errInvalidEditorInput    = errors.New("shelltest: editor input must be valid UTF-8 on both sides of the cursor")
)

type shellStartupOperation string

const (
	startupApplicationHelper   shellStartupOperation = "application helper"
	startupBoundaryHelper      shellStartupOperation = "completion boundary helper"
	startupEnvironment         shellStartupOperation = "prepare shell environment"
	startupRuntimeVerification shellStartupOperation = "runtime verification"
)

type shellStartupError struct {
	operation shellStartupOperation
	cause     error
}

func (e shellStartupError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e shellStartupError) Unwrap() error { return e.cause }

type failureSource interface {
	error
	selection() failureSelection
}
