package conformance

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestIndependentProviderAndDomainFailure(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	domainCause := errors.New("domain cause")
	providerCause := errors.New("independent provider cause")
	for _, name := range []string{"run", "inspect", "complete"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			domainCalls, blockedCalls, failedCalls := 0, 0, 0
			definition := cli.Definition[config]{
				Name: "proof",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[config]) {
					d := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						domainCalls++
						d.Value("one", "one")
						return domainCause
					})
					v := b.Values.Value(&b.Config.Mode, d)
					b.Flags.ValueFor(v).Long("mode")
					b.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[config]) error { blockedCalls++; return nil }, v)
					b.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[config]) error { failedCalls++; return providerCause })
				},
				Run: func(context.Context, *config) error { t.Error("handler ran"); return nil },
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			args := []string{"--mode", "one", "child"}
			var projected []cli.Diagnostic
			switch name {
			case "inspect":
				var actual cli.Inspection
				request := cli.InspectionRequest{
					Args: args,
				}
				actual, err = app.Inspect(t.Context(), request)
				if actual.Status != cli.InspectionStatusRejected {
					t.Errorf("status=%v", actual.Status)
				}
				projected = actual.Diagnostics
			case "complete":
				var actual cli.Completion
				request := cli.CompletionRequest{
					Args: args,
					Cursor: cli.CompletionCursor{
						Argument: 2,
						Byte:     5,
					},
				}
				actual, err = app.Complete(t.Context(), request)
				if !actual.Partial {
					t.Error("Completion not partial")
				}
				projected = actual.Diagnostics
			case "run":
				request := cli.RunRequest{
					Args: args,
				}
				err = app.Run(t.Context(), request)
			}
			if domainCalls != 1 || blockedCalls != 0 || failedCalls != 1 {
				t.Fatalf("domain=%d blocked=%d failed=%d", domainCalls, blockedCalls, failedCalls)
			}
			if !errors.Is(err, domainCause) || !errors.Is(err, providerCause) {
				t.Errorf("lost independent cause: %v", err)
			}
			want := []cli.DiagnosticCode{cli.DiagnosticCommandProviderFailure, cli.DiagnosticValueDomainProvisionFailure}
			var codes []cli.DiagnosticCode
			for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
				if diagnostic.Code == want[0] || diagnostic.Code == want[1] {
					codes = append(codes, diagnostic.Code)
				}
			}
			if !reflect.DeepEqual(codes, want) {
				t.Errorf("materialization diagnostics=%v want %v", codes, want)
			}
			if name != "run" {
				codes = nil
				for _, diagnostic := range projected {
					if diagnostic.Code == want[0] || diagnostic.Code == want[1] {
						codes = append(codes, diagnostic.Code)
					}
				}
				if !reflect.DeepEqual(codes, want) {
					t.Errorf("artifact materialization diagnostics=%v want %v", codes, want)
				}
			}
		})
	}
}
