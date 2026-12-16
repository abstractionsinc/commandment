package clitest_test

import (
	"context"
	"errors"
	"fmt"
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

func TestCanonicalValuesUseResolvedProtection(t *testing.T) {
	t.Parallel()
	type pair struct{ Left, Right string }
	type opaque struct{ N int }
	type config struct {
		Public, Secret, Long string
		Tags                 []string
		Labels               map[string]string
		Pair, SecretPair     pair
		Opaque               opaque
	}
	parse := func(s string) (pair, error) { return pair{}, fmt.Errorf("unexpected scalar parse %q", s) }
	format := func(p pair) string { return p.Left + ":" + p.Right }
	codec := cli.ValueCodec[pair]{
		Name:     "pair-value",
		Parse:    parse,
		Format:   format,
		Snapshot: cli.Value.Assign[pair](),
	}
	languageParse := func(_ context.Context, tokens []string) (pair, error) {
		pairValue := pair{
			Left:  tokens[0],
			Right: tokens[1],
		}
		return pairValue, nil
	}
	languageFormat := func(p pair) []string { return []string{"flag-" + p.Left, "flag-" + p.Right} }
	language := cli.TokenLanguage[pair]{
		Name:   "flag-pair",
		Count:  cli.Count.Exactly(2),
		Parse:  languageParse,
		Format: languageFormat,
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "reporting",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.ValueFor(root.Values.String(&root.Config.Secret).Sensitive()).Long("secret")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			parseEntries := func(text string) ([]cli.KeyedEntryText, error) {
				key, value, ok := strings.Cut(text, "=")
				if !ok {
					return nil, errors.New("missing equals")
				}
				return []cli.KeyedEntryText{{
					Key:      key,
					Value:    value,
					HasValue: true,
				}}, nil
			}
			root.Flags.KeyedEntries(labels, parseEntries).Long("label")
			root.Flags.Tokens(root.Values.Value(&root.Config.Pair, codec), language).Long("pair")
			root.Flags.Tokens(root.Values.Value(&root.Config.SecretPair, codec).Sensitive(), language).Long("secret-pair")
			root.Values.Default(root.Values.String(&root.Config.Long), strings.Repeat("a", 1000)+"y")
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "ordinary-observed-11", "--secret", "protected-observed-22", "--tag", "element-observed-33", "--label", "key-observed-44=value-observed-55", "--pair", "left", "right", "--secret-pair", "protected-left-77", "protected-right-88"},
	}
	result := clitest.Inspect(ctx, app, request)
	i, err := result.Inspection()
	if err != nil {
		t.Fatal("invalid fixture: status (check 1): err is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid fixture: status (check 2): i.Truncated = true, want false")
	}
	if i.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid fixture: status (check 3): i.Status = %v, want %v", i.Status, cli.InspectionStatusReady)
	}

	root := clitest.RootCommand()
	public := root.Flag("--public").Value()
	secret := root.Flag("--secret").Value()
	tag := root.Flag("--tag").Value().CandidateAt(0).ElementAt(0)
	entry := root.Flag("--label").Value().CandidateAt(0).EntryAt(0)
	tokens := root.Flag("--pair").Value().CandidateAt(0)
	protectedTokens := root.Flag("--secret-pair").Value().CandidateAt(0)
	long := root.ValueAt(6)
	opaqueValue := root.ValueAt(7)
	expectations := []clitest.InspectionExpectation{
		public.Text("ordinary-observed-11"),
		public.CandidateAt(0).Text("ordinary-observed-11"),
		secret.Sensitive(),
		secret.Redacted(),
		secret.CandidateAt(0).Sensitive(),
		tag.Text("element-observed-33"),
		entry.Key().Text("key-observed-44"),
		entry.Value().Text("value-observed-55"),
		tokens.Tokens("flag-left", "flag-right"),
		protectedTokens.Redacted(),
		protectedTokens.Sensitive(),
		long.Text(strings.Repeat("a", 1000) + "y"),
		opaqueValue.Resolved(),
	}
	result.Require(t, expectations...)
}

func TestNestedValuePropertyCoordinatesPositiveAndTruncatedPremises(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second int
		Mode          string
		Tags          []string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String())
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "value", "--tag", "first", "--tag", "second"},
	}
	ready := clitest.Inspect(ctx, app, request)
	complete, err := ready.Inspection()
	if err != nil {
		t.Fatal("invalid complete coordinate premise: status (check 1): err is non-nil, want nil")
	}
	if complete.Truncated {
		t.Fatal("invalid complete coordinate premise: status (check 2): complete.Truncated = true, want false")
	}
	if complete.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid complete coordinate premise: status (check 3): complete.Status = %v, want %v", complete.Status, cli.InspectionStatusReady)
	}

	mode := clitest.RootCommand().Flag("--mode").Value()
	tags := clitest.RootCommand().Flag("--tag").Value()
	expectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		mode.Resolved(),
		mode.CandidateAt(0).Disposition(cli.ValueCandidateDispositionEffective),
		tags.ElementsExactly(tags.CandidateAt(0).ElementAt(0), tags.CandidateAt(1).ElementAt(0)),
	}
	ready.Require(t, expectations...)

	truncatedProofRequest := cli.InspectionRequest{
		Args: []string{"--mode", "value", "--tag", "first", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, app, truncatedProofRequest)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated coordinate premise: err (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("invalid truncated coordinate premise: err (check 2): truncated.Truncated = false, want true")
	}
	truncatedProof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}

func TestProtectedValuesAndTruncatedInspectionPremises(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Secret, Public string
		First, Second  int
		Tags           []string
		Labels         map[string]string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
			root.Flags.String(&root.Config.Public).Long("public")
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			tags := root.Values.Sequence(&root.Config.Tags, cli.Value.String()).Sensitive()
			root.Flags.ValueFor(tags).Occurrences(cli.Count.ZeroOrMore()).Long("tag")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String())).Sensitive()
			parseEntries := func(text string) ([]cli.KeyedEntryText, error) {
				key, value, ok := strings.Cut(text, "=")
				if !ok {
					return nil, errors.New("missing equals")
				}
				return []cli.KeyedEntryText{{
					Key:      key,
					Value:    value,
					HasValue: true,
				}}, nil
			}
			root.Flags.KeyedEntries(labels, parseEntries).Long("label")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--public", "ordinary-observed", "--tag", "hidden-element", "--label", "hidden-key=hidden-value"},
	}
	result := clitest.Inspect(ctx, app, request)
	inspection, err := result.Inspection()
	if err != nil {
		t.Fatal("invalid fixture (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid fixture (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid fixture (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	root := clitest.RootCommand()
	secret := root.Flag("--secret").Value()
	tags := root.Flag("--tag").Value()
	labels := root.Flag("--label").Value()
	expectations := []clitest.InspectionExpectation{
		secret.Sensitive(),
		secret.CandidatesExactly(),
		secret.ContributorsExactly(),
		tags.Sensitive(),
		labels.Sensitive(),
		tags.CandidateAt(0).Sensitive(),
		labels.CandidateAt(0).Sensitive(),
		root.Flag("--public").Value().CandidateAt(0).InputText("ordinary-observed"),
	}
	result.Require(t, expectations...)

	truncatedRequest := cli.InspectionRequest{
		Args: []string{"--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	observed, err := truncated.Inspection()
	if err == nil {
		t.Fatal("truncated inspection fixture did not truncate (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("truncated inspection fixture did not truncate (check 2): observed.Truncated = false, want true")
	}
	truncated.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
}

func TestRelationalValueDeclarationProperties(t *testing.T) {
	t.Parallel()
	type config struct {
		Flag               int
		Term, Fact, Public string
		Environment        bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.ValueFor(root.Values.Int(&root.Config.Flag).Sensitive()).Required().Long("flag")
			term := root.Values.String(&root.Config.Term).Sensitive()
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("set"); form.ValueFor(term, "term") })
			root.Values.Environment(root.Values.Bool(&root.Config.Environment).Sensitive(), "TOOL_ENV")
			root.Facts.Require(&root.Config.Fact).Sensitive()
			root.Flags.String(&root.Config.Public).Long("public")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	s := schema.Schema()
	r, err := reference.Reference()
	if err != nil {
		t.Fatal("invalid declaration premise (check 1): err is non-nil, want nil")
	}
	if len(s.Commands[s.Root].Facts) != 1 {
		t.Fatalf("invalid declaration premise (check 2): len(s.Commands[s.Root].Facts) = %d, want %d", len(s.Commands[s.Root].Facts), 1)
	}
	if len(s.Commands[s.Root].ArgumentForms) != 1 {
		t.Fatalf("invalid declaration premise (check 3): len(s.Commands[s.Root].ArgumentForms) = %d, want %d", len(s.Commands[s.Root].ArgumentForms), 1)
	}
	if len(s.EnvironmentInputs) != 1 {
		t.Fatalf("invalid declaration premise (check 4): len(s.EnvironmentInputs) = %d, want %d", len(s.EnvironmentInputs), 1)
	}

	root := clitest.RootCommand()
	command := s.Commands[s.Root]
	if len(command.Flags) != 2 {
		t.Fatalf("invalid relational declaration cardinality (check 1): len(command.Flags) = %d, want %d", len(command.Flags), 2)
	}
	if len(command.Values) != 4 {
		t.Fatal("invalid relational declaration cardinality (check 2): len(command.Values) != 4 = true, want false")
	}
	if len(s.ArgumentForms[command.ArgumentForms[0]].Terms) != 2 {
		t.Fatalf("invalid relational declaration cardinality (check 3): len(s.ArgumentForms[command.ArgumentForms[0]].Terms) = %d, want %d", len(s.ArgumentForms[command.ArgumentForms[0]].Terms), 2)
	}

	flag := command.Flags[0]
	literal, term := s.ArgumentForms[command.ArgumentForms[0]].Terms[0], s.ArgumentForms[command.ArgumentForms[0]].Terms[1]
	var environment cli.EnvironmentInputID
	for id, entry := range s.EnvironmentInputs {
		if entry.Name == "TOOL_ENV" {
			environment = id
		}
	}
	fact := command.Facts[0]
	if environment == 0 {
		t.Fatal("invalid authored declaration identity (check 1): environment == 0 = true, want false")
	}
	if s.ArgumentTerms[term].Name != "term" {
		t.Fatal("invalid authored declaration identity (check 2): s.ArgumentTerms[term].Name != \"term\" = true, want false")
	}
	if s.ArgumentTerms[literal].Literal != "set" {
		t.Fatal("invalid authored declaration identity (check 3): s.ArgumentTerms[literal].Literal != \"set\" = true, want false")
	}
	if s.ArgumentTerms[literal].Destination != 0 {
		t.Fatal("invalid authored declaration identity (check 4): s.ArgumentTerms[literal].Destination != 0 = true, want false")
	}

	locators := []clitest.ValueLocator{
		clitest.FlagByID(flag).Value(), clitest.ArgumentTermByID(term).Value(), clitest.EnvironmentInputByID(environment).Value(), clitest.FactByID(fact).Value(),
	}
	named := []clitest.ValueLocator{root.Flag("--flag").Value(), root.Argument("term").Value(), root.Environment("TOOL_ENV").Value(), root.FactAt(0).Value()}
	ids := []cli.ValueID{s.Flags[flag].Destination, s.ArgumentTerms[term].Destination, s.EnvironmentInputs[environment].Destination, fact}
	kinds := []cli.ValueDestinationKind{cli.ValueDestinationScalar, cli.ValueDestinationScalar, cli.ValueDestinationScalar, cli.ValueDestinationFactRequired}
	types := []cli.ValueType{{
		Kind: cli.ValueKindInt,
	}, {
		Kind: cli.ValueKindString,
	}, {
		Kind: cli.ValueKindBool,
	}}
	seen := make(map[cli.ValueID]bool)
	for index, id := range ids {
		value, ok := s.Values[id]
		if id == 0 {
			t.Fatal("invalid distinct value premise at (check 1): id == 0 = true, want false")
		}
		if seen[id] {
			t.Fatal("invalid distinct value premise at (check 2): seen[id] = true, want false")
		}
		if !ok {
			t.Fatal("invalid distinct value premise at (check 3): ok = false, want true")
		}
		if value.Kind != kinds[index] {
			t.Fatal("invalid distinct value premise at (check 4): value.Kind != kinds[index] = true, want false")
		}
		if !value.Sensitive {
			t.Fatal("invalid distinct value premise at (check 5): value.Sensitive = false, want true")
		}

		seen[id] = true
		for _, locator := range []clitest.ValueLocator{locators[index], named[index]} {
			schema.Require(t, locator.Kind(kinds[index]))
			reference.Require(t, locator.Kind(kinds[index]))
			if index < len(types) {
				if !value.HasType || value.Type != types[index] {
					t.Fatalf("invalid value type premise: %+v", value)
				}
				schema.Require(t, locator.Type(types[index]))
				reference.Require(t, locator.Type(types[index]))
			}
		}
	}
	// The producer declares five distinct values. Structural flag requirement
	// and fact kind are not the independent oracle for ValueSchema.Required.
	if len(s.Values) != 5 {
		t.Fatal("invalid value count: schema (check 1): len(s.Values) != 5 = true, want false")
	}
	if len(r.Values) != 5 {
		t.Fatal("invalid value count: schema (check 2): len(r.Values) != 5 = true, want false")
	}

	var sensitive int
	for id, value := range s.Values {
		if value.Sensitive {
			sensitive++
		}
		if value.Required != r.Values[id].Required {
			t.Fatal("unexpected value projection for (check 1): value.Required != r.Values[id].Required = true, want false")
		}
		if !r.Values[id].Available {
			t.Fatal("unexpected value projection for (check 2): r.Values[id].Available = false, want true")
		}
		if !r.Values[id].Visible {
			t.Fatal("unexpected value projection for (check 3): r.Values[id].Visible = false, want true")
		}
		if value.Sensitive != r.Values[id].Sensitive {
			t.Fatal("unexpected value projection for (check 4): value.Sensitive != r.Values[id].Sensitive = true, want false")
		}
	}
	if sensitive != 4 {
		t.Fatalf("want four distinct sensitive declarations, got %d", sensitive)
	}
	for index, value := range locators {
		schema.Require(t, value.Exists(), value.DeclaredSensitive())
		expectations := []clitest.ReferenceExpectation{
			value.Exists(),
			value.DeclaredSensitive(),
			value.Available(),
			value.Visible(),
		}
		reference.Require(t, expectations...)
		if s.Values[ids[index]].Required {
			schema.Require(t, value.Required())
			reference.Require(t, value.Required())
		}
	}
	for _, value := range []clitest.ValueLocator{root.Flag("--missing").Value(), root.Argument("missing").Value(), root.Environment("MISSING").Value(), clitest.FlagByID(999999).Value(), clitest.ArgumentTermByID(999999).Value(), clitest.EnvironmentInputByID(999999).Value(), clitest.FactByID(999999).Value()} {
		schema.Require(t, value.DoesNotExist())
		reference.Require(t, value.DoesNotExist())
	}
	// A literal term has no value coordinate. It is a real declaration,
	// but its value relationship cannot name an existing identity or prove
	// absence through an invalid coordinate.
	literalTerms := []clitest.ArgumentTermLocator{clitest.ArgumentTermByID(literal), root.ArgumentFormAt(0).Literal("set")}
	for _, term := range literalTerms {
		schema.Require(t, term.Exists())
		reference.Require(t, term.Exists())
	}
}

// A value's effective reference visibility follows its owning command's
// visibility, while availability is a separate fact. Missing value and fact
// identities in a complete static projection are disproved, not unknown.
func TestValueReferenceVisibilityAndMissingIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Public, Hidden string }
	run := func(ctx context.Context, _ *config) error { return ctx.Err() }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Public).Long("public")
			command := cli.Command[config]{
				Name:   "hidden",
				Hidden: true,
				Declare: func(hidden *cli.CommandBuilder[config]) {
					hidden.Flags.String(&hidden.Config.Hidden).Long("hidden")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	visibleAll := clitest.Reference(app, options)
	public := clitest.RootCommand().Flag("--public").Value()
	hidden := clitest.Command("hidden").Flag("--hidden").Value()
	missingValue := clitest.ValueByID(cli.ValueID(900000))
	missingFact := clitest.FactByID(cli.ValueID(900000))
	expectations := []clitest.SchemaExpectation{
		public.Exists(),
		hidden.Exists(),
		missingValue.DoesNotExist(),
		missingFact.DoesNotExist(),
	}
	schema.Require(t, expectations...)
	referenceExpectations := []clitest.ReferenceExpectation{
		public.Available(),
		public.Visible(),
		hidden.DoesNotExist(),
		missingValue.DoesNotExist(),
		missingFact.DoesNotExist(),
	}
	reference.Require(t, referenceExpectations...)
	visibleAll.Require(t, hidden.Available(), hidden.Visible())
}

func TestValueRepresentationAndRelationshipAuthority(t *testing.T) {
	t.Parallel()

	type opaque struct{ N int }
	type config struct {
		Opaque opaque
		Text   string
		Tokens string
		Seq    []string
		Labels map[string]string
		Secret []string
		A, B   int
		Mode   string
	}
	const inputCanary = "private-observation-canary"
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("alpha", "alpha") })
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
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
			textValue := root.Values.String(&root.Config.Text)
			root.Values.Default(textValue, "hello")
			destination := root.Values.String(&root.Config.Tokens)
			parse := func(_ context.Context, v []string) (string, error) {
				text := strings.Join(v, ":")
				return text, nil
			}
			format := func(v string) []string { return strings.Split(v, ":") }
			language := cli.TokenLanguage[string]{
				Name:   "word-pair",
				Count:  cli.Count.Exactly(2),
				Parse:  parse,
				Format: format,
			}
			root.Flags.Tokens(destination, language).Long("tokens")
			sequence := root.Values.Sequence(&root.Config.Seq, cli.Value.String())
			root.Flags.Sequence(sequence).Long("seq")
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Flags.Keyed(labels).Long("label")
			protectedSequence := root.Values.Sequence(&root.Config.Secret, cli.Value.String()).Sensitive()
			root.Flags.Sequence(protectedSequence).Long("secret")
			root.Flags.Int(&root.Config.A).Long("a")
			root.Flags.Int(&root.Config.B).Long("b")
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--tokens", "one", "two", "--seq", "a", "--label", "k=v", "--secret", inputCanary, "--mode", "alpha"}
	schema := clitest.Schema(app)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: args,
	}
	inspection := clitest.Inspect(ctx, app, request)
	rawInspection, inspectionErr := inspection.Inspection()
	if inspectionErr != nil {
		t.Fatal("ready values (check 1): inspectionErr is non-nil, want nil")
	}
	if rawInspection.Truncated {
		t.Fatal("ready values (check 2): rawInspection.Truncated = true, want false")
	}

	rawSchema := schema.Schema()
	root := clitest.RootCommand()
	opaqueValue := root.ValueAt(0)
	tokens := root.Flag("--tokens").Value()
	secretValue := root.Flag("--secret").Value()
	mode := root.Flag("--mode").Value()
	valueDomain := mode.Domain(cli.ValueDomainUseDestination)
	valueIDs := rawSchema.Commands[rawSchema.Root].Values
	if len(valueIDs) != 9 {
		t.Fatal("value inventory (check 1): len(valueIDs) != 9 = true, want false")
	}
	if rawInspection.Values[valueIDs[0]].State != cli.ResolutionStateResolved {
		t.Fatal("value inventory (check 2): rawInspection.Values[valueIDs[0]].State != cli.ResolutionStateResolved = true, want false")
	}
	if rawInspection.Values[valueIDs[0]].Representation != nil {
		t.Fatal("value inventory (check 3): rawInspection.Values[valueIDs[0]].Representation is non-nil, want nil")
	}
	if len(rawInspection.Values[valueIDs[1]].Producers) != 1 {
		t.Fatal("value inventory (check 4): len(rawInspection.Values[valueIDs[1]].Producers) != 1 = true, want false")
	}

	if rawInspection.Values[valueIDs[2]].Representation == nil || rawInspection.Values[valueIDs[2]].Representation.Kind != cli.ValueRepresentationText {
		t.Fatal("token representation: rawInspection.Values[valueIDs[2]].Representation == nil || rawInspection.Values[valueIDs[2]].Representation.Kind != cli.ValueRepresentationText = true, want false")
	}
	if rawInspection.Values[valueIDs[2]].Representation.Text != "one:two" {
		t.Fatal("token representation: rawInspection.Values[valueIDs[2]].Representation.Text != \"one:two\" = true, want false")
	}

	if len(rawInspection.Values[valueIDs[4]].Entries) != 1 {
		t.Fatal("aggregate premise (check 1): len(rawInspection.Values[valueIDs[4]].Entries) != 1 = true, want false")
	}
	if len(rawInspection.Values[valueIDs[3]].Elements) != 1 {
		t.Fatal("aggregate premise (check 2): len(rawInspection.Values[valueIDs[3]].Elements) != 1 = true, want false")
	}

	truncatedRequest := cli.InspectionRequest{
		Args: append(append([]string{}, args...), "--a", "x", "--b", "y"),
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncated := clitest.Inspect(ctx, app, truncatedRequest)
	rawTruncated, truncatedErr := truncated.Inspection()
	if truncatedErr == nil {
		t.Fatal("partial values (check 1): truncatedErr is nil, want non-nil")
	}
	if !rawTruncated.Truncated {
		t.Fatal("partial values (check 2): rawTruncated.Truncated = false, want true")
	}

	t.Run("opaque-no-representation", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, opaqueValue.NoRepresentation())
	})
	t.Run("exact-candidate-tokens", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, tokens.CandidateAt(0).Tokens("one", "two"))
	})
	t.Run("sensitive-element-redacted", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, secretValue.CandidateAt(0).ElementAt(0).Redacted())
	})
	t.Run("sensitive-element", func(t *testing.T) {
		t.Parallel()
		inspection.Require(t, secretValue.CandidateAt(0).ElementAt(0).Sensitive())
	})
	t.Run("schema-domain-uses", func(t *testing.T) {
		t.Parallel()
		schema.Require(t, valueDomain.UsesExactly(valueDomain))
	})
}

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

// Exact attached-diagnostic membership is a value-owned fact, not the global
// diagnostic list: it uses the value's own DiagnosticIndexes.
func TestAttachedDiagnosticExactnessAndTruncatedUnsettledPremises(t *testing.T) {
	t.Parallel()

	proof, complete := attachedDiagnosticProof(t, 2)
	if complete.Truncated {
		t.Fatal("invalid complete attached-diagnostic premise: truncated (check 1): complete.Truncated = true, want false")
	}
	if len(complete.Diagnostics) < 2 {
		t.Fatal("invalid complete attached-diagnostic premise: truncated (check 2): len(complete.Diagnostics) < 2 = true, want false")
	}

	var valueID cli.ValueID
	var valueIndexes []int
	for id, value := range complete.Values {
		if len(value.DiagnosticIndexes) != 0 && value.State != cli.ResolutionStateUnknown {
			valueID, valueIndexes = id, value.DiagnosticIndexes
			break
		}
	}
	var candidateID cli.ValueCandidateID
	var candidateIndexes []int
	for id, candidate := range complete.ValueCandidates {
		if len(candidate.DiagnosticIndexes) != 0 {
			candidateID, candidateIndexes = id, candidate.DiagnosticIndexes
			break
		}
	}
	if valueID == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 1): valueID == 0 = true, want false")
	}
	if len(valueIndexes) == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 2): len(valueIndexes) == 0 = true, want false")
	}
	if candidateID == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 3): candidateID == 0 = true, want false")
	}
	if len(candidateIndexes) == 0 {
		t.Fatal("producer did not attach diagnostics to a settled value/candidate: values (check 4): len(candidateIndexes) == 0 = true, want false")
	}

	truncatedProof, truncated := attachedDiagnosticProof(t, 1)
	if !truncated.Truncated {
		t.Fatal("invalid truncated attached-diagnostic premise (check 1): truncated.Truncated = false, want true")
	}
	if len(truncated.Diagnostics) == 0 {
		t.Fatal("invalid truncated attached-diagnostic premise (check 2): len(truncated.Diagnostics) == 0 = true, want false")
	}

	var truncatedValueID cli.ValueID
	var truncatedValueIndexes []int
	for id, value := range truncated.Values {
		if len(value.DiagnosticIndexes) != 0 {
			truncatedValueID, truncatedValueIndexes = id, value.DiagnosticIndexes
			break
		}
	}
	if truncatedValueID == 0 || len(truncatedValueIndexes) == 0 {
		t.Fatalf("truncated producer did not retain an attached value diagnostic: %+v", truncated.Values)
	}

	ctx := t.Context()
	app := attachedDiagnosticApplication(t)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	unsettledProof := clitest.Inspect(ctx, app, request)
	unsettled, unsettledErr := unsettledProof.Inspection()
	if unsettledErr == nil {
		t.Fatal("unknown flag unexpectedly produced a successful inspection")
	}
	var unsettledValueID cli.ValueID
	for id, value := range unsettled.Values {
		if value.State == cli.ResolutionStateUnknown {
			unsettledValueID = id
			break
		}
	}
	if unsettledValueID == 0 {
		t.Fatalf("rejected inspection did not expose an unsettled value: %+v", unsettled.Values)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	inspectionExpectations := []clitest.InspectionExpectation{
		failure,
		clitest.ValueByID(valueID).DiagnosticsExactly(clitest.DiagnosticAt(valueIndexes[0])),
		clitest.ValueCandidateByID(candidateID).DiagnosticsExactly(clitest.DiagnosticAt(candidateIndexes[0])),
	}
	proof.Require(t, inspectionExpectations...)
	truncatedProof.Require(t, failure)
	unsettledProof.Require(t, failure)
}

func attachedDiagnosticProof(t *testing.T, diagnosticLimit int) (clitest.InspectionResult, cli.Inspection) {
	t.Helper()
	app := attachedDiagnosticApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--alpha", "x", "--beta", "y"},
		Limits: cli.AnalysisLimits{
			Diagnostics: diagnosticLimit,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid flag values unexpectedly produced a successful inspection")
	}
	return proof, inspection
}

func attachedDiagnosticApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Alpha, Beta int }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "attached-diagnostics",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.Int(&root.Config.Alpha).Long("alpha")
			root.Flags.Int(&root.Config.Beta).Long("beta")
		},
	}
	return clitest.Compile(t, definition)
}

func TestValueHistoryPhaseAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name:    "tool",
		Run:     run,
		Declare: func(b *cli.CommandBuilder[config]) { v := b.Values.String(&b.Config.V); b.Values.Default(v, "value") },
	}
	app := clitest.Compile(t, definition)
	loc := clitest.RootCommand().ValueAt(0)
	ctx := t.Context()
	ready := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	expectations := []clitest.InspectionExpectation{
		loc.Resolved(),
		loc.Text("value"),
		loc.CandidatesExactly(loc.CandidateAt(0)),
		loc.ContributorsExactly(loc.CandidateAt(0)),
	}
	ready.Require(t, expectations...)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	proof := clitest.Inspect(ctx, app, request)
	raw, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid rejection premise (check 1): err is nil, want non-nil")
	}
	if raw.Truncated {
		t.Fatal("invalid rejection premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusRejected {
		t.Fatalf("invalid rejection premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusRejected)
	}

	for _, v := range raw.Values {
		if v.State != cli.ResolutionStateUnknown {
			t.Fatal("expected catalog placeholder")
		}
	}
	fail := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	proof.Require(t, fail)
}

func TestValueAggregatePhaseAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Tags   []string
		Labels map[string]string
	}
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  run,
		Declare: func(b *cli.CommandBuilder[config]) {
			tags := b.Values.Sequence(&b.Config.Tags, cli.Value.String())
			b.Values.Default(tags, []string{"one"})
			labels := b.Values.Keyed(&b.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			b.Values.Default(labels, map[string]string{"a": "one"})
		},
	}
	app := clitest.Compile(t, definition)
	tags := clitest.RootCommand().ValueAt(0)
	labels := clitest.RootCommand().ValueAt(1)
	ctx := t.Context()
	ready := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	expectations := []clitest.InspectionExpectation{
		tags.Resolved(),
		labels.Resolved(),
		tags.ElementsExactly(tags.CandidateAt(0).ElementAt(0)),
		labels.EntriesExactly(labels.CandidateAt(0).EntryAt(0)),
		tags.ProducersExactly(tags.ProducerAt(0)),
	}
	ready.Require(t, expectations...)
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	partial := clitest.Inspect(ctx, app, request)
	raw, err := partial.Inspection()
	if err == nil {
		t.Fatal("invalid rejected premise (check 1): err is nil, want non-nil")
	}
	if raw.Truncated {
		t.Fatal("invalid rejected premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusRejected {
		t.Fatalf("invalid rejected premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusRejected)
	}

	for _, v := range raw.Values {
		if v.State != cli.ResolutionStateUnknown {
			t.Fatal("not a catalog placeholder")
		}
	}
	fail := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	partial.Require(t, fail)
}

// Observed, NotObserved, State, StateIfObserved and Inactive are distinct
// public facts over the same locator. A completed absence is observable and
// conditionally proved, an unobserved value is not a state contradiction, and
// a truncated observation turns every missing-value branch into NotProvable.
func TestValueObservationAndConditionalStateBranches(t *testing.T) {
	t.Parallel()
	type absentConfig struct{ Mode string }
	run := func(context.Context, *absentConfig) error { return nil }
	definition := cli.Definition[absentConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[absentConfig]) {
			root.Flags.String(&root.Config.Mode).Long("mode")
		},
	}
	absentApp := clitest.Compile(t, definition)
	ctx := t.Context()
	absentProof := clitest.Inspect(ctx, absentApp, cli.InspectionRequest{})
	absent, err := absentProof.Inspection()
	if err != nil {
		t.Fatal("invalid absent-value premise: status (check 1): err is non-nil, want nil")
	}
	if absent.Truncated {
		t.Fatal("invalid absent-value premise: status (check 2): absent.Truncated = true, want false")
	}
	if absent.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid absent-value premise: status (check 3): absent.Status = %v, want %v", absent.Status, cli.InspectionStatusReady)
	}

	root := absent.Commands[absent.CommandOrder[0]]
	if len(root.Values) != 1 || absent.Values[root.Values[0]].State != cli.ResolutionStateAbsent {
		t.Fatalf("invalid absent-value observation: %+v", absent.Values[root.Values[0]])
	}
	absentValue := clitest.RootCommand().Flag("--mode").Value()
	missing := clitest.ValueByID(cli.ValueID(900000))

	app := valueTruncatedApplication(t)
	request := cli.InspectionRequest{
		Args: []string{"--mode", "held", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, app, request)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated premise: err (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("invalid truncated premise: err (check 2): truncated.Truncated = false, want true")
	}

	testApp := valueBlockedApplication(t)
	inactiveProof := clitest.Inspect(ctx, testApp, cli.InspectionRequest{})
	inactive, err := inactiveProof.Inspection()
	if err != nil {
		t.Fatal("invalid inactive premise (check 1): err is non-nil, want nil")
	}
	if len(inactive.CommandOrder) == 0 {
		t.Fatal("invalid inactive premise (check 2): len(inactive.CommandOrder) == 0 = true, want false")
	}

	source := clitest.RootCommand().ValueAt(0)
	derived := clitest.RootCommand().ValueAt(1)
	sourceRecord := inactive.Values[inactive.Commands[inactive.CommandOrder[0]].Values[0]]
	derivedRecord := inactive.Values[inactive.Commands[inactive.CommandOrder[0]].Values[1]]
	if sourceRecord.State != cli.ResolutionStateInactive {
		t.Fatal("invalid inactive/blocked premise (check 1): sourceRecord.State != cli.ResolutionStateInactive = true, want false")
	}
	if derivedRecord.State != cli.ResolutionStateBlocked {
		t.Fatal("invalid inactive/blocked premise (check 2): derivedRecord.State != cli.ResolutionStateBlocked = true, want false")
	}

	absentProof.Require(t, absentValue.Observed(), absentValue.State(cli.ResolutionStateAbsent), missing.NotObserved(), missing.StateIfObserved(cli.ResolutionStateAbsent))
	inactiveProof.Require(t, source.Inactive(), source.State(cli.ResolutionStateInactive), source.StateIfObserved(cli.ResolutionStateInactive, cli.ResolutionStateAbsent), derived.Blocked())
	states := []cli.ResolutionState{cli.ResolutionStateInactive}
	retained := source.StateIfObserved(states...)
	states[0] = cli.ResolutionStateFailed
	inactiveProof.Require(t, retained)
	if _, ok := truncated.Values[900000]; ok {
		t.Fatal("unexpected foreign destination")
	}
	truncatedProof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), missing.NotObserved(), missing.StateIfObserved(cli.ResolutionStateAbsent))
}

// A scalar destination's effective value and its complete producer/candidate
// history are two distinct public facts. The explicit flag wins by tier while
// the environment and static-default candidates remain visible suppressions.
func TestValueScalarPrecedenceAndCompleteness(t *testing.T) {
	t.Parallel()
	app := valueScalarApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.CommandOrder[0]]
	if len(root.Values) != 1 {
		t.Fatalf("declared root values = %v, want the scalar destination", root.Values)
	}
	valueID := root.Values[0]
	value := clitest.RootCommand().Flag("--mode").Value()
	byID := clitest.ValueByID(valueID)
	missing := clitest.ValueByID(cli.ValueID(900000))
	valueType := cli.ValueType{
		Kind: cli.ValueKindString,
	}
	schemaExpectations := []clitest.SchemaExpectation{
		value.Exists(),
		byID.Kind(cli.ValueDestinationScalar),
		byID.Type(valueType),
		byID.StaticDefault().Exists(),
		byID.StaticDefault().Scalar().Text("fallback"),
		missing.DoesNotExist(),
	}
	schemaResult.Require(t, schemaExpectations...)

	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "explicit"},
		Env: cli.Env{{
			Name:  "ALIEN_MODE",
			Value: "environment",
		}},
	}
	proof := clitest.Inspect(ctx, app, request)
	flagCandidate := value.CandidateAt(0)
	environmentCandidate := value.CandidateAt(1)
	defaultCandidate := value.CandidateAt(2)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		value.Resolved(),
		byID.Kind(cli.ValueDestinationScalar),
		value.Type(valueType),
		value.Text("explicit"),
		value.ContributedBy(cli.ValueProducerKindFlag),
		value.ProducersExactly(value.ProducerAt(0), value.ProducerAt(1), value.ProducerAt(2)),
		value.ProducerAt(0).Kind(cli.ValueProducerKindFlag),
		value.ProducerAt(0).Tier(cli.ResolutionTierExplicit),
		value.ProducerAt(0).Outcome(cli.ValueProducerOutcomeContributed),
		value.ProducerAt(1).Kind(cli.ValueProducerKindEnvironment),
		value.ProducerAt(1).Tier(cli.ResolutionTierEnvironment),
		value.ProducerAt(2).Kind(cli.ValueProducerKindStaticDefault),
		value.ProducerAt(2).Tier(cli.ResolutionTierStaticDefault),
		value.CandidatesExactly(flagCandidate, environmentCandidate, defaultCandidate),
		value.ContributorsExactly(flagCandidate),
		flagCandidate.Disposition(cli.ValueCandidateDispositionEffective),
		flagCandidate.ProducedBy(value.ProducerAt(0)),
		flagCandidate.Text("explicit"),
		environmentCandidate.Disposition(cli.ValueCandidateDispositionSuppressed),
		environmentCandidate.Suppression(cli.ValueCandidateSuppressionPrecedence),
		environmentCandidate.SuppressedByExactly(flagCandidate),
		environmentCandidate.InputText("environment"),
		defaultCandidate.Disposition(cli.ValueCandidateDispositionSuppressed),
		defaultCandidate.Suppression(cli.ValueCandidateSuppressionPrecedence),
		defaultCandidate.SuppressedByExactly(flagCandidate),
		missing.NotObserved(),
	}
	proof.Require(t, inspectionExpectations...)
}

// A diagnostic budget does not remove committed candidate history or domain entries.
func TestDiagnosticLimitPreservesCommittedValueHistory(t *testing.T) {
	t.Parallel()
	app := valueTruncatedApplication(t)
	value := clitest.RootCommand().Flag("--mode").Value()
	domain := value.Domain(cli.ValueDomainUseDestination)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "held", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.DiagnosticAt(0).Present()),
		value.Resolved(),
		value.Text("held"),
		value.CandidateAt(0).Text("held"),
	}
	proof.Require(t, inspectionExpectations...)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected truncated inspection error, got truncated (check 1): err is nil, want non-nil")
	}
	if !inspection.Truncated {
		t.Fatal("expected truncated inspection error, got truncated (check 2): inspection.Truncated = false, want true")
	}

	var dynamicDomains int
	for _, candidate := range inspection.ValueDomains {
		if !candidate.InvocationScoped {
			continue
		}
		dynamicDomains++
		if candidate.Outcome != cli.ValueDomainOutcomeReady {
			t.Fatal("truncated dynamic domain (check 1): candidate.Outcome != cli.ValueDomainOutcomeReady = true, want false")
		}
		if len(candidate.Entries) != 2 {
			t.Fatalf("truncated dynamic domain (check 2): len(candidate.Entries) = %d, want %d", len(candidate.Entries), 2)
		}
	}
	if dynamicDomains != 1 {
		t.Fatalf("truncated invocation-scoped domains = %d, want one", dynamicDomains)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	proof.Require(t, failure, value.CandidatesExactly(value.CandidateAt(0)), domain.EntriesExactly(domain.EntryAt(0), domain.EntryAt(1)))
}

func valueScalarApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.Default(mode, "fallback")
			root.Values.Environment(mode, "ALIEN_MODE")
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	return clitest.Compile(t, definition)
}

func valueTruncatedApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct {
		First  int
		Second int
		Mode   string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			domain := root.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("held", "held")
				builder.Value("other", "other")
				return nil
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	return clitest.Compile(t, definition)
}

func TestValueProducerSensitivity(t *testing.T) {
	t.Parallel()
	const flagCanary = "PRODUCER_FLAG_SECRET_7219"
	const defaultCanary = "PRODUCER_DEFAULT_SECRET_8327"
	type configuration struct{ Explicit, Default, Ordinary string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Explicit).Long("explicit").Sensitive()
			fallback := root.Values.String(&root.Config.Default)
			root.Values.Default(fallback, defaultCanary).Sensitive()
			root.Flags.ValueFor(fallback).Long("default")
			root.Flags.String(&root.Config.Ordinary).Long("ordinary")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--explicit", flagCanary, "--ordinary", "ordinary"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid producer premise: status (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("invalid producer premise: status (check 2): inspection.Truncated = true, want false")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid producer premise: status (check 3): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	schema := app.Schema()
	root := schema.Commands[schema.Root]
	for _, expected := range []struct {
		name      string
		kind      cli.ValueProducerKind
		sensitive bool
	}{
		{
			name:      "--explicit",
			kind:      cli.ValueProducerKindFlag,
			sensitive: true,
		},
		{
			name:      "--default",
			kind:      cli.ValueProducerKindStaticDefault,
			sensitive: true,
		},
		{
			name: "--ordinary",
			kind: cli.ValueProducerKindFlag,
		},
	} {
		var destination cli.ValueID
		for _, flagID := range root.Flags {
			flag := schema.Flags[flagID]
			for _, spellingID := range flag.Spellings {
				if schema.FlagSpellings[spellingID].Spelling.Text == expected.name {
					destination = flag.Destination
				}
			}
		}
		value, exists := inspection.Values[destination]
		if destination == 0 {
			t.Fatal("invalid producer identity/count premise for (check 1): destination == 0 = true, want false")
		}
		if !exists {
			t.Fatal("invalid producer identity/count premise for (check 2): exists = false, want true")
		}
		if len(value.Producers) != 1 {
			t.Fatal("invalid producer identity/count premise for (check 3): len(value.Producers) != 1 = true, want false")
		}

		producer := value.Producers[0]
		if producer.Kind != expected.kind {
			t.Fatal("invalid producer premise for (check 1): producer.Kind != expected.kind = true, want false")
		}
		if producer.Outcome != cli.ValueProducerOutcomeContributed {
			t.Fatal("invalid producer premise for (check 2): producer.Outcome != cli.ValueProducerOutcomeContributed = true, want false")
		}
		if producer.Sensitive != expected.sensitive {
			t.Fatal("invalid producer premise for (check 3): producer.Sensitive != expected.sensitive = true, want false")
		}
	}
	command := clitest.RootCommand()
	explicit := command.Flag("--explicit").Value().ProducerAt(0)
	fallback := command.Flag("--default").Value().ProducerAt(0)
	ordinary := command.Flag("--ordinary").Value().ProducerAt(0)
	expectations := []clitest.InspectionExpectation{
		explicit.Sensitive(),
		fallback.Sensitive(),
		explicit.Kind(cli.ValueProducerKindFlag),
		fallback.Kind(cli.ValueProducerKindStaticDefault),
		ordinary.Kind(cli.ValueProducerKindFlag),
	}
	proof.Require(t, expectations...)
}

func TestRetainedValueRelationsUnderTruncation(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second                   int
		Source, Derived, Mode, Conflict string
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
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
			source := root.Values.String(&root.Config.Source)
			compute := func(_ context.Context, _ *config, d cli.Dependencies) (string, error) {
				v, _ := d.Get(source)
				return v, nil
			}
			root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(compute).From(source))
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ResolveWith(mode, cli.Value.KeepLast())
			root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
			root.Flags.String(&root.Config.Conflict).Occurrences(cli.Count.Between(1, 2)).Long("conflict")
		},
	}
	app := clitest.Compile(t, definition)
	args := []string{"--mode", "one", "--mode", "two", "--conflict", "one", "--conflict", "two", "--first", "bad", "--second", "bad"}
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: args,
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated relation premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid truncated relation premise (check 2): i.Truncated = false, want true")
	}

	root := clitest.RootCommand()
	source, derived := root.ValueAt(2), root.ValueAt(3)
	mode, conflict := root.Flag("--mode").Value(), root.Flag("--conflict").Value()
	r := i.Commands[i.CommandOrder[0]]
	if len(r.Values) != 6 {
		t.Fatalf("invalid relation value inventory: %v", r.Values)
	}
	derivedRecord := i.Values[r.Values[3]]
	modeRecord := i.Values[r.Values[4]]
	conflictRecord := i.Values[r.Values[5]]
	if len(derivedRecord.Producers) != 1 {
		t.Fatalf("invalid retained relation inventory (check 1): len(derivedRecord.Producers) = %d, want %d", len(derivedRecord.Producers), 1)
	}
	if len(derivedRecord.Producers[0].BlockedBy) != 1 {
		t.Fatalf("invalid retained relation inventory (check 2): len(derivedRecord.Producers[0].BlockedBy) = %d, want %d", len(derivedRecord.Producers[0].BlockedBy), 1)
	}
	if len(derivedRecord.Producers[0].Dependencies) != 1 {
		t.Fatalf("invalid retained relation inventory (check 3): len(derivedRecord.Producers[0].Dependencies) = %d, want %d", len(derivedRecord.Producers[0].Dependencies), 1)
	}
	if len(modeRecord.Candidates) != 2 {
		t.Fatalf("invalid retained relation inventory (check 4): len(modeRecord.Candidates) = %d, want %d", len(modeRecord.Candidates), 2)
	}
	if len(conflictRecord.Candidates) != 2 {
		t.Fatalf("invalid retained relation inventory (check 5): len(conflictRecord.Candidates) = %d, want %d", len(conflictRecord.Candidates), 2)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	first := mode.CandidateAt(0)
	conflictFirst := conflict.CandidateAt(0)
	producer := derived.ProducerAt(0)
	expectations := []clitest.InspectionExpectation{
		failure,
		producer.BlockedByExactly(clitest.ValueByID(r.Values[2])),
		producer.DependenciesExactly(source),
		first.SuppressedByExactly(clitest.ValueCandidateByID(modeRecord.Candidates[1])),
		conflictFirst.ConflictsWithExactly(clitest.ValueCandidateByID(conflictRecord.Candidates[1])),
	}
	proof.Require(t, expectations...)
}

// A canonical representation is a distinct observation from the presence of a
// candidate. An opaque destination publishes a resolved scalar candidate with
// no representation, so text and token equality are Disproved rather than
// silently empty. A sensitive resolved fact retains a redacted value.
func TestCanonicalMissingCandidateRepresentationAndSensitiveFact(t *testing.T) {
	t.Parallel()
	type opaque struct{ N int }
	type opaqueConfig struct{ Opaque opaque }
	run := func(context.Context, *opaqueConfig) error { return nil }
	definition := cli.Definition[opaqueConfig]{
		Name: "reporting",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[opaqueConfig]) {
			root.Values.Default(root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]()), opaque{
				N: 7,
			})
		},
	}
	opaqueApp := clitest.Compile(t, definition)
	ctx := t.Context()
	opaqueProof := clitest.Inspect(ctx, opaqueApp, cli.InspectionRequest{})
	opaqueInspection, err := opaqueProof.Inspection()
	if err != nil {
		t.Fatal("invalid opaque candidate premise: status (check 1): err is non-nil, want nil")
	}
	if opaqueInspection.Truncated {
		t.Fatal("invalid opaque candidate premise: status (check 2): opaqueInspection.Truncated = true, want false")
	}
	if opaqueInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid opaque candidate premise: status (check 3): opaqueInspection.Status = %v, want %v", opaqueInspection.Status, cli.InspectionStatusReady)
	}

	opaqueValue := clitest.RootCommand().ValueAt(0)
	opaqueCandidate := opaqueValue.CandidateAt(0)
	candidateRecord := opaqueInspection.ValueCandidates[opaqueInspection.Values[opaqueInspection.Commands[opaqueInspection.CommandOrder[0]].Values[0]].Candidates[0]]
	if candidateRecord.Representation != nil {
		t.Fatalf("opaque candidate unexpectedly has a canonical representation: %+v", candidateRecord.Representation)
	}
	opaqueProof.Require(t, opaqueValue.Resolved(), opaqueCandidate.Disposition(cli.ValueCandidateDispositionEffective))

	type factConfig struct{ Base, Fact string }
	const protectedBase = "private-base"
	factDefinitionRun := func(context.Context, *factConfig) error { return nil }
	factDefinition := cli.Definition[factConfig]{
		Name: "reporting",
		Run:  factDefinitionRun,
		Declare: func(root *cli.CommandBuilder[factConfig]) {
			base := root.Values.String(&root.Config.Base)
			root.Flags.ValueFor(base).Long("base")
			resolve := func(_ context.Context, _ *factConfig, dependencies cli.Dependencies) (string, error) {
				value, _ := dependencies.Get(base)
				return "fact:" + value, nil
			}
			root.Facts.Resolve(&root.Config.Fact, resolve).From(base).Sensitive()
		},
	}
	factApp := clitest.Compile(t, factDefinition)
	request := cli.InspectionRequest{
		Args: []string{"--base", protectedBase},
	}
	factProof := clitest.Inspect(ctx, factApp, request)
	fact := clitest.RootCommand().FactAt(0)
	factInspection, err := factProof.Inspection()
	if err != nil {
		t.Fatal("invalid sensitive fact premise: status (check 1): err is non-nil, want nil")
	}
	if factInspection.Truncated {
		t.Fatal("invalid sensitive fact premise: status (check 2): factInspection.Truncated = true, want false")
	}
	if factInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid sensitive fact premise: status (check 3): factInspection.Status = %v, want %v", factInspection.Status, cli.InspectionStatusReady)
	}

	factProof.Require(t, fact.Value().Resolved(), fact.Value().Sensitive(), fact.Value().Redacted())
}

func TestDeclaredAndEffectiveSensitivityUseDifferentAuthorities(t *testing.T) {
	t.Parallel()
	type config struct{ Declared, Spelling, Public string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "sensitivity",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.ValueFor(root.Values.String(&root.Config.Declared).Sensitive()).Long("declared")
			root.Flags.String(&root.Config.Spelling).Long("spelling").Sensitive()
			root.Flags.String(&root.Config.Public).Long("public")
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--declared", "secret-d", "--spelling", "secret-s", "--public", "ordinary"},
	}
	proof := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	raw, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid producer premise (check 1): err is non-nil, want nil")
	}
	if raw.Truncated {
		t.Fatal("invalid producer premise (check 2): raw.Truncated = true, want false")
	}
	if raw.Status != cli.InspectionStatusReady {
		t.Fatalf("invalid producer premise (check 3): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
	}

	// The flag spelling is sensitive, but its destination declaration is not.
	// Effective protection follows the candidate, not just the declaration.
	values := s.Commands[s.CommandOrder[0]].Values
	if len(values) != 3 {
		t.Fatal("invalid sensitivity premise (check 1): len(values) != 3 = true, want false")
	}
	if !s.Values[values[0]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 2): s.Values[values[0]].Sensitive = false, want true")
	}
	if s.Values[values[1]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 3): s.Values[values[1]].Sensitive = true, want false")
	}
	if s.Values[values[2]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 4): s.Values[values[2]].Sensitive = true, want false")
	}
	if !raw.Values[values[0]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 5): raw.Values[values[0]].Sensitive = false, want true")
	}
	if !raw.Values[values[1]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 6): raw.Values[values[1]].Sensitive = false, want true")
	}
	if raw.Values[values[2]].Sensitive {
		t.Fatal("invalid sensitivity premise (check 7): raw.Values[values[2]].Sensitive = true, want false")
	}

	root := clitest.RootCommand()
	declared, spelling, public := root.Flag("--declared").Value(), root.Flag("--spelling").Value(), root.Flag("--public").Value()
	schema.Require(t, declared.DeclaredSensitive())
	reference.Require(t, declared.DeclaredSensitive())
	proof.Require(t, declared.Sensitive(), spelling.Sensitive(), spelling.Redacted(), public.Text("ordinary"))
}

// Sensitivity is a destination and candidate observation policy. A sensitive
// canonical representation is present but structurally redacted, so exact
// equality cannot recover the protected text.
func TestValueSensitivityRedactsObservations(t *testing.T) {
	t.Parallel()
	app := valueSensitiveApplication(t)
	value := clitest.RootCommand().Flag("--secret").Value()
	schema := clitest.Schema(app)
	schema.Require(t, value.DeclaredSensitive())
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--secret", "private-value"},
	}
	proof := clitest.Inspect(ctx, app, request)
	candidate := value.CandidateAt(0)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		value.Resolved(),
		value.Sensitive(),
		value.Redacted(),
		candidate.Sensitive(),
		candidate.InputRedacted(),
		candidate.Redacted(),
	}
	proof.Require(t, inspectionExpectations...)
}

func valueSensitiveApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Secret string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret")
		},
	}
	return clitest.Compile(t, definition)
}
