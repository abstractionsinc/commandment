package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func inspectionMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

func inspectionOnlyInspectionCandidate(t *testing.T, inspection cli.Inspection) cli.ValueCandidateInspection {
	t.Helper()
	if len(inspection.ValueCandidates) != 1 {
		t.Fatalf("Inspection.ValueCandidates = %#v, want exactly one candidate", inspection.ValueCandidates)
	}
	for _, candidate := range inspection.ValueCandidates {
		return candidate
	}
	panic("unreachable")
}

func TestInspectionCandidateIDsAreResultLocal(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) { root.Flags.String(&root.Config.Name).Long("name") },
	}
	app := inspectionMustCompilePublic(t, definition)

	inspect := func(value string) cli.Inspection {
		t.Helper()
		request := cli.InspectionRequest{
			Args: []string{"--name", value},
		}
		result, err := app.Inspect(t.Context(), request)
		if err != nil {
			t.Fatalf("Inspect(%q): %v", value, err)
		}
		if result.Status != cli.InspectionStatusReady {
			t.Fatalf("Inspect(%q).Status = %v, want Ready", value, result.Status)
		}
		return result
	}

	first := inspect("alpha")
	second := inspect("beta")
	firstCandidate := inspectionOnlyInspectionCandidate(t, first)
	secondCandidate := inspectionOnlyInspectionCandidate(t, second)
	if firstCandidate.ID != cli.ValueCandidateID(1) || secondCandidate.ID != cli.ValueCandidateID(1) {
		t.Fatalf("candidate IDs = first %v second %v, want result-local ID 1 in both artifacts", firstCandidate.ID, secondCandidate.ID)
	}
	if firstCandidate.Input == nil || secondCandidate.Input == nil || firstCandidate.Input.Text != "alpha" || secondCandidate.Input.Text != "beta" {
		t.Fatalf("candidate observations crossed result boundary: first=%#v second=%#v", firstCandidate, secondCandidate)
	}
	static := app.Schema()
	for _, artifact := range []struct {
		name   string
		result cli.Inspection
		want   string
	}{
		{"alpha", first, "alpha"}, {"beta", second, "beta"},
	} {
		candidate := inspectionOnlyInspectionCandidate(t, artifact.result)
		bound, exists := artifact.result.ValueCandidates[candidate.ID]
		if !exists || bound.Input == nil || bound.Input.Text != artifact.want {
			t.Errorf("%s local candidate lookup[%d] = %#v, exists=%v", artifact.name, candidate.ID, bound, exists)
		}
		if len(artifact.result.CommandOrder) == 0 || artifact.result.CommandOrder[0] != static.Root {
			t.Errorf("%s static CommandID root order = %v, want %d", artifact.name, artifact.result.CommandOrder, static.Root)
		}
	}
	if first.ValueCandidates[firstCandidate.ID].Input.Text != "alpha" {
		t.Fatal("a second inspection changed the first result's candidate snapshot")
	}
}

func TestStructuralConditionDependencyFailurePreservesCause(t *testing.T) {
	t.Parallel()

	type config struct {
		Gate string
		Mode string
	}
	cause := errors.New("condition dependency failure")
	gateLanguage := cli.ValueCodec[string]{
		Name: "gate",
		Parse: func(text string) (string, error) {
			if text == "boom" {
				return "", cause
			}
			return text, nil
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}

	t.Run("availability", func(t *testing.T) {
		t.Parallel()

		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.Value(&root.Config.Gate, gateLanguage)
				root.Flags.ValueFor(gate).Long("gate")
				mode := root.Flags.String(&root.Config.Mode)
				mode.Long("mode")
				mode.AvailableWhen(root.When.Equal(gate, "on"))
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)

		args := []string{"--gate", "boom", "--mode", "value"}
		runRequest := cli.RunRequest{
			Args: args,
		}
		if err := app.Run(t.Context(), runRequest); !errors.Is(err, cause) {
			t.Fatalf("Run() error = %v, want condition dependency cause", err)
		}
		inspectionRequest := cli.InspectionRequest{
			Args: args,
		}
		if _, err := app.Inspect(t.Context(), inspectionRequest); !errors.Is(err, cause) {
			t.Fatalf("Inspect() error = %v, want condition dependency cause", err)
		}
	})

	t.Run("conditional default", func(t *testing.T) {
		t.Parallel()

		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				gate := root.Values.Value(&root.Config.Gate, gateLanguage)
				root.Flags.ValueFor(gate).Long("gate")
				child := cli.Command[struct{}]{
					Name: "child",
				}
				root.Subcommands.Command(child).DefaultWhen(root.When.Equal(gate, "on"))
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)

		args := []string{"--gate", "boom"}
		runRequest := cli.RunRequest{
			Args: args,
		}
		if err := app.Run(t.Context(), runRequest); !errors.Is(err, cause) {
			t.Fatalf("Run() error = %v, want condition dependency cause", err)
		}
		inspectionRequest := cli.InspectionRequest{
			Args: args,
		}
		if _, err := app.Inspect(t.Context(), inspectionRequest); !errors.Is(err, cause) {
			t.Fatalf("Inspect() error = %v, want condition dependency cause", err)
		}
	})
}

func TestInspectionAmbiguousCommandDefaultsPreserveIndependentConditionFailure(t *testing.T) {
	t.Parallel()

	type config struct {
		Selector string
		Gate     string
	}
	cause := errors.New("default condition computation failure")
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			selector := root.Values.String(&root.Config.Selector)
			root.Values.Default(selector, "a")
			gate := root.Values.Derive(
				&root.Config.Gate,
				cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					return "", cause
				}).From(selector),
			)
			first := cli.Command[struct{}]{
				Name: "first",
			}
			root.Subcommands.Command(first).DefaultWhen(root.When.Matches(selector, "a"))
			second := cli.Command[struct{}]{
				Name: "second",
			}
			root.Subcommands.Command(second).DefaultWhen(root.When.Matches(selector, ".*"))
			third := cli.Command[struct{}]{
				Name: "third",
			}
			root.Subcommands.Command(third).DefaultWhen(root.When.Resolved(gate))
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{}

	proof := clitest.Inspect(t.Context(), app, request)
	_, err := proof.Inspection()
	if err == nil || !errors.Is(err, cause) {
		t.Fatalf("Inspect() error = %v, want condition computation cause", err)
	}
	proof.Require(t, clitest.FailsWith(
		clitest.DiagnosticsExactly(clitest.DiagnosticAt(0), clitest.DiagnosticAt(1)),
		clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Present(),
		clitest.Diagnostic(cli.DiagnosticValueComputationFailure).Present(),
	))

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"second"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.Command("second").Selected(),
		clitest.Diagnostic(cli.DiagnosticAmbiguousCommandDefault).Absent(),
	)
}

func TestInspectionCorrelatesProviderPolicyBySemanticIdentity(t *testing.T) {
	t.Parallel()
	type childConfig struct{ Gate string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				command := cli.Command[childConfig]{
					Name: "remote",
					Declare: func(remote *cli.CommandBuilder[childConfig]) {
						gate := remote.Values.String(&remote.Config.Gate)
						remote.Values.Default(gate, "ready")
						remote.Rule.Require(gate)
						remote.Rule.When(remote.When.Equal(gate, "never")).Require(gate)
						remote.Advisory.Always(cli.Advisory{
							Code:     "matched",
							Severity: cli.NoticeSeverityInformation,
							Message:  "matched",
						})
						remote.Advisory.When(remote.When.Equal(gate, "never"), cli.Advisory{
							Code:     "not-matched",
							Severity: cli.NoticeSeverityInformation,
							Message:  "not matched",
						})
					},
					Run: func(context.Context, *childConfig) error { return nil },
				}
				batch.Command(command)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"remote"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	var remote cli.CommandInspection
	found := false
	for _, command := range inspection.Commands {
		if len(command.Path) != 0 && command.Path[len(command.Path)-1] == "remote" {
			remote = command
			found = true
			break
		}
	}
	if !found {
		t.Fatal("remote command inspection not found")
	}
	if len(remote.Rules) != 2 {
		t.Fatalf("rules = %#v, want two", remote.Rules)
	}
	if remote.Rules[0].DeclarationIndex != remote.Rules[1].DeclarationIndex {
		t.Fatalf("provider rule declaration indexes = %d/%d, want shared provider position", remote.Rules[0].DeclarationIndex, remote.Rules[1].DeclarationIndex)
	}
	if remote.Rules[0].ID == remote.Rules[1].ID || remote.Rules[0].ID == 0 || remote.Rules[1].ID == 0 {
		t.Fatalf("rule IDs = %v/%v, want distinct nonzero semantic identity", remote.Rules[0].ID, remote.Rules[1].ID)
	}
	if remote.Rules[0].Outcome != cli.EvaluationOutcomeSatisfied || remote.Rules[1].Outcome != cli.EvaluationOutcomeSkipped {
		t.Fatalf("rule outcomes = %v/%v, want satisfied/skipped", remote.Rules[0].Outcome, remote.Rules[1].Outcome)
	}
	if len(remote.Advisories) != 2 {
		t.Fatalf("advisories = %#v, want two", remote.Advisories)
	}
	if remote.Advisories[0].DeclarationIndex != remote.Advisories[1].DeclarationIndex {
		t.Fatalf("provider advisory declaration indexes = %d/%d, want shared provider position", remote.Advisories[0].DeclarationIndex, remote.Advisories[1].DeclarationIndex)
	}
	if remote.Advisories[0].Code != "matched" || remote.Advisories[1].Code != "not-matched" {
		t.Fatalf("advisory codes = %q/%q, want matched/not-matched", remote.Advisories[0].Code, remote.Advisories[1].Code)
	}
	if remote.Advisories[0].Outcome != cli.AdvisoryOutcomeMatched || remote.Advisories[1].Outcome != cli.AdvisoryOutcomeNotMatched {
		t.Fatalf("advisory outcomes = %v/%v, want matched/not-matched", remote.Advisories[0].Outcome, remote.Advisories[1].Outcome)
	}
}

func TestInspectionProjectsResolvedScalarCandidatesAcrossFlagAndEnvironmentSources(t *testing.T) {
	t.Parallel()
	type config struct {
		FlagName string
		EnvName  string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			flagValue := root.Values.String(&root.Config.FlagName)
			root.Flags.ValueFor(flagValue).Long("name")
			envValue := root.Values.String(&root.Config.EnvName)
			root.Values.Environment(envValue, "TOOL_NAME")
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	flag := root.Flag("--name")
	flagValue := flag.Value()
	flagCandidate := flagValue.CandidateAt(0)
	env := root.Environment("TOOL_NAME")
	envValue := env.Value()
	envCandidate := envValue.CandidateAt(0)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--name", "alice"},
		Env: cli.Env{{
			Name:  "TOOL_NAME",
			Value: "from-env",
		}},
	}).Require(t,
		clitest.InspectionReady(),
		flagValue.Resolved(),
		flagValue.Text("alice"),
		flagValue.CandidatesExactly(flagCandidate),
		flagValue.ContributorsExactly(flagCandidate),
		flagCandidate.Disposition(cli.ValueCandidateDispositionEffective),
		flagCandidate.Contribution(cli.ValueCandidateContributionWhole),
		flagCandidate.Declaration(flag.Spelling("--name")),
		flagCandidate.InputText("alice"),
		flagCandidate.Text("alice"),
		envValue.Resolved(),
		envValue.Text("from-env"),
		envValue.CandidatesExactly(envCandidate),
		envValue.ContributorsExactly(envCandidate),
		envCandidate.Disposition(cli.ValueCandidateDispositionEffective),
		envCandidate.Declaration(env),
	)
}

func TestInspectionEnvironmentContributionGranularity(t *testing.T) {
	t.Parallel()
	type config struct {
		EntryLabels  map[string]int
		PrefixLabels map[string]string
		WholeLabels  map[string]int
		SegmentTags  []string
		WholeTags    []string
	}

	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			entryLabels := root.Values.Keyed(&root.Config.EntryLabels, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			root.Values.Environment(entryLabels, "TOOL_ENTRIES").KeyedEntries(",")

			prefixLabels := root.Values.Keyed(&root.Config.PrefixLabels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Values.EnvironmentPrefix(prefixLabels, "APP_LABEL_")

			wholeLabels := root.Values.Keyed(&root.Config.WholeLabels, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
			root.Values.Environment(wholeLabels, "TOOL_WHOLE").WholeKeyed(",")
			root.Values.Default(wholeLabels, map[string]int{"fallback": 1})

			segmentTags := root.Values.Sequence(&root.Config.SegmentTags, cli.Value.String())
			root.Values.Environment(segmentTags, "TOOL_SEGMENTS").Elements(",")
			root.Values.Default(segmentTags, []string{"fallback"})

			wholeTags := root.Values.Sequence(&root.Config.WholeTags, cli.Value.String())
			root.Values.Environment(wholeTags, "TOOL_SEQUENCE").WholeSequence(",")
			root.Values.Default(wholeTags, []string{"fallback"})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()

	entryEnv := root.Environment("TOOL_ENTRIES")
	entryValue := entryEnv.Value()
	entry0, entry1 := entryValue.CandidateAt(0), entryValue.CandidateAt(1)

	prefixEnv := root.Environment("APP_LABEL_")
	prefixValue := prefixEnv.Value()
	prefix0, prefix1 := prefixValue.CandidateAt(0), prefixValue.CandidateAt(1)
	prefixEntry0, prefixEntry1 := prefix0.EntryAt(0), prefix1.EntryAt(0)

	wholeEnv := root.Environment("TOOL_WHOLE")
	wholeValue := wholeEnv.Value()
	wholeCandidate, wholeFallback := wholeValue.CandidateAt(0), wholeValue.CandidateAt(1)

	segmentEnv := root.Environment("TOOL_SEGMENTS")
	segmentValue := segmentEnv.Value()
	segmentCandidate, segmentFallback := segmentValue.CandidateAt(0), segmentValue.CandidateAt(1)

	sequenceEnv := root.Environment("TOOL_SEQUENCE")
	sequenceValue := sequenceEnv.Value()
	sequenceCandidate, sequenceFallback := sequenceValue.CandidateAt(0), sequenceValue.CandidateAt(1)

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Env: cli.Env{
			{
				Name:  "TOOL_ENTRIES",
				Value: "a=1,b=2",
			},
			{
				Name:  "APP_LABEL_name",
				Value: "alice",
			},
			{
				Name:  "APP_LABEL_",
				Value: "",
			},
			{
				Name:  "TOOL_WHOLE",
				Value: "",
			},
			{
				Name:  "TOOL_SEGMENTS",
				Value: "",
			},
			{
				Name:  "TOOL_SEQUENCE",
				Value: "",
			},
		},
	}).Require(t,
		clitest.InspectionReady(),

		entryValue.Resolved(),
		entryValue.CandidatesExactly(entry0, entry1),
		entryValue.ContributorsExactly(entry0, entry1),
		entryValue.EntriesExactly(entry0.EntryAt(0), entry1.EntryAt(0)),
		entry0.Declaration(entryEnv),
		entry0.Contribution(cli.ValueCandidateContributionKeyedEntry),
		entry0.Disposition(cli.ValueCandidateDispositionEffective),
		entry0.EntryCount(1),
		entry0.EntryAt(0).Key().Text("a"),
		entry0.EntryAt(0).Value().Text("1"),
		entry1.Declaration(entryEnv),
		entry1.Contribution(cli.ValueCandidateContributionKeyedEntry),
		entry1.Disposition(cli.ValueCandidateDispositionEffective),
		entry1.EntryCount(1),
		entry1.EntryAt(0).Key().Text("b"),
		entry1.EntryAt(0).Value().Text("2"),

		prefixValue.Resolved(),
		prefixValue.CandidatesExactly(prefix0, prefix1),
		prefixValue.ContributorsExactly(prefix0, prefix1),
		prefixValue.EntriesExactly(prefixEntry0, prefixEntry1),
		prefix0.Declaration(prefixEnv),
		prefix0.Contribution(cli.ValueCandidateContributionKeyedEntry),
		prefix0.Disposition(cli.ValueCandidateDispositionEffective),
		prefix0.EntryCount(1),
		prefixEntry0.Key().InputText("name"),
		prefixEntry0.Key().Text("name"),
		prefixEntry0.Value().InputText("alice"),
		prefixEntry0.Value().Text("alice"),
		prefix1.Declaration(prefixEnv),
		prefix1.Contribution(cli.ValueCandidateContributionKeyedEntry),
		prefix1.Disposition(cli.ValueCandidateDispositionEffective),
		prefix1.EntryCount(1),
		prefixEntry1.Key().InputText(""),
		prefixEntry1.Key().Text(""),
		prefixEntry1.Value().InputText(""),
		prefixEntry1.Value().Text(""),

		wholeValue.Resolved(),
		wholeValue.CandidatesExactly(wholeCandidate, wholeFallback),
		wholeValue.ContributorsExactly(wholeCandidate),
		wholeValue.EntriesExactly(),
		wholeCandidate.Declaration(wholeEnv),
		wholeCandidate.Contribution(cli.ValueCandidateContributionKeyedReplacement),
		wholeCandidate.Disposition(cli.ValueCandidateDispositionEffective),
		wholeCandidate.EntryCount(0),
		wholeFallback.Disposition(cli.ValueCandidateDispositionSuppressed),

		segmentValue.Resolved(),
		segmentValue.CandidatesExactly(segmentCandidate, segmentFallback),
		segmentValue.ContributorsExactly(segmentFallback),
		segmentValue.ElementsExactly(segmentFallback.ElementAt(0)),
		segmentCandidate.Declaration(segmentEnv),
		segmentCandidate.Contribution(cli.ValueCandidateContributionSequenceSegment),
		segmentCandidate.Disposition(cli.ValueCandidateDispositionNoEffect),
		segmentCandidate.ElementCount(0),
		segmentFallback.Disposition(cli.ValueCandidateDispositionEffective),
		segmentFallback.ElementCount(1),
		segmentFallback.ElementAt(0).Text("fallback"),

		sequenceValue.Resolved(),
		sequenceValue.CandidatesExactly(sequenceCandidate, sequenceFallback),
		sequenceValue.ContributorsExactly(sequenceCandidate),
		sequenceValue.ElementsExactly(),
		sequenceCandidate.Declaration(sequenceEnv),
		sequenceCandidate.Contribution(cli.ValueCandidateContributionWhole),
		sequenceCandidate.Disposition(cli.ValueCandidateDispositionEffective),
		sequenceCandidate.ElementCount(0),
		sequenceFallback.Disposition(cli.ValueCandidateDispositionSuppressed),
	)
}

// Rejection of one batch must not publish its valid-looking peers or revoke
// identity already accepted from an unrelated provider.
func TestInspectionRejectedProviderBatchNeverPublishesPeerIDs(t *testing.T) {
	t.Parallel()
	stableCalls, rejectedCalls := 0, 0
	type childConfig struct{ Name string }
	app := inspectionMustCompilePublic(t, cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				stableCalls++
				batch.Command(cli.Command[struct{}]{Name: "stable", Run: func(context.Context, *struct{}) error { return nil }})
				return nil
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				rejectedCalls++
				batch.Command(cli.Command[childConfig]{Name: "candidate", Declare: func(child *cli.CommandBuilder[childConfig]) {
					name := child.Values.String(&child.Config.Name)
					child.Values.Default(name, "good")
					child.Rule.Require(name)
				}})
				batch.Alias(cli.CommandPath{"missing"}, cli.CommandAlias{Name: "broken"})
				return nil
			})
		},
	})
	// Use the completed inspection artifact even on a structured provider error;
	// it must preserve accepted commands but exclude the failed batch entirely.
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err == nil || inspection.Status != cli.InspectionStatusRejected {
		t.Fatalf("invalid provider batch: err=%v status=%v", err, inspection.Status)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidCommandBatch).Present())
	if stableCalls != 1 || rejectedCalls != 1 {
		t.Fatalf("provider calls = stable %d rejected %d, want 1/1", stableCalls, rejectedCalls)
	}
	stable := 0
	for id, command := range inspection.Commands {
		switch command.Name {
		case "stable":
			stable++
			if id == 0 || command.CanonicalEntry == 0 {
				t.Fatalf("accepted stable provider lost valid identity: %#v", command)
			}
			if _, exists := inspection.CommandEntries[command.CanonicalEntry]; !exists {
				t.Fatalf("accepted stable command entry %d not addressable", command.CanonicalEntry)
			}
		case "candidate", "broken":
			t.Errorf("rejected batch leaked command %q as ID %d", command.Name, id)
		}
	}
	for id, entry := range inspection.CommandEntries {
		if entry.Name == "candidate" || entry.Name == "broken" {
			t.Errorf("rejected batch leaked command entry %q as ID %d", entry.Name, id)
		}
	}
	if stable != 1 {
		t.Fatalf("independently accepted stable command count=%d, want 1", stable)
	}
}
