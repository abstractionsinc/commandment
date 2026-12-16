package clibench_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clibench"
)

const benchmarkChildName = "child"

type benchmarkCallRecorder struct {
	mu    sync.Mutex
	calls int
	wrong bool
}

func (recorder *benchmarkCallRecorder) reset() {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.calls = 0
	recorder.wrong = false
}

func (recorder *benchmarkCallRecorder) record(matches bool) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.calls++
	if !matches {
		recorder.wrong = true
	}
}

func (recorder *benchmarkCallRecorder) result() (int, bool) {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	return recorder.calls, recorder.wrong
}

func BenchmarkContractRun(b *testing.B) {
	benchmarkCtx := b.Context()
	recorder := &benchmarkCallRecorder{}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run: func(ctx context.Context, _ *struct{}) error {
			recorder.record(ctx == benchmarkCtx)
			return nil
		},
	}
	app := mustCompile(b, definition)
	request := cli.RunRequest{}
	if err := app.Run(benchmarkCtx, request); err != nil {
		b.Fatalf("Run preflight: %v", err)
	}
	recorder.reset()

	clibench.Run(b, app, request)

	calls, wrongContext := recorder.result()
	if calls != b.N || wrongContext {
		b.Fatalf("Run calls %d, want %d, context mismatch %t", calls, b.N, wrongContext)
	}
}

func BenchmarkContractInspect(b *testing.B) {
	benchmarkCtx := b.Context()
	recorder := &benchmarkCallRecorder{}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Run: func(context.Context, *struct{}) error {
			return nil
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[struct{}]) error {
				recorder.record(ctx == benchmarkCtx)
				batch.Command(cli.Command[struct{}]{
					Name: benchmarkChildName,
				})
				return nil
			})
		},
	}
	app := mustCompile(b, definition)
	request := cli.InspectionRequest{
		Args: []string{benchmarkChildName},
	}
	preflight, err := app.Inspect(benchmarkCtx, request)
	if err != nil {
		b.Fatalf("Inspect preflight: %v", err)
	}
	if preflight.Status != cli.InspectionStatusReady {
		b.Fatalf("Inspect preflight = %#v, want ready observation", preflight)
	}
	recorder.reset()

	clibench.Inspect(b, app, request)

	calls, wrongContext := recorder.result()
	if calls != b.N || wrongContext {
		b.Fatalf("Inspect calls %d, want %d, context mismatch %t", calls, b.N, wrongContext)
	}
}

func BenchmarkContractComplete(b *testing.B) {
	benchmarkCtx := b.Context()
	recorder := &benchmarkCallRecorder{}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(ctx context.Context, batch *cli.CommandBatch[struct{}]) error {
				recorder.record(ctx == benchmarkCtx)
				batch.Command(cli.Command[struct{}]{
					Name: "remote",
				})
				return nil
			})
		},
	}
	app := mustCompile(b, definition)
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	preflight, err := app.Complete(benchmarkCtx, request)
	if err != nil {
		b.Fatalf("Complete preflight: %v", err)
	}
	found := false
	for _, item := range preflight.Items {
		if item.Value == "remote" {
			found = true
			break
		}
	}
	if !found {
		b.Fatalf("Complete preflight does not contain provider command: %#v", preflight.Items)
	}
	recorder.reset()

	clibench.Complete(b, app, request)

	calls, wrongContext := recorder.result()
	if calls != b.N || wrongContext {
		b.Fatalf("Complete calls %d, want %d, context mismatch %t", calls, b.N, wrongContext)
	}
}

func BenchmarkContractSchema(b *testing.B) {
	definition := cli.Definition[struct{}]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
	}
	app := mustCompile(b, definition)
	preflight := app.Schema()
	if len(preflight.Commands) != 1 {
		b.Fatalf("Schema preflight commands = %d, want 1", len(preflight.Commands))
	}

	clibench.Schema(b, app)

	if b.N < 1 {
		b.Fatalf("Schema benchmark N = %d, want positive", b.N)
	}
}

func BenchmarkContractReference(b *testing.B) {
	definition := cli.Definition[struct{}]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
	}
	app := mustCompile(b, definition)
	options := cli.ReferenceOptions{}
	preflight, err := app.Reference(options)
	if err != nil {
		b.Fatalf("Reference preflight: %v", err)
	}
	if len(preflight.Commands) != 1 {
		b.Fatalf("Reference preflight commands = %d, want 1", len(preflight.Commands))
	}

	clibench.Reference(b, app, options)

	if b.N < 1 {
		b.Fatalf("Reference benchmark N = %d, want positive", b.N)
	}
}

func BenchmarkContractCompile(b *testing.B) {
	var declarations atomic.Int64
	definition := cli.Definition[struct{}]{
		Name: "tool",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(*cli.CommandBuilder[struct{}]) {
			declarations.Add(1)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		b.Fatalf("Compile preflight: %v", err)
	}
	if schema := app.Schema(); len(schema.Commands) != 1 {
		b.Fatalf("Compile preflight schema commands = %d, want 1", len(schema.Commands))
	}
	declarations.Store(0)

	clibench.Compile(b, definition)

	if got := declarations.Load(); got != int64(b.N) {
		b.Fatalf("Compile declarations = %d, want %d", got, b.N)
	}
}

func mustCompile(t testing.TB, definition cli.Definition[struct{}]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}
