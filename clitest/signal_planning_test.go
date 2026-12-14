package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalPlanningPhaseAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Source, Derived string
		Events          <-chan cli.SignalEvent
	}
	for _, ready := range []bool{true, false} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			Run:  run,
			Declare: func(b *cli.CommandBuilder[config]) {
				source := b.Values.String(&b.Config.Source)
				if ready {
					b.Values.Default(source, "present")
				}
				compute := func(_ context.Context, _ *config, d cli.Dependencies) (string, error) {
					v, ok := d.Get(source)
					if !ok {
						return "", errors.New("source absent")
					}
					return v, nil
				}
				b.Values.Derive(&b.Config.Derived, cli.Value.ComputedBy(compute).From(source))
				events := b.Signals.Endpoint(&b.Config.Events)
				open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
				registeredSource := cli.SignalSource[string]{
					Signals: []cli.SignalDescriptor[string]{{
						Signal:   "interrupt",
						Classes:  cli.SignalClassInterrupt,
						Fidelity: cli.SignalSourceDeliveryFidelityExact,
					}},
					Open: open,
				}
				registered := b.Signals.Source(registeredSource)
				b.Signals.Policy(b.Signals.Match.On(registered.Signal("interrupt")).Each(), b.Signals.Action.Emit(events))
				b.Advisory.Always(cli.Advisory{
					Code:     "advice",
					Severity: cli.NoticeSeverityWarning,
					Message:  "late phase notice",
				})
			},
		}
		app := clitest.Compile(t, definition)
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		raw, err := proof.Inspection()
		if err != nil {
			t.Fatal("invalid premise (check 1): err is non-nil, want nil")
		}
		if raw.Truncated {
			t.Fatal("invalid premise (check 2): raw.Truncated = true, want false")
		}
		if len(raw.SignalEndpoints) != 1 {
			t.Fatalf("invalid premise (check 3): len(raw.SignalEndpoints) = %d, want %d", len(raw.SignalEndpoints), 1)
		}

		for id, ep := range raw.SignalEndpoints {
			loc := clitest.SignalEndpointByID(id)
			if ready {
				if raw.Status != cli.InspectionStatusReady {
					t.Fatalf("ready premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
				}
				if raw.SignalSource.Status != cli.SignalIntegrationStatusReady {
					t.Fatalf("ready premise failed (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusReady)
				}
				if len(ep.EffectivePolicies) != 1 {
					t.Fatalf("ready premise failed (check 3): len(ep.EffectivePolicies) = %d, want %d", len(ep.EffectivePolicies), 1)
				}

				proof.Require(t, loc.EffectivePoliciesExactly(clitest.RootCommand().SignalPolicyAt(0)), loc.BlockedPoliciesExactly())
				continue
			}
			if raw.Status != cli.InspectionStatusIncomplete {
				t.Fatalf("partial premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusIncomplete)
			}
			if raw.SignalSource.Status != cli.SignalIntegrationStatusUnknown {
				t.Fatalf("partial premise failed (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusUnknown)
			}
			if len(ep.EffectivePolicies) != 0 {
				t.Fatalf("partial premise failed (check 3): len(ep.EffectivePolicies) = %d, want %d", len(ep.EffectivePolicies), 0)
			}
			if len(ep.BlockedPolicies) != 0 {
				t.Fatalf("partial premise failed (check 4): len(ep.BlockedPolicies) = %d, want %d", len(ep.BlockedPolicies), 0)
			}

			if ep.Status != cli.SignalEndpointStatusUnknown {
				t.Error("unplanned endpoint has authoritative status")
			}
			for _, policy := range raw.SignalPolicies {
				if policy.Status != cli.SignalPolicyStatusUnknown {
					t.Error("unplanned policy has authoritative status")
				}
			}
		}
	}
}

func TestMissingSignalSourceRetainsBlockedEndpointPlan(t *testing.T) {
	t.Parallel()
	type config struct{ Events <-chan cli.SignalEvent }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "endpoint",
		Run:  run,
		Declare: func(b *cli.CommandBuilder[config]) {
			endpoint := b.Signals.Endpoint(&b.Config.Events)
			b.Signals.Policy(b.Signals.Match.Interrupt().Each(), b.Signals.Action.Emit(endpoint))
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	raw, err := proof.Inspection()
	if err == nil {
		t.Fatal("missing-source premise (check 1): err is nil, want non-nil")
	}
	if raw.SignalSource.Status != cli.SignalIntegrationStatusMissing {
		t.Fatalf("missing-source premise (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusMissing)
	}
	if !raw.SignalSource.Required {
		t.Fatal("missing-source premise (check 3): raw.SignalSource.Required = false, want true")
	}
	if raw.SignalSource.Supplied {
		t.Fatal("missing-source premise (check 4): raw.SignalSource.Supplied = true, want false")
	}
	if len(raw.SignalSource.ResolvedSignals) != 0 {
		t.Fatalf("missing-source premise (check 5): len(raw.SignalSource.ResolvedSignals) = %d, want %d", len(raw.SignalSource.ResolvedSignals), 0)
	}
	if len(raw.SignalSource.MissingSignals) != 0 {
		t.Fatalf("missing-source premise (check 6): len(raw.SignalSource.MissingSignals) = %d, want %d", len(raw.SignalSource.MissingSignals), 0)
	}
	if len(raw.SignalEndpoints) != 1 {
		t.Fatalf("missing-source premise (check 7): len(raw.SignalEndpoints) = %d, want %d", len(raw.SignalEndpoints), 1)
	}

	policy := clitest.RootCommand().SignalPolicyAt(0)
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present())
	integration := clitest.SignalIntegration()
	expectations := []clitest.InspectionExpectation{
		failure,
		integration.Status(cli.SignalIntegrationStatusMissing),
		integration.Required(),
		integration.ResolvedSignalsExactly(),
		integration.MissingSignalsExactly(),
	}
	proof.Require(t, expectations...)
	for id, endpoint := range raw.SignalEndpoints {
		if endpoint.Status != cli.SignalEndpointStatusBlocked {
			t.Fatalf("blocked endpoint plan not published (check 1): endpoint.Status = %v, want %v", endpoint.Status, cli.SignalEndpointStatusBlocked)
		}
		if len(endpoint.BlockedPolicies) != 1 {
			t.Fatalf("blocked endpoint plan not published (check 2): len(endpoint.BlockedPolicies) = %d, want %d", len(endpoint.BlockedPolicies), 1)
		}
		if len(endpoint.EffectivePolicies) != 0 {
			t.Fatalf("blocked endpoint plan not published (check 3): len(endpoint.EffectivePolicies) = %d, want %d", len(endpoint.EffectivePolicies), 0)
		}

		locator := clitest.SignalEndpointByID(id)
		expectations := []clitest.InspectionExpectation{
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
			locator.Status(cli.SignalEndpointStatusBlocked),
			locator.BlockedPoliciesExactly(policy),
			locator.EffectivePoliciesExactly(),
		}
		proof.Require(t, expectations...)
	}
}
