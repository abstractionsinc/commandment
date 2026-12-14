package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
