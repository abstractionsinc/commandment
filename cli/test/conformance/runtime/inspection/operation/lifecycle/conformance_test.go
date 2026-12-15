package conformance

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type concurrencyValueConfig struct{ Value string }

type concurrencyOperationTag struct {
	worker    int
	operation string
}

type concurrencyOperationContextKey struct{}

type concurrencyRunObservation struct {
	tag      concurrencyOperationTag
	config   *concurrencyValueConfig
	original string
	current  string
}

type concurrencyRunResult struct {
	worker int
	err    error
}

type inspectionConcurrencyConfig struct{}

func TestConcurrentIndependentPublicOperationsRemainOperationLocal(t *testing.T) {
	t.Parallel()
	type config = concurrencyValueConfig
	type operationTag = concurrencyOperationTag
	type operationContextKey = concurrencyOperationContextKey
	type runObservation = concurrencyRunObservation
	type runResult = concurrencyRunResult

	const operations = 8
	operationKey := operationContextKey{}
	providerCalls := make(map[operationTag]int)
	completerCalls := make(map[operationTag]int)
	var accountingMu sync.Mutex
	recordCall := func(calls map[operationTag]int, ctx context.Context) {
		tag, ok := ctx.Value(operationKey).(operationTag)
		if !ok {
			tag = operationTag{
				worker:    -1,
				operation: "missing operation context",
			}
		}
		accountingMu.Lock()
		calls[tag]++
		accountingMu.Unlock()
	}

	runStarted := make(chan runObservation, operations)
	runFinished := make(chan runObservation, operations)
	releaseRuns := make(chan struct{})
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[config]) error {
				recordCall(providerCalls, ctx)
				batch.Command(cli.Command[config]{
					Name: "remote",
				})
				return nil
			})
			root.Flags.String(&root.Config.Value).CompleteBy(func(ctx context.Context, cfg *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				recordCall(completerCalls, ctx)
				if cfg.Value != "" {
					return cli.CompletionContribution{}, fmt.Errorf(
						"completion observed contaminated config value %q",
						cfg.Value,
					)
				}
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "stable",
					}},
				}
				return contribution, nil
			}).
				Long("value")
		},
		Run: func(ctx context.Context, cfg *config) error {
			tag, _ := ctx.Value(operationKey).(operationTag)
			original := cfg.Value
			cfg.Value = "mutated:" + original
			runStarted <- runObservation{
				tag:      tag,
				config:   cfg,
				original: original,
				current:  cfg.Value,
			}
			<-releaseRuns
			runFinished <- runObservation{
				tag:      tag,
				config:   cfg,
				original: original,
				current:  cfg.Value,
			}
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	// Admit every Run and keep its mutable handed-off configuration live while
	// the other public operations execute. This is a causal overlap barrier, not
	// a scheduler-timing assumption.
	runResults := make(chan runResult, operations)
	for worker := range operations {
		ctx := context.WithValue(t.Context(), operationKey, operationTag{
			worker:    worker,
			operation: "Run",
		})
		go func(worker int, ctx context.Context) {
			runResults <- runResult{
				worker: worker,
				err: app.Run(ctx, cli.RunRequest{
					Args: []string{"--value", fmt.Sprintf("run-%d", worker)},
				}),
			}
		}(worker, ctx)
	}

	started := make(map[int]runObservation, operations)
	configs := make(map[*config]int, operations)
	for len(started) < operations {
		select {
		case result := <-runResults:
			t.Fatalf("Run %d returned before overlap barrier: %v", result.worker, result.err)
		case observation := <-runStarted:
			worker := observation.tag.worker
			if observation.tag.operation != "Run" || worker < 0 || worker >= operations {
				t.Fatalf("Run admitted without operation-local context: %#v", observation.tag)
			}
			if _, exists := started[worker]; exists {
				t.Fatalf("Run %d admitted more than once", worker)
			}
			wantOriginal := fmt.Sprintf("run-%d", worker)
			wantCurrent := "mutated:" + wantOriginal
			if observation.original != wantOriginal || observation.current != wantCurrent {
				t.Fatalf(
					"Run %d config = original %q current %q, want %q/%q",
					worker,
					observation.original,
					observation.current,
					wantOriginal,
					wantCurrent,
				)
			}
			if previous, exists := configs[observation.config]; exists {
				t.Fatalf("Runs %d and %d shared configuration storage %p", previous, worker, observation.config)
			}
			started[worker] = observation
			configs[observation.config] = worker
		}
	}

	startMixed := make(chan struct{})
	errs := make(chan error, operations)
	var wg sync.WaitGroup
	for worker := range operations {
		wg.Go(func() {
			<-startMixed

			inspectCtx := context.WithValue(
				t.Context(),
				operationKey,
				operationTag{
					worker:    worker,
					operation: "Inspect",
				},
			)
			request := cli.InspectionRequest{
				Args: []string{"--value", fmt.Sprintf("inspect-%d", worker)},
			}
			inspection, err := app.Inspect(inspectCtx, request)
			if err != nil || inspection.Status != cli.InspectionStatusReady {
				errs <- concurrentOperationError{
					operation: "Inspect",
					err:       err,
				}
				return
			}

			commandCtx := context.WithValue(
				t.Context(),
				operationKey,
				operationTag{
					worker:    worker,
					operation: "command Complete",
				},
			)
			completionRequest := cli.CompletionRequest{
				Args: []string{""},
				Cursor: cli.CompletionCursor{
					Argument: 0,
				},
			}
			commandCompletion, err := app.Complete(commandCtx, completionRequest)
			if err != nil || !completionContainsValue(commandCompletion, "remote") {
				errs <- concurrentOperationError{
					operation: "command Complete",
					err:       err,
				}
				return
			}

			valueCtx := context.WithValue(
				t.Context(),
				operationKey,
				operationTag{
					worker:    worker,
					operation: "value Complete",
				},
			)
			valueCompletionRequest := cli.CompletionRequest{
				Args: []string{"--value", ""},
				Cursor: cli.CompletionCursor{
					Argument: 1,
				},
			}
			valueCompletion, err := app.Complete(valueCtx, valueCompletionRequest)
			if err != nil || !completionContainsValue(valueCompletion, "stable") {
				errs <- concurrentOperationError{
					operation: "value Complete",
					err:       err,
				}
				return
			}
			if schema := app.Schema(); schema.Root == 0 {
				errs <- concurrentOperationError{
					operation: "Schema",
					err:       nil,
				}
				return
			}
			reference, err := app.Reference(cli.ReferenceOptions{})
			if err != nil || reference.Root == 0 {
				errs <- concurrentOperationError{
					operation: "Reference",
					err:       err,
				}
			}
		})
	}
	close(startMixed)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if t.Failed() {
		close(releaseRuns)
		return
	}

	close(releaseRuns)
	for range operations {
		observation := <-runFinished
		worker := observation.tag.worker
		wantCurrent := "mutated:" + fmt.Sprintf("run-%d", worker)
		if observation.current != wantCurrent {
			t.Fatalf(
				"Run %d config changed while other public operations overlapped: got %q, want %q",
				worker,
				observation.current,
				wantCurrent,
			)
		}
		if startedObservation, ok := started[worker]; !ok || startedObservation.config != observation.config {
			t.Fatalf(
				"Run %d changed configuration identity across admission: %p -> %p",
				worker,
				startedObservation.config,
				observation.config,
			)
		}
	}
	for range operations {
		result := <-runResults
		if result.err != nil {
			t.Fatalf("Run %d error = %v", result.worker, result.err)
		}
	}

	// A completed Run's mutation must not contaminate later public-operation
	// observations from the same compiled Application.
	postWorker := operations
	postInspectCtx := context.WithValue(
		t.Context(),
		operationKey,
		operationTag{
			worker:    postWorker,
			operation: "Inspect",
		},
	)
	request := cli.InspectionRequest{
		Args: []string{"--value", "post"},
	}
	postInspection, err := app.Inspect(postInspectCtx, request)
	if err != nil || postInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("post-Run Inspect = status %v err %v", postInspection.Status, err)
	}
	postCommandCtx := context.WithValue(
		t.Context(),
		operationKey,
		operationTag{
			worker:    postWorker,
			operation: "command Complete",
		},
	)
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	postCommandCompletion, err := app.Complete(postCommandCtx, completionRequest)
	if err != nil || !completionContainsValue(postCommandCompletion, "remote") {
		t.Fatalf("post-Run command Complete = %#v err %v", postCommandCompletion, err)
	}
	postValueCtx := context.WithValue(
		t.Context(),
		operationKey,
		operationTag{
			worker:    postWorker,
			operation: "value Complete",
		},
	)
	postValueCompletionRequest := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	postValueCompletion, err := app.Complete(postValueCtx, postValueCompletionRequest)
	if err != nil || !completionContainsValue(postValueCompletion, "stable") {
		t.Fatalf("post-Run value Complete = %#v err %v", postValueCompletion, err)
	}
	if schema := app.Schema(); schema.Root == 0 {
		t.Fatal("post-Run Schema() returned an invalid root")
	}
	if reference, err := app.Reference(cli.ReferenceOptions{}); err != nil || reference.Root == 0 {
		t.Fatalf("post-Run Reference() = root %v err %v", reference.Root, err)
	}

	accountingMu.Lock()
	providerSnapshot := make(map[operationTag]int, len(providerCalls))
	maps.Copy(providerSnapshot, providerCalls)
	completerSnapshot := make(map[operationTag]int, len(completerCalls))
	maps.Copy(completerSnapshot, completerCalls)
	accountingMu.Unlock()

	expectedProviders := make(map[operationTag]int, operations*4+3)
	expectedCompleters := make(map[operationTag]int, operations+1)
	for worker := range operations {
		expectedProviders[operationTag{
			worker:    worker,
			operation: "Run",
		}] = 1
		expectedProviders[operationTag{
			worker:    worker,
			operation: "Inspect",
		}] = 1
		expectedProviders[operationTag{
			worker:    worker,
			operation: "command Complete",
		}] = 1
		expectedProviders[operationTag{
			worker:    worker,
			operation: "value Complete",
		}] = 1
		expectedCompleters[operationTag{
			worker:    worker,
			operation: "value Complete",
		}] = 1
	}
	expectedProviders[operationTag{
		worker:    postWorker,
		operation: "Inspect",
	}] = 1
	expectedProviders[operationTag{
		worker:    postWorker,
		operation: "command Complete",
	}] = 1
	expectedProviders[operationTag{
		worker:    postWorker,
		operation: "value Complete",
	}] = 1
	expectedCompleters[operationTag{
		worker:    postWorker,
		operation: "value Complete",
	}] = 1
	if len(providerSnapshot) != len(expectedProviders) {
		t.Fatalf("provider accounting keys = %#v, want %#v", providerSnapshot, expectedProviders)
	}
	for tag, want := range expectedProviders {
		if got := providerSnapshot[tag]; got != want {
			t.Fatalf("provider calls for %#v = %d, want %d; all = %#v", tag, got, want, providerSnapshot)
		}
	}
	if len(completerSnapshot) != len(expectedCompleters) {
		t.Fatalf("completer accounting keys = %#v, want %#v", completerSnapshot, expectedCompleters)
	}
	for tag, want := range expectedCompleters {
		if got := completerSnapshot[tag]; got != want {
			t.Fatalf("completer calls for %#v = %d, want %d; all = %#v", tag, got, want, completerSnapshot)
		}
	}

	// Mutating one detached public snapshot cannot reconfigure the compiled
	// application or a later snapshot.
	first := app.Schema()
	if len(first.CommandOrder) == 0 {
		t.Fatal("Schema() returned empty command order")
	}
	first.CommandOrder[0] = 0
	second := app.Schema()
	if len(second.CommandOrder) == 0 || second.CommandOrder[0] == 0 {
		t.Fatalf("later Schema() was contaminated by retained snapshot mutation: %#v", second.CommandOrder)
	}
}

type concurrentOperationError struct {
	operation string
	err       error
}

func (err concurrentOperationError) Error() string {
	if err.err != nil {
		return err.operation + ": " + err.err.Error()
	}
	return err.operation + ": unexpected result"
}

func completionContainsValue(result cli.Completion, want string) bool {
	for _, item := range result.Items {
		if item.Value == want {
			return true
		}
	}
	return false
}

func TestInspectionDoesNotEnterExecutionOrSignalRuntime(t *testing.T) {
	t.Parallel()
	type config = inspectionConcurrencyConfig
	middlewareCalled := false
	handlerCalled := false
	noticeDelivered := false
	source := &inspectionCountingSignalSource{}
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			registeredSignal := root.Signals.Source(source.Source()).Signal("counted")
			root.Signals.Policy(
				root.Signals.Match.On(registeredSignal).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Advisory.Always(cli.Advisory{
				Code:     "observed",
				Severity: cli.NoticeSeverityWarning,
				Message:  "observed",
			})
		},
		Middleware: []cli.Middleware[config]{func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
			middlewareCalled = true
			return next(ctx)
		}},
		Run: func(context.Context, *config) error {
			handlerCalled = true
			return nil
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		clitest.NoticesExactly(clitest.Notice(cli.NoticeAdvisory).Advisory("observed")),
	)
	if middlewareCalled || handlerCalled || noticeDelivered {
		t.Fatalf(
			"Inspection entered execution side effects: middleware=%v handler=%v notice=%v",
			middlewareCalled,
			handlerCalled,
			noticeDelivered,
		)
	}
	if source.open != 0 {
		t.Fatalf("Inspection created signal runtime: open=%d", source.open)
	}
}

// Schema, Reference and Completion are non-Run frontends: none may establish
// or subscribe to a signal source. The source panics and counts on Open so a
// violation is both loud and directly measurable across all three frontends.
func TestSchemaReferenceAndCompletionNeverOpenSignalSources(t *testing.T) {
	t.Parallel()
	type config = inspectionConcurrencyConfig
	var opens atomic.Int32
	source := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "counted",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(context.Context) (cli.SignalStream[string], error) {
			opens.Add(1)
			panic("signal source opened by a non-Run frontend")
		},
	}
	definition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			registeredSignal := root.Signals.Source(source).Signal("counted")
			root.Signals.Policy(
				root.Signals.Match.On(registeredSignal).During(cli.SignalPhaseExecution).Each(),
				root.Signals.Action.Ignore(),
			)
			root.Subcommands.Command(cli.Command[config]{Name: "remote"})
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	if schema.Root == 0 {
		t.Fatal("Schema() returned an invalid root")
	}
	if got := opens.Load(); got != 0 {
		t.Fatalf("Schema opened the signal source %d times", got)
	}
	reference, err := app.Reference(cli.ReferenceOptions{})
	if err != nil || reference.Root == 0 {
		t.Fatalf("Reference() = root %v err %v", reference.Root, err)
	}
	if got := opens.Load(); got != 0 {
		t.Fatalf("Reference opened the signal source %d times", got)
	}
	request := cli.CompletionRequest{
		Args:   []string{""},
		Cursor: cli.CompletionCursor{Argument: 0},
	}
	completion, err := app.Complete(t.Context(), request)
	if err != nil || !completionContainsValue(completion, "remote") {
		t.Fatalf("Complete() candidates = %#v err %v", completion.Items, err)
	}
	if got := opens.Load(); got != 0 {
		t.Fatalf("Completion opened the signal source %d times", got)
	}
	// Inspection is a non-Run frontend too; keep the counter control local to
	// this app so all four frontends are observed against one source.
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t, clitest.InspectionReady())
	if got := opens.Load(); got != 0 {
		t.Fatalf("Inspection opened the signal source %d times", got)
	}
}

type inspectionCountingSignalSource struct {
	open int
}

func (source *inspectionCountingSignalSource) Source() cli.SignalSource[string] {
	signalSource := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "counted",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(_ context.Context) (cli.SignalStream[string], error) {
			source.open++
			stream := cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
			}
			return stream, nil
		},
	}
	return signalSource
}

type inspectionModeConfig struct{ Mode string }

func TestInspectionMaterializesDynamicDomainOnlyOnDemandAndReusesCanonicalDomainLanguage(t *testing.T) {
	t.Parallel()
	type config = inspectionModeConfig
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					calls++
					canonical := builder.Value(
						"prod",
						"production",
					).Description("Production environment").Hidden()

					builder.Alias("p", canonical)
					return nil
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	if calls != 0 {
		t.Fatalf("Compile() executed dynamic domain %d times", calls)
	}

	root := clitest.RootCommand()
	value := root.Flag("--mode").Value()
	domain := value.Domain(cli.ValueDomainUseDestination)
	canonical := domain.Entry("prod")
	alias := domain.Entry("p")
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), domain.Outcome(cli.ValueDomainOutcomeNotNeeded), domain.InvocationScoped(),
	)
	if calls != 0 {
		t.Fatalf("idle Inspect() executed dynamic domain %d times", calls)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "p"},
	}).Require(t,
		clitest.InspectionReady(),
		domain.Outcome(cli.ValueDomainOutcomeReady), domain.InvocationScoped(), domain.EntriesExactly(canonical, alias),
		canonical.Hidden(), canonical.PresentedDescription(cli.Description{
			Short: "Production environment",
		}),
		alias.Canonical(canonical), alias.PresentedDescription(cli.Description{}), value.Resolved(), value.Text("prod"),
	)
	if calls != 1 {
		t.Fatalf("dynamic domain calls = %d, want 1", calls)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "prod"},
	}).Require(t,
		clitest.InspectionReady(), domain.Outcome(cli.ValueDomainOutcomeReady), domain.InvocationScoped(),
	)
	if calls != 2 {
		t.Fatalf("dynamic domain calls after second operation = %d, want 2", calls)
	}
}
