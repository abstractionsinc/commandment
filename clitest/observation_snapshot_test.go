package clitest_test

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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
