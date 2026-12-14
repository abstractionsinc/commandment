package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Finite source-defined domain entries are actually compiled into Schema and
// Reference, rather than assembled as private resolver input structures.
func TestValueDomainEntryResolutionAndExactOrder(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			declareDomain := func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("first", "first")
				builder.Value("second", "second")
				builder.Value("third", "third").Hidden()
			}
			domain := cli.Value.Domain(cli.Value.Assign[string](), declareDomain)
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	visibleAll := clitest.Reference(app, options)
	domain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	absentDomain := clitest.ValueByID(999999).Domain(cli.ValueDomainUseDestination)
	schema.Require(t, domain.Exists(), absentDomain.DoesNotExist())
	reference.Require(t, domain.Exists(), absentDomain.DoesNotExist())
	first := domain.Entry("first")
	second := domain.Entry("second")
	hidden := domain.Entry("third")
	expectations := []clitest.SchemaExpectation{
		first.Exists(),
		second.Exists(),
		hidden.Exists(),
		hidden.Hidden(),
		domain.EntriesExactly(first, second, hidden),
	}
	schema.Require(t, expectations...)
	reference.Require(t, first.Exists(), second.Exists())
	resolvedHidden := clitest.ResolveDeclaration(t, schema, hidden)
	reference.Require(t, resolvedHidden.NotVisible())
	visibleAll.Require(t, hidden.Exists(), hidden.Available(), hidden.Visible())
	var firstID cli.ValueDomainEntryID
	for id, entry := range schema.Schema().ValueDomainEntries {
		if entry.Name == "first" {
			firstID = id
		}
	}
	if firstID == 0 {
		t.Fatal("compiled finite domain has no first entry identity")
	}
	schema.Require(t, clitest.ValueDomainEntryByID(firstID).Exists())
	reference.Require(t, clitest.ValueDomainEntryByID(firstID).Exists())
}

// Positive match identity is verified separately by
// TestCandidateDomainEntryIdentity.
func TestCandidateAndComponentDomainEntryPremises(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second int
		Scalar        string
		Modes         []string
		Labels        map[string]string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("first", "typed-first")
				builder.Value("second", "typed-second")
				return nil
			})
			root.Flags.ValueFor(root.Values.Value(&root.Config.Scalar, domain)).Long("scalar")
			modes := root.Values.Sequence(&root.Config.Modes, domain)
			root.Flags.ValueFor(modes).Occurrences(cli.Count.ZeroOrMore()).Long("mode")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), domain))
			parseEntries := func(text string) ([]cli.KeyedEntryText, error) {
				return []cli.KeyedEntryText{{
					Key:      text,
					Value:    text,
					HasValue: true,
				}}, nil
			}
			root.Flags.KeyedEntries(labels, parseEntries).Long("label")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--scalar", "first", "--mode", "first", "--mode", "second", "--label", "first"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid dynamic domain premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid dynamic domain premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid dynamic domain premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("invalid dynamic domain premise: status (check 4): len(inspection.ValueDomains) != 1 = true, want false")
	}
	if len(inspection.ValueDomainEntries) != 2 {
		t.Fatal("invalid dynamic domain premise: status (check 5): len(inspection.ValueDomainEntries) != 2 = true, want false")
	}

	var firstID, secondID cli.ValueDomainEntryID
	for id, entry := range inspection.ValueDomainEntries {
		switch entry.Name {
		case "first":
			firstID = id
		case "second":
			secondID = id
		}
	}
	if firstID == 0 || secondID == 0 || firstID == secondID {
		t.Fatalf("invalid domain entry identities: first=%v second=%v", firstID, secondID)
	}
	domain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseSequenceElement)
	candidate := clitest.RootCommand().Flag("--scalar").Value().CandidateAt(0)
	element := clitest.RootCommand().Flag("--mode").Value().CandidateAt(0).ElementAt(0)
	keyedValue := clitest.RootCommand().Flag("--label").Value().CandidateAt(0).EntryAt(0).Value()
	proof.Require(t, clitest.InspectionReady(), domain.EntriesExactly(clitest.ValueDomainEntryByID(firstID), clitest.ValueDomainEntryByID(secondID)))
	proof.Require(t, candidate.Text("first"), element.Text("first"), keyedValue.Text("first"))

	truncatedProofRequest := cli.InspectionRequest{
		Args: []string{"--scalar", "first", "--mode", "first", "--label", "first", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, app, truncatedProofRequest)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated domain premise: err (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("invalid truncated domain premise: err (check 2): truncated.Truncated = false, want true")
	}
	truncatedProof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}
