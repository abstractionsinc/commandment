package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

// Same-tier suppression and conflicting contributions are distinct candidate
// outcomes produced by real resolution policy and real repeated input.
func TestValueCandidateSuppressionAndConflict(t *testing.T) {
	t.Parallel()
	suppression := valueSuppressionInspection(t)
	suppressedValue := clitest.RootCommand().Flag("--mode").Value()
	first, second := suppressedValue.CandidateAt(0), suppressedValue.CandidateAt(1)
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		suppressedValue.Resolved(),
		suppressedValue.Text("second"),
		suppressedValue.CandidatesExactly(first, second),
		suppressedValue.ContributorsExactly(second),
		first.Disposition(cli.ValueCandidateDispositionSuppressed),
		first.Suppression(cli.ValueCandidateSuppressionKeepLast),
		first.SuppressedByExactly(second),
		second.Disposition(cli.ValueCandidateDispositionEffective),
		second.Text("second"),
	}
	suppression.Require(t, inspectionExpectations...)

	conflict := valueConflictInspection(t)
	conflictValue := clitest.RootCommand().Flag("--mode").Value()
	conflictFirst, conflictSecond := conflictValue.CandidateAt(0), conflictValue.CandidateAt(1)
	inspectionExpectations2 := []clitest.InspectionExpectation{
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		conflictValue.Failed(),
		conflictValue.CandidatesExactly(conflictFirst, conflictSecond),
		conflictFirst.Disposition(cli.ValueCandidateDispositionConflicting),
		conflictFirst.ConflictsWithExactly(conflictSecond),
		conflictSecond.Disposition(cli.ValueCandidateDispositionConflicting),
		conflictSecond.ConflictsWithExactly(conflictFirst),
	}
	conflict.Require(t, inspectionExpectations2...)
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

func valueSuppressionInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ResolveWith(mode, cli.Value.KeepLast())
			root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "first", "--mode", "second"},
	}
	return clitest.Inspect(ctx, app, request)
}

func valueConflictInspection(t *testing.T) clitest.InspectionResult {
	t.Helper()
	type configuration struct{ Mode string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode", "first", "--mode", "second"},
	}
	return clitest.Inspect(ctx, app, request)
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
