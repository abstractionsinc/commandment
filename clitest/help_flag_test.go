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

func TestHelpPresentationSpellingAndDomainRelations(t *testing.T) {
	t.Parallel()

	realPage := helpRenderedPage(t)
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup("Scan options").Flag("--mode").Exists(),
		clitest.HelpFlagSpelling("--mode").Exists(),
	}
	clitest.RequireHelpPresentation(t, realPage, helpPresentationExpectations...)

	replacementPage := helpReplacementPage()
	helpPresentationExpectations2 := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup("flags").Flag("--old").Exists(),
		clitest.HelpFlagSpelling("--old").Exists(),
		clitest.HelpFlagSpelling("--old").Replacement().Spelling(cli.FlagSpelling{
			Text: "--new",
		}),
		clitest.HelpFlagSpelling("--new").Replacement().DoesNotExist(),
		clitest.HelpFlagGroup("flags").FlagAt(99).DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, replacementPage, helpPresentationExpectations2...)

	domainPage := helpDomainPage()
	helpPresentationExpectations3 := []clitest.HelpPresentationExpectation{
		clitest.HelpValueDomainEntry("alias").Exists(),
		clitest.HelpValueDomainEntry("alias").Canonical().Name("canonical"),
		clitest.HelpValueDomainEntry("alias").Replacement().Name("replacement"),
		clitest.HelpValueDomainEntry("plain").Canonical().DoesNotExist(),
		clitest.HelpValueDomainEntry("plain").Replacement().DoesNotExist(),
		clitest.HelpFlagGroup("flags").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("alias"),
	}
	clitest.RequireHelpPresentation(t, domainPage, helpPresentationExpectations3...)
}

func helpDeleteSpellingDetail(t *testing.T, page *cli.HelpPage, text string) {
	t.Helper()
	for id, spelling := range page.FlagSpellings {
		if spelling.Spelling.Text == text {
			delete(page.FlagSpellings, id)
			return
		}
	}
	t.Fatalf("real HelpPage has no spelling detail %q", text)
}

func helpReplacementPage() cli.HelpPage {
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "flags",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{1, 2},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			1: {
				ID: 1,
				Spelling: cli.FlagSpelling{
					Text: "--old",
				},
				Replacement: 2,
			},
			2: {
				ID: 2,
				Spelling: cli.FlagSpelling{
					Text: "--new",
				},
			},
		},
	}
	return page
}

func helpDomainPage() cli.HelpPage {
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "flags",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{10},
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{1, 2},
				}},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			10: {
				ID: 10,
				Spelling: cli.FlagSpelling{
					Text: "--mode",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			1: {
				ID:          1,
				Name:        "alias",
				Canonical:   2,
				Replacement: 3,
			},
			2: {
				ID:   2,
				Name: "canonical",
			},
			3: {
				ID:   3,
				Name: "replacement",
			},
			4: {
				ID:   4,
				Name: "plain",
			},
		},
	}
	return page
}

func TestHelpFlagIdentityUsesRelevantSpellingDetails(t *testing.T) {
	t.Parallel()
	page := helpRenderedPage(t)
	group := clitest.HelpFlagGroup("Scan options")
	flag := group.Flag("--mode")
	helpDeleteSpellingDetail(t, &page, "-m")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		flag.Exists(),
		flag.Description("Select the scan mode."),
		flag.SpellingCount(2),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityDoesNotRequireReplacementClosure(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	old := page.FlagSpellings[1]
	old.Replacement = 99
	page.FlagSpellings[1] = old
	group := clitest.HelpFlagGroup("flags")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Flag("--old").Exists(),
		group.Flag("--new").Exists(),
		group.Flag("--missing").DoesNotExist(),
		group.Flag("--old").SpellingAt(0).Spelling(old.Spelling),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityResolvesDistinctRows(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	group := clitest.HelpFlagGroup("flags")
	page.FlagGroups[0].Flags = append(page.FlagGroups[0].Flags, cli.HelpFlag{
		FlagSpellings: []cli.FlagSpellingID{3},
	})
	page.FlagSpellings[3] = cli.HelpFlagSpelling{
		ID: 3,
		Spelling: cli.FlagSpelling{
			Text: "--other",
		},
	}
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Flag("--old").Exists(),
		group.Flag("--other").Exists(),
		group.Flag("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityExcludesOtherGroupsAndActionRows(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	page.FlagGroups = append(page.FlagGroups, cli.HelpFlagGroup{
		Title: "other",
		Flags: []cli.HelpFlag{{
			FlagSpellings: []cli.FlagSpellingID{99},
		}},
	})
	page.FlagGroups[0].Flags = append(page.FlagGroups[0].Flags, cli.HelpFlag{
		ActionEntry: 7,
		ActionSpelling: cli.FlagSpelling{
			Text: "--old",
		},
	})
	group := clitest.HelpFlagGroup("flags")
	clitest.RequireHelpPresentation(t, page, group.Flag("--old").Ordinary(), group.ActionFlag("--old").Action())
}

// A caller-held page can describe direct replacement relationships that the
// CLI declaration compiler would reject. The direct relationship is the proof
// subject here. It does not require a terminating replacement chain.
func TestHelpSpellingDirectReplacementDoesNotRequireAcyclicGraph(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	next := page.FlagSpellings[2]
	next.Replacement = 1
	page.FlagSpellings[2] = next
	old := clitest.HelpFlagSpelling("--old")
	newSpelling := clitest.HelpFlagSpelling("--new")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		old.Exists(),
		newSpelling.Exists(),
		old.Replacement().Spelling(next.Spelling),
		newSpelling.Replacement().Spelling(page.FlagSpellings[1].Spelling),
		clitest.HelpFlagSpelling("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

// HelpPage.FlagSpellings is a global identity map; ordered spelling
// traversal belongs to a HelpFlag row. A retained but unreferenced spelling
// detail is therefore visible by exact text while remaining absent from every
// row-scoped lookup.
func TestHelpSpellingIdentityDistinguishesGlobalAndRowCoordinates(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	page.FlagSpellings[3] = cli.HelpFlagSpelling{
		ID: 3,
		Spelling: cli.FlagSpelling{
			Text: "--orphan",
		},
	}
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagSpelling("--orphan").Exists(),
		clitest.HelpFlagGroup("flags").Flag("--orphan").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagPresentationProperties(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Kind:  cli.HelpGroupInherited,
			Title: "Options",
			Flags: []cli.HelpFlag{
				{
					Flag:           1,
					FlagSpellings:  []cli.FlagSpellingID{1},
					Origin:         cli.DeclarationOriginApplication,
					Hidden:         true,
					Placement:      cli.FlagPlacementSubtree,
					LifecycleState: cli.LifecycleStateDeprecated,
				},
				{
					Flag:           2,
					FlagSpellings:  []cli.FlagSpellingID{2},
					Sensitive:      true,
					Placement:      cli.FlagPlacementCommand,
					LifecycleState: cli.LifecycleStateCurrent,
				},
				{
					ActionEntry: 3,
					ActionSpelling: cli.FlagSpelling{
						Text: "--help",
					},
					Origin: cli.DeclarationOriginFrontend,
				},
			},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--old",
			},
			LifecycleState: cli.LifecycleStateCurrent,
		}, 2: {
			ID: 2,
			Spelling: cli.FlagSpelling{
				Text: "--secret",
			},
			LifecycleState: cli.LifecycleStateDeprecated,
		}},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{1: {
			ID:             1,
			Name:           "stable",
			Kind:           cli.ValueDomainEntryCanonical,
			Canonical:      1,
			LifecycleState: cli.LifecycleStateCurrent,
		}},
	}
	group := clitest.HelpFlagGroup("Options")
	old, secret, action := group.Flag("--old"), group.Flag("--secret"), group.ActionFlag("--help")
	cases := []struct {
		name string
		good clitest.HelpPresentationExpectation
	}{
		{
			name: "group-kind",
			good: group.Kind(cli.HelpGroupInherited),
		},
		{
			name: "flag-origin",
			good: old.Origin(cli.DeclarationOriginApplication),
		},
		{
			name: "action-identity",
			good: action.ActionEntryIdentityPresent(),
		},
		{
			name: "placement",
			good: old.Placement(cli.FlagPlacementSubtree),
		},
		{
			name: "hidden",
			good: old.Hidden(),
		},
		{
			name: "sensitive",
			good: secret.Sensitive(),
		},
		{
			name: "not-sensitive",
			good: old.NotSensitive(),
		},
		{
			name: "flag-lifecycle",
			good: old.Lifecycle(cli.LifecycleStateDeprecated),
		},
		{
			name: "spelling-lifecycle",
			good: old.SpellingAt(0).Lifecycle(cli.LifecycleStateCurrent),
		},
		{
			name: "domain-lifecycle",
			good: clitest.HelpValueDomainEntry("stable").Lifecycle(cli.LifecycleStateCurrent),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			clitest.RequireHelpPresentation(t, page, c.good)
		})
	}
}

// An action entry owns inline syntax. Inactive ordinary spelling references
// cannot create an action-owned spelling identity in a caller-held page.
func TestHelpActionRowHasNoOrdinarySpellingRelationship(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{
				{
					ActionEntry: 7,
					ActionSpelling: cli.FlagSpelling{
						Text: "--help",
					},
					FlagSpellings: []cli.FlagSpellingID{1, 99},
				},
				{
					Flag:          8,
					FlagSpellings: []cli.FlagSpellingID{1},
				},
			},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--mode",
			},
		}},
	}
	action := clitest.HelpFlagGroup("Options").ActionFlag("--help")
	ordinary := clitest.HelpFlagGroup("Options").Flag("--mode")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		action.Action(),
		action.ActionSpelling(cli.FlagSpelling{
			Text: "--help",
		}),
		action.SpellingCount(0),
		action.SpellingAt(0).DoesNotExist(),
		action.SpellingAt(1).DoesNotExist(),
		ordinary.SpellingCount(1),
		ordinary.SpellingAt(0).Exists(),
		clitest.HelpFlagSpelling("--mode").Exists(),
		clitest.HelpFlagSpelling("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

// These are caller-held public structures, not claims about the combinations
// a CLI producer emits.
func TestHelpSpellingStructuralEqualityAcceptsEquivalentContributions(t *testing.T) {
	t.Parallel()
	literal := cli.ValueLiteral{
		Type: cli.ValueType{
			Kind: cli.ValueKindString,
		},
		Text: "one",
	}
	contribution := func() *cli.ValueDefault {
		value := cli.ValueDefault{
			HasRepresentation: true,
			Scalar: &cli.ValueLiteral{
				Type: literal.Type,
				Text: literal.Text,
			},
			Sequence: &cli.ValueSequenceLiteral{
				ElementType: literal.Type,
				Elements: []cli.ValueLiteral{literal, {
					Type: literal.Type,
					Text: "two",
				}},
			},
			Keyed: &cli.ValueKeyedLiteral{
				KeyType:   literal.Type,
				ValueType: literal.Type,
				Entries: []cli.ValueKeyedEntry{{
					Key:   literal,
					Value: literal,
				}, {
					Key: cli.ValueLiteral{
						Type: literal.Type,
						Text: "two",
					},
					Value: literal,
				}},
			},
		}
		return &value
	}

	require := func(expected, actual cli.FlagSpelling) {
		expected.Text, actual.Text = "--mode", "--mode"
		page := cli.HelpPage{
			FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
				ID:       1,
				Spelling: actual,
			}},
		}
		clitest.RequireHelpPresentation(t, page, clitest.HelpFlagSpelling("--mode").Spelling(expected))
	}
	left := cli.FlagSpelling{
		FixedValue: &cli.ValueDefault{
			Sequence: &cli.ValueSequenceLiteral{},
			Keyed:    &cli.ValueKeyedLiteral{},
		},
	}
	right := cli.FlagSpelling{
		FixedValue: &cli.ValueDefault{
			Sequence: &cli.ValueSequenceLiteral{
				Elements: []cli.ValueLiteral{},
			},
			Keyed: &cli.ValueKeyedLiteral{
				Entries: []cli.ValueKeyedEntry{},
			},
		},
		ValueForms: []cli.FlagValueForm{},
	}
	require(cli.FlagSpelling{
		FixedValue: contribution(),
	}, cli.FlagSpelling{
		FixedValue: contribution(),
	})
	require(cli.FlagSpelling{
		ImplicitValue: contribution(),
	}, cli.FlagSpelling{
		ImplicitValue: contribution(),
	})
	require(left, right)
}

func TestHelpSpellingProtectedSequenceEquality(t *testing.T) {
	t.Parallel()
	const expected = "expected-guess-canary"
	makeSequence := func(text string, secret bool) *cli.ValueDefault {
		literal := cli.ValueLiteral{
			Text:      text,
			Sensitive: secret,
		}
		return &cli.ValueDefault{
			HasRepresentation: true,
			Sequence: &cli.ValueSequenceLiteral{
				Elements: []cli.ValueLiteral{literal},
			},
		}
	}
	// Protection does not change the truth of structural equality.
	page := cli.HelpPage{
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text:       "--mode",
				FixedValue: makeSequence(expected, true),
			},
		}},
	}
	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagSpelling("--mode").Spelling(cli.FlagSpelling{
		Text:       "--mode",
		FixedValue: makeSequence(expected, true),
	}))
}

func TestHelpOrdinarySpellingAuthority(t *testing.T) {
	t.Parallel()
	type Config struct{ Mode string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *Config) error { return nil }
	definition := cli.Definition[Config]{
		Name: "probe",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[Config]) {
			b.Flags.HelpGroup("Options", func(flags *cli.Flags[Config]) { flags.String(&b.Config.Mode).Long("mode") })
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: io.Discard,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	var n int
	for _, g := range page.FlagGroups {
		if g.Title != "Options" {
			continue
		}
		for _, f := range g.Flags {
			n++
			if f.ActionEntry != 0 {
				t.Fatal("unexpected row (check 1): f.ActionEntry != 0 = true, want false")
			}
			if f.ActionSpelling.Text != "" {
				t.Fatal("unexpected row (check 2): f.ActionSpelling.Text != \"\" = true, want false")
			}
			if len(f.FlagSpellings) != 1 {
				t.Fatalf("unexpected row (check 3): len(f.FlagSpellings) = %d, want %d", len(f.FlagSpellings), 1)
			}
			if page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text != "--mode" {
				t.Fatal("unexpected row (check 4): page.FlagSpellings[f.FlagSpellings[0]].Spelling.Text != \"--mode\" = true, want false")
			}
		}
	}
	if n != 1 {
		t.Fatalf("fixture: ordinary rows=%d", n)
	}
	g := clitest.HelpFlagGroup("Options")
	expectations := []clitest.HelpPresentationExpectation{
		g.Flag("--mode").Exists(),
		g.Flag("--other").DoesNotExist(),
		g.ActionFlag("").DoesNotExist(),
		g.Flag("").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

func TestHelpInlineSpellingAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	var page cli.HelpPage
	render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "probe",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Flags.HelpGroup("Options", func(f *cli.Flags[config]) { f.String(&b.Config.Mode).Long("mode") })
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: io.Discard,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatal(err)
	}
	var actionGroup string
	var action cli.FlagSpelling
	for _, g := range page.FlagGroups {
		for _, f := range g.Flags {
			if f.ActionEntry != 0 && f.ActionSpelling.Text == "--help" {
				actionGroup = g.Title
				action = f.ActionSpelling
			}
		}
	}
	if action.Text != "--help" {
		t.Fatal("missing genuine action row (check 1): action.Text != \"--help\" = true, want false")
	}
	if action.FixedValue != nil {
		t.Fatal("missing genuine action row (check 2): action.FixedValue is non-nil, want nil")
	}
	if action.ImplicitValue != nil {
		t.Fatal("missing genuine action row (check 3): action.ImplicitValue is non-nil, want nil")
	}

	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagGroup(actionGroup).ActionFlag("--help").ActionSpelling(action), clitest.HelpFlagGroup("Options").Flag("--mode").Ordinary())
}

func TestHelpPresentEmptySpellingAuthority(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{1},
			}, {
				FlagSpellings: []cli.FlagSpellingID{2},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "",
			},
		}, 2: {
			ID: 2,
			Spelling: cli.FlagSpelling{
				Text: "--other",
			},
		}},
	}
	clitest.RequireHelpPresentation(t, page, clitest.HelpFlagGroup("Options").Flag("").Exists(), clitest.HelpFlagGroup("Options").Flag("--other").Exists())
}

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
