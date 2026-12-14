package clitest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An inactive source makes its dependent derivation blocked, not absent. The
// blocked value and its producer retain the real dependency identity.
func TestValueBlockedDerivationIsNotResolved(t *testing.T) {
	t.Parallel()
	app := valueBlockedApplication(t)
	value := clitest.RootCommand().ValueAt(0)
	derived := clitest.RootCommand().ValueAt(1)
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionIncomplete(),
		value.Inactive(),
		value.CandidatesExactly(),
		derived.Blocked(),
		derived.BlockedBy(value),
		derived.StateIfObserved(cli.ResolutionStateBlocked),
		derived.ProducerAt(0).Outcome(cli.ValueProducerOutcomeBlocked),
		derived.ProducerAt(0).BlockedByExactly(value),
	}
	proof.Require(t, inspectionExpectations...)
}

func valueBlockedApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Source, Derived string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			source := root.Values.String(&root.Config.Source)
			compute := func(_ context.Context, _ *configuration, dependencies cli.Dependencies) (string, error) {
				value, ok := dependencies.Get(source)
				if !ok {
					return "", errors.New("source unavailable")
				}
				return value, nil
			}
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(compute).From(source))
		},
	}
	return clitest.Compile(t, definition)
}

// Exact candidate, contributor, element and entry collections compare ordered
// public identities. Reversal, a prefix, a foreign identity and an invalid
// coordinate are all definite contradictions on a complete settled record.
func TestValueExactCollectionsPreserveOrderAndIdentity(t *testing.T) {
	t.Parallel()
	suppression := valueSuppressionInspection(t)
	suppressedValue := clitest.RootCommand().Flag("--mode").Value()
	first, second := suppressedValue.CandidateAt(0), suppressedValue.CandidateAt(1)
	ctx := t.Context()
	app := valueComponentApplication(t)
	request := cli.InspectionRequest{
		Args: []string{"--tag", "alpha", "--tag", "beta", "--label", "a=one", "--label", "z=two"},
	}
	componentProof := clitest.Inspect(ctx, app, request)
	sequence, keyed := clitest.RootCommand().ValueAt(0), clitest.RootCommand().ValueAt(1)
	firstTag, secondTag := sequence.CandidateAt(0).ElementAt(0), sequence.CandidateAt(1).ElementAt(0)
	firstLabel, secondLabel := keyed.CandidateAt(0).EntryAt(0), keyed.CandidateAt(1).EntryAt(0)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		suppressedValue.CandidatesExactly(first, second),
		suppressedValue.ContributorsExactly(second),
		first.Disposition(cli.ValueCandidateDispositionSuppressed),
		second.Disposition(cli.ValueCandidateDispositionEffective),
	}
	suppression.Require(t, inspectionExpectations...)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		sequence.ElementsExactly(firstTag, secondTag),
		keyed.EntriesExactly(firstLabel, secondLabel),
		firstTag.Text("alpha"),
		secondTag.Text("beta"),
		firstLabel.Key().Text("a"),
		firstLabel.Value().Text("one"),
	}
	componentProof.Require(t, inspectionExpectations2...)
	testApp := valueComponentApplication(t)
	singleProofRequest := cli.InspectionRequest{
		Args: []string{"--tag", "alpha", "--label", "a=one"},
	}
	singleProof := clitest.Inspect(ctx, testApp, singleProofRequest)
	singleSequence, singleKeyed := clitest.RootCommand().ValueAt(0), clitest.RootCommand().ValueAt(1)
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		singleSequence.ElementsExactly(singleSequence.CandidateAt(0).ElementAt(0)),
		singleKeyed.EntriesExactly(singleKeyed.CandidateAt(0).EntryAt(0)),
	}
	singleProof.Require(t, inspectionExpectations3...)
}

// Producer, candidate, component, domain and exact-collection properties are
// read from their own record.
func TestValuePropertiesAndRelations(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, Region, Mode string
		Tags               []string
		Labels             map[string]string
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
			root.Flags.String(&root.Config.A).Long("a")
			root.Flags.String(&root.Config.B).Long("b")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			parseEntries := func(text string) ([]cli.KeyedEntryText, error) {
				key, value, ok := strings.Cut(text, "=")
				if !ok {
					return nil, errors.New("label must use key=value syntax")
				}
				return []cli.KeyedEntryText{{
					Key:      key,
					Value:    value,
					HasValue: true,
				}}, nil
			}
			root.Flags.KeyedEntries(labels, parseEntries).Long("label")
			region := root.Values.String(&root.Config.Region)
			root.Flags.ValueFor(region).Long("region")
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("first", "first")
				builder.Value("second", "second")
				return nil
			}, region)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--a", "ax", "--b", "bx", "--tag", "ta", "--label", "k=v", "--region", "eu", "--mode", "first"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid value property premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid value property premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid value property premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("invalid value property premise: status (check 4): len(inspection.ValueDomains) != 1 = true, want false")
	}

	root := clitest.RootCommand()
	a := root.Flag("--a").Value()
	tags, labels := root.Flag("--tag").Value(), root.Flag("--label").Value()
	region, mode := root.Flag("--region").Value(), root.Flag("--mode").Value()
	domain := mode.Domain(cli.ValueDomainUseDestination)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		a.ProducerAt(0).Kind(cli.ValueProducerKindFlag),
		a.ProducerAt(0).Tier(cli.ResolutionTierExplicit),
		a.CandidateAt(0).ProducedBy(a.ProducerAt(0)),
		a.CandidateAt(0).Disposition(cli.ValueCandidateDispositionEffective),
		tags.CandidateAt(0).ElementCount(1),
		labels.CandidateAt(0).EntryCount(1),
		domain.Outcome(cli.ValueDomainOutcomeReady),
		domain.InvocationScoped(),
		domain.DependenciesExactly(region),
	}
	proof.Require(t, inspectionExpectations...)
	rootValues := inspection.Commands[inspection.CommandOrder[0]].Values
	tagsID := rootValues[2]
	candidateID := inspection.Values[tagsID].Candidates[0]
	elementOrigins := inspection.ValueCandidates[candidateID].Elements[0].Origins
	originLocators := make([]clitest.InputOriginLocator, 0, len(elementOrigins))
	for _, id := range elementOrigins {
		originLocators = append(originLocators, clitest.InputOriginByID(id))
	}
	proof.Require(t, tags.CandidateAt(0).ElementAt(0).OriginsExactly(originLocators...))
}
