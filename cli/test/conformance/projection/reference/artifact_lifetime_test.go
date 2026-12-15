package conformance

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestStaticInvocationAndPresentationArtifactsKeepDistinctSemantics(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	definition := cli.Definition[config]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Flags.ValueFor(name).Long("name")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				batch.Command(cli.Command[struct{}]{Name: "dynamic"})
				return nil
			})
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)

	schema := app.Schema()
	reference, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll})
	if err != nil {
		t.Fatalf("Reference() error = %v", err)
	}
	if _, ok := schema.Commands[schema.Root]; !ok {
		t.Fatal("static Schema has no root command")
	}
	if _, ok := reference.Commands[reference.Root]; !ok {
		t.Fatal("static Reference has no root command")
	}
	for id, command := range schema.Commands {
		if command.Name == "dynamic" {
			t.Errorf("static Schema contains provider command %q with identity %d", command.Name, id)
		}
	}
	for id, command := range reference.Commands {
		if command.Name == "dynamic" {
			t.Errorf("static Reference contains provider command %q with identity %d", command.Name, id)
		}
	}

	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", "inspected"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v error=%v", inspection.Status, err)
	}
	providerInspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"dynamic"}})
	if err != nil || providerInspection.Status != cli.InspectionStatusReady {
		t.Fatalf("provider Inspect() status=%v error=%v", providerInspection.Status, err)
	}
	var inspectedName string
	for id, command := range providerInspection.Commands {
		if command.Name != "dynamic" {
			continue
		}
		if id == 0 {
			t.Error("dynamic inspection command identity is zero")
		}
		inspectedName = command.Name
	}
	if inspectedName != "dynamic" {
		t.Fatalf("Inspection dynamic command = %q, want dynamic", inspectedName)
	}
	rootInspection := inspection.Commands[inspection.Selection.Command.Root]
	if len(rootInspection.Values) != 1 {
		t.Fatalf("Inspection root values = %v", rootInspection.Values)
	}
	inspectedValue := inspection.Values[rootInspection.Values[0]]
	if inspectedValue.Representation == nil || inspectedValue.Representation.Kind != cli.ValueRepresentationText ||
		inspectedValue.Representation.Text != "inspected" {
		t.Fatalf("Inspection resolved representation = %#v, want inspected text", inspectedValue.Representation)
	}

	completion, err := app.Complete(t.Context(), cli.CompletionRequest{Args: []string{""}})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	var completedDynamic bool
	for _, item := range completion.Items {
		if item.Value == "dynamic" {
			completedDynamic = true
		}
	}
	if !completedDynamic {
		t.Fatalf("Completion presentation did not include the provider command: %#v", completion.Items)
	}

	// Presentation and invocation artifacts are not hidden query facades for
	// static artifacts. Re-obtaining each static artifact after both operations
	// still exposes only static declarations.
	againSchema := app.Schema()
	againReference, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll})
	if err != nil {
		t.Fatalf("second Reference() error = %v", err)
	}
	for id, command := range againSchema.Commands {
		if command.Name == "dynamic" {
			t.Errorf("later Schema contains invocation-only command %q identity %d", command.Name, id)
		}
	}
	for id, command := range againReference.Commands {
		if command.Name == "dynamic" {
			t.Errorf("later Reference contains invocation-only command %q identity %d", command.Name, id)
		}
	}
	if len(againSchema.Commands) != len(schema.Commands) {
		t.Errorf("Schema command population changed after invocation: before=%d after=%d", len(schema.Commands), len(againSchema.Commands))
	}
	if len(againReference.Commands) != len(reference.Commands) {
		t.Errorf("Reference command population changed after invocation: before=%d after=%d", len(reference.Commands), len(againReference.Commands))
	}
}

func TestRetainedArtifactsSurviveCallerFixtureMutationAndLaterOperations(t *testing.T) {
	t.Parallel()
	type config struct {
		Name  string
		Items []string
		Tag   string
	}
	examples := []cli.Example{{Description: "first", CommandLine: "tool --name first"}}
	translations := cli.Translations{"tool short": "outil court"}
	bundles := []cli.TranslationBundle{{Locale: "fr", Translations: translations}}
	aliases := cli.Aliases("kid")
	defaults := []string{"a", "b"}
	definition := cli.Definition[config]{
		Name:        "tool",
		Description: cli.Description{Short: "tool short"},
		Examples:    examples,
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles:       bundles,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Flags.ValueFor(name).Long("name")
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Values.Default(items, defaults)
			tag := root.Values.String(&root.Config.Tag)
			tagFlag := root.Flags.ValueFor(tag)
			tagFlag.Long("tag")
			tagFlag.CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(name)
				if !ok {
					return cli.CompletionContribution{}, nil
				}
				representation, ok := state.Representation()
				if !ok {
					return cli.CompletionContribution{}, nil
				}
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: representation.Text}}}, nil
			}).From(name)
			root.Subcommands.Command(cli.Command[struct{}]{Name: "child", Aliases: aliases})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)

	schema := app.Schema()
	options := cli.ReferenceOptions{
		Locale:     "fr",
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference, err := app.Reference(options)
	if err != nil {
		t.Fatalf("Reference() error = %v", err)
	}
	rootSchema := schema.Commands[schema.Root]
	if len(rootSchema.Values) != 3 {
		t.Fatalf("schema root values = %v", rootSchema.Values)
	}
	var itemsValue cli.ValueSchema
	for _, id := range rootSchema.Values {
		if schema.Values[id].Kind == cli.ValueDestinationSequence {
			itemsValue = schema.Values[id]
		}
	}
	if !itemsValue.HasStaticDefault || itemsValue.StaticDefault.Sequence == nil ||
		len(itemsValue.StaticDefault.Sequence.Elements) != 2 ||
		itemsValue.StaticDefault.Sequence.Elements[0].Text != "a" ||
		itemsValue.StaticDefault.Sequence.Elements[1].Text != "b" {
		t.Fatalf("schema sequence default = %#v", itemsValue.StaticDefault)
	}
	if reference.Commands[reference.Root].Description.Short != "outil court" {
		t.Fatalf("reference root description = %q, want localized text", reference.Commands[reference.Root].Description.Short)
	}
	var childReference cli.CommandReference
	for _, command := range reference.Commands {
		if command.Name == "child" {
			childReference = command
		}
	}
	if childReference.ID == 0 {
		t.Fatal("reference child command missing")
	}
	hasKidAlias := false
	for _, entry := range reference.CommandEntries {
		if entry.Name != "kid" || entry.Kind != cli.CommandEntryAlias {
			continue
		}
		if len(entry.TargetPath) != 0 && entry.TargetPath[len(entry.TargetPath)-1] == childReference.ID {
			hasKidAlias = true
		}
	}
	if !hasKidAlias {
		t.Fatalf("reference alias entries = %#v, want kid targeting child %d", reference.CommandEntries, childReference.ID)
	}
	if len(reference.Commands[reference.Root].Examples) != 1 ||
		reference.Commands[reference.Root].Examples[0].Description != "first" {
		t.Fatalf("reference examples = %#v", reference.Commands[reference.Root].Examples)
	}

	inspectionArgs := []string{"--name", "retained", "--tag", "tag-value"}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: inspectionArgs})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect() status=%v error=%v", inspection.Status, err)
	}
	completionArgs := []string{"--name", "completed", "--tag", ""}
	completionRequest := cli.CompletionRequest{
		Args:   completionArgs,
		Cursor: cli.CompletionCursor{Argument: 3},
	}
	completion, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}

	// Mutate every accessible caller fixture after the retained artifacts were
	// produced.
	examples[0].Description = "mutated"
	translations["tool short"] = "mutated short"
	bundles[0].Locale = "de"
	aliases[0].Name = "mutated-alias"
	defaults[0] = "mutated"
	inspectionArgs[1] = "caller-replacement"
	completionArgs[1] = "caller-replacement"

	// A later operation must not rewrite the retained results.
	if _, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", "later"}}); err != nil {
		t.Fatalf("later Inspect() error = %v", err)
	}
	if _, err := app.Complete(t.Context(), cli.CompletionRequest{Args: []string{"--name", "later", "--tag", ""}, Cursor: cli.CompletionCursor{Argument: 3}}); err != nil {
		t.Fatalf("later Complete() error = %v", err)
	}

	if reference.Commands[reference.Root].Description.Short != "outil court" {
		t.Error("retained Reference description changed after caller mutation")
	}
	if reference.Commands[reference.Root].Examples[0].Description != "first" {
		t.Error("retained Reference examples changed after caller mutation")
	}
	if len(reference.Commands) == 0 {
		t.Fatal("retained Reference lost its command population")
	}
	hasKidAlias = false
	for _, entry := range reference.CommandEntries {
		if entry.Name == "mutated-alias" {
			t.Error("retained Reference observed a mutated caller alias")
		}
		if entry.Name == "kid" && entry.Kind == cli.CommandEntryAlias {
			hasKidAlias = true
		}
	}
	if !hasKidAlias {
		t.Error("retained Reference lost its original caller alias")
	}
	if schema.Values[itemsValue.ID].StaticDefault.Sequence.Elements[0].Text != "a" {
		t.Error("retained Schema default changed after caller mutation")
	}

	rootInspection := inspection.Commands[inspection.Selection.Command.Root]
	inspected := inspection.Values[rootInspection.Values[0]]
	if inspected.Representation == nil || inspected.Representation.Text != "retained" {
		t.Errorf("retained Inspection representation = %#v, want retained", inspected.Representation)
	}
	var completed bool
	for _, item := range completion.Items {
		if item.Value == "completed" {
			completed = true
		}
		if item.Value == "caller-replacement" {
			t.Error("retained Completion observed mutated caller arguments")
		}
	}
	if !completed {
		t.Fatalf("retained Completion items = %#v, want completed candidate", completion.Items)
	}

	// The retained artifacts are safe for concurrent read while another
	// operation runs. This test is expected to be selected under -race.
	var group sync.WaitGroup
	var corrupt atomic.Bool
	for range 4 {
		group.Go(func() {
			for range 32 {
				if reference.Commands[reference.Root].Description.Short != "outil court" ||
					reference.Commands[reference.Root].Examples[0].Description != "first" ||
					schema.Values[itemsValue.ID].StaticDefault.Sequence.Elements[0].Text != "a" ||
					inspection.Values[rootInspection.Values[0]].Representation.Text != "retained" {
					corrupt.Store(true)
					return
				}
			}
		})
	}
	group.Go(func() {
		if _, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", "concurrent"}}); err != nil {
			t.Errorf("concurrent Inspect() error = %v", err)
		}
	})
	group.Wait()
	if corrupt.Load() {
		t.Fatal("retained artifact changed during concurrent read and later operation")
	}
}

func TestConcurrentPublicOperationsKeepTaggedInputsIsolated(t *testing.T) {
	t.Parallel()
	type config struct{ Name, Tag string }
	type runResult struct{ Name string }
	var mu sync.Mutex
	var runs []runResult
	definition := cli.Definition[config]{
		Name:            "tool",
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Flags.ValueFor(name).Long("name")
			tag := root.Values.String(&root.Config.Tag)
			tagFlag := root.Flags.ValueFor(tag)
			tagFlag.Long("tag")
			tagFlag.CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(name)
				if !ok {
					return cli.CompletionContribution{}, nil
				}
				representation, ok := state.Representation()
				if !ok {
					return cli.CompletionContribution{}, nil
				}
				return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: representation.Text}}}, nil
			}).From(name)
		},
		Run: func(_ context.Context, config *config) error {
			mu.Lock()
			runs = append(runs, runResult{Name: config.Name})
			mu.Unlock()
			return nil
		},
	}
	app := clitest.Compile(t, definition)

	const workers = 8
	const workerNames = "abcdefgh"
	inspections := make([]cli.Inspection, workers)
	completions := make([]cli.Completion, workers)
	var group sync.WaitGroup
	for index := range workers {
		group.Go(func() {
			runTag := "run-" + workerNames[index:index+1]
			if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--name", runTag}}); err != nil {
				t.Errorf("Run(%s) error = %v", runTag, err)
			}
			inspectTag := "inspect-" + workerNames[index:index+1]
			inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--name", inspectTag}})
			if err != nil {
				t.Errorf("Inspect(%s) error = %v", inspectTag, err)
				return
			}
			inspections[index] = inspection
			completeTag := "complete-" + workerNames[index:index+1]
			request := cli.CompletionRequest{
				Args:   []string{"--name", completeTag, "--tag", ""},
				Cursor: cli.CompletionCursor{Argument: 3},
			}
			completion, err := app.Complete(t.Context(), request)
			if err != nil {
				t.Errorf("Complete(%s) error = %v", completeTag, err)
				return
			}
			completions[index] = completion
			if _, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll}); err != nil {
				t.Errorf("Reference() error = %v", err)
			}
			_ = app.Schema()
		})
	}
	group.Wait()
	if t.Failed() {
		return
	}

	runNames := make(map[string]bool, len(runs))
	for _, result := range runs {
		runNames[result.Name] = true
	}
	for index := range workers {
		runTag := "run-" + string(rune('a'+index))
		if !runNames[runTag] {
			t.Errorf("Run observation for %q missing; observed %v", runTag, runNames)
		}
		inspectTag := "inspect-" + string(rune('a'+index))
		inspection := inspections[index]
		root := inspection.Commands[inspection.Selection.Command.Root]
		if len(root.Values) == 0 {
			t.Fatalf("Inspection %d has no values", index)
		}
		value := inspection.Values[root.Values[0]]
		if value.Representation == nil || value.Representation.Text != inspectTag {
			t.Errorf("Inspection %d representation = %#v, want %q", index, value.Representation, inspectTag)
		}
		completeTag := "complete-" + string(rune('a'+index))
		var found bool
		for _, item := range completions[index].Items {
			if item.Value == completeTag {
				found = true
			}
			if strings.HasPrefix(item.Value, "inspect-") || strings.HasPrefix(item.Value, "run-") {
				t.Errorf("Completion %d cross-contaminated value %q", index, item.Value)
			}
		}
		if !found {
			t.Errorf("Completion %d items = %#v, want %q", index, completions[index].Items, completeTag)
		}
	}
}

func TestRunSettlesOwnedSignalResourcesExactlyOnceAcrossSuccessCancelAndPanic(t *testing.T) {
	t.Parallel()
	type config struct{}
	type resourcePanic struct{ phase string }
	type phaseCase struct {
		name string
		run  func(t *testing.T, app cli.Application, opened <-chan struct{}, sentinel any)
	}
	cases := []phaseCase{
		{
			name: "success",
			run: func(t *testing.T, app cli.Application, opened <-chan struct{}, _ any) {
				t.Helper()
				if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
					t.Fatalf("Run(success) error = %v", err)
				}
				select {
				case <-opened:
				default:
				}
			},
		},
		{
			name: "cancel",
			run: func(t *testing.T, app cli.Application, opened <-chan struct{}, _ any) {
				t.Helper()
				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan error, 1)
				go func() { done <- app.Run(ctx, cli.RunRequest{}) }()
				select {
				case <-opened:
				case <-time.After(2 * time.Second):
					cancel()
					t.Fatal("signal source did not open before cancellation")
				}
				cancel()
				select {
				case err := <-done:
					if err == nil || !errors.Is(err, context.Canceled) {
						t.Fatalf("Run(cancel) error = %v, want context.Canceled", err)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("Run(cancel) did not return after cancellation")
				}
			},
		},
		{
			name: "panic",
			run: func(t *testing.T, app cli.Application, opened <-chan struct{}, sentinel any) {
				t.Helper()
				var recovered any
				func() {
					defer func() { recovered = recover() }()
					_ = app.Run(t.Context(), cli.RunRequest{})
				}()
				if recovered != sentinel {
					t.Fatalf("panic identity = %#v, want sentinel", recovered)
				}
				_ = opened
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var opens, closes atomic.Int32
			opened := make(chan struct{}, 1)
			sentinel := &resourcePanic{phase: test.name}
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[config]) {
					source := root.Signals.Source(cli.SignalSource[string]{
						Signals: []cli.SignalDescriptor[string]{{Signal: "reload", Fidelity: cli.SignalSourceDeliveryFidelityExact}},
						Open: func(context.Context) (cli.SignalStream[string], error) {
							opens.Add(1)
							select {
							case opened <- struct{}{}:
							default:
							}
							return cli.SignalStream[string]{
								Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
									<-ctx.Done()
									return cli.SignalNotification[string]{}, ctx.Err()
								},
								Close: func() error {
									closes.Add(1)
									return nil
								},
							}, nil
						},
					})
					root.Signals.Policy(root.Signals.Match.On(source.Signal("reload")).Each(), root.Signals.Action.Ignore())
				},
				Run: func(ctx context.Context, _ *config) error {
					switch test.name {
					case "success":
						return nil
					case "cancel":
						<-ctx.Done()
						return ctx.Err()
					case "panic":
						panic(sentinel)
					default:
						return nil
					}
				},
			}
			app := clitest.Compile(t, definition)
			test.run(t, app, opened, sentinel)
			if opens.Load() != 1 || closes.Load() != 1 {
				t.Fatalf("source open/close = %d/%d, want exactly 1/1", opens.Load(), closes.Load())
			}
			if active := opens.Load() - closes.Load(); active != 0 {
				t.Fatalf("post-return active signal resources = %d, want zero", active)
			}
		})
	}
}
