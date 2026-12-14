package clitest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A rejected component is still observed input. Its absent representation is
// a contradiction of a canonical-text or token expectation, not an unknown
// locator or an empty canonical value.
func TestRejectedComponentRepresentation(t *testing.T) {
	t.Parallel()
	type config struct {
		Sequence []int
		Keyed    map[string]int
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			sequence := root.Values.Sequence(&root.Config.Sequence, cli.Value.Int())
			root.Flags.Sequence(sequence).Long("seq")
			keyed := root.Values.Keyed(&root.Config.Keyed, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			root.Flags.Keyed(keyed).Long("map")
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	ids := schema.Commands[schema.Root].Values
	if len(ids) != 2 || ids[0] == 0 || ids[1] == 0 || ids[0] == ids[1] {
		t.Fatalf("invalid declared component destinations: %v", ids)
	}
	root := clitest.RootCommand()
	element := root.Flag("--seq").Value().CandidateAt(0).ElementAt(0)
	entry := root.Flag("--map").Value().CandidateAt(0).EntryAt(0)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--seq", "7", "--map", "key=9"},
	}
	valid := clitest.Inspect(ctx, app, request)
	expectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		element.InputText("7"),
		element.Text("7"),
		entry.Key().Text("key"),
		entry.Value().InputText("9"),
		entry.Value().Text("9"),
	}
	valid.Require(t, expectations...)
	if t.Failed() {
		t.Fatal("invalid represented component premise")
	}
	const invalid = "invalid-int"
	sequenceRequest := cli.InspectionRequest{
		Args: []string{"--seq", invalid},
	}
	sequence := clitest.Inspect(ctx, app, sequenceRequest)
	keyedRequest := cli.InspectionRequest{
		Args: []string{"--map", "key=" + invalid},
	}
	keyed := clitest.Inspect(ctx, app, keyedRequest)
	for _, test := range []struct {
		proof    clitest.InspectionResult
		id       cli.ValueID
		sequence bool
	}{{
		proof:    sequence,
		id:       ids[0],
		sequence: true,
	}, {
		proof:    keyed,
		id:       ids[1],
		sequence: false,
	}} {
		i, err := test.proof.Inspection()
		if err == nil {
			t.Fatal("invalid rejected component premise: sequence (check 1): err is nil, want non-nil")
		}
		if i.Truncated {
			t.Fatal("invalid rejected component premise: sequence (check 2): i.Truncated = true, want false")
		}
		if len(i.Diagnostics) != 1 {
			t.Fatalf("invalid rejected component premise: sequence (check 3): len(i.Diagnostics) = %d, want %d", len(i.Diagnostics), 1)
		}
		if len(i.Values[test.id].Candidates) != 1 {
			t.Fatal("invalid rejected component premise: sequence (check 4): len(i.Values[test.id].Candidates) != 1 = true, want false")
		}

		candidate, present := i.ValueCandidates[i.Values[test.id].Candidates[0]]
		if !present || candidate.Disposition != cli.ValueCandidateDispositionRejected {
			t.Fatalf("invalid rejected candidate: present=%t candidate=%+v", present, candidate)
		}
		var component cli.ValueComponentInspection
		if test.sequence {
			if len(candidate.Elements) != 1 {
				t.Fatalf("invalid element population: %v", candidate.Elements)
			}
			component = candidate.Elements[0]
		} else {
			if len(candidate.Entries) != 1 {
				t.Fatalf("invalid entry population: %v", candidate.Entries)
			}
			component = candidate.Entries[0].Value
		}
		if component.Input == nil || component.Input.Text != invalid {
			t.Fatal("invalid unavailable canonical premise: component.Input == nil || component.Input.Text != invalid = true, want false")
		}
		if component.Representation != nil {
			t.Fatal("invalid unavailable canonical premise: component.Representation is non-nil, want nil")
		}
		if component.Sensitive {
			t.Fatal("invalid unavailable canonical premise: component.Sensitive = true, want false")
		}
	}
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	sequence.Require(t, failure, element.InputText(invalid))
	keyed.Require(t, failure, entry.Key().Text("key"), entry.Value().InputText(invalid))
}

// Sequence elements and keyed entries are candidate-owned components. The
// effective destination keeps the authoritative contribution order.
func TestValueSequenceAndKeyedComponents(t *testing.T) {
	t.Parallel()
	app := valueComponentApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--tag", "alpha", "--tag", "beta", "--label", "a=one", "--label", "z=two"},
	}
	proof := clitest.Inspect(ctx, app, request)
	sequence := clitest.RootCommand().ValueAt(0)
	keyed := clitest.RootCommand().ValueAt(1)
	firstTag, secondTag := sequence.CandidateAt(0), sequence.CandidateAt(1)
	firstLabel, secondLabel := keyed.CandidateAt(0), keyed.CandidateAt(1)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		sequence.Kind(cli.ValueDestinationSequence),
		sequence.Resolved(),
		sequence.ElementsExactly(firstTag.ElementAt(0), secondTag.ElementAt(0)),
		firstTag.ElementAt(0).Text("alpha"),
		secondTag.ElementAt(0).Text("beta"),
		firstTag.Contribution(cli.ValueCandidateContributionSequenceSegment),
		secondTag.Contribution(cli.ValueCandidateContributionSequenceSegment),
		keyed.Kind(cli.ValueDestinationKeyed),
		keyed.Resolved(),
		keyed.EntriesExactly(firstLabel.EntryAt(0), secondLabel.EntryAt(0)),
		firstLabel.EntryAt(0).Key().Text("a"),
		firstLabel.EntryAt(0).Value().Text("one"),
		secondLabel.EntryAt(0).Key().Text("z"),
		secondLabel.EntryAt(0).Value().Text("two"),
		firstLabel.Contribution(cli.ValueCandidateContributionKeyedEntry),
		secondLabel.Contribution(cli.ValueCandidateContributionKeyedEntry),
	}
	proof.Require(t, inspectionExpectations...)
}

// Component redaction is a component-owned property, not a destination or
// candidate shortcut. A sensitive keyed destination redacts both key and value
// components; ordinary components remain observable; an unavailable canonical
// representation is absence, not redaction.
func TestComponentRedactionIdentityAndUnavailableRepresentation(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Secret map[string]string
		Public map[string]string
		Values []int
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "component-redaction",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			secret := root.Values.Keyed(&root.Config.Secret, cli.Value.Keyed(cli.Value.String(), cli.Value.String())).Sensitive()
			root.Flags.Keyed(secret).Long("secret")
			public := root.Values.Keyed(&root.Config.Public, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Flags.Keyed(public).Long("public")
			sequence := root.Values.Sequence(&root.Config.Values, cli.Value.Int())
			root.Flags.Sequence(sequence).Long("seq")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--secret", "k=secret", "--public", "k=public", "--seq", "invalid-int"},
	}
	result := clitest.Inspect(ctx, app, request)
	inspection, err := result.Inspection()
	if err == nil {
		t.Fatal("invalid redaction premise: error (check 1): err is nil, want non-nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid redaction premise: error (check 2): inspection.Truncated = true, want false")
	}
	if len(inspection.Diagnostics) != 1 {
		t.Fatalf("invalid redaction premise: error (check 3): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
	}

	secret := clitest.RootCommand().Flag("--secret").Value().CandidateAt(0).EntryAt(0)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		secret.Key().Sensitive(),
		secret.Key().Redacted(),
		secret.Value().Sensitive(),
		secret.Value().Redacted(),
	}
	result.Require(t, inspectionExpectations...)
}

func valueComponentApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct {
		Tags   []string
		Labels map[string]string
	}
	parseLabel := func(text string) ([]cli.KeyedEntryText, error) {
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
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Flags.KeyedEntries(labels, parseLabel).Long("label")
		},
	}
	return clitest.Compile(t, definition)
}
