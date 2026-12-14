package clitest_test

import (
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
