package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
