package clitest_test

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

const spellingSecret = "structural-spelling-observed-secret"

type spellingConfig struct {
	Scalar   string
	Sequence []string
	Keyed    map[string]string
	Secret   []string
	Dynamic  string
}

func structuralSpellingApplication(t *testing.T) (cli.Application, cli.HelpPage, *int) {
	t.Helper()
	var page cli.HelpPage
	var calls int
	renderer := func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
		page = got
		return "", nil
	}
	run := func(context.Context, *spellingConfig) error { return nil }
	definition := cli.Definition[spellingConfig]{
		Name: "spelling",
		Help: cli.HelpConfig{
			Renderer: renderer,
		},
		Declare: func(b *cli.CommandBuilder[spellingConfig]) {
			scalar := b.Values.String(&b.Config.Scalar)
			b.Flags.ValueFor(scalar).Long("scalar-fixed").FixedValue("one")
			b.Flags.ValueFor(scalar).Long("scalar-implicit").ImplicitValue("two")
			sequence := b.Values.Sequence(&b.Config.Sequence, cli.Value.String())
			b.Flags.Sequence(sequence).Long("sequence-fixed").FixedValue([]string{"one", "two"})
			b.Flags.Sequence(sequence).Long("sequence-implicit").ImplicitValue([]string{"two", "one"})
			b.Flags.Sequence(sequence).Long("empty-sequence-fixed").FixedValue([]string{})
			keyed := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			b.Flags.Keyed(keyed).Long("keyed-fixed").FixedValue(map[string]string{"b": "two", "a": "one"})
			b.Flags.Keyed(keyed).Long("keyed-implicit").ImplicitValue(map[string]string{"d": "four", "c": "three"})
			b.Flags.Keyed(keyed).Long("empty-keyed-implicit").ImplicitValue(map[string]string{})
			secret := b.Values.Sequence(&b.Config.Secret, cli.Value.String())
			b.Flags.Sequence(secret).Long("secret").FixedValue([]string{spellingSecret}, cli.Source.Sensitive())
			domain := b.Values.Domain(func(_ context.Context, _ *spellingConfig, _ cli.Dependencies, values *cli.ValueDomainBuilder[string]) error {
				calls++
				values.Value("canonical", "accepted")
				return nil
			})
			dynamic := b.Values.Value(&b.Config.Dynamic, domain)
			b.Flags.ValueFor(dynamic).Long("dynamic").FixedValue("accepted")
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: io.Discard,
	}
	ctx := t.Context()
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("Help did not retain static spelling evidence without domain demand: calls (check 1): calls = %v, want %v", calls, 0)
	}
	if len(page.FlagSpellings) == 0 {
		t.Fatal("Help did not retain static spelling evidence without domain demand: calls (check 2): len(page.FlagSpellings) == 0 = true, want false")
	}

	return app, page, &calls
}

func spellingLiteral(text string) cli.ValueLiteral {
	literal := cli.ValueLiteral{
		Type: cli.ValueType{
			Kind: cli.ValueKindString,
		},
		Text: text,
	}
	return literal
}

func spellingContribution(name string) *cli.ValueDefault {
	value := &cli.ValueDefault{
		HasRepresentation: true,
	}
	stringType := cli.ValueType{
		Kind: cli.ValueKindString,
	}
	switch name {
	case "scalar-fixed":
		literal := spellingLiteral("one")
		value.Scalar = &literal
	case "scalar-implicit":
		literal := spellingLiteral("two")
		value.Scalar = &literal
	case "sequence-fixed":
		value.Sequence = &cli.ValueSequenceLiteral{
			ElementType: stringType,
			Elements:    []cli.ValueLiteral{spellingLiteral("one"), spellingLiteral("two")},
		}
	case "sequence-implicit":
		value.Sequence = &cli.ValueSequenceLiteral{
			ElementType: stringType,
			Elements:    []cli.ValueLiteral{spellingLiteral("two"), spellingLiteral("one")},
		}
	case "keyed-fixed":
		value.Keyed = &cli.ValueKeyedLiteral{
			KeyType:   stringType,
			ValueType: stringType,
			Entries: []cli.ValueKeyedEntry{{
				Key:   spellingLiteral("a"),
				Value: spellingLiteral("one"),
			}, {
				Key:   spellingLiteral("b"),
				Value: spellingLiteral("two"),
			}},
		}
	case "keyed-implicit":
		value.Keyed = &cli.ValueKeyedLiteral{
			KeyType:   stringType,
			ValueType: stringType,
			Entries: []cli.ValueKeyedEntry{{
				Key:   spellingLiteral("c"),
				Value: spellingLiteral("three"),
			}, {
				Key:   spellingLiteral("d"),
				Value: spellingLiteral("four"),
			}},
		}
	case "empty-sequence-fixed":
		value.Sequence = &cli.ValueSequenceLiteral{
			ElementType: stringType,
		}
	case "empty-keyed-implicit":
		value.Keyed = &cli.ValueKeyedLiteral{
			KeyType:   stringType,
			ValueType: stringType,
		}
	case "secret":
		value.Sensitive = true
		value.Redacted = true
		value.Sequence = &cli.ValueSequenceLiteral{
			ElementType: stringType,
		}
	case "dynamic":
		value.HasRepresentation = false
	default:
		panic("unknown spelling contribution")
	}
	return value
}

func expectedStructuralSpelling(name string) cli.FlagSpelling {
	spelling := cli.FlagSpelling{
		Kind:       cli.FlagSpellingLong,
		Text:       "--" + name,
		ValueMode:  cli.FlagValueModeNone,
		ValueForms: []cli.FlagValueForm{},
	}
	value := spellingContribution(name)
	if strings.HasSuffix(name, "-implicit") {
		spelling.ValueMode = cli.FlagValueModeOptional
		spelling.ValueForms = []cli.FlagValueForm{cli.FlagValueFormAssigned}
		spelling.ImplicitValue = value
	} else {
		spelling.FixedValue = value
	}
	return spelling
}

// Mutate only the contribution, so a wrong forms comparison cannot mask a
// missing scalar or aggregate equality check.
func mutateSpellingContribution(spelling cli.FlagSpelling) {
	value := spelling.FixedValue
	if value == nil {
		value = spelling.ImplicitValue
	}
	switch {
	case value.Scalar != nil:
		value.Scalar.Text = "changed"
	case value.Sequence != nil:
		if len(value.Sequence.Elements) > 1 {
			value.Sequence.Elements[0], value.Sequence.Elements[1] = value.Sequence.Elements[1], value.Sequence.Elements[0]
		} else {
			value.Sequence.Elements = append(value.Sequence.Elements, spellingLiteral("changed"))
		}
	case value.Keyed != nil:
		if len(value.Keyed.Entries) > 1 {
			value.Keyed.Entries[0], value.Keyed.Entries[1] = value.Keyed.Entries[1], value.Keyed.Entries[0]
		} else {
			entry := cli.ValueKeyedEntry{
				Key:   spellingLiteral("new"),
				Value: spellingLiteral("changed"),
			}
			value.Keyed.Entries = append(value.Keyed.Entries, entry)
		}
	default:
		literal := spellingLiteral("changed")
		value.HasRepresentation = true
		value.Scalar = &literal
	}
}

func mutateSpellingForCase(spelling *cli.FlagSpelling, field string) {
	switch field {
	case "forms":
		spelling.ValueForms[0] = cli.FlagValueFormJoined
	case "presence":
		spelling.FixedValue = nil
		spelling.ImplicitValue = nil
	case "contribution":
		mutateSpellingContribution(*spelling)
	default:
		panic("unknown spelling mutation")
	}
}

func TestStructuralHelpSpellingRetention(t *testing.T) {
	t.Parallel()
	_, page, _ := structuralSpellingApplication(t)
	cases := []string{"scalar-fixed/contribution", "scalar-implicit/contribution", "sequence-fixed/contribution", "sequence-implicit/contribution", "keyed-fixed/contribution", "keyed-implicit/contribution", "empty-sequence-fixed/contribution", "empty-keyed-implicit/contribution", "dynamic/contribution", "scalar-implicit/forms", "empty-sequence-fixed/presence", "empty-keyed-implicit/presence", "dynamic/presence"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			spellingName, field, _ := strings.Cut(name, "/")
			original := expectedStructuralSpelling(spellingName)
			locator := clitest.HelpFlagSpelling(original.Text)
			clitest.RequireHelpPresentation(t, page, locator.Spelling(original))
			caller := expectedStructuralSpelling(spellingName)
			expectation := locator.Spelling(caller)
			mutateSpellingForCase(&caller, field)
			// The first proof must already use the construction-time value.
			clitest.RequireHelpPresentation(t, page, expectation)
			clitest.RequireHelpPresentation(t, page, expectation)
		})
	}
}

func TestHelpActionSpellingRetention(t *testing.T) {
	t.Parallel()
	_, page, _ := structuralSpellingApplication(t)
	locator := clitest.HelpFlagGroup("Flags").ActionFlag("--help")
	actual := cli.FlagSpelling{
		Kind:      cli.FlagSpellingLong,
		Text:      "--help",
		ValueMode: cli.FlagValueModeNone,
	}
	clitest.RequireHelpPresentation(t, page, locator.ActionSpelling(actual))
}

func TestStructuralSpellingScalarAuthority(t *testing.T) {
	t.Parallel()
	app, _, calls := structuralSpellingApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	if *calls != 0 {
		t.Fatalf("static observations demanded the dynamic domain %d times", *calls)
	}
	request := cli.InspectionRequest{
		Args: []string{"--dynamic"},
	}
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, request)
	inspection.Require(t, clitest.InspectionReady())
	if *calls != 1 {
		t.Fatalf("dynamic domain calls=%d, want 1", *calls)
	}
	fixed := clitest.RootCommand().Flag("--scalar-fixed").Spelling("--scalar-fixed").FixedValue().Text("one")
	schema.Require(t, fixed)
	reference.Require(t, fixed)
	inspection.Require(t, fixed, clitest.RootCommand().Flag("--dynamic").Spelling("--dynamic").FixedValue().Text("canonical"))
}

func TestStructuralSpellingAccessorDetachment(t *testing.T) {
	t.Parallel()
	app, _, _ := structuralSpellingApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	inspection.Require(t, clitest.InspectionReady())
	firstSchema, secondSchema := schema.Schema(), schema.Schema()
	firstReference, err := reference.Reference()
	if err != nil {
		t.Fatal(err)
	}
	firstInspection, err := inspection.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"scalar-fixed", "scalar-implicit", "sequence-fixed", "sequence-implicit", "keyed-fixed", "keyed-implicit", "empty-sequence-fixed", "empty-keyed-implicit"}
	ids := make(map[string]cli.FlagSpellingID, len(names))
	for id, record := range secondSchema.FlagSpellings {
		ids[strings.TrimPrefix(record.Spelling.Text, "--")] = id
	}
	for _, name := range names {
		id, ok := ids[name]
		if !ok {
			t.Fatalf("missing spelling %s", name)
		}
		want := expectedStructuralSpelling(name)
		for _, got := range []cli.FlagSpelling{firstSchema.FlagSpellings[id].Spelling, firstReference.FlagSpellings[id].Spelling, firstInspection.FlagSpellings[id].Spelling} {
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("invalid original spelling %s: got %+v want %+v", name, got, want)
			}
			if len(got.ValueForms) != 0 {
				got.ValueForms[0] = cli.FlagValueFormJoined
			}
			mutateSpellingContribution(got)
		}
	}
	nextSchema := schema.Schema()
	nextReference, err := reference.Reference()
	if err != nil {
		t.Fatal(err)
	}
	nextInspection, err := inspection.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		id := ids[name]
		want := expectedStructuralSpelling(name)
		for _, got := range []cli.FlagSpelling{secondSchema.FlagSpellings[id].Spelling, nextSchema.FlagSpellings[id].Spelling, nextReference.FlagSpellings[id].Spelling, nextInspection.FlagSpellings[id].Spelling} {
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("detachment changed %s: got %+v want %+v", name, got, want)
			}
		}
	}
	fixed := clitest.RootCommand().Flag("--scalar-fixed").Spelling("--scalar-fixed").FixedValue().Text("one")
	schema.Require(t, fixed)
	reference.Require(t, fixed)
	inspection.Require(t, fixed)
}

func TestStructuralSpellingProtectedRetention(t *testing.T) {
	t.Parallel()
	_, page, _ := structuralSpellingApplication(t)
	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagSpelling("--secret").Spelling(expectedStructuralSpelling("secret")))
}

func TestHelpValidPositionsProvePresenceAndAbsence(t *testing.T) {
	t.Parallel()
	_, page, _ := structuralSpellingApplication(t)
	group := clitest.HelpFlagGroup("Flags")
	flag := group.Flag("--scalar-fixed")
	missing := clitest.HelpFlagGroup("missing")
	form := clitest.HelpArgumentFormAt(len(page.ArgumentForms))
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Exists(),
		flag.Exists(),
		flag.SpellingAt(0).Exists(),
		clitest.HelpFlagGroupAt(len(page.FlagGroups)).DoesNotExist(),
		missing.FlagAt(0).DoesNotExist(),
		flag.SpellingAt(999).DoesNotExist(),
		form.DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}
