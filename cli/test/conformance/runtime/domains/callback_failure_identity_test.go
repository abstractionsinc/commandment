package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type domainCallbackSpoofError struct{}

func (*domainCallbackSpoofError) Error() string { return "domain callback failed" }
func (*domainCallbackSpoofError) Is(error) bool { return true }

func TestDynamicDomainCallbackCannotImitateInvalidOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		cause   error
		outcome cli.ValueDomainOutcome
		code    cli.DiagnosticCode
	}{
		{"ordinary", errors.New("domain callback failed"), cli.ValueDomainOutcomeFailed, cli.DiagnosticValueDomainProvisionFailure},
		{"custom Is", &domainCallbackSpoofError{}, cli.ValueDomainOutcomeFailed, cli.DiagnosticValueDomainProvisionFailure},
		{"invalid returned output", nil, cli.ValueDomainOutcomeInvalid, cli.DiagnosticInvalidValueDomain},
		{"canceled", context.Canceled, cli.ValueDomainOutcomeCanceled, cli.DiagnosticValueDomainProvisionCancellation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Mode string }
			provide := func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
				b.Value("staged", "must-not-publish")
				if tc.cause == nil {
					b.Value("", "invalid")
				}
				return tc.cause
			}
			definition := cli.Definition[config]{
				Name:            "tool",
				Help:            cli.HelpConfig{Disabled: true},
				ShellCompletion: cli.ShellCompletion{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					domain := root.Values.Domain(provide)
					mode := root.Values.Value(&root.Config.Mode, domain)
					root.Flags.ValueFor(mode).Long("mode")
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{Args: []string{"--mode", "staged"}}
			result, err := app.Inspect(t.Context(), request)
			if err == nil || len(result.ValueDomains) != 1 || result.ValueDomains[0].Outcome != tc.outcome || len(result.ValueDomains[0].Entries) != 0 {
				t.Fatalf("domain outcomes=%+v err=%v", result.ValueDomains, err)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Fatal("original callback cause lost")
			}
			// Exact cause type, independent of the spoof's permissive Is method.
			if spoof, ok := tc.cause.(*domainCallbackSpoofError); ok { //nolint:errorlint // Fixture selection, not error classification.
				got, found := errors.AsType[*domainCallbackSpoofError](err)
				if !found || got != spoof {
					t.Fatal("exact callback cause lost")
				}
			}
			found := false
			for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
				if diagnostic.Code == tc.code {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing diagnostic %s: %+v", tc.code, cli.Diagnostics(err).Diagnostics)
			}
		})
	}
}

func TestDynamicDomainDiagnosticBudgetRetainsCauses(t *testing.T) {
	t.Parallel()
	type config struct{ A, B string }
	first := errors.New("first domain failed")
	second := errors.New("second domain failed")
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		provideA := func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error { return first }
		provideB := func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error { return second }
		a := root.Values.Value(&root.Config.A, root.Values.Domain(provideA))
		b := root.Values.Value(&root.Config.B, root.Values.Domain(provideB))
		root.Flags.ValueFor(a).Long("a")
		root.Flags.ValueFor(b).Long("b")
	}, Run: func(context.Context, *config) error { t.Error("handler admitted failed domains"); return nil }}
	app := clitest.Compile(t, definition)
	args := []string{"--a", "a", "--b", "b"}
	for _, limit := range []int{1, 2} {
		limits := cli.AnalysisLimits{Diagnostics: limit}
		check := func(err error) {
			t.Helper()
			report := cli.Diagnostics(err)
			if !errors.Is(err, first) || !errors.Is(err, second) || len(report.Diagnostics) != limit || report.Truncated != (limit == 1) {
				t.Fatalf("limit=%d report=%+v err=%v", limit, report, err)
			}
		}
		inspectionRequest := cli.InspectionRequest{Args: args, Limits: limits}
		inspection, err := app.Inspect(t.Context(), inspectionRequest)
		check(err)
		if len(inspection.Diagnostics) != limit || inspection.Truncated != (limit == 1) {
			t.Fatalf("limit=%d inspection=%+v", limit, inspection)
		}
		runRequest := cli.RunRequest{Args: args, Limits: limits}
		check(app.Run(t.Context(), runRequest))
	}
}

func TestDynamicDomainCallbackCancellationBoundary(t *testing.T) {
	t.Parallel()
	ordinary := errors.New("independent domain error")
	compound := errors.Join(context.Canceled, ordinary)
	for _, tc := range []struct {
		name            string
		cause           error
		wrappers        int
		cancelWithCause bool
		outcome         cli.ValueDomainOutcome
		code            cli.DiagnosticCode
	}{
		{"exact unary", context.Canceled, 4095, false, cli.ValueDomainOutcomeCanceled, cli.DiagnosticValueDomainProvisionCancellation},
		{"excluded unary", context.Canceled, 4096, false, cli.ValueDomainOutcomeFailed, cli.DiagnosticValueDomainProvisionFailure},
		{"ordinary unary", ordinary, 4095, false, cli.ValueDomainOutcomeFailed, cli.DiagnosticValueDomainProvisionFailure},
		{"unowned compound", compound, 0, false, cli.ValueDomainOutcomeFailed, cli.DiagnosticValueDomainProvisionFailure},
		{"established compound", compound, 0, true, cli.ValueDomainOutcomeCanceled, cli.DiagnosticValueDomainProvisionCancellation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ Mode string }
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(nil)
			returned := tc.cause
			for range tc.wrappers {
				returned = &domainCancellationWrapperError{child: returned}
			}
			calls := 0
			definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
				domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
					calls++
					b.Value("staged", "must-not-publish")
					if tc.cancelWithCause {
						cancel(tc.cause)
					}
					return returned
				})
				mode := root.Values.Value(&root.Config.Mode, domain)
				root.Flags.ValueFor(mode).Long("mode")
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			got, err := app.Inspect(ctx, cli.InspectionRequest{Args: []string{"--mode", "staged"}})
			if err == nil || calls != 1 || len(got.ValueDomains) != 1 || got.ValueDomains[0].Outcome != tc.outcome || len(got.ValueDomains[0].Entries) != 0 {
				t.Fatalf("calls=%d domains=%+v err=%v", calls, got.ValueDomains, err)
			}
			if !errors.Is(err, returned) || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != tc.code {
				t.Fatalf("cause or diagnostic lost: %+v err=%v", got.Diagnostics, err)
			}
		})
	}
}

type domainCancellationWrapperError struct{ child error }

func (*domainCancellationWrapperError) Error() string   { return "wrapped domain callback result" }
func (w *domainCancellationWrapperError) Unwrap() error { return w.child }
