package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestNoticeCollectionPhaseAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Source, Derived string }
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
				b.Advisory.Always(cli.Advisory{
					Code:     "advice",
					Severity: cli.NoticeSeverityWarning,
					Message:  "notice canary",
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

		root := raw.Commands[raw.CommandOrder[0]]
		if len(root.Advisories) != 1 {
			t.Fatal("missing advisory declaration")
		}
		if ready {
			if raw.Status != cli.InspectionStatusReady {
				t.Fatalf("positive premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
			}
			if root.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched {
				t.Fatal("positive premise failed (check 2): root.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched = true, want false")
			}
			if len(raw.Notices) != 1 {
				t.Fatalf("positive premise failed (check 3): len(raw.Notices) = %d, want %d", len(raw.Notices), 1)
			}

			expectations := []clitest.InspectionExpectation{
				clitest.NoticesExactly(clitest.NoticeAt(0)),
				clitest.Notice(cli.NoticeAdvisory).Present(),
				clitest.Notice(cli.NoticeSignalHint).Absent(),
			}
			proof.Require(t, expectations...)
			continue
		}
		if raw.Status != cli.InspectionStatusIncomplete {
			t.Fatalf("partial premise failed (check 1): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusIncomplete)
		}
		if root.Advisories[0].Outcome == cli.AdvisoryOutcomeMatched {
			t.Fatal("partial premise failed (check 2): root.Advisories[0].Outcome == cli.AdvisoryOutcomeMatched = true, want false")
		}
		if len(raw.Notices) != 0 {
			t.Fatalf("partial premise failed (check 3): len(raw.Notices) = %d, want %d", len(raw.Notices), 0)
		}
	}
}

func TestNoticePrefixAndLaterRejectionAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Events <-chan cli.SignalEvent
		Gate   string
	}
	cause := errors.New("advisory independent failure")
	for _, partial := range []bool{false, true} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			Run:  run,
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Advisory.Always(cli.Advisory{
					Code:     "first",
					Severity: cli.NoticeSeverityWarning,
					Message:  "first",
				})
				if partial {
					gate := b.Values.String(&b.Config.Gate)
					b.Values.Default(gate, "present")
					b.Notice.SuppressWhen(b.When.Resolved(gate), cli.NoticeMatch{
						AdvisoryCode: "first",
					})
					detect := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, cause }
					b.Advisory.Detect(detect, cli.Advisory{
						Code:     "second",
						Severity: cli.NoticeSeverityWarning,
						Message:  "second",
					})
					b.Advisory.Always(cli.Advisory{
						Code:     "third",
						Severity: cli.NoticeSeverityWarning,
						Message:  "third",
					})
				} else {
					endpoint := b.Signals.Endpoint(&b.Config.Events)
					open := func(context.Context) (cli.SignalStream[string], error) { panic("inspection opened source") }
					source := cli.SignalSource[string]{
						Signals: []cli.SignalDescriptor[string]{{
							Signal:   "interrupt",
							Classes:  cli.SignalClassInterrupt,
							Fidelity: cli.SignalSourceDeliveryFidelityExact,
						}},
						Open: open,
					}
					registered := b.Signals.Source(source)
					b.Signals.Policy(b.Signals.Match.On(registered.Signal("interrupt")).Each(), b.Signals.Action.Emit(endpoint).ThenAbort(5))
				}
			},
		}
		app := clitest.Compile(t, definition)
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		raw, err := proof.Inspection()
		if err == nil {
			t.Fatal("invalid fixture (check 1): err is nil, want non-nil")
		}
		if raw.Truncated {
			t.Fatal("invalid fixture (check 2): raw.Truncated = true, want false")
		}
		if raw.Status != cli.InspectionStatusRejected {
			t.Fatalf("invalid fixture (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusRejected)
		}
		if len(raw.Notices) != 1 {
			t.Fatalf("invalid fixture (check 4): len(raw.Notices) = %d, want %d", len(raw.Notices), 1)
		}
		if raw.Notices[0].AdvisoryCode != "first" {
			t.Fatal("invalid fixture (check 5): raw.Notices[0].AdvisoryCode != \"first\" = true, want false")
		}

		first := clitest.NoticeAt(0)
		if !partial {
			if raw.SignalSource.Status != cli.SignalIntegrationStatusIncompatible {
				t.Fatal("late failure premise failed")
			}
			expectations := []clitest.InspectionExpectation{
				clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticIncompatibleSignalSource).Present()),
				clitest.NoticesExactly(first),
				clitest.Notice(cli.NoticeAdvisory).Present(),
			}
			proof.Require(t, expectations...)
			continue
		}
		if !errors.Is(err, cause) {
			t.Fatal("partial cause or phase premise failed (check 1): !errors.Is(err, cause) = true, want false")
		}
		if raw.SignalSource.Status != cli.SignalIntegrationStatusUnknown {
			t.Fatalf("partial cause or phase premise failed (check 2): raw.SignalSource.Status = %v, want %v", raw.SignalSource.Status, cli.SignalIntegrationStatusUnknown)
		}

		root := raw.Commands[raw.CommandOrder[0]]
		if len(root.Advisories) != 3 {
			t.Fatalf("partial advisory premise failed (check 1): len(root.Advisories) = %d, want %d", len(root.Advisories), 3)
		}
		if root.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched {
			t.Fatal("partial advisory premise failed (check 2): root.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched = true, want false")
		}
		if root.Advisories[2].Outcome != cli.AdvisoryOutcomeNotEvaluated {
			t.Fatal("partial advisory premise failed (check 3): root.Advisories[2].Outcome != cli.AdvisoryOutcomeNotEvaluated = true, want false")
		}

		fail := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticAdvisoryEvaluationFailure).Present())
		expectations := []clitest.InspectionExpectation{
			fail,
			first.Present(),
			first.Message("first"),
			first.Severity(cli.NoticeSeverityWarning),
		}
		proof.Require(t, expectations...)
	}
}

// Policy truncation can retain lifecycle Notices even though it cannot
// establish the complete Notice collection or suppression analysis.
func TestNoticeLifecyclePrefixUnderTruncation(t *testing.T) {
	t.Parallel()
	type config struct{ Old string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Old).Long("old").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.0.0",
				DeprecatedIn: "2.0.0",
			})
			reject := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil }
			root.Rule.Check("first", reject)
			root.Rule.Check("second", reject)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old", "value"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated Notice premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid truncated Notice premise (check 2): i.Truncated = false, want true")
	}
	if len(i.Diagnostics) != 1 {
		t.Fatalf("invalid truncated Notice premise (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
	}
	if len(i.Notices) != 1 {
		t.Fatalf("invalid truncated Notice premise (check 4): len(i.Notices) = %d, want %d", len(i.Notices), 1)
	}
	if i.Notices[0].Code != cli.NoticeDeprecatedFlag {
		t.Fatalf("invalid truncated Notice premise (check 5): i.Notices[0].Code = %v, want %v", i.Notices[0].Code, cli.NoticeDeprecatedFlag)
	}
	if i.Notices[0].Declaration.FlagSpelling == 0 {
		t.Fatal("invalid truncated Notice premise (check 6): i.Notices[0].Declaration.FlagSpelling == 0 = true, want false")
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Code(cli.DiagnosticRuleViolation))
	first := clitest.NoticeAt(0)
	const foreign = 999999
	if _, ok := i.Commands[foreign]; ok || i.Notices[0].Command == 0 {
		t.Fatal("invalid command identity premise")
	}
	expectations := []clitest.InspectionExpectation{
		failure,
		first.Present(),
		first.Code(cli.NoticeDeprecatedFlag),
		first.Severity(cli.NoticeSeverityWarning),
		first.On(clitest.FlagSpellingByID(i.Notices[0].Declaration.FlagSpelling)).Present(),
		first.On(clitest.FlagByID(999999)).Absent(),
		first.On(clitest.CommandByID(i.Notices[0].Command)).Present(),
		first.On(clitest.RootCommand()).Present(),
		first.On(clitest.CommandByID(foreign)).Absent(),
		first.On(clitest.CommandByID(foreign).Flag("--missing")).Absent(),
		clitest.Notice(cli.NoticeDeprecatedFlag).On(clitest.CommandByID(foreign)).Absent(),
	}
	proof.Require(t, expectations...)
}
