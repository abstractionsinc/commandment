package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Notice suppression is separate from Notice semantic presence. The exact
// collection, severity, presentation fields, subject ownership, and ordered
// suppressing declarations are all read from one real Inspection.
func TestDiagnosticNoticeSuppressionAndPresentation(t *testing.T) {
	t.Parallel()
	app := diagnosticNoticeApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"approach", "--reckless", "--old-speed", "3", "earth"},
	}
	unquiet := clitest.Inspect(ctx, app, request)
	unquietReport, err := unquiet.Inspection()
	if err != nil {
		t.Fatal("expected advisory and deprecated-flag notices (check 1): err is non-nil, want nil")
	}
	if len(unquietReport.Notices) != 2 {
		t.Fatalf("expected advisory and deprecated-flag notices (check 2): len(unquietReport.Notices) = %d, want %d", len(unquietReport.Notices), 2)
	}

	var deprecatedNotice cli.NoticeInspection
	for _, notice := range unquietReport.Notices {
		if notice.Code == cli.NoticeDeprecatedFlag {
			deprecatedNotice = notice
		}
	}
	deprecatedSpelling := deprecatedNotice.Declaration.FlagSpelling
	if deprecatedSpelling == 0 {
		t.Fatalf("deprecated-flag notice has no flag-spelling identity: %+v", deprecatedNotice)
	}
	spelling, ok := unquietReport.FlagSpellings[deprecatedSpelling]
	if !ok || spelling.Flag == 0 {
		t.Fatalf("deprecated-flag notice spelling does not resolve to a flag: %+v", unquietReport.FlagSpellings)
	}
	advisory := clitest.Notice(cli.NoticeAdvisory).Advisory("reckless-approach")
	deprecated := clitest.Notice(cli.NoticeDeprecatedFlag).On(clitest.FlagSpellingByID(deprecatedSpelling))
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.NoticesExactly(advisory, deprecated),
		advisory.On(clitest.Command("approach")).Present(),
		advisory.Severity(cli.NoticeSeverityWarning),
		advisory.Message("reckless approach enabled"),
		advisory.Reason("high risk"),
		advisory.Hint("prefer safe mode"),
		advisory.Suppression(cli.NoticeSuppressionNotSuppressed),
		advisory.RepairCount(0),
		deprecated.Severity(cli.NoticeSeverityWarning),
		deprecated.Message(""),
		deprecated.Reason("use --speed"),
		deprecated.Suppression(cli.NoticeSuppressionNotSuppressed),
		clitest.NoticeAt(2).Absent(),
		clitest.Notice(cli.NoticeSignalHint).Absent(),
		clitest.Notice(cli.NoticeAdvisory).Advisory("missing").Absent(),
		clitest.NoticeAt(0).Advisory("missing").Absent(),
		clitest.NoticeAt(0).Present(),
	}
	unquiet.Require(t, inspectionExpectations...)

	quietRequest := cli.InspectionRequest{
		Args: []string{"approach", "--reckless", "--quiet", "--old-speed", "3", "earth"},
	}
	quiet := clitest.Inspect(ctx, app, quietRequest)
	quietReport, err := quiet.Inspection()
	if err != nil {
		t.Fatal("expected suppressed advisory and deprecated-flag notices (check 1): err is non-nil, want nil")
	}
	if len(quietReport.Notices) != 2 {
		t.Fatalf("expected suppressed advisory and deprecated-flag notices (check 2): len(quietReport.Notices) = %d, want %d", len(quietReport.Notices), 2)
	}

	for index, notice := range quietReport.Notices {
		if notice.Suppression != cli.NoticeSuppressionSuppressed || len(notice.SuppressedBy) != 1 {
			t.Fatalf("notice %d did not retain its exact suppression relational state: %+v", index, notice)
		}
	}
	suppressing := clitest.Command("approach").NoticeSuppressionAt(0)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.NoticesExactly(advisory, deprecated),
		advisory.Suppression(cli.NoticeSuppressionSuppressed),
		advisory.SuppressedByExactly(suppressing),
		deprecated.Suppression(cli.NoticeSuppressionSuppressed),
		deprecated.SuppressedByExactly(suppressing),
		clitest.Command("approach").NoticeSuppressionsExactly(suppressing),
	}
	quiet.Require(t, inspectionExpectations2...)

	if deprecatedNotice.Replacement != nil {
		t.Fatal("invalid notice relation premise")
	}
}

// A sensitive lifecycle Notice keeps its safe severity, reason, and exact
// declaration identity while withholding its subject and presentation text.
func TestDiagnosticSensitiveNoticeRedaction(t *testing.T) {
	t.Parallel()
	app := diagnosticSensitiveNoticeApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"approach", "--mode", "old"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	report, err := inspection.Inspection()
	if err != nil {
		t.Fatal("expected one sensitive deprecated-value notice (check 1): err is non-nil, want nil")
	}
	if len(report.Notices) != 1 {
		t.Fatalf("expected one sensitive deprecated-value notice (check 2): len(report.Notices) = %d, want %d", len(report.Notices), 1)
	}

	notice := report.Notices[0]
	entryID := notice.Declaration.ValueDomainEntry
	if entryID == 0 {
		t.Fatal("sensitive notice did not retain safe structure only (check 1): entryID == 0 = true, want false")
	}
	if !notice.Sensitive {
		t.Fatal("sensitive notice did not retain safe structure only (check 2): notice.Sensitive = false, want true")
	}
	if notice.Subject != "" {
		t.Fatal("sensitive notice did not retain safe structure only (check 3): notice.Subject != \"\" = true, want false")
	}

	locator := clitest.Notice(cli.NoticeDeprecatedValue).On(clitest.ValueDomainEntryByID(entryID))
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.NoticesExactly(locator),
		locator.Sensitive(),
		locator.SubjectRedacted(),
		locator.Severity(cli.NoticeSeverityWarning),
		locator.Reason("old is retired"),
		locator.RepairCount(0),
	}
	inspection.Require(t, inspectionExpectations...)

	publicApp := diagnosticSensitiveNoticeApplicationWithPublicEntry(t)
	publicInspectionRequest := cli.InspectionRequest{
		Args: []string{"approach", "--public", "old"},
	}
	publicInspection := clitest.Inspect(ctx, publicApp, publicInspectionRequest)
	publicReport, err := publicInspection.Inspection()
	if err != nil {
		t.Fatal("expected one public deprecated-value notice (check 1): err is non-nil, want nil")
	}
	if len(publicReport.Notices) != 1 {
		t.Fatalf("expected one public deprecated-value notice (check 2): len(publicReport.Notices) = %d, want %d", len(publicReport.Notices), 1)
	}

	publicNotice := publicReport.Notices[0]
	if publicNotice.Sensitive {
		t.Fatal("public lifecycle notice was unexpectedly redacted (check 1): publicNotice.Sensitive = true, want false")
	}
	if publicNotice.Subject != "old" {
		t.Fatal("public lifecycle notice was unexpectedly redacted (check 2): publicNotice.Subject != \"old\" = true, want false")
	}
}

func diagnosticNoticeApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct {
		Target   string
		Reckless bool
		Quiet    bool
		Old      int
	}
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[configuration]{
				Name: "approach",
				Declare: func(child *cli.CommandBuilder[configuration]) {
					target := child.Arguments.String(&child.Config.Target, "target")
					reckless := child.Flags.Bool(&child.Config.Reckless).Occurrences(cli.Count.Optional())
					reckless.Long("reckless")
					quiet := child.Flags.Bool(&child.Config.Quiet).Occurrences(cli.Count.Optional())
					quiet.Long("quiet")
					old := child.Flags.Int(&child.Config.Old)
					old.Long("old-speed").Release(cli.ReleaseLifecycle{
						IntroducedIn: "1.0.0",
						DeprecatedIn: "2.0.0",
						Reason:       "use --speed",
					})
					advisory := cli.Advisory{
						Code:     "reckless-approach",
						Severity: cli.NoticeSeverityWarning,
						Message:  "reckless approach enabled",
						Reason:   "high risk",
						Hint:     "prefer safe mode",
					}
					child.Advisory.When(child.When.Equal(reckless, true), advisory).Subject(target)
					child.Notice.SuppressWhen(child.When.Equal(quiet, true), cli.NoticeMatch{
						All: true,
					})
				},
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

func diagnosticSensitiveNoticeApplication(t *testing.T) cli.Application {
	t.Helper()
	return diagnosticDeprecatedValueApplication(t, true)
}

func diagnosticSensitiveNoticeApplicationWithPublicEntry(t *testing.T) cli.Application {
	t.Helper()
	return diagnosticDeprecatedValueApplication(t, false)
}

func diagnosticDeprecatedValueApplication(t *testing.T, sensitive bool) cli.Application {
	t.Helper()
	type configuration struct {
		Mode   string
		Public string
	}
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[configuration]{
				Name: "approach",
				Declare: func(child *cli.CommandBuilder[configuration]) {
					domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
						values.Value("old", "old").Release(cli.ReleaseLifecycle{
							IntroducedIn: "1.0.0",
							DeprecatedIn: "2.0.0",
							Reason:       "old is retired",
						})
						values.Value("new", "new")
					})
					mode := child.Values.Value(&child.Config.Mode, domain)
					if sensitive {
						mode = mode.Sensitive()
					}
					child.Flags.ValueFor(mode).Long("mode")
					public := child.Values.Value(&child.Config.Public, domain)
					child.Flags.ValueFor(public).Long("public")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	return clitest.Compile(t, definition)
}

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

func TestNoticeCodeSelectionMatchesZeroOneAndFilteredNotices(t *testing.T) {
	t.Parallel()

	app := noticeSelectionApplication(t)
	ctx := t.Context()
	noNotice := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	request := cli.InspectionRequest{
		Args: []string{"--old-a", "a"},
	}
	oneNotice := clitest.Inspect(ctx, app, request)
	manyNotices := noticeManyMatchesCase(t)

	noReport, err := noNotice.Inspection()
	if err != nil {
		t.Fatal("invalid zero-match premise: notices (check 1): err is non-nil, want nil")
	}
	if len(noReport.Notices) != 0 {
		t.Fatalf("invalid zero-match premise: notices (check 2): len(noReport.Notices) = %d, want %d", len(noReport.Notices), 0)
	}

	noNotice.Require(t, clitest.Notice(cli.NoticeDeprecatedFlag).Absent())

	oneReport, err := oneNotice.Inspection()
	if err != nil {
		t.Fatal("invalid one-match premise: notices (check 1): err is non-nil, want nil")
	}
	if len(oneReport.Notices) != 1 {
		t.Fatalf("invalid one-match premise: notices (check 2): len(oneReport.Notices) = %d, want %d", len(oneReport.Notices), 1)
	}

	oneNotice.Require(t, clitest.Notice(cli.NoticeDeprecatedFlag).Present())

	manyReport, err := manyNotices.Inspection()
	if err != nil {
		t.Fatal("invalid many-match premise: notices (check 1): err is non-nil, want nil")
	}
	if len(manyReport.Notices) != 2 {
		t.Fatalf("invalid many-match premise: notices (check 2): len(manyReport.Notices) = %d, want %d", len(manyReport.Notices), 2)
	}

	first := clitest.Notice(cli.NoticeDeprecatedFlag).On(clitest.FlagSpellingByID(manyReport.Notices[0].Declaration.FlagSpelling))
	second := clitest.Notice(cli.NoticeDeprecatedFlag).On(clitest.FlagSpellingByID(manyReport.Notices[1].Declaration.FlagSpelling))
	newSpelling := noticeNewFlagSpelling(t, manyReport)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		first.Present(),
		first.Code(cli.NoticeDeprecatedFlag),
		second.Present(),
		second.Code(cli.NoticeDeprecatedFlag),
		clitest.Notice(cli.NoticeDeprecatedFlag).On(clitest.FlagSpellingByID(newSpelling)).Absent(),
	}
	manyNotices.Require(t, inspectionExpectations2...)

	incompleteApp := proofBoundaryProviderApplication(t)
	incompleteProof := clitest.Inspect(ctx, incompleteApp, cli.InspectionRequest{})
	incompleteInspection, err := incompleteProof.Inspection()
	if err == nil {
		t.Fatal("invalid incomplete Notice premise (check 1): err is nil, want non-nil")
	}
	if incompleteInspection.Truncated {
		t.Fatal("invalid incomplete Notice premise (check 2): incompleteInspection.Truncated = true, want false")
	}
	if incompleteInspection.Status == cli.InspectionStatusReady {
		t.Fatal("invalid incomplete Notice premise (check 3): incompleteInspection.Status == cli.InspectionStatusReady = true, want false")
	}
	incompleteProof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()))
}

func noticeManyMatchesCase(t *testing.T) clitest.InspectionResult {
	t.Helper()
	app := noticeSelectionApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old-a", "a", "--old-b", "b"},
	}
	return clitest.Inspect(ctx, app, request)
}

func noticeSelectionApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ OldA, OldB, New string }
	definition := cli.Definition[configuration]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			oldA := root.Flags.String(&root.Config.OldA)
			oldA.Long("old-a").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.0.0",
				DeprecatedIn: "2.0.0",
				Reason:       "use --new",
			})
			oldB := root.Flags.String(&root.Config.OldB)
			oldB.Long("old-b").Release(cli.ReleaseLifecycle{
				IntroducedIn: "1.0.0",
				DeprecatedIn: "2.0.0",
				Reason:       "use --new",
			})
			newFlag := root.Flags.String(&root.Config.New)
			newFlag.Long("new")
		},
	}
	return clitest.Compile(t, definition)
}

func noticeNewFlagSpelling(t *testing.T, inspection cli.Inspection) cli.FlagSpellingID {
	t.Helper()
	for id, spelling := range inspection.FlagSpellings {
		if spelling.Spelling.Text == "--new" {
			return id
		}
	}
	t.Fatal("new flag spelling is absent from the real inspection")
	return 0
}
