package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A value domain reached through a flag value is the same published domain and
// entry identity as the domain reached directly from the destination ValueID.
// The same relational identity is a real Notice subject on a produced
// Inspection, including complete absence and the incomplete-observation
// boundary.
func TestRelationalValueDomainIdentityAndNoticeSubject(t *testing.T) {
	t.Parallel()

	type config struct{ Mode string }
	build := func(failRules bool) cli.Application {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name:    "tool",
			Release: cli.Release.SemVer("2.0.0"),
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Run: run,
			Declare: func(root *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
					modern := builder.Value("modern", "modern")
					builder.Value("legacy", "legacy").Release(cli.ReleaseLifecycle{
						IntroducedIn: "1.0.0",
						DeprecatedIn: "2.0.0",
						Reason:       "legacy is retired",
					}).ReplacedBy(modern)
				})
				root.Flags.Value(&root.Config.Mode, domain).Long("mode")
				if !failRules {
					return
				}
				reject := func(context.Context, *config, cli.Dependencies) (bool, error) { return false, nil }
				root.Rule.Check("first", reject)
				root.Rule.Check("second", reject)
			},
		}
		return clitest.Compile(t, definition)
	}

	app := build(false)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.Root]
	var destination cli.ValueID
	for _, flagID := range root.Flags {
		for _, spellingID := range schema.Flags[flagID].Spellings {
			if schema.FlagSpellings[spellingID].Spelling.Text == "--mode" {
				destination = schema.Flags[flagID].Destination
			}
		}
	}
	if destination == 0 {
		t.Fatal("compiled schema has no --mode destination")
	}

	direct := clitest.ValueByID(destination).Domain(cli.ValueDomainUseDestination)
	relational := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	directLegacy, directModern := direct.Entry("legacy"), direct.Entry("modern")
	relationalLegacy, relationalModern := relational.Entry("legacy"), relational.Entry("modern")

	// Schema and Reference publish one static domain. Cross-resolution of the
	// entries proves the direct and relational coordinates name the same
	// ordered entry identities, not merely sibling lookalikes. Source order is
	// modern then legacy.
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	schemaExpectations := []clitest.SchemaExpectation{
		direct.Exists(),
		relational.Exists(),
		relational.EntriesExactly(directModern, directLegacy),
		direct.EntriesExactly(relationalModern, relationalLegacy),
		relational.EntryAt(0).Exists(),
		relational.EntryAt(1).Exists(),
		relationalLegacy.ReplacedBy(relationalModern),
		directLegacy.ReplacedBy(directModern),
	}
	schemaResult.Require(t, schemaExpectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		direct.Exists(),
		relational.Exists(),
		relational.EntriesExactly(directModern, directLegacy),
		direct.EntriesExactly(relationalModern, relationalLegacy),
		relational.EntryAt(0).Exists(),
		relational.EntryAt(1).Exists(),
		relationalLegacy.ReplacedBy(relationalModern),
		directLegacy.ReplacedBy(directModern),
	}
	reference.Require(t, referenceExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "legacy"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid observed domain premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid observed domain premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid observed domain premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		relational.Outcome(cli.ValueDomainOutcomeReady),
		relational.EntriesExactly(directModern, directLegacy),
		direct.EntriesExactly(relationalModern, relationalLegacy),
		clitest.NoticesExactly(clitest.Notice(cli.NoticeDeprecatedValue).On(relationalLegacy)),
		clitest.Notice(cli.NoticeDeprecatedValue).On(relationalLegacy).Present(),
		clitest.Notice(cli.NoticeDeprecatedValue).On(relationalLegacy).Reason("legacy is retired"),
		clitest.Notice(cli.NoticeDeprecatedValue).On(relationalLegacy).ReplacedBy(relationalModern),
	}
	proof.Require(t, inspectionExpectations...)

	// A complete observation can prove a missing relational domain and entry
	// and a missing relational Notice subject. A domain reached through a
	// missing flag is absent, not unprovable, on a complete observation.
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.Command("missing").Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).DoesNotExist(),
		relational.Entry("missing").DoesNotExist(),
		clitest.Notice(cli.NoticeDeprecatedValue).On(direct.Entry("missing")).Absent(),
	}
	proof.Require(t, inspectionExpectations2...)

	// A missing declaration in a closed catalog cannot be a Notice subject,
	// even when Notice discovery itself is incomplete.
	testApp := build(true)
	truncatedProofRequest := cli.InspectionRequest{
		Args: []string{"--mode", "legacy"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, testApp, truncatedProofRequest)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated Notice premise: err (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("invalid truncated Notice premise: err (check 2): truncated.Truncated = false, want true")
	}
	if len(truncated.Notices) != 1 {
		t.Fatalf("invalid truncated Notice premise: err (check 3): len(truncated.Notices) = %d, want %d", len(truncated.Notices), 1)
	}

	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		clitest.Command("missing").Flag("--mode").Value().Domain(cli.ValueDomainUseDestination).DoesNotExist(),
		relational.Entry("missing").DoesNotExist(),
		clitest.Notice(cli.NoticeDeprecatedValue).On(relational.Entry("missing")).Absent(),
	}
	truncatedProof.Require(t, inspectionExpectations3...)
}
