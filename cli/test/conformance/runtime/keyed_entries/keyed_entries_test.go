package conformance

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A nil occurrence decomposer cannot silently fall back to a different
// keyed producer: its lexical contract is required at declaration time.
func TestKeyedEntriesNilParserRejectsDeclarationWithoutAffectingValidParser(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	declare := func(parser cli.KeyedEntriesParser) cli.Definition[config] {
		return cli.Definition[config]{
			Name: "keyed-parser",
			Declare: func(root *cli.CommandBuilder[config]) {
				labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
				root.Flags.KeyedEntries(labels, parser).Long("labels")
			},
		}
	}
	clitest.CompileFails(t, declare(nil)).Require(t,
		clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present(),
	)
	clitest.Compile(t, declare(func(value string) ([]cli.KeyedEntryText, error) {
		return []cli.KeyedEntryText{{Key: "from-parser", Value: value, HasValue: true}}, nil
	}))
}

func TestKeyedEntriesUsesExistingKeyValueLanguageAndResolution(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]int }
	var got map[string]int
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			got = cfg.Labels
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.Int())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Values.ResolveWith(labels, cli.Value.KeepLast())
			root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--labels", "app=1,tier=2,app=3"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got["app"] != 3 || got["tier"] != 2 || len(got) != 2 {
		t.Fatalf("labels = %#v", got)
	}
}

func TestKeyedEntriesResolveIndependentlyAgainstLaterContributions(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]string }
	var got map[string]string
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			got = cfg.Labels
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Values.ResolveWith(labels, cli.Value.KeepLast())
			root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
			root.Flags.Keyed(labels).Long("label")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--labels", "app=old,tier=frontend", "--label", "app=new"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if got["app"] != "new" || got["tier"] != "frontend" || len(got) != 2 {
		t.Fatalf("labels = %#v", got)
	}
}

func TestKeyedEntriesPreservesKeyOnlyAndExplicitEmptyAndCommitsAtomically(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]string }
	var got map[string]string
	parserFailure := errors.New("entry parser failure")
	parse := func(text string) ([]cli.KeyedEntryText, error) {
		switch text {
		case "mixed":
			entries := []cli.KeyedEntryText{
				{
					Key: "key-only",
				},
				{
					Key:      "empty",
					Value:    "",
					HasValue: true,
				},
			}
			return entries, nil
		case "empty":
			return nil, nil
		case "bad":
			return nil, parserFailure
		default:
			return splitKeyedEntries(text)
		}
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			got = cfg.Labels
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).KeyOnly("fallback")
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Flags.KeyedEntries(labels, parse).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	mixedRequest := cli.RunRequest{
		Args: []string{"--labels", "mixed"},
	}
	if err := app.Run(t.Context(), mixedRequest); err != nil {
		t.Fatal(err)
	}
	if got["key-only"] != "fallback" || got["empty"] != "" {
		t.Fatalf("mixed labels = %#v", got)
	}
	got = nil
	emptyRequest := cli.RunRequest{
		Args: []string{"--labels", "empty"},
	}
	if err := app.Run(t.Context(), emptyRequest); err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("empty batch = %#v, want non-nil empty map", got)
	}
	got = nil
	badRequest := cli.RunRequest{
		Args: []string{"--labels", "bad"},
	}
	err := app.Run(t.Context(), badRequest)
	if err == nil {
		t.Fatal("parser failure Run() error = nil")
	}
	if !errors.Is(err, parserFailure) {
		t.Fatalf("parser failure = %v, want cause %v", err, parserFailure)
	}
	if got != nil {
		t.Fatalf("handler observed partial parser failure value %#v", got)
	}
}

func TestKeyedEntriesZeroKeyBatchIsContributedWithoutCandidates(t *testing.T) {
	t.Parallel()
	type config = struct{ Labels map[string]string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Flags.KeyedEntries(labels, func(string) ([]cli.KeyedEntryText, error) { return nil, nil }).Long("labels")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	emptyValue := clitest.RootCommand().Flag("--labels").Value()
	emptyProducer := emptyValue.ProducerAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--labels", "empty"}}).Require(t,
		clitest.InspectionReady(), clitest.DiagnosticsExactly(),
		emptyValue.ProducersExactly(emptyProducer), emptyValue.CandidatesExactly(),
		emptyProducer.Kind(cli.ValueProducerKindFlag),
		emptyProducer.Outcome(cli.ValueProducerOutcomeContributed),
	)
}

func TestKeyedEntriesParserFailurePreservesOccurrenceProvenance(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]string }
	parserFailure := errors.New("entry parser failure")
	parse := func(text string) ([]cli.KeyedEntryText, error) {
		if text == "ok=ok" {
			entry := cli.KeyedEntryText{
				Key:      "ok",
				Value:    "ok",
				HasValue: true,
			}
			entries := []cli.KeyedEntryText{entry}
			return entries, nil
		}
		return nil, parserFailure
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Flags.KeyedEntries(labels, parse).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--labels", "boom"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err == nil || !errors.Is(err, parserFailure) {
		t.Fatalf("Inspect() error = %v, want parser cause %v", err, parserFailure)
	}
	if len(inspection.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one", inspection.Diagnostics)
	}
	diagnostic := inspection.Diagnostics[0]
	if diagnostic.Code != cli.DiagnosticInputParserFailure || diagnostic.Input != "boom" {
		t.Fatalf("diagnostic = %#v", diagnostic)
	}
	if diagnostic.InputSource == (cli.InputSourceID{}) || len(diagnostic.Origins) == 0 {
		t.Fatalf("diagnostic provenance = source %v origins %#v", diagnostic.InputSource, diagnostic.Origins)
	}
	if diagnostic.ProducerKind != cli.ValueProducerKindFlag || diagnostic.Tier != cli.ResolutionTierExplicit ||
		diagnostic.Disposition != cli.ValueCandidateDispositionRejected {
		t.Fatalf("diagnostic candidate facts = %#v", diagnostic)
	}
	if len(inspection.ValueCandidates) != 1 {
		t.Fatalf("value candidates = %#v, want one rejected occurrence", inspection.ValueCandidates)
	}
	for _, candidate := range inspection.ValueCandidates {
		if candidate.Disposition != cli.ValueCandidateDispositionRejected || candidate.Input == nil || candidate.Input.Text != "boom" {
			t.Fatalf("rejected candidate = %#v", candidate)
		}
		if len(candidate.Origins) == 0 {
			t.Fatalf("rejected candidate origins = %#v", candidate.Origins)
		}
	}
}

func TestKeyedEntriesParserFailureIdentifiesFailingOwnedChild(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]string }
	parserFailure := errors.New("entry parser failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			parse := func(text string) ([]cli.KeyedEntryText, error) {
				if text == "bad" {
					return nil, parserFailure
				}
				return splitKeyedEntries(text)
			}
			root.Flags.KeyedEntries(labels, parse).ValuesPerOccurrence(cli.Count.Exactly(2)).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--labels", "good=1", "bad"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err == nil || !errors.Is(err, parserFailure) {
		t.Fatalf("Inspect() error = %v, want parser cause %v", err, parserFailure)
	}
	if len(inspection.Diagnostics) != 1 || inspection.Diagnostics[0].Input != "bad" {
		t.Fatalf("diagnostics = %#v, want failing child input", inspection.Diagnostics)
	}
}

func TestKeyedEntriesRejectsCompetingDelimiterAndFailedEntryConversion(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]int }
	invalidDefinition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.Int())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Flags.KeyedEntries(labels, splitKeyedEntries).DelimitedBy(",").Long("labels")
		},
	}
	clitest.CompileFails(t, invalidDefinition).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())

	called := false
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(context.Context, *config) error {
			called = true
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.Int())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--labels", "good=1,bad=nope"},
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("conversion failure Run() error = nil")
	}
	if called {
		t.Fatal("handler called after failed atomic keyed batch")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
	inspection, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: request.Args})
	if inspectErr == nil || inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("conversion Inspection status=%v error=%v", inspection.Status, inspectErr)
	}
	checked := false
	for _, flag := range inspection.Flags {
		for _, spellingID := range flag.Spellings {
			if inspection.FlagSpellings[spellingID].Spelling.Text != "--labels" {
				continue
			}
			value, ok := inspection.Values[flag.Destination]
			if !ok || len(value.Producers) != 1 || value.Producers[0].Outcome != cli.ValueProducerOutcomeContributed {
				t.Fatalf("rejected keyed input producer = %#v, found=%v", value.Producers, ok)
			}
			checked = true
		}
	}
	if !checked {
		t.Fatal("rejected keyed input flag was not projected")
	}
}

func TestKeyedEntriesParsesEachOwnedChildInOccurrenceOrder(t *testing.T) {
	t.Parallel()

	type config = struct{ Labels map[string]string }
	var parsed []string
	var got map[string]string
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			got = cfg.Labels
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			parse := func(text string) ([]cli.KeyedEntryText, error) {
				parsed = append(parsed, text)
				return splitKeyedEntries(text)
			}
			root.Flags.KeyedEntries(labels, parse).ValuesPerOccurrence(cli.Count.Exactly(2)).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--labels", "a=1", "b=2"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(parsed) != 2 || parsed[0] != "a=1" || parsed[1] != "b=2" {
		t.Fatalf("parser inputs = %#v", parsed)
	}
	if got["a"] != "1" || got["b"] != "2" || len(got) != 2 {
		t.Fatalf("labels = %#v", got)
	}
}

func splitKeyedEntries(text string) ([]cli.KeyedEntryText, error) {
	entries := make([]cli.KeyedEntryText, 0, strings.Count(text, ",")+1)
	for part := range strings.SplitSeq(text, ",") {
		key, value, found := strings.Cut(part, "=")
		entry := cli.KeyedEntryText{
			Key:      key,
			Value:    value,
			HasValue: found,
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func TestKeyedValueLanguageCanonicalKeyCollisionRejectsAndOutputSorts(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[int]string }
	codec := cli.ValueCodec[int]{
		Name:     "typed-int-key",
		Parse:    strconv.Atoi,
		Format:   strconv.Itoa,
		Snapshot: cli.Value.Assign[int](),
	}
	var executed map[int]string
	definition := cli.Definition[config]{
		Name: "sorted-map", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(codec, cli.Value.String()))
			root.Values.Default(labels, map[int]string{2: "second", 1: "first"})
		},
		Run: func(_ context.Context, cfg *config) error { executed = cfg.Labels; return nil },
	}
	valid := clitest.Compile(t, definition)
	schema := valid.Schema()
	root := schema.Commands[schema.Root]
	if len(root.Values) != 1 {
		t.Fatalf("root value ids=%#v", root.Values)
	}
	value := schema.Values[root.Values[0]]
	literal := value.StaticDefault.Keyed
	if !value.HasStaticDefault || !value.StaticDefault.HasRepresentation || literal == nil || len(literal.Entries) != 2 ||
		literal.Entries[0].Key.Text != "1" || literal.Entries[0].Value.Text != "first" ||
		literal.Entries[1].Key.Text != "2" || literal.Entries[1].Value.Text != "second" {
		t.Fatalf("unordered or untyped static keyed default=%#v", value.StaticDefault)
	}
	if err := valid.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("typed default Run: %v", err)
	}
	if len(executed) != 2 || executed[1] != "first" || executed[2] != "second" {
		t.Fatalf("typed keyed Run=%#v, want original int identities", executed)
	}
	collisionCodec := cli.ValueCodec[int]{
		Name:     "colliding-int-key",
		Parse:    strconv.Atoi,
		Format:   func(int) string { return "same" },
		Snapshot: cli.Value.Assign[int](),
	}
	// Distinct typed keys must not become indistinguishable in a public static
	// artifact. A generic or builder-misuse failure is not a correct substitute.
	clitest.CompileFails(t, cli.Definition[config]{Name: "colliding-map", Declare: func(root *cli.CommandBuilder[config]) {
		labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(collisionCodec, cli.Value.String()))
		root.Values.Default(labels, map[int]string{1: "first", 2: "second"})
	}}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestKeyedLowerInvalidKeyConvertsBeforePerKeySuppression(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[int]string }
	handlerCalled := false
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.Int(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Values.ResolveWith(labels, cli.Value.KeepLast())
			root.Values.Environment(labels, "LABELS").KeyedEntries(",")
			root.Flags.Keyed(labels).Long("label")
		},
		Run: func(context.Context, *config) error { handlerCalled = true; return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Env:  cli.Env{{Name: "LABELS", Value: "bad=x"}},
		Args: []string{"--label", "1=y"},
	}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("Run() error = nil, want lower invalid key conversion failure")
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
	if handlerCalled {
		t.Fatal("handler ran after lower invalid key was suppressed instead of converted")
	}
}

func TestKeyedSensitiveChildrenRedactValuesButRetainIdentity(t *testing.T) {
	t.Parallel()
	type config = struct{ Labels map[string]string }
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			labels := root.Values.Keyed(&root.Config.Labels, language).Sensitive()
			root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--labels").Value()
	candidate := value.CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--labels", "secret=value"}}).Require(t,
		clitest.InspectionReady(),
		value.Resolved(), value.CandidatesExactly(candidate),
		candidate.Sensitive(), candidate.EntryAt(0).Value().Sensitive(), candidate.EntryAt(0).Value().Redacted(),
	)
}

func TestKeyedHigherSameKeySuppressesInvalidLowerValueWithoutConversion(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[int]int }
	var got map[int]int
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.Int(), cli.Value.Int())
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Values.ResolveWith(labels, cli.Value.KeepLast())
			root.Values.Environment(labels, "LABELS").KeyedEntries(",")
			root.Flags.Keyed(labels).Long("label")
		},
		Run: func(_ context.Context, cfg *config) error { got = cfg.Labels; return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Env:  cli.Env{{Name: "LABELS", Value: "1=bad"}},
		Args: []string{"--label", "1=2"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v, want suppressed invalid lower value not converted", err)
	}
	if len(got) != 1 || got[1] != 2 {
		t.Fatalf("resolved keyed map = %#v, want map[1:2]", got)
	}
}
