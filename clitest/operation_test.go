package clitest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestIncompleteInspectionCollectionAuthority(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Old  string
		A, B bool
	}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("ready", "ready") })
			old := root.Values.Value(&root.Config.Old, domain)
			root.Flags.ValueFor(old).Long("old")
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--old", "ready"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated Inspection premise (check 1): err is nil, want non-nil")
	}
	if !i.Truncated {
		t.Fatal("invalid truncated Inspection premise (check 2): i.Truncated = false, want true")
	}
	if len(i.ValueDomains) != 1 {
		t.Fatal("invalid truncated Inspection premise (check 3): len(i.ValueDomains) != 1 = true, want false")
	}

	domain := clitest.RootCommand().Flag("--old").Value().Domain(cli.ValueDomainUseDestination)
	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	if len(i.ValueDomains[0].Uses) != 1 || i.ValueDomains[0].Uses[0].Kind != cli.ValueDomainUseDestination {
		t.Fatal("missing published domain use")
	}
	proof.Require(t, failure, clitest.InspectionObservedValueDomainsExactly(domain), domain.Exists())
}

func snapshotApplication(t *testing.T) cli.Application {
	t.Helper()
	type rootConfig struct{ Profile, Target string }
	type childConfig struct {
		Count int
		Tags  []string
		Code  string
	}
	run := func(context.Context, *childConfig) error { return nil }
	assign := cli.Value.Assign[string]()
	profileDomain := cli.Value.Domain(assign, func(values *cli.ValueDomainBuilder[string]) {
		values.Value("one", "one")
		values.Value("two", "two")
	})
	definition := cli.Definition[rootConfig]{
		Name: "snapshot",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Dialect.EndOfOptions("--")
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "one")
			flag := root.Flags.ValueFor(profile)
			optional := cli.Count.Optional()
			flag.Occurrences(optional)
			flag.Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[rootConfig, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[rootConfig]) {
					cmd := cli.Command[struct{}]{
						Name: "alpha",
					}
					active.Subcommands.Command(cmd)
				})
				cases.Case("two", func(active *cli.CommandBuilder[rootConfig]) {
					cmd := cli.Command[struct{}]{
						Name: "beta",
					}
					active.Subcommands.Command(cmd)
				})
			})
			complete := func(context.Context, *rootConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value:            "alpha",
						Replacement:      []string{"alpha"},
						SearchTerms:      []string{"alpha", "a"},
						GroupID:          "targets",
						CommitCharacters: []rune{':'},
					}},
					Groups: []cli.CompletionGroup{{
						ID:    "targets",
						Label: "Targets",
					}},
				}
				return contribution, nil
			}
			target := root.Flags.String(&root.Config.Target)
			completion := target.CompleteBy(complete)
			completion.Long("target")
			cmd := cli.Command[childConfig]{
				Name: "child",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					text := cli.Value.String()
					tags := child.Values.Sequence(&child.Config.Tags, text)
					tag := child.Flags.ValueFor(tags)
					tag.Long("tag")
					shortcutSpec := cli.CommandShortcut{
						Name: "quick",
					}
					shortcut := child.Shortcut(shortcutSpec)
					defaults := []string{"one", "two"}
					shortcut.Default(tags, defaults)
					count := child.Values.Int(&child.Config.Count)
					child.Values.Default(count, 1)
					form := child.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
						form.Literal("run")
					})
					condition := child.When.Equal(count, 1)
					form.AvailableWhen(condition)
					parse := func(context.Context, []string) (string, error) {
						at := cli.Rejection.At(0, 0, 2)
						expected := cli.Rejection.Expected("AB")
						err := cli.Rejection.Message("bad-code", "invalid code", at, expected)
						return "", err
					}
					format := func(value string) []string { return []string{value} }
					code := child.Values.String(&child.Config.Code)
					arity := cli.Count.Exactly(1)
					language := cli.TokenLanguage[string]{
						Name:   "code",
						Count:  arity,
						Parse:  parse,
						Format: format,
					}
					codeFlag := child.Flags.Tokens(code, language)
					codeFlag.Long("code")
				},
			}
			root.Subcommands.Command(cmd)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("fixture compile: %+v", err)
	}
	return app
}

func TestSchemaAccessorDetachesDeclarations(t *testing.T) {
	t.Parallel()
	app := snapshotApplication(t)
	result := clitest.Schema(app)
	first := result.Schema()
	var childID cli.CommandID
	var shortcutID cli.CommandEntryID
	for id, command := range first.Commands {
		if command.Name == "child" {
			childID = id
		}
	}
	for id, entry := range first.CommandEntries {
		if entry.Name == "quick" {
			shortcutID = id
		}
	}
	root := first.Commands[first.Root]
	child := first.Commands[childID]
	shortcut := first.CommandEntries[shortcutID]
	if root.Dialect == nil || !slices.Equal(root.Dialect.EndOfOptions, []string{"--"}) {
		t.Fatal("incomplete schema fixture: root: root.Dialect == nil || !slices.Equal(root.Dialect.EndOfOptions, []string{\"--\"}) = true, want false")
	}
	if !slices.Equal(child.Path, []string{"child"}) {
		t.Fatal("incomplete schema fixture: root: !slices.Equal(child.Path, []string{\"child\"}) = true, want false")
	}
	if len(child.Conditions) != 1 {
		t.Fatalf("incomplete schema fixture: root: len(child.Conditions) = %d, want %d", len(child.Conditions), 1)
	}
	if len(shortcut.Defaults) != 1 {
		t.Fatalf("incomplete schema fixture: root: len(shortcut.Defaults) = %d, want %d", len(shortcut.Defaults), 1)
	}
	if shortcut.Defaults[0].Value.Sequence == nil {
		t.Fatal("incomplete schema fixture: root: shortcut.Defaults[0].Value.Sequence is nil, want non-nil")
	}

	literal := child.Conditions[0].Expression.Operands[0].Literal
	if literal == nil || literal.Text != "1" {
		t.Fatal("unexpected declaration literal: expected public literal 1")
	}
	if shortcut.Defaults[0].Value.Sequence.Elements[0].Text != "one" {
		t.Fatal("unexpected declaration literal: expected public shortcut element one")
	}

	root.Dialect.EndOfOptions[0] = "mutated"
	child.Path[0] = "mutated"
	literal.Text = "mutated"
	shortcut.Defaults[0].Value.Sequence.Elements[0].Text = "mutated"
	delete(first.Commands, childID)
	delete(first.CommandEntries, shortcutID)
	result.Require(t, clitest.Command("child").Exists(), clitest.RootCommand().Shortcut("quick").Exists())
	fresh := result.Schema()
	if !slices.Equal(fresh.Commands[fresh.Root].Dialect.EndOfOptions, []string{"--"}) {
		t.Fatal("Schema changed after accessor mutation (check 1): !slices.Equal(fresh.Commands[fresh.Root].Dialect.EndOfOptions, []string{\"--\"}) = true, want false")
	}
	if !slices.Equal(fresh.Commands[childID].Path, []string{"child"}) {
		t.Fatal("Schema changed after accessor mutation (check 2): !slices.Equal(fresh.Commands[childID].Path, []string{\"child\"}) = true, want false")
	}
	if fresh.Commands[childID].Conditions[0].Expression.Operands[0].Literal.Text != "1" {
		t.Fatal("Schema changed after accessor mutation (check 3): fresh.Commands[childID].Conditions[0].Expression.Operands[0].Literal.Text != \"1\" = true, want false")
	}
	if fresh.CommandEntries[shortcutID].Defaults[0].Value.Sequence.Elements[0].Text != "one" {
		t.Fatal("Schema changed after accessor mutation (check 4): fresh.CommandEntries[shortcutID].Defaults[0].Value.Sequence.Elements[0].Text != \"one\" = true, want false")
	}
}

func TestReferenceAccessorDetachesProfileRelations(t *testing.T) {
	t.Parallel()
	app := snapshotApplication(t)
	result := clitest.Reference(app, cli.ReferenceOptions{})
	first, err := result.Reference()
	if err != nil {
		t.Fatal(err)
	}
	root := first.Commands[first.Root]
	if root.Profiles == nil || len(root.Profiles.Cases) != 2 {
		t.Fatal("fixture lacks profile relations: root.Profiles == nil || len(root.Profiles.Cases) != 2 = true, want false")
	}
	if len(root.Profiles.Profiles) != 2 {
		t.Fatalf("fixture lacks profile relations: len(root.Profiles.Profiles) = %d, want %d", len(root.Profiles.Profiles), 2)
	}

	want := slices.Clone(root.Profiles.Cases)
	id := want[0]
	profile := root.Profiles.Profiles[id]
	if len(profile.Dialect.EndOfOptions) == 0 {
		t.Fatal("fixture lacks profile dialect")
	}
	end := slices.Clone(profile.Dialect.EndOfOptions)
	profile.Dialect.EndOfOptions[0] = "mutated"
	root.Profiles.Cases[0] = 0
	delete(root.Profiles.Profiles, id)
	delete(first.Commands, first.Root)
	result.Require(t, clitest.RootCommand().Exists())
	fresh, err := result.Reference()
	if err != nil {
		t.Fatal(err)
	}
	got := fresh.Commands[fresh.Root].Profiles
	if got == nil || !slices.Equal(got.Cases, want) {
		t.Fatal("Reference profile relations changed after accessor mutation: got == nil || !slices.Equal(got.Cases, want) = true, want false")
	}
	if len(got.Profiles) != 2 {
		t.Fatalf("Reference profile relations changed after accessor mutation: len(got.Profiles) = %d, want %d", len(got.Profiles), 2)
	}
	if !slices.Equal(got.Profiles[id].Dialect.EndOfOptions, end) {
		t.Fatal("Reference profile relations changed after accessor mutation: !slices.Equal(got.Profiles[id].Dialect.EndOfOptions, end) = true, want false")
	}
}

func TestInspectionAccessorDetachesSelectedCommand(t *testing.T) {
	t.Parallel()
	app := snapshotApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child", "run"},
	}
	result := clitest.Inspect(ctx, app, request)
	first, err := result.Inspection()
	if err != nil {
		t.Fatal(err)
	}
	id := first.Selection.Command.Selected
	command := first.Commands[id]
	if !slices.Equal(command.Path, []string{"child"}) {
		t.Fatalf("selected path = %v", command.Path)
	}
	command.Path[0] = "mutated"
	delete(first.Commands, id)
	result.Require(t, clitest.Command("child").Selected())
	fresh, err := result.Inspection()
	if err != nil {
		t.Fatal("Inspection changed after accessor mutation (check 1): err is non-nil, want nil")
	}
	if fresh.Selection.Command.Selected != id {
		t.Fatal("Inspection changed after accessor mutation (check 2): fresh.Selection.Command.Selected != id = true, want false")
	}
	if !slices.Equal(fresh.Commands[id].Path, []string{"child"}) {
		t.Fatal("Inspection changed after accessor mutation (check 3): !slices.Equal(fresh.Commands[id].Path, []string{\"child\"}) = true, want false")
	}
}

func TestCompletionAccessorDetachesCandidateRelationships(t *testing.T) {
	t.Parallel()
	app := snapshotApplication(t)
	request := cli.CompletionRequest{
		Args: []string{"--target", "a"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups:           true,
				MatchRanges:      true,
				CommitCharacters: true,
			},
		},
	}
	ctx := t.Context()
	result := clitest.Complete(ctx, app, request)
	first, err := result.Completion()
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 {
		t.Fatalf("incomplete candidate fixture (check 1): len(first.Items) = %d, want %d", len(first.Items), 1)
	}
	if len(first.Items[0].Replacement) != 1 {
		t.Fatalf("incomplete candidate fixture (check 2): len(first.Items[0].Replacement) = %d, want %d", len(first.Items[0].Replacement), 1)
	}
	if len(first.Items[0].SearchTerms) == 0 {
		t.Fatal("incomplete candidate fixture (check 3): len(first.Items[0].SearchTerms) == 0 = true, want false")
	}
	if len(first.Items[0].TargetIndexes) != 1 {
		t.Fatalf("incomplete candidate fixture (check 4): len(first.Items[0].TargetIndexes) = %d, want %d", len(first.Items[0].TargetIndexes), 1)
	}
	if len(first.Items[0].Match.Ranges) != 1 {
		t.Fatalf("incomplete candidate fixture (check 5): len(first.Items[0].Match.Ranges) = %d, want %d", len(first.Items[0].Match.Ranges), 1)
	}
	if len(first.Groups) != 1 {
		t.Fatalf("incomplete candidate fixture (check 6): len(first.Groups) = %d, want %d", len(first.Groups), 1)
	}

	item := first.Items[0]
	wantTerms := slices.Clone(item.SearchTerms)
	wantTarget := item.TargetIndexes[0]
	wantRange := item.Match.Ranges[0]
	item.Replacement[0] = "mutated"
	item.SearchTerms[0] = "mutated"
	item.TargetIndexes[0] = 99
	item.Match.Ranges[0].End = 99
	first.Groups[0].Label = "mutated"
	result.Require(t, clitest.CompletionItem("alpha").Present())
	fresh, err := result.Completion()
	if err != nil {
		t.Fatal("Completion changed after accessor mutation (check 1): err is non-nil, want nil")
	}
	if !slices.Equal(fresh.Items[0].Replacement, []string{"alpha"}) {
		t.Fatal("Completion changed after accessor mutation (check 2): !slices.Equal(fresh.Items[0].Replacement, []string{\"alpha\"}) = true, want false")
	}
	if !slices.Equal(fresh.Items[0].SearchTerms, wantTerms) {
		t.Fatal("Completion changed after accessor mutation (check 3): !slices.Equal(fresh.Items[0].SearchTerms, wantTerms) = true, want false")
	}
	if !slices.Equal(fresh.Items[0].TargetIndexes, []int{wantTarget}) {
		t.Fatal("Completion changed after accessor mutation (check 4): !slices.Equal(fresh.Items[0].TargetIndexes, []int{wantTarget}) = true, want false")
	}
	if !slices.Equal(fresh.Items[0].Match.Ranges, []cli.CompletionRange{wantRange}) {
		t.Fatal("Completion changed after accessor mutation (check 5): !slices.Equal(fresh.Items[0].Match.Ranges, []cli.CompletionRange{wantRange}) = true, want false")
	}
	if fresh.Groups[0].Label != "Targets" {
		t.Fatal("Completion changed after accessor mutation (check 6): fresh.Groups[0].Label != \"Targets\" = true, want false")
	}
}

func TestDiagnosticAccessorDetachesRejectionGraph(t *testing.T) {
	t.Parallel()
	app := snapshotApplication(t)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child", "--code", "ZZ", "run"},
	}
	_, err := app.Inspect(ctx, request)
	if err == nil {
		t.Fatal("expected parser rejection")
	}
	result := clitest.Diagnostics(err)
	first := result.Report()
	if len(first.Diagnostics) != 1 {
		t.Fatalf("incomplete diagnostic fixture: len(first.Diagnostics) = %d, want %d", len(first.Diagnostics), 1)
	}
	if len(first.Diagnostics[0].Origins) != 1 {
		t.Fatalf("incomplete diagnostic fixture: len(first.Diagnostics[0].Origins) = %d, want %d", len(first.Diagnostics[0].Origins), 1)
	}
	if first.Diagnostics[0].Rejection == nil || len(first.Diagnostics[0].Rejection.Spans) != 1 {
		t.Fatal("incomplete diagnostic fixture: first.Diagnostics[0].Rejection == nil || len(first.Diagnostics[0].Rejection.Spans) != 1 = true, want false")
	}

	diagnostic := first.Diagnostics[0]

	wantOrigin := diagnostic.Origins[0]
	wantRejectionSpan := diagnostic.Rejection.Spans[0]
	wantPath := slices.Clone(diagnostic.CommandPath)
	if len(wantPath) != 0 {
		diagnostic.CommandPath[0] = "mutated"
	}

	diagnostic.Rejection.Spans[0].Start.Offset = 99
	diagnostic.Rejection.Expected[0] = "mutated"
	diagnostic.Origins[0] = cli.InputOriginID{}
	delete(first.Origins, wantOrigin)
	result.Require(t, clitest.DiagnosticAt(0).Code(cli.DiagnosticInvalidValue), clitest.DiagnosticInputGraphClosed())
	fresh := result.Report().Diagnostics[0]
	if fresh.Rejection.Spans[0] != wantRejectionSpan {
		t.Fatal("DiagnosticReport changed after accessor mutation (check 1): fresh.Rejection.Spans[0] != wantRejectionSpan = true, want false")
	}
	if !slices.Equal(fresh.Rejection.Expected, []string{"AB"}) {
		t.Fatal("DiagnosticReport changed after accessor mutation (check 2): !slices.Equal(fresh.Rejection.Expected, []string{\"AB\"}) = true, want false")
	}
	if !slices.Equal(fresh.Origins, []cli.InputOriginID{wantOrigin}) {
		t.Fatal("DiagnosticReport changed after accessor mutation (check 3): !slices.Equal(fresh.Origins, []cli.InputOriginID{wantOrigin}) = true, want false")
	}
	if !slices.Equal(fresh.CommandPath, wantPath) {
		t.Fatal("DiagnosticReport changed after accessor mutation (check 4): !slices.Equal(fresh.CommandPath, wantPath) = true, want false")
	}
}

func TestRawAccessorsPreserveFailedObservationAndError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "failure",
	}
	app := clitest.Compile(t, definition)
	testCtx := t.Context()
	ctx, cancel := context.WithCancel(testCtx)
	cancel()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	firstInspection, firstErr := inspection.Inspection()
	secondInspection, secondErr := inspection.Inspection()
	if firstErr == nil || firstErr != secondErr || firstInspection.Truncated != secondInspection.Truncated || firstInspection.Status != secondInspection.Status { //nolint:errorlint,err113 // Exact opaque error identity is the contract.
		t.Fatalf("Inspection failure changed: %v / %v", firstErr, secondErr)
	}
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	firstCompletion, firstErr := completion.Completion()
	secondCompletion, secondErr := completion.Completion()
	if firstErr == nil || firstErr != secondErr || !firstCompletion.Partial || !secondCompletion.Partial { //nolint:errorlint,err113 // Exact opaque error identity is the contract.
		t.Fatalf("Completion failure changed: %v / %v", firstErr, secondErr)
	}
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibility(255),
	}
	reference := clitest.Reference(app, options)
	firstReference, firstErr := reference.Reference()
	secondReference, secondErr := reference.Reference()
	if firstErr == nil || firstErr != secondErr || firstReference.Root != secondReference.Root || firstReference.EvaluatedRelease != secondReference.EvaluatedRelease { //nolint:errorlint,err113 // Exact opaque error identity is the contract.
		t.Fatalf("Reference failure changed: %v / %v", firstErr, secondErr)
	}
}

// Operation expectations are contract claims over actually produced frontend
// artifacts. In particular, a mismatch is proved through Require's public
// failure report, never by inspecting an evaluator's private status enum.
func TestOperationExpectationsObserveProducedArtifacts(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("1.0.0"),
		Localization: cli.Localization{
			DefaultLocale: "en",
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode: cli.CompletionMatchModePrefix,
				Case: cli.CompletionCaseSensitive,
			},
		},
	}
	completion := clitest.Complete(ctx, app, completionRequest)

	observedSchema := schema.Schema()
	observedReference, referenceErr := reference.Reference()
	observedInspection, inspectionErr := inspection.Inspection()
	observedCompletion, completionErr := completion.Completion()
	if observedSchema.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced operation prerequisites: schema release (check 1): observedSchema.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if referenceErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 2): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 3): inspectionErr is non-nil, want nil")
	}
	if completionErr != nil {
		t.Fatal("produced operation prerequisites: schema release (check 4): completionErr is non-nil, want nil")
	}

	if observedReference.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced release/locale mismatch: reference (check 1): observedReference.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if observedInspection.EvaluatedRelease != "1.0.0" {
		t.Fatal("produced release/locale mismatch: reference (check 2): observedInspection.EvaluatedRelease != \"1.0.0\" = true, want false")
	}
	if observedCompletion.Locale != "en" {
		t.Fatal("produced release/locale mismatch: reference (check 3): observedCompletion.Locale != \"en\" = true, want false")
	}

	schema.Require(t, clitest.EvaluatedRelease("1.0.0"))
	reference.Require(t, clitest.EvaluatedRelease("1.0.0"), clitest.EffectiveLocale("en"))
	inspection.Require(t, clitest.EvaluatedRelease("1.0.0"), clitest.EffectiveLocale("en"))
	expectations := []clitest.CompletionExpectation{
		clitest.EffectiveLocale("en"),
		clitest.CompletionRankingAlgorithm(observedCompletion.RankingAlgorithm),
		clitest.CompletionSpacing(observedCompletion.Spacing),
	}
	completion.Require(t, expectations...)
}

func TestOperationFailureReportsRealCommandmentError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--definitely-unknown"},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	_, err := proof.Inspection()
	if err == nil {
		t.Fatal("unknown input unexpectedly accepted")
	}
	proof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()))
}

type applicationOwnedError struct{ cause error }

func (err *applicationOwnedError) Error() string { return "application-owned: " + err.cause.Error() }

func (err *applicationOwnedError) Unwrap() error { return err.cause }

func TestApplicationOwnedEffectsAndErrorsRemainOrdinaryGo(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("business sentinel")
	var effects int
	run := func(context.Context, *struct{}) error {
		effects++
		failure := &applicationOwnedError{
			cause: sentinel,
		}
		return failure
	}
	definition := cli.Definition[struct{}]{
		Name: "ordinary-go-boundary",
		Run:  run,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	ctx := t.Context()
	got := app.Run(ctx, cli.RunRequest{})
	if effects != 1 {
		t.Fatalf("application effects = %d, want 1", effects)
	}
	if !errors.Is(got, sentinel) {
		t.Fatalf("errors.Is(%v, sentinel) = false", got)
	}
	typed, ok := errors.AsType[*applicationOwnedError](got)
	if !ok || typed.cause != sentinel { //nolint:errorlint,err113 // The wrapper cause must retain the exact sentinel identity.
		t.Fatal("application-owned error did not retain exact type and sentinel identity")
	}
	diagnostics := clitest.Diagnostics(got)
	if report := diagnostics.Report(); len(report.Diagnostics) != 0 {
		t.Fatalf("clitest invented Commandment diagnostics for business error: %#v", report)
	}
}

func TestOperationRetainsObservationWithoutProviderReplay(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	var providerCalls atomic.Int64
	var completionCalls atomic.Int64
	run := func(context.Context, *config) error { return nil }
	//nolint:unparam // The public callback contract fixes this result signature.
	completeValue := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		completionCalls.Add(1)
		contribution := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{{
				Value: "alpha",
			}},
		}
		return contribution, nil
	}
	advisory := cli.Advisory{
		Code:     "expectation",
		Severity: cli.NoticeSeverityInformation,
		Message:  "expectation",
	}
	//nolint:unparam // The public callback contract fixes this result signature.
	provideCommands := func(_ context.Context, batch *cli.CommandBatch[config]) error {
		providerCalls.Add(1)
		child := cli.Command[config]{
			Name: "child",
			Run:  run,
		}
		batch.Command(child)
		return nil
	}
	declare := func(root *cli.CommandBuilder[config]) {
		root.Flags.String(&root.Config.Value).CompleteBy(completeValue).Long("value")
		root.Advisory.Always(advisory)
		root.Subcommands.CommandsFrom(provideCommands)
	}
	definition := cli.Definition[config]{
		Name:    "expectation-spine",
		Run:     run,
		Declare: declare,
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	inspectionRequest := cli.InspectionRequest{
		Args: []string{"child"},
	}
	ctx := t.Context()
	inspectionResult := clitest.Inspect(ctx, app, inspectionRequest)
	inspection, err := inspectionResult.Inspection()
	if err != nil {
		t.Fatal("clitest.Inspect = status (check 1): err is non-nil, want nil")
	}
	if inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("clitest.Inspect = status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
	}

	if providerCalls.Load() != 1 {
		observedCount := providerCalls.Load()
		t.Fatalf("provider calls for one clitest.Inspect = %d, want 1", observedCount)
	}
	selected := inspection.Selection.Command.Selected
	if selected == 0 {
		t.Fatalf("selection = %#v", inspection.Selection)
	}
	expectations := []clitest.InspectionExpectation{
		clitest.InspectionReady(),
		clitest.CommandByID(selected).Selected(),
		clitest.ExecutionAdmission().Ready(),
	}
	inspectionResult.Require(t, expectations...)
	if providerCalls.Load() != 1 {
		observedCount := providerCalls.Load()
		t.Fatalf("expectation reran provider: %d", observedCount)
	}

	// A later operation can materialize fresh operation-local state without
	// changing the retained observation from the first result.
	firstSelection := inspection.Selection.Command.Selected
	freshInspectionRequest := cli.InspectionRequest{
		Args: []string{"child"},
	}
	testCtx := t.Context()
	freshInspection := clitest.Inspect(testCtx, app, freshInspectionRequest)
	_, _ = freshInspection.Inspection()
	retained, _ := inspectionResult.Inspection()
	if retained.Selection.Command.Selected != firstSelection {
		t.Fatalf("retained inspection changed across later operation: %#v", retained.Selection)
	}

	valueInspectionRequest := cli.InspectionRequest{
		Args: []string{"--value", "alpha"},
	}
	valueResult := clitest.Inspect(ctx, app, valueInspectionRequest)
	valueInspection, err := valueResult.Inspection()
	if err != nil {
		t.Fatalf("clitest.Inspect(value): %v", err)
	}
	var valueID cli.ValueID
	for _, flag := range valueInspection.Flags {
		for _, spellingID := range flag.Spellings {
			if valueInspection.FlagSpellings[spellingID].Spelling.Text == "--value" {
				valueID = flag.Destination
			}
		}
	}
	if valueID == 0 {
		t.Fatal("value destination not projected")
	}
	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.ValueByID(valueID).Resolved(),
		clitest.Notice(cli.NoticeAdvisory).Advisory("expectation").Present(),
		clitest.TokenAt(0).MatchedSpelling("--value"),
	}
	valueResult.Require(t, inspectionExpectations...)

	completionRequest := cli.CompletionRequest{
		Args: []string{"--value", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
	}
	completionResult := clitest.Complete(ctx, app, completionRequest)
	completion, err := completionResult.Completion()
	if err != nil {
		observedCount := completionCalls.Load()
		t.Fatalf("clitest.Complete: operation returned an error; call count = %d", observedCount)
	}
	callsBeforeFailure := completionCalls.Load()
	if callsBeforeFailure != 1 {
		observedCount := completionCalls.Load()
		t.Fatalf("clitest.Complete: call count = %d, want 1; failure observation = %d", callsBeforeFailure, observedCount)
	}

	expectation := clitest.CompletionItem("alpha").Present()
	completionResult.Require(t, expectation, clitest.CompletionTargetAt(0).Present())
	if len(completion.Items) != 1 {
		t.Fatalf("unexpected completion item count: %d", len(completion.Items))
	}
	completion.Items[0].Value = "caller mutation"
	completionResult.Require(t, expectation, clitest.CompletionItem("caller mutation").Absent())
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			completionResult.Require(t, expectation, clitest.CompletionTargetAt(0).Present())
			if completionCalls.Load() != 1 {
				observedCount := completionCalls.Load()
				t.Fatalf("concurrent reuse reran completion callback: %d", observedCount)
			}
		})
	}
	if completionCalls.Load() != 1 {
		observedCount := completionCalls.Load()
		t.Fatalf("expectation reran completion callback: %d", observedCount)
	}

	schemaResult := clitest.Schema(app)
	if len(schemaResult.Schema().Commands) == 0 {
		t.Fatal("clitest.Schema returned no commands")
	}
	schemaResult.Require(t, clitest.RootCommand().Exists())

	referenceResult := clitest.Reference(app, cli.ReferenceOptions{})
	if _, err := referenceResult.Reference(); err != nil {
		t.Fatalf("clitest.Reference: %v", err)
	}
	referenceResult.Require(t, clitest.RootCommand().Exists())
}

func proofSensitiveGroup(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Groups: []cli.CompletionGroup{{
						ID:        "group-id",
						Label:     "private-group-label",
						Sensitive: true,
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

func proofSensitiveResponseSource(t *testing.T) (clitest.InspectionResult, cli.InputSourceID) {
	t.Helper()
	type config struct{ Count int }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:       "private-response-source",
			Revision:  cli.Revision("v1"),
			Location:  "private-source-location",
			Content:   []byte("--count 7"),
			Sensitive: true,
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@private"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("real response-file input source: %v", err)
	}
	for id, source := range inspection.Sources {
		if source.Sensitive && id != (cli.InputSourceID{}) {
			return proof, id
		}
	}
	t.Fatalf("real CLI producer did not expose sensitive nonzero response-file source: %+v", inspection.Sources)
	return proof, cli.InputSourceID{}
}

func proofIncompleteNamespaceApp(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Environment(root.Values.String(&root.Config.Path), "PATH")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				return errors.New("intentional provider failure")
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	return clitest.Compile(t, definition)
}

// The producer marks a returned snapshot truncated after a legitimate limit.
// Observed membership remains certain; exhaustive semantic completion does not.
func TestProofTruncatedObservedSnapshot(t *testing.T) {
	t.Parallel()
	proof := proofTruncatedCompletion(t)
	completed, err := proof.Completion()
	if err != nil {
		t.Fatal("expected one observed member of truncated public completion (check 1): err is non-nil, want nil")
	}
	if !completed.Truncated {
		t.Fatal("expected one observed member of truncated public completion (check 2): completed.Truncated = false, want true")
	}
	if len(completed.Items) != 1 {
		t.Fatalf("expected one observed member of truncated public completion (check 3): len(completed.Items) = %d, want %d", len(completed.Items), 1)
	}

	proof.Require(t, clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)), clitest.CompletionItemAt(0).Value("alpha"))
}

func proofTruncatedCompletion(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "alpha",
					}, {
						Value: "beta",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Limit: 1,
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

// These positive checks are performed on exact CLI-produced observations.
func TestProofObservedSnapshotsAndOriginRelations(t *testing.T) {
	t.Parallel()
	t.Run("truncated completion snapshot", func(t *testing.T) {
		t.Parallel()
		proof := proofTruncatedCompletion(t)
		actual, err := proof.Completion()
		if err != nil {
			t.Fatal("expected truncated result (check 1): err is non-nil, want nil")
		}
		if !actual.Truncated {
			t.Fatal("expected truncated result (check 2): actual.Truncated = false, want true")
		}

		targets := make([]clitest.CompletionTargetLocator, 0, len(actual.Targets))
		for i := range actual.Targets {
			targets = append(targets, clitest.CompletionTargetAt(i))
		}
		native := make([]clitest.CompletionNativeRequestLocator, 0, len(actual.NativeRequests))
		for i := range actual.NativeRequests {
			native = append(native, clitest.CompletionNativeRequestAt(i))
		}
		expectations := []clitest.CompletionExpectation{
			clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
			clitest.CompletionObservedTargetsExactly(targets...),
			clitest.CompletionObservedNativeRequestsExactly(native...),
		}
		proof.Require(t, expectations...)
	})
	t.Run("sensitive group observed membership", func(t *testing.T) {
		t.Parallel()
		proof := proofSensitiveGroup(t)
		actual, err := proof.Completion()
		if err != nil {
			t.Fatal("expected real group (check 1): err is non-nil, want nil")
		}
		if len(actual.Groups) != 1 {
			t.Fatalf("expected real group (check 2): len(actual.Groups) = %d, want %d", len(actual.Groups), 1)
		}

		proof.Require(t, clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0)), clitest.CompletionGroupAt(0).ID("group-id"))
	})
	t.Run("observed inspection maps", func(t *testing.T) {
		t.Parallel()
		proof, sourceID := proofSensitiveResponseSource(t)
		proof.Require(t, clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile, clitest.InputSourceByID(sourceID)))
		ctx := t.Context()
		app := proofIncompleteNamespaceApp(t)
		providerProof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		inspection, _ := providerProof.Inspection()
		providers := make([]clitest.CommandProviderLocator, 0, len(inspection.CommandProviders))
		for id := range inspection.CommandProviders {
			providers = append(providers, clitest.CommandProviderByID(id))
		}
		providerProof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()), clitest.InspectionObservedCommandProvidersExactly(providers...))
	})
	t.Run("real nested response origins and producer relations", func(t *testing.T) {
		t.Parallel()
		proof, child, candidateID, parent := proofInputOrigins(t)
		inspection, err := proof.Inspection()
		if err != nil {
			t.Fatal(err)
		}
		candidate := inspection.ValueCandidates[candidateID]
		if len(candidate.Origins) < 2 {
			t.Fatalf("expected two distinct response-file argument origins, got %+v", candidate.Origins)
		}
		locators := make([]clitest.InputOriginLocator, 0, len(candidate.Origins))
		for _, id := range candidate.Origins {
			locators = append(locators, clitest.InputOriginByID(id))
		}
		parentIDs := clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(parent))
		parentCoordinates := clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(child).ParentAt(0))
		candidateOrigins := clitest.ValueCandidateByID(candidateID).OriginsExactly(locators...)
		proof.Require(t, parentIDs, parentCoordinates, candidateOrigins)
		for valueID, value := range inspection.Values {
			if len(value.Producers) == 0 {
				continue
			}
			producerLocators := make([]clitest.InputOriginLocator, 0, len(value.Producers[0].Origins))
			for _, id := range value.Producers[0].Origins {
				producerLocators = append(producerLocators, clitest.InputOriginByID(id))
			}
			proof.Require(t, clitest.ValueByID(valueID).ProducerAt(0).OriginsExactly(producerLocators...))
		}
	})
}

type changingFailureError struct {
	nested atomic.Pointer[error]
	calls  atomic.Int64
}

func (e *changingFailureError) Error() string { return "provider failed" }
func (e *changingFailureError) Unwrap() error {
	e.calls.Add(1)
	if p := e.nested.Load(); p != nil {
		return *p
	}
	return nil
}

func TestRetainedFailureEvidence(t *testing.T) {
	t.Parallel()
	nestedAppDefinition := cli.Definition[struct{}]{
		Name: "nested",
	}
	nestedApp := clitest.Compile(t, nestedAppDefinition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unknown"},
	}
	_, nested := nestedApp.Inspect(ctx, request)
	if nested == nil {
		t.Fatal("nested operation succeeded")
	}
	diagnostics := clitest.Diagnostics(nested)
	diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	for _, operation := range []string{"inspection", "completion"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()
			cause := &changingFailureError{}
			var providerCalls atomic.Int64
			definition := cli.Definition[struct{}]{
				Name: "outer",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
						providerCalls.Add(1)
						return cause
					}
					root.Subcommands.CommandsFrom(provideCommands)
				},
			}
			app := clitest.Compile(t, definition)
			var raw error
			var require func(testing.TB, clitest.FailureExpectation)
			var readError func() error
			if operation == "inspection" {
				ctx := t.Context()
				result := clitest.Inspect(ctx, app, cli.InspectionRequest{})
				_, raw = result.Inspection()
				require = func(tb testing.TB, e clitest.FailureExpectation) { tb.Helper(); result.Require(tb, e) }
				readError = func() error {
					_, err := result.Inspection()
					return fmt.Errorf("inspection accessor: %w", err)
				}
			} else {
				ctx := t.Context()
				request := cli.CompletionRequest{
					Args: []string{""},
					Cursor: cli.CompletionCursor{
						Argument: 0,
					},
					Client: cli.CompletionClient{
						Match: cli.CompletionMatchOptions{
							Mode: cli.CompletionMatchModePrefix,
							Case: cli.CompletionCaseSensitive,
						},
					},
				}
				result := clitest.Complete(ctx, app, request)
				_, raw = result.Completion()
				require = func(tb testing.TB, e clitest.FailureExpectation) { tb.Helper(); result.Require(tb, e) }
				readError = func() error {
					_, err := result.Completion()
					return fmt.Errorf("completion accessor: %w", err)
				}
			}
			if raw == nil {
				observedCount := providerCalls.Load()
				t.Fatalf("expected one failed provider call: provider error absent; call count = %d", observedCount)
			}
			callsBeforeFailure := providerCalls.Load()
			if callsBeforeFailure != 1 {
				observedCount := providerCalls.Load()
				t.Fatalf("expected one failed provider call: call count = %d, want 1; failure observation = %d", callsBeforeFailure, observedCount)
			}

			stable := clitest.Diagnostics(raw)
			stable.Require(t, clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present(), clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			// Change the cause before the first Require, so lazy discovery cannot pass.
			cause.nested.Store(&nested)
			diagnostics := clitest.Diagnostics(raw)
			diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
			stable.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			before := cause.calls.Load()
			expect := clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present(), clitest.Diagnostic(cli.DiagnosticUnknownFlag).Absent())
			for range 3 {
				require(t, expect)
				if !errors.Is(readError(), raw) {
					t.Fatal("accessor changed original error identity")
				}
			}
			if got := cause.calls.Load(); got != before {
				t.Errorf("Require/accessor discovered mutable error again: %d additional Unwrap calls", got-before)
			}
			if providerCalls.Load() != 1 {
				t.Fatal("provider replay")
			}
		})
	}
}

func TestSuccessfulCompletionAndReferenceExposeNoError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, request)
	observedCompletion, completionErr := completion.Completion()
	if completionErr != nil {
		t.Fatal("invalid successful completion premise (check 1): completionErr is non-nil, want nil")
	}
	if observedCompletion.Truncated {
		t.Fatal("invalid successful completion premise (check 2): observedCompletion.Truncated = true, want false")
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	if _, err := reference.Reference(); err != nil {
		t.Fatalf("invalid successful reference premise: %v", err)
	}
}

// Reference rejects invalid projection options without structured diagnostics.
func TestReferenceUnstructuredRejectionAndSuccessControl(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "tool",
	}
	app := clitest.Compile(t, definition)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibility(255),
	}
	result := clitest.Reference(app, options)
	_, err := result.Reference()
	if err == nil {
		t.Fatal("expected unstructured reference rejection: operation returned no error")
	}
	diagnostics := clitest.Diagnostics(err)
	report := diagnostics.Report()
	if len(report.Diagnostics) != 0 {
		t.Fatalf("expected unstructured reference rejection: diagnostics = %d, want 0", len(report.Diagnostics))
	}

	reference := clitest.Reference(app, cli.ReferenceOptions{})
	reference.Require(t, clitest.RootCommand().Exists())
}

// The zero value is intentionally unusable as an operation result. This is
// ordinary public Go API behavior, not a contract over a private state field.
func TestOperationResultsRejectZeroValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		read func()
	}{
		{
			name: "inspection",
			read: func() { var v clitest.InspectionResult; _, _ = v.Inspection() },
		},
		{
			name: "completion",
			read: func() { var v clitest.CompletionResult; _, _ = v.Completion() },
		},
		{
			name: "schema",
			read: func() { var v clitest.SchemaResult; _ = v.Schema() },
		},
		{
			name: "reference",
			read: func() { var v clitest.ReferenceResult; _, _ = v.Reference() },
		},
		{
			name: "diagnostics",
			read: func() { var v clitest.DiagnosticsResult; _ = v.Report() },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Fatal("uninitialized public result unexpectedly accepted")
				}
			}()
			tc.read()
		})
	}
}

// Diagnostics takes the actual structured error of a public CLI operation.
// Reading a second report must not expose a mutable alias into the retained
// observation, and its diagnostic code must remain independently provable.
func TestDiagnosticsCaptureExactProducedError(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--definitely-unrecognized"},
	}
	ctx := t.Context()
	inspection := clitest.Inspect(ctx, app, request)
	_, err := inspection.Inspection()
	if err == nil {
		t.Fatal("unknown input did not produce a Commandment error")
	}
	original := cli.Diagnostics(err)
	if len(original.Diagnostics) == 0 {
		t.Fatalf("no structured diagnostics from real error: %v", err)
	}
	proof := clitest.Diagnostics(err)
	observed := proof.Report()
	if len(observed.Diagnostics) != len(original.Diagnostics) || observed.Truncated != original.Truncated {
		t.Fatalf("captured report differs from public diagnostic report: %#v vs %#v", observed, original)
	}
	code := original.Diagnostics[0].Code
	if observed.Diagnostics[0].Code != code {
		t.Fatalf("captured code %q != emitted code %q", observed.Diagnostics[0].Code, code)
	}
	proof.Require(t, clitest.Diagnostic(code).Present())
	original.Diagnostics[0].Code = cli.DiagnosticCode("corrupted-caller-copy")
	if got := proof.Report(); got.Diagnostics[0].Code != code {
		t.Fatalf("retained error mutated by separate returned report: %#v", got)
	}
}

func TestSchemaEvaluatedRelease(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "alienctl",
		Release: cli.Release.SemVer("1.2.3"),
	}
	app := clitest.Compile(t, definition)
	proof := clitest.Schema(app)
	proof.Require(t, clitest.EvaluatedRelease("1.2.3"))
}

// FailsWith's nested expectation snapshot is verified against a real structured
// CLI failure.
func TestFailsWithSnapshotsExpectationsOnStructuredFailure(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--unrecognized"},
	}
	bad := clitest.Inspect(ctx, app, request)
	_, err := bad.Inspection()
	if err == nil {
		t.Fatal("expected real structured unknown-input failure, got (check 1): err is nil, want non-nil")
	}
	if len(cli.Diagnostics(err).Diagnostics) == 0 {
		t.Fatal("expected real structured unknown-input failure, got (check 2): len(cli.Diagnostics(err).Diagnostics) == 0 = true, want false")
	}

	nested := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present(),
	}
	snapshotted := clitest.FailsWith(nested...)
	nested[0] = clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present()
	bad.Require(t, snapshotted)
}

// Both complete ordering and incomplete absence are measured on CLI-produced
// diagnostics. They must not be inferred from a fabricated report's Truncated
// field or a private status enum.
func TestDiagnosticExactnessAndTruncationFromEmittedInspection(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("required-a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("required-b")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	complete := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	observed, err := complete.Inspection()
	if err == nil {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 2): observed.Truncated = true, want false")
	}
	if len(observed.Diagnostics) < 2 {
		t.Fatal("expected at least two fully observed missing-value diagnostics (check 3): len(observed.Diagnostics) < 2 = true, want false")
	}

	locators := make([]clitest.DiagnosticLocator, len(observed.Diagnostics))
	for i := range locators {
		locators[i] = clitest.DiagnosticAt(i)
	}
	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticsExactly(locators...))
	firstCode := observed.Diagnostics[0].Code
	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticAt(0).Code(firstCode))

	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	limited := clitest.Inspect(ctx, app, request)
	partial, limitedErr := limited.Inspection()
	if limitedErr == nil {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 1): limitedErr is nil, want non-nil")
	}
	if !partial.Truncated {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 2): partial.Truncated = false, want true")
	}
	if len(partial.Diagnostics) == 0 {
		t.Fatal("expected genuinely truncated CLI-produced diagnostics (check 3): len(partial.Diagnostics) == 0 = true, want false")
	}

	limited.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), clitest.DiagnosticAt(0).Code(partial.Diagnostics[0].Code))
	root := clitest.RootCommand()
	if len(partial.Commands[partial.Selection.Command.Root].Rules) != 0 {
		t.Fatalf("invalid missing-rule premise (check 1): len(partial.Commands[partial.Selection.Command.Root].Rules) = %d, want %d", len(partial.Commands[partial.Selection.Command.Root].Rules), 0)
	}
	if len(observed.Commands[observed.Selection.Command.Root].Rules) != 0 {
		t.Fatalf("invalid missing-rule premise (check 2): len(observed.Commands[observed.Selection.Command.Root].Rules) = %d, want %d", len(observed.Commands[observed.Selection.Command.Root].Rules), 0)
	}

	complete.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), root.Rule("missing").DoesNotExist(), root.Advisory("missing").DoesNotExist())
	if len(partial.Commands[partial.Selection.Command.Root].Examples) != 0 {
		t.Fatal("unexpected presented examples")
	}
	limited.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()), root.PresentedExamplesExactly(), root.Rule("missing").DoesNotExist(), root.Advisory("missing").DoesNotExist())
}

func TestCompleteDiagnosticsAndCompletionAreNotTruncated(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--missing"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	_, err := inspection.Inspection()
	if err == nil {
		t.Fatal("expected real unknown-flag failure")
	}
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present())
	completionRequest := cli.CompletionRequest{
		Args: []string{""},
		Cursor: cli.CompletionCursor{
			Argument: 0,
		},
	}
	completion := clitest.Complete(ctx, app, completionRequest)
	observedCompletion, completionErr := completion.Completion()
	if completionErr != nil {
		t.Fatal("expected nontruncated public Completion (check 1): completionErr is non-nil, want nil")
	}
	if observedCompletion.Truncated {
		t.Fatal("expected nontruncated public Completion (check 2): observedCompletion.Truncated = true, want false")
	}
}
