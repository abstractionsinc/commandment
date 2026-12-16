package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A diagnostic limit does not invalidate a published domain use or a closed catalog.
func TestObservedDomainCollectionPreservesDestinationAuthority(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode          string
		First, Second int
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
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("one", "typed-one") })
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
			root.Flags.Int(&root.Config.First).Long("first")
			root.Flags.Int(&root.Config.Second).Long("second")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--mode", "one", "--first", "bad", "--second", "bad"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated domain premise: error (check 1): err is nil, want non-nil")
	}
	if !inspection.Truncated {
		t.Fatal("invalid truncated domain premise: error (check 2): inspection.Truncated = false, want true")
	}
	if len(inspection.Diagnostics) != 1 {
		t.Fatalf("invalid truncated domain premise: error (check 3): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("invalid truncated domain premise: error (check 4): len(inspection.ValueDomains) != 1 = true, want false")
	}

	schema := app.Schema()
	values := schema.Commands[schema.Root].Values
	if len(values) != 3 {
		t.Fatal("unexpected domain identity or uses (check 1): len(values) != 3 = true, want false")
	}
	if len(inspection.ValueDomains[0].Uses) != 1 {
		t.Fatal("unexpected domain identity or uses (check 2): len(inspection.ValueDomains[0].Uses) != 1 = true, want false")
	}
	if inspection.ValueDomains[0].Uses[0].Destination != values[0] {
		t.Fatal("unexpected domain identity or uses (check 3): inspection.ValueDomains[0].Uses[0].Destination != values[0] = true, want false")
	}
	if inspection.ValueDomains[0].Uses[0].Kind != cli.ValueDomainUseDestination {
		t.Fatalf("unexpected domain identity or uses (check 4): inspection.ValueDomains[0].Uses[0].Kind = %v, want %v", inspection.ValueDomains[0].Uses[0].Kind, cli.ValueDomainUseDestination)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	root := clitest.RootCommand()
	named := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	direct := clitest.ValueByID(values[0]).Domain(cli.ValueDomainUseDestination)
	expectations := []clitest.InspectionExpectation{
		failure,
		named.Exists(),
		clitest.InspectionObservedValueDomainsExactly(named),
		clitest.InspectionObservedValueDomainsExactly(direct),
	}
	proof.Require(t, expectations...)
}

func TestExpectedDomainDependencyAuthority(t *testing.T) {
	t.Parallel()
	type config struct{ Region, Mode string }
	cause := errors.New("provider independent failure")
	for _, fail := range []bool{false, true} {
		run := func(context.Context, *config) error { return nil }
		definition := cli.Definition[config]{
			Name: "tool",
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Run: run,
			Declare: func(b *cli.CommandBuilder[config]) {
				region := b.Values.String(&b.Config.Region)
				b.Values.Default(region, "region")
				domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
					d.Value("one", "one")
					return nil
				}, region)
				mode := b.Values.Value(&b.Config.Mode, domain)
				b.Flags.ValueFor(mode).Long("mode")
				provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
					if fail {
						return cause
					}
					return nil
				}
				b.Subcommands.CommandsFrom(provideCommands)
			},
		}
		app := clitest.Compile(t, definition)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--mode", "one"},
		}
		proof := clitest.Inspect(ctx, app, request)
		raw, err := proof.Inspection()
		root := raw.Commands[raw.CommandOrder[0]]
		if raw.Truncated {
			t.Fatal("invalid fixture (check 1): raw.Truncated = true, want false")
		}
		if len(raw.ValueDomains) != 1 {
			t.Fatal("invalid fixture (check 2): len(raw.ValueDomains) != 1 = true, want false")
		}
		if len(raw.ValueDomains[0].Dependencies) != 1 {
			t.Fatal("invalid fixture (check 3): len(raw.ValueDomains[0].Dependencies) != 1 = true, want false")
		}
		if len(root.Values) < 2 {
			t.Fatal("invalid fixture (check 4): len(root.Values) < 2 = true, want false")
		}

		loc := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
		expected := clitest.RootCommand().ValueAt(0)
		if fail {
			if !errors.Is(err, cause) {
				t.Fatal("incomplete namespace premise failed (check 1): !errors.Is(err, cause) = true, want false")
			}
			if root.NamespaceCompleteness != cli.CommandNamespaceIncomplete {
				t.Fatal("incomplete namespace premise failed (check 2): root.NamespaceCompleteness != cli.CommandNamespaceIncomplete = true, want false")
			}

			f := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())
			proof.Require(t, f, loc.DependenciesExactly(expected))
			continue
		}
		if err != nil {
			t.Fatal("complete premise failed (check 1): err is non-nil, want nil")
		}
		if raw.Status != cli.InspectionStatusReady {
			t.Fatalf("complete premise failed (check 2): raw.Status = %v, want %v", raw.Status, cli.InspectionStatusReady)
		}
		if root.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("complete premise failed (check 3): root.NamespaceCompleteness != cli.CommandNamespaceComplete = true, want false")
		}

		proof.Require(t, loc.DependenciesExactly(expected))
	}
}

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

// The public observed-domain slice is ordered. A shared domain has two distinct
// destination uses, rather than two fabricated independent observations.
func TestInspectionValueDomainSelectionOrderAndRelations(t *testing.T) {
	t.Parallel()
	type config struct {
		First  string
		Second string
		Third  string
	}
	build := func(runnable, helpDisabled bool) (cli.Application, *[2]int) {
		calls := new([2]int)
		definition := cli.Definition[config]{
			Name: "alienctl",
			Help: cli.HelpConfig{
				Disabled: helpDisabled,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				provideFirst := func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					calls[0]++
					builder.Value("one", "one")
					return nil
				}
				provideSecond := func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					calls[1]++
					builder.Value("two", "two")
					return nil
				}
				firstDomain := root.Values.Domain(provideFirst)
				secondDomain := root.Values.Domain(provideSecond)
				first := root.Values.Value(&root.Config.First, firstDomain)
				second := root.Values.Value(&root.Config.Second, secondDomain)
				third := root.Values.Value(&root.Config.Third, firstDomain)
				root.Flags.ValueFor(first).Long("first")
				root.Flags.ValueFor(second).Long("second")
				root.Flags.ValueFor(third).Long("third")
			},
		}
		if runnable {
			definition.Run = func(context.Context, *config) error { return nil }
		}
		observedApp := clitest.Compile(t, definition)
		return observedApp, calls
	}
	app, calls := build(true, false)
	request := cli.InspectionRequest{
		Args: []string{"--first", "one", "--second", "two", "--third", "one"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("produced domain observation (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("produced domain observation (check 2): inspection.Truncated = true, want false")
	}
	if len(inspection.ValueDomains) != 2 {
		t.Fatal("produced domain observation (check 3): len(inspection.ValueDomains) != 2 = true, want false")
	}

	first := clitest.RootCommand().Flag("--first").Value().Domain(cli.ValueDomainUseDestination)
	second := clitest.RootCommand().Flag("--second").Value().Domain(cli.ValueDomainUseDestination)
	third := clitest.RootCommand().Flag("--third").Value().Domain(cli.ValueDomainUseDestination)
	expectations := []clitest.InspectionExpectation{
		clitest.InvocationAction(cli.InvocationActionRun).Selected(),
		clitest.DiagnosticsExactly(),
		first.Outcome(cli.ValueDomainOutcomeReady),
		second.Outcome(cli.ValueDomainOutcomeReady),
		third.Outcome(cli.ValueDomainOutcomeReady),
		first.UsesExactly(first, third), second.UsesExactly(second),
		clitest.InspectionObservedValueDomainsExactly(first, second),
	}
	proof.Require(t, expectations...)
	if len(inspection.ValueDomains[0].Uses) != 2 {
		t.Fatal("produced domain use counts (check 1): len(inspection.ValueDomains[0].Uses) != 2 = true, want false")
	}
	if len(inspection.ValueDomains[1].Uses) != 1 {
		t.Fatal("produced domain use counts (check 2): len(inspection.ValueDomains[1].Uses) != 1 = true, want false")
	}

	if *calls != [2]int{1, 1} {
		t.Fatalf("invalid runnable domain premise: calls=%v", *calls)
	}
	structural, structuralCalls := build(false, false)
	structuralProof := clitest.Inspect(ctx, structural, request)
	structuralInspection, err := structuralProof.Inspection()
	if err != nil {
		t.Fatal("invalid structural Help premise (check 1): err is non-nil, want nil")
	}
	if structuralInspection.Truncated {
		t.Fatal("invalid structural Help premise (check 2): structuralInspection.Truncated = true, want false")
	}
	if len(structuralInspection.ValueDomains) != 2 {
		t.Fatal("invalid structural Help premise (check 3): len(structuralInspection.ValueDomains) != 2 = true, want false")
	}
	if *structuralCalls != [2]int{0, 0} {
		t.Fatal("invalid structural Help premise (check 4): *structuralCalls != [2]int{0, 0} = true, want false")
	}

	structuralProofExpectations := []clitest.InspectionExpectation{
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		first.Outcome(cli.ValueDomainOutcomeNotNeeded),
		second.Outcome(cli.ValueDomainOutcomeNotNeeded),
		third.Outcome(cli.ValueDomainOutcomeNotNeeded),
		first.UsesExactly(first, third),
		second.UsesExactly(second),
		clitest.InspectionObservedValueDomainsExactly(first, second),
	}
	structuralProof.Require(t, structuralProofExpectations...)
	// Explicitly disabling automatic Help also permits ordinary analysis of a
	// non-runnable command. Keep this distinct from the runnable fixture.
	disabled, disabledCalls := build(false, true)
	disabledProof := clitest.Inspect(ctx, disabled, request)
	disabledInspection, err := disabledProof.Inspection()
	if err != nil {
		t.Fatal("invalid Help-disabled premise (check 1): err is non-nil, want nil")
	}
	if disabledInspection.Truncated {
		t.Fatal("invalid Help-disabled premise (check 2): disabledInspection.Truncated = true, want false")
	}
	if len(disabledInspection.ValueDomains) != 2 {
		t.Fatal("invalid Help-disabled premise (check 3): len(disabledInspection.ValueDomains) != 2 = true, want false")
	}
	if *disabledCalls != [2]int{1, 1} {
		t.Fatal("invalid Help-disabled premise (check 4): *disabledCalls != [2]int{1, 1} = true, want false")
	}

	disabledProof.Require(t, expectations[1:]...)
}

// Schema and Reference are complete static projections; Inspection has an
// independently bounded observed universe. Verify these claims through the
// produced artifacts and the public expectation/reporting boundary.
func TestValueDomainCompletenessRemainsArtifactScoped(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("ready", "ready")
				return nil
			})
			value := root.Values.Value(&root.Config.Value, domain)
			root.Flags.ValueFor(value).Long("value")
		},
	}
	app := clitest.Compile(t, definition)
	missing := clitest.ValueByID(cli.ValueID(900000)).Domain(cli.ValueDomainUseDestination)
	missingEntry := clitest.ValueDomainEntryByID(cli.ValueDomainEntryID(900001))
	schema := clitest.Schema(app)
	schema.Require(t, missing.DoesNotExist(), missingEntry.DoesNotExist())
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, missing.DoesNotExist(), missingEntry.DoesNotExist())
	request := cli.InspectionRequest{
		Args: []string{"--value", "ready"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("complete public inspection = truncated (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("complete public inspection = truncated (check 2): inspection.Truncated = true, want false")
	}

	proof.Require(t, missing.DoesNotExist(), missingEntry.DoesNotExist())

	type incompleteConfig struct{ A, B bool }
	incompleteDefinition := cli.Definition[incompleteConfig]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[incompleteConfig]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
		},
	}
	incompleteApp := clitest.Compile(t, incompleteDefinition)
	limited := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	truncatedProof := clitest.Inspect(ctx, incompleteApp, limited)
	truncated, err := truncatedProof.Inspection()
	if err == nil {
		t.Fatal("expected producer-truncated inspection: truncated (check 1): err is nil, want non-nil")
	}
	if !truncated.Truncated {
		t.Fatal("expected producer-truncated inspection: truncated (check 2): truncated.Truncated = false, want true")
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	if _, exists := truncated.Values[cli.ValueID(900000)]; exists {
		t.Fatal("foreign destination is present in static catalog")
	}
	for _, domain := range truncated.ValueDomains {
		for _, use := range domain.Uses {
			if use.Destination == cli.ValueID(900000) {
				t.Fatal("foreign destination owns a published domain use")
			}
		}
	}
	truncatedProof.Require(t, failure, missing.DoesNotExist())
}

// Domain publication belongs to the declared destination identity, not to
// successful value resolution. A provider failure retains the relationship
// even though the runtime value has not been evaluated.
func TestFailedDomainRetainsDestinationIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Mode, Other string }
	cause := errors.New("domain provider failed")
	var calls int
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
			domain := root.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				calls++
				return cause
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Other).Long("other")
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	ids := schema.Commands[schema.Root].Values
	if len(ids) != 2 || ids[0] == 0 || ids[1] == 0 || ids[0] == ids[1] {
		t.Fatalf("invalid declared destinations: %v", ids)
	}
	request := cli.InspectionRequest{
		Args: []string{"--mode", "one"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if !errors.Is(err, cause) {
		t.Fatal("invalid failed domain premise: calls (check 1): !errors.Is(err, cause) = true, want false")
	}
	if calls != 1 {
		t.Fatalf("invalid failed domain premise: calls (check 2): calls = %v, want %v", calls, 1)
	}
	if inspection.Truncated {
		t.Fatal("invalid failed domain premise: calls (check 3): inspection.Truncated = true, want false")
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("invalid failed domain premise: calls (check 4): len(inspection.ValueDomains) != 1 = true, want false")
	}

	domain := inspection.ValueDomains[0]
	value, present := inspection.Values[ids[0]]
	if !present {
		t.Fatal("invalid retained identity premise: present (check 1): present = false, want true")
	}
	if value.ID != ids[0] {
		t.Fatal("invalid retained identity premise: present (check 2): value.ID != ids[0] = true, want false")
	}
	if value.State != cli.ResolutionStateUnknown {
		t.Fatal("invalid retained identity premise: present (check 3): value.State != cli.ResolutionStateUnknown = true, want false")
	}
	if domain.Outcome != cli.ValueDomainOutcomeFailed {
		t.Fatal("invalid retained identity premise: present (check 4): domain.Outcome != cli.ValueDomainOutcomeFailed = true, want false")
	}
	if len(domain.Uses) != 1 {
		t.Fatalf("invalid retained identity premise: present (check 5): len(domain.Uses) = %d, want %d", len(domain.Uses), 1)
	}
	if domain.Uses[0] != (cli.ValueDomainUse{
		Destination: ids[0],
		Kind:        cli.ValueDomainUseDestination,
	}) {
		t.Fatal("invalid retained identity premise: present (check 6): domain.Uses[0] != (cli.ValueDomainUse{   Destination: ids[0],   Kind:        cli.ValueDomainUseDestination,  }) = true, want false")
	}

	root := clitest.RootCommand()
	direct := clitest.ValueByID(ids[0]).Domain(cli.ValueDomainUseDestination)
	indexed := root.ValueAt(0).Domain(cli.ValueDomainUseDestination)
	named := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	foreign := root.ValueAt(1).Domain(cli.ValueDomainUseDestination)
	failure := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure).Present())
	expectations := []clitest.InspectionExpectation{
		failure,
		root.ValueAt(0).Observed(),
		root.ValueAt(0).StateIfObserved(cli.ResolutionStateUnknown),
		direct.Outcome(cli.ValueDomainOutcomeFailed),
		indexed.Outcome(cli.ValueDomainOutcomeFailed),
		named.UsesExactly(direct),
		indexed.UsesExactly(named),
		foreign.DoesNotExist(),
	}
	proof.Require(t, expectations...)
}

// Invocation-scoped domains publish their materialization outcome and accepted
// entries in authoritative order; a non-ready domain commits no entries.
func TestValueDynamicDomainOutcomesAndIndexes(t *testing.T) {
	t.Parallel()
	ready := valueDynamicDomainInspection(t)
	domain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	inspection, err := ready.Inspection()
	if err != nil {
		t.Fatal("produced domain observation (check 1): err is non-nil, want nil")
	}
	if inspection.Truncated {
		t.Fatal("produced domain observation (check 2): inspection.Truncated = true, want false")
	}
	if len(inspection.ValueDomains) != 1 {
		t.Fatal("produced domain observation (check 3): len(inspection.ValueDomains) != 1 = true, want false")
	}

	entries := inspection.ValueDomains[0].Entries
	if len(entries) != 2 {
		t.Fatalf("dynamic domain entries = %v, want two committed entries", entries)
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.InspectionObservedValueDomainsExactly(domain),
		domain.Outcome(cli.ValueDomainOutcomeReady),
		domain.InvocationScoped(),
		domain.EntriesExactly(domain.Entry("first"), domain.Entry("second")),
		domain.EntryAt(0).Exists(),
		domain.EntryAt(0).Kind(cli.ValueDomainEntryCanonical),
		domain.EntryAt(1).Exists(),
		domain.Entry("second").Exists(),
		clitest.ValueDomainEntryByID(entries[1]).Exists(),
		clitest.InspectionObservedValueDomainEntriesExactly(domain.EntryAt(0), domain.EntryAt(1)),
	}
	ready.Require(t, inspectionExpectations...)

	failedDomain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	failed := valueFailedDomainInspection(t)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticValueDomainProvisionFailure).Present()),
		clitest.InspectionObservedValueDomainsExactly(failedDomain),
		failedDomain.Outcome(cli.ValueDomainOutcomeFailed),
		failedDomain.InvocationScoped(),
		failedDomain.EntriesExactly(),
		clitest.InspectionObservedValueDomainEntriesExactly(),
	}
	failed.Require(t, inspectionExpectations2...)

	blockedDomain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	blocked := valueBlockedDomainInspection(t)
	inspectionExpectations3 := []clitest.InspectionExpectation{
		clitest.DiagnosticsExactly(),
		clitest.InspectionObservedValueDomainsExactly(blockedDomain),
		blockedDomain.Outcome(cli.ValueDomainOutcomeBlocked),
		blockedDomain.EntriesExactly(),
	}
	blocked.Require(t, inspectionExpectations3...)
}

func valueDynamicDomainInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := root.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
				builder.Value("first", "first")
				builder.Value("second", "second")
				return nil
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "first"},
	}
	return clitest.Inspect(ctx, app, request)
}

func valueFailedDomainInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := root.Values.Domain(func(context.Context, *configuration, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				return errors.New("domain unavailable")
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "missing"},
	}
	return clitest.Inspect(ctx, app, request)
}

func valueBlockedDomainInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Region, Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			region := root.Facts.Require(&root.Config.Region)
			domain := root.Values.Domain(func(context.Context, *configuration, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
				return nil
			}, region)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.ValueFor(mode).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "missing"},
	}
	return clitest.Inspect(ctx, app, request)
}

// A candidate must retain the match identity established by the value domain.
// The names intentionally differ from the application-owned typed values.
func TestCandidateDomainEntryIdentity(t *testing.T) {
	t.Parallel()
	for _, dynamic := range []bool{false, true} {
		name := "static"
		if dynamic {
			name = "dynamic"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type configuration struct {
				Scalar   string
				Sequence []string
				Keyed    map[string]string
			}
			var calls int
			declareDomain := func(b *cli.ValueDomainBuilder[string]) {
				b.Value("one", "typed-one")
				b.Value("two", "typed-two")
			}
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
					var domain cli.ValueDomain[string]
					if dynamic {
						domain = root.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
							calls++
							declareDomain(b)
							return nil
						})
					} else {
						domain = cli.Value.Domain(cli.Value.Assign[string](), declareDomain)
					}
					root.Flags.ValueFor(root.Values.Value(&root.Config.Scalar, domain)).Long("scalar")
					root.Flags.Sequence(root.Values.Sequence(&root.Config.Sequence, domain)).Long("seq")
					root.Flags.Keyed(root.Values.Keyed(&root.Config.Keyed, cli.Value.Keyed(domain, domain))).Long("map")
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"--scalar", "one", "--seq", "two", "--map", "one=two"},
			}
			ctx := t.Context()
			proof := clitest.Inspect(ctx, app, request)
			inspection, err := proof.Inspection()
			if err != nil {
				t.Fatal("invalid domain fixture: status (check 1): err is non-nil, want nil")
			}
			if inspection.Status != cli.InspectionStatusReady {
				t.Fatalf("invalid domain fixture: status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
			}
			if inspection.Truncated {
				t.Fatal("invalid domain fixture: status (check 3): inspection.Truncated = true, want false")
			}

			if (dynamic && calls != 1) || (!dynamic && calls != 0) {
				t.Fatalf("domain demand count = %d", calls)
			}
			schema := app.Schema()
			root := clitest.RootCommand()
			var one, two cli.ValueDomainEntryID
			for id, entry := range inspection.ValueDomainEntries {
				switch entry.Name {
				case "one":
					one = id
				case "two":
					two = id
				}
			}
			if one == 0 || two == 0 || one == two || len(inspection.ValueDomains) != 1 || inspection.ValueDomains[0].Outcome != cli.ValueDomainOutcomeReady {
				t.Fatal("invalid domain catalog premise")
			}
			check := func(label string, actual, expected cli.ValueDomainEntryID, representation *cli.ValueRepresentation, text string) {
				t.Helper()
				if representation == nil || representation.Redacted {
					t.Fatal("verification premise: representation == nil || representation.Redacted = true, want false")
				}
				if representation.Text != text {
					t.Fatal("verification premise: representation.Text != text = true, want false")
				}

				if actual != expected {
					t.Errorf("%s: exact domain entry = %d, want %d", label, actual, expected)
				}
			}
			for _, flagID := range schema.Commands[schema.Root].Flags {
				flag := schema.Flags[flagID]
				name := schema.FlagSpellings[flag.Spellings[0]].Spelling.Text
				value := inspection.Values[flag.Destination]
				if len(value.Contributors) != 1 {
					t.Fatalf("%s: invalid contributor premise", name)
				}
				candidate, exists := inspection.ValueCandidates[value.Contributors[0]]
				if !exists || candidate.Disposition != cli.ValueCandidateDispositionEffective {
					t.Fatalf("%s: invalid candidate premise", name)
				}
				switch name {
				case "--scalar":
					check(name, candidate.DomainEntry, one, candidate.Representation, "one")
				case "--seq":
					if len(candidate.Elements) != 1 {
						t.Fatal("invalid sequence premise")
					}
					c := candidate.Elements[0]
					check(name, c.DomainEntry, two, c.Representation, "two")
				case "--map":
					if len(candidate.Entries) != 1 {
						t.Fatal("invalid keyed premise")
					}
					c := candidate.Entries[0]
					check(name+" key", c.Key.DomainEntry, one, c.Key.Representation, "one")
					check(name+" value", c.Value.DomainEntry, two, c.Value.Representation, "two")
				default:
					t.Fatalf("unexpected flag %q", name)
				}
			}
			scalar := root.Flag("--scalar").Value()
			sequence := root.Flag("--seq").Value()
			keyed := root.Flag("--map").Value()
			candidate := scalar.ContributorAt(0)
			element := sequence.ContributorAt(0).ElementAt(0)
			key := keyed.ContributorAt(0).EntryAt(0).Key()
			value := keyed.ContributorAt(0).EntryAt(0).Value()
			inspectionExpectations := []clitest.InspectionExpectation{
				candidate.DomainEntry(clitest.ValueDomainEntryByID(one)),
				element.DomainEntry(clitest.ValueDomainEntryByID(two)),
				key.DomainEntry(clitest.ValueDomainEntryByID(one)),
				value.DomainEntry(clitest.ValueDomainEntryByID(two)),
				candidate.DomainEntry(scalar.Domain(cli.ValueDomainUseDestination).Entry("one")),
				element.DomainEntry(sequence.Domain(cli.ValueDomainUseSequenceElement).Entry("two")),
			}
			proof.Require(t, inspectionExpectations...)
		})
	}
}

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
