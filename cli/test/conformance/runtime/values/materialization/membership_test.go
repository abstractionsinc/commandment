package conformance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestValueMembershipDistinguishesInactiveFailedBlockedAndUndeclared(t *testing.T) {
	t.Parallel()
	type config struct {
		Inactive string
		Absent   string
		Empty    string
		Failed   int
		Source   string
		Blocked  string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.String(&root.Config.Inactive)
			root.Flags.String(&root.Config.Absent).Long("absent")
			root.Flags.String(&root.Config.Empty).Long("empty").ValueForms(cli.FlagValueFormAssigned)
			root.Flags.Int(&root.Config.Failed).Long("failed")
			source := root.Values.String(&root.Config.Source)
			root.Values.Derive(&root.Config.Blocked, cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
				value, ok := dependencies.Get(source)
				if !ok {
					return "", errors.New("source unavailable")
				}
				return value, nil
			}).From(source))
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	inactive := root.ValueAt(0)
	absent := root.Flag("--absent").Value()
	empty := root.Flag("--empty").Value()
	failed := root.Flag("--failed").Value()
	source := root.ValueAt(4)
	blocked := root.ValueAt(5)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--empty=", "--failed", "not-an-int"},
	}).Require(t,
		clitest.InspectionRejected(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		inactive.State(cli.ResolutionStateInactive),
		inactive.CandidatesExactly(),
		absent.State(cli.ResolutionStateAbsent),
		absent.CandidatesExactly(),
		empty.Resolved(),
		empty.Text(""),
		empty.CandidatesExactly(empty.CandidateAt(0)),
		failed.Failed(),
		source.State(cli.ResolutionStateInactive),
		blocked.Blocked(),
		blocked.BlockedBy(source),
		root.Flag("--undeclared").DoesNotExist(),
	)
}

func TestDefaultAndDerivedProvenanceAndDemandRemainDistinctUnderExplicitInput(t *testing.T) {
	t.Parallel()
	type config struct{ Name, Derived string }
	derivedCalls := 0
	var executed []config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Default(name, "fallback")
			root.Flags.ValueFor(name).Long("name")
			derived := root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, dependencies cli.Dependencies) (string, error) {
				derivedCalls++
				value, ok := dependencies.Get(name)
				if !ok {
					return "", errors.New("name unavailable")
				}
				return "derived:" + value, nil
			}).From(name))
			root.Rule.Require(derived)
		},
		Run: func(_ context.Context, value *config) error {
			executed = append(executed, *value)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	observe := func(t *testing.T, args []string, wantName, wantDerived string, wantDerivedCalls int) {
		t.Helper()
		inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
		if err != nil || inspection.Status != cli.InspectionStatusReady {
			t.Fatalf("Inspect(%v) status=%v error=%v", args, inspection.Status, err)
		}
		root := inspection.Commands[inspection.Selection.Command.Root]
		if len(root.Values) != 2 {
			t.Fatalf("root values = %v", root.Values)
		}
		name := inspection.Values[root.Values[0]]
		derived := inspection.Values[root.Values[1]]
		if name.Representation == nil || name.Representation.Text != wantName {
			t.Fatalf("name representation = %#v, want %q", name.Representation, wantName)
		}
		if derived.State != cli.ResolutionStateResolved {
			t.Fatalf("derived state = %v, want resolved", derived.State)
		}
		_ = wantDerived
		var defaultCandidates, effectiveCandidates, suppressedCandidates int
		for _, id := range name.Candidates {
			candidate := inspection.ValueCandidates[id]
			if candidate.ProducerIndex >= 0 && candidate.ProducerIndex < len(name.Producers) &&
				name.Producers[candidate.ProducerIndex].Kind == cli.ValueProducerKindStaticDefault {
				defaultCandidates++
			}
			switch candidate.Disposition {
			case cli.ValueCandidateDispositionEffective:
				effectiveCandidates++
			case cli.ValueCandidateDispositionSuppressed:
				suppressedCandidates++
			default:
				// Other dispositions are absent from this fixture's history.
			}
		}
		if defaultCandidates != 1 {
			t.Fatalf("static-default candidates = %d, want 1: %#v", defaultCandidates, name.Candidates)
		}
		if effectiveCandidates != 1 {
			t.Fatalf("effective candidates = %d, want 1: %#v", effectiveCandidates, name.Candidates)
		}
		var defaultProducers, derivedProducers int
		for _, producer := range name.Producers {
			if producer.Kind == cli.ValueProducerKindStaticDefault {
				defaultProducers++
				if producer.Outcome != cli.ValueProducerOutcomeContributed {
					t.Fatalf("static-default producer outcome = %v", producer.Outcome)
				}
			}
		}
		for _, producer := range derived.Producers {
			if producer.Kind == cli.ValueProducerKindDerived {
				derivedProducers++
				if producer.Outcome != cli.ValueProducerOutcomeContributed {
					t.Fatalf("derived producer outcome = %v", producer.Outcome)
				}
			}
		}
		if defaultProducers != 1 || derivedProducers != 1 {
			t.Fatalf("producer kinds: default=%d derived=%d", defaultProducers, derivedProducers)
		}
		if wantName == "explicit" && suppressedCandidates != 1 {
			t.Fatalf("suppressed fallback candidates = %d, want 1: %#v", suppressedCandidates, name.Candidates)
		}
		if wantName == "fallback" && suppressedCandidates != 0 {
			t.Fatalf("fallback default candidates unexpectedly suppressed: %#v", name.Candidates)
		}
		if derivedCalls != wantDerivedCalls {
			t.Fatalf("derived demand calls = %d, want %d", derivedCalls, wantDerivedCalls)
		}
	}
	observe(t, []string{"--name", "explicit"}, "explicit", "derived:explicit", 1)
	observe(t, nil, "fallback", "derived:fallback", 2)
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--name", "explicit"}}); err != nil {
		t.Fatalf("Run(explicit) error = %v", err)
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run(fallback) error = %v", err)
	}
	if len(executed) != 2 ||
		executed[0] != (config{Name: "explicit", Derived: "derived:explicit"}) ||
		executed[1] != (config{Name: "fallback", Derived: "derived:fallback"}) {
		t.Fatalf("typed default/derived execution = %#v", executed)
	}
	if derivedCalls != 4 {
		t.Fatalf("typed execution derived demand = %d, want 4", derivedCalls)
	}
}

func TestDetachedValueRepresentationsRemainStructuralAndFreeOfReplaySyntax(t *testing.T) {
	t.Parallel()
	type opaqueValue struct{ Payload string }
	type config struct {
		Scalar string
		Seq    []string
		Keyed  map[string]string
		Opaque opaqueValue
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Scalar).Long("scalar")
			seq := root.Values.Sequence(&root.Config.Seq, cli.Value.String())
			root.Flags.Sequence(seq).DelimitedBy(",").Long("seq").ValueForms(cli.FlagValueFormAssigned)
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String())
			keyed := root.Values.Keyed(&root.Config.Keyed, language)
			root.Flags.Keyed(keyed).DelimitedBy(",").Long("kv").ValueForms(cli.FlagValueFormAssigned)
			opaque := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaqueValue]())
			root.Values.Default(opaque, opaqueValue{Payload: "arbitrary-application-memory"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{`--scalar=a b"c'd$e;`, `--seq=x y,z"w`, `--kv=k=v,q="r s"`}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v error=%v", inspection.Status, err)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) != 4 {
		t.Fatalf("root values = %v", root.Values)
	}
	scalar := inspection.Values[root.Values[0]]
	if scalar.Representation == nil || scalar.Representation.Kind != cli.ValueRepresentationText ||
		scalar.Representation.Text != `a b"c'd$e;` {
		t.Fatalf("scalar representation = %#v", scalar.Representation)
	}
	if strings.HasPrefix(scalar.Representation.Text, `"`) || strings.HasSuffix(scalar.Representation.Text, `"`) {
		t.Fatalf("scalar text carries shell quoting: %q", scalar.Representation.Text)
	}
	if len(scalar.Representation.Tokens) != 0 {
		t.Fatalf("scalar representation invented tokens: %v", scalar.Representation.Tokens)
	}

	sequence := inspection.Values[root.Values[1]]
	if sequence.Kind != cli.ValueDestinationSequence || sequence.Representation != nil {
		t.Fatalf("sequence representation = %#v, kind=%v", sequence.Representation, sequence.Kind)
	}
	if len(sequence.Elements) != 2 {
		t.Fatalf("sequence elements = %#v", sequence.Elements)
	}
	sequenceTexts := make([]string, 0, len(sequence.Elements))
	for index, element := range sequence.Elements {
		candidate := inspection.ValueCandidates[element.Candidate]
		if element.Index < 0 || element.Index >= len(candidate.Elements) {
			t.Fatalf("sequence element %d has no candidate component: %#v", index, element)
		}
		component := candidate.Elements[element.Index]
		if component.Representation == nil || component.Representation.Kind != cli.ValueRepresentationText {
			t.Fatalf("sequence element %d representation = %#v", index, component.Representation)
		}
		sequenceTexts = append(sequenceTexts, component.Representation.Text)
	}
	if fmt.Sprint(sequenceTexts) != fmt.Sprint([]string{`x y`, `z"w`}) {
		t.Fatalf("sequence detached representation = %v", sequenceTexts)
	}

	keyed := inspection.Values[root.Values[2]]
	if keyed.Kind != cli.ValueDestinationKeyed || keyed.Representation != nil {
		t.Fatalf("keyed representation = %#v, kind=%v", keyed.Representation, keyed.Kind)
	}
	if len(keyed.Entries) != 2 {
		t.Fatalf("keyed entries = %#v", keyed.Entries)
	}
	keyedPairs := make([][2]string, 0, len(keyed.Entries))
	for index, entry := range keyed.Entries {
		candidate := inspection.ValueCandidates[entry.Candidate]
		if entry.Index < 0 || entry.Index >= len(candidate.Entries) {
			t.Fatalf("keyed entry %d has no candidate component: %#v", index, entry)
		}
		component := candidate.Entries[entry.Index]
		if component.Key.Representation == nil || component.Value.Representation == nil {
			t.Fatalf("keyed entry %d components = %#v", index, component)
		}
		keyedPairs = append(keyedPairs, [2]string{component.Key.Representation.Text, component.Value.Representation.Text})
	}
	if fmt.Sprint(keyedPairs) != fmt.Sprint([][2]string{{"k", "v"}, {"q", `"r s"`}}) {
		t.Fatalf("keyed detached representation = %v", keyedPairs)
	}

	opaque := inspection.Values[root.Values[3]]
	if opaque.Kind != cli.ValueDestinationOpaque || opaque.Representation != nil {
		t.Fatalf("opaque representation = %#v, kind=%v", opaque.Representation, opaque.Kind)
	}
	for _, candidateID := range opaque.Candidates {
		candidate := inspection.ValueCandidates[candidateID]
		if candidate.Representation != nil {
			t.Fatalf("opaque candidate exposed arbitrary application memory: %#v", candidate.Representation)
		}
	}

	// Caller mutation of the detached representation does not feed back into a
	// later operation.
	inspection.Values[root.Values[0]].Representation.Text = "mutated"
	inspection.Values[root.Values[1]].Elements[0].Index = 0
	again, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
	if err != nil {
		t.Fatalf("second Inspect() error = %v", err)
	}
	againRoot := again.Commands[again.Selection.Command.Root]
	if again.Values[againRoot.Values[0]].Representation.Text != `a b"c'd$e;` {
		t.Fatalf("later scalar representation = %#v", again.Values[againRoot.Values[0]].Representation)
	}
}

func TestInvocationProducerContributionNamesExactlyOneDestination(t *testing.T) {
	t.Parallel()
	type config struct {
		A string
		B string
		C string
	}
	var executed []config
	var aDestination cli.Destination[config, string]
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			aDestination = root.Values.String(&root.Config.A)
			root.Flags.ValueFor(aDestination).Long("a")
			root.Flags.String(&root.Config.B).Long("b")
			root.Flags.String(&root.Config.C).Long("c")
		},
		Run: func(_ context.Context, value *config) error {
			executed = append(executed, *value)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	defaults := []cli.DefaultProvider{
		cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
			supply.Set(aDestination, "a-default")
			return nil
		}),
	}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Defaults: defaults})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v error=%v", inspection.Status, err)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) != 3 {
		t.Fatalf("root values = %v", root.Values)
	}
	a, b, c := inspection.Values[root.Values[0]], inspection.Values[root.Values[1]], inspection.Values[root.Values[2]]
	if a.Representation == nil || a.Representation.Text != "a-default" {
		t.Fatalf("A representation = %#v", a.Representation)
	}
	if b.State != cli.ResolutionStateAbsent || c.State != cli.ResolutionStateAbsent {
		t.Fatalf("B/C state = %v/%v, want absent (default must not replace the configuration)", b.State, c.State)
	}
	if len(a.Candidates) != 1 {
		t.Fatalf("A candidates = %v, want one contribution", a.Candidates)
	}
	candidate := inspection.ValueCandidates[a.Candidates[0]]
	if candidate.Destination != root.Values[0] {
		t.Fatalf("producer candidate destination = %d, want A %d", candidate.Destination, root.Values[0])
	}
	for _, id := range b.Candidates {
		if inspection.ValueCandidates[id].Destination == root.Values[0] {
			t.Fatalf("A producer also contributed to B candidate %d", id)
		}
	}

	request := cli.RunRequest{
		Args:     []string{"--b", "b-explicit"},
		Defaults: defaults,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := config{A: "a-default", B: "b-explicit"}
	if len(executed) != 1 || executed[0] != want {
		t.Fatalf("typed config = %#v, want %#v (one destination default plus explicit peer)", executed, want)
	}
}

func TestOpaqueValueFamilyOwnsExplicitSnapshotPolicyWithoutReflectiveDeepCopy(t *testing.T) {
	t.Parallel()
	type opaqueValue struct {
		Pointer *int
		Values  []string
	}
	type config struct {
		Opaque opaqueValue
		Items  []string
	}
	number := 7
	callerOpaque := opaqueValue{Pointer: &number, Values: []string{"original"}}
	callerItems := []string{"a"}
	var executed []config
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			opaque := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaqueValue]())
			root.Values.Default(opaque, callerOpaque)
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Values.Default(items, callerItems)
		},
		Run: func(_ context.Context, value *config) error {
			executed = append(executed, *value)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	rootSchema := schema.Commands[schema.Root]
	if len(rootSchema.Values) != 2 {
		t.Fatalf("root values = %v", rootSchema.Values)
	}
	var opaqueSchema cli.ValueSchema
	for _, id := range rootSchema.Values {
		if schema.Values[id].Kind == cli.ValueDestinationOpaque {
			opaqueSchema = schema.Values[id]
		}
	}
	if opaqueSchema.ID == 0 || opaqueSchema.HasType || opaqueSchema.Kind != cli.ValueDestinationOpaque {
		t.Fatalf("opaque schema = %#v", opaqueSchema)
	}
	if !opaqueSchema.HasStaticDefault || opaqueSchema.StaticDefault.HasRepresentation ||
		opaqueSchema.StaticDefault.Scalar != nil || opaqueSchema.StaticDefault.Sequence != nil ||
		opaqueSchema.StaticDefault.Keyed != nil {
		t.Fatalf("opaque static default exposed reflective structure: %#v", opaqueSchema.StaticDefault)
	}

	// Value.Assign[opaqueValue]() is an explicit typed ownership policy. It must
	// not be replaced by reflective deep copying of pointer or slice members.
	number = 9
	callerOpaque.Values[0] = "mutated"
	// The built-in sequence family has its own static snapshot policy.
	callerItems[0] = "mutated-sequence"
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(executed) != 1 {
		t.Fatalf("executed configurations = %d", len(executed))
	}
	if executed[0].Opaque.Pointer == nil || *executed[0].Opaque.Pointer != 9 ||
		len(executed[0].Opaque.Values) != 1 || executed[0].Opaque.Values[0] != "mutated" {
		t.Fatalf("opaque ownership policy reflected a deep copy: %#v", executed[0].Opaque)
	}
	if len(executed[0].Items) != 1 || executed[0].Items[0] != "a" {
		t.Fatalf("sequence family snapshot = %#v, want original", executed[0].Items)
	}
}

func assertNoSensitiveText(t *testing.T, label, text, secret string) {
	t.Helper()
	if strings.Contains(text, secret) {
		t.Fatalf("%s exposed sensitive text %q in %s", label, secret, text)
	}
}

func assertInspectionSafeProjections(t *testing.T, inspection cli.Inspection, secret string) {
	t.Helper()
	for id, value := range inspection.Values {
		if value.Representation != nil {
			assertNoSensitiveText(t, fmt.Sprintf("Inspection.Values[%d].Representation", id), fmt.Sprintf("%#v", *value.Representation), secret)
		}
	}
	for id, candidate := range inspection.ValueCandidates {
		if candidate.Input != nil {
			assertNoSensitiveText(t, fmt.Sprintf("Inspection.ValueCandidates[%d].Input", id), candidate.Input.Text, secret)
		}
		if candidate.Representation != nil {
			assertNoSensitiveText(t, fmt.Sprintf("Inspection.ValueCandidates[%d].Representation", id), fmt.Sprintf("%#v", *candidate.Representation), secret)
		}
		for index, element := range candidate.Elements {
			if element.Representation != nil {
				assertNoSensitiveText(t, fmt.Sprintf("candidate %d element %d", id, index), fmt.Sprintf("%#v", *element.Representation), secret)
			}
		}
		for index, entry := range candidate.Entries {
			if entry.Key.Representation != nil {
				assertNoSensitiveText(t, fmt.Sprintf("candidate %d entry %d key", id, index), fmt.Sprintf("%#v", *entry.Key.Representation), secret)
			}
			if entry.Value.Representation != nil {
				assertNoSensitiveText(t, fmt.Sprintf("candidate %d entry %d value", id, index), fmt.Sprintf("%#v", *entry.Value.Representation), secret)
			}
		}
	}
	for index, diagnostic := range inspection.Diagnostics {
		assertNoSensitiveText(t, fmt.Sprintf("Inspection.Diagnostics[%d]", index), fmt.Sprintf("%#v", diagnostic), secret)
	}
	for index, notice := range inspection.Notices {
		assertNoSensitiveText(t, fmt.Sprintf("Inspection.Notices[%d]", index), fmt.Sprintf("%#v", notice), secret)
	}
}

func TestSensitiveValueRemainsRedactedAcrossResolutionDiagnosticsCompletionsAndNotices(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Tag, Violate string }
	var delivered []cli.Notice
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
			violate := root.Values.String(&root.Config.Violate)
			root.Rule.Check("sensitive-check", func(_ context.Context, config *config, _ cli.Dependencies) (bool, error) {
				return config.Violate != "yes", nil
			}).Subject(secret).DependsOn(violate.OptionalDependency())
			root.Flags.ValueFor(violate).Long("violate")
			root.Advisory.Always(cli.Advisory{
				Code:     "sensitive-subject",
				Severity: cli.NoticeSeverityWarning,
				Message:  "sensitive subject",
			}).Subject(secret)
			tag := root.Values.String(&root.Config.Tag)
			tagFlag := root.Flags.ValueFor(tag)
			tagFlag.Long("tag")
			tagFlag.CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(secret)
				if !ok || state.State() != cli.ResolutionStateResolved {
					return cli.CompletionContribution{}, nil
				}
				return cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{Value: "classified", Sensitive: true}},
					Messages:   []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "classified", Sensitive: true}},
				}, nil
			}).From(secret)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	inspection, _ := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--secret", "classified", "--violate", "yes"}})
	if inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("Inspect() status=%v, want rejected Rule violation with preserved partial artifact", inspection.Status)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) != 3 {
		t.Fatalf("root values = %v", root.Values)
	}
	secretValue := inspection.Values[root.Values[0]]
	if !secretValue.Sensitive || secretValue.Representation == nil || !secretValue.Representation.Redacted ||
		secretValue.Representation.Text != "" || len(secretValue.Representation.Tokens) != 0 {
		t.Fatalf("sensitive value representation = %#v", secretValue)
	}
	for _, candidateID := range secretValue.Candidates {
		candidate := inspection.ValueCandidates[candidateID]
		if candidate.Input != nil && (!candidate.Input.Redacted || candidate.Input.Text != "") {
			t.Fatalf("sensitive candidate input = %#v", candidate.Input)
		}
		if candidate.Representation != nil && (!candidate.Representation.Redacted || candidate.Representation.Text != "") {
			t.Fatalf("sensitive candidate representation = %#v", candidate.Representation)
		}
	}
	if len(inspection.Diagnostics) == 0 {
		t.Fatal("sensitive Rule.Equal produced no diagnostic")
	}
	var ruleDiagnostic cli.Diagnostic
	for _, diagnostic := range inspection.Diagnostics {
		if diagnostic.Rule != nil && diagnostic.Rule.RuleKind == cli.RuleCustom {
			ruleDiagnostic = diagnostic
		}
	}
	if ruleDiagnostic.Rule == nil || ruleDiagnostic.Rule.RuleID == 0 ||
		len(ruleDiagnostic.Rule.Subjects) != 1 || ruleDiagnostic.Rule.Subjects[0] != secretValue.ID {
		t.Fatalf("sensitive Rule diagnostic = %#v", ruleDiagnostic)
	}
	assertInspectionSafeProjections(t, inspection, "classified")

	noticeInspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--secret", "classified"}})
	if err != nil || noticeInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Notice Inspect() status=%v error=%v", noticeInspection.Status, err)
	}
	if len(noticeInspection.Notices) != 1 || len(noticeInspection.Notices[0].AdvisorySubjects) != 1 {
		t.Fatalf("inspection notices = %#v", noticeInspection.Notices)
	}
	subjectState := noticeInspection.Notices[0].AdvisorySubjects[0].State
	if !subjectState.Sensitive() {
		t.Fatal("Advisory subject state lost sensitivity")
	}
	subjectRepresentation, ok := subjectState.Representation()
	if !ok || !subjectRepresentation.Redacted || subjectRepresentation.Text != "" || len(subjectRepresentation.Tokens) != 0 {
		t.Fatalf("Advisory subject representation = %#v", subjectRepresentation)
	}
	assertInspectionSafeProjections(t, noticeInspection, "classified")

	completionRequest := cli.CompletionRequest{
		Args:   []string{"--secret", "classified", "--tag", ""},
		Cursor: cli.CompletionCursor{Argument: 3},
	}
	completion, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	var sensitiveItem bool
	for _, item := range completion.Items {
		if item.Sensitive {
			sensitiveItem = true
			if item.Value != "" || item.DisplayText != "" || item.Description != "" || item.Detail != "" ||
				len(item.Replacement) != 0 || len(item.SearchTerms) != 0 || item.SortText != "" ||
				len(item.CommitCharacters) != 0 {
				t.Fatalf("sensitive completion item retained text: %#v", item)
			}
		}
	}
	for _, message := range completion.Messages {
		if message.Sensitive && message.Text != "" {
			t.Fatalf("sensitive completion message retained text: %#v", message)
		}
	}
	if !sensitiveItem {
		t.Fatalf("completion did not project the sensitive candidate: items=%#v", completion.Items)
	}
	assertNoSensitiveText(t, "Completion", fmt.Sprintf("%#v", completion), "classified")

	runRequest := cli.RunRequest{
		Args: []string{"--secret", "classified"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, notice)
			return nil
		},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(delivered) != 1 || len(delivered[0].AdvisorySubjects) != 1 {
		t.Fatalf("delivered notices = %#v", delivered)
	}
	deliveredRepresentation, ok := delivered[0].AdvisorySubjects[0].State.Representation()
	if !ok || !deliveredRepresentation.Redacted || deliveredRepresentation.Text != "" {
		t.Fatalf("delivered Advisory subject representation = %#v", deliveredRepresentation)
	}
	assertNoSensitiveText(t, "delivered Notice", fmt.Sprintf("%#v", delivered[0]), "classified")
}
