package clitest_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Every public result accessor returns a generated structural snapshot of one
// actual root. Re-acquiring the accessor after mutating the first snapshot
// proves detachment through the public API without touching private snapshot
// helpers. The generator's own fixture and type-check behavior is tested in
// snapshotgen.go.
func TestPublicRootSnapshotsDetachActualArtifacts(t *testing.T) {
	t.Parallel()

	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name: "snapshot-roots",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "serve",
			})
		},
	}
	app := clitest.Compile(t, definition)

	t.Run("Inspection", func(t *testing.T) {
		t.Parallel()
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		first, err := proof.Inspection()
		if err != nil {
			t.Fatal("invalid Inspection premise (check 1): err is non-nil, want nil")
		}
		if len(first.CommandOrder) == 0 {
			t.Fatal("invalid Inspection premise (check 2): len(first.CommandOrder) == 0 = true, want false")
		}
		if len(first.Commands) == 0 {
			t.Fatal("invalid Inspection premise (check 3): len(first.Commands) == 0 = true, want false")
		}

		first.CommandOrder[0] = 0
		first.Commands[first.CommandOrder[0]] = cli.CommandInspection{
			Name: "mutated",
		}
		second, err := proof.Inspection()
		if err != nil {
			t.Fatal("mutating Inspection snapshot changed retained state (check 1): err is non-nil, want nil")
		}
		if second.CommandOrder[0] == 0 {
			t.Fatal("mutating Inspection snapshot changed retained state (check 2): second.CommandOrder[0] == 0 = true, want false")
		}
		if len(second.Commands) == 0 {
			t.Fatal("mutating Inspection snapshot changed retained state (check 3): len(second.Commands) == 0 = true, want false")
		}
	})

	t.Run("Completion", func(t *testing.T) {
		t.Parallel()
		native := nativeCompletionRoot(t)
		first, err := native.Completion()
		if err != nil {
			t.Fatal("invalid Completion premise (check 1): err is non-nil, want nil")
		}
		if len(first.NativeRequests) != 1 {
			t.Fatalf("invalid Completion premise (check 2): len(first.NativeRequests) = %d, want %d", len(first.NativeRequests), 1)
		}
		if len(first.Targets) == 0 {
			t.Fatal("invalid Completion premise (check 3): len(first.Targets) == 0 = true, want false")
		}

		first.NativeRequests[0].TargetIndex = 99
		first.Targets[0].Kind = cli.CompletionTargetEndOfOptions
		second, err := native.Completion()
		if err != nil {
			t.Fatal("mutating Completion snapshot changed retained state (check 1): err is non-nil, want nil")
		}
		if len(second.NativeRequests) != 1 {
			t.Fatalf("mutating Completion snapshot changed retained state (check 2): len(second.NativeRequests) = %d, want %d", len(second.NativeRequests), 1)
		}
		if second.NativeRequests[0].TargetIndex == 99 {
			t.Fatal("mutating Completion snapshot changed retained state (check 3): second.NativeRequests[0].TargetIndex == 99 = true, want false")
		}
		if second.Targets[0].Kind == cli.CompletionTargetEndOfOptions {
			t.Fatal("mutating Completion snapshot changed retained state (check 4): second.Targets[0].Kind == cli.CompletionTargetEndOfOptions = true, want false")
		}
	})

	t.Run("Completion native filters", func(t *testing.T) {
		t.Parallel()
		type config struct{ File string }
		extensions := []string{".yaml", ".yml"}
		definition := cli.Definition[config]{
			Name: "native-filters",
			Declare: func(cb *cli.CommandBuilder[config]) {
				cb.Flags.String(&cb.Config.File).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					return cli.CompletionContribution{Native: &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: extensions,
					}}, nil
				}).Long("file")
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.CompletionRequest{
			Args:   []string{"--file", ""},
			Cursor: cli.CompletionCursor{Argument: 1},
			Client: cli.CompletionClient{Capabilities: cli.CompletionClientCapabilities{
				Native: cli.CompletionNativeCapabilities{Files: true, FileExtensions: true},
			}},
		}
		proof := clitest.Complete(t.Context(), app, request)
		first, err := proof.Completion()
		if err != nil || len(first.NativeRequests) != 1 {
			t.Fatalf("native filter premise: requests=%+v, err=%v", first.NativeRequests, err)
		}
		want := []string{".yaml", ".yml"}
		if !slices.Equal(first.NativeRequests[0].Extensions, want) {
			t.Fatalf("native filter = %q, want %q", first.NativeRequests[0].Extensions, want)
		}
		extensions[0] = ".json"
		first.NativeRequests[0].Extensions[1] = ".txt"
		second, err := proof.Completion()
		if err != nil || len(second.NativeRequests) != 1 {
			t.Fatalf("second native filter snapshot: requests=%+v, err=%v", second.NativeRequests, err)
		}
		if !slices.Equal(second.NativeRequests[0].Extensions, want) {
			t.Errorf("native filter snapshot = %q, want %q", second.NativeRequests[0].Extensions, want)
		}
	})

	t.Run("Schema", func(t *testing.T) {
		t.Parallel()
		schema := clitest.Schema(app)
		first := schema.Schema()
		if len(first.CommandOrder) == 0 {
			t.Fatal("invalid Schema premise (check 1): len(first.CommandOrder) == 0 = true, want false")
		}
		if len(first.Commands) == 0 {
			t.Fatal("invalid Schema premise (check 2): len(first.Commands) == 0 = true, want false")
		}

		first.CommandOrder[0] = 0
		first.Commands[first.CommandOrder[0]] = cli.CommandSchema{
			Name: "mutated",
		}
		proofSchema := clitest.Schema(app)
		second := proofSchema.Schema()
		if second.CommandOrder[0] == 0 {
			t.Fatal("mutating Schema snapshot changed retained state (check 1): second.CommandOrder[0] == 0 = true, want false")
		}
		if len(second.Commands) == 0 {
			t.Fatal("mutating Schema snapshot changed retained state (check 2): len(second.Commands) == 0 = true, want false")
		}
	})

	t.Run("Reference", func(t *testing.T) {
		t.Parallel()
		proof := clitest.Reference(app, cli.ReferenceOptions{})
		first, err := proof.Reference()
		if err != nil {
			t.Fatal("invalid Reference premise (check 1): err is non-nil, want nil")
		}
		if len(first.CommandOrder) == 0 {
			t.Fatal("invalid Reference premise (check 2): len(first.CommandOrder) == 0 = true, want false")
		}
		if len(first.Commands) == 0 {
			t.Fatal("invalid Reference premise (check 3): len(first.Commands) == 0 = true, want false")
		}

		first.CommandOrder[0] = 0
		first.Commands[first.CommandOrder[0]] = cli.CommandReference{
			Name: "mutated",
		}
		second, err := proof.Reference()
		if err != nil {
			t.Fatal("mutating Reference snapshot changed retained state (check 1): err is non-nil, want nil")
		}
		if second.CommandOrder[0] == 0 {
			t.Fatal("mutating Reference snapshot changed retained state (check 2): second.CommandOrder[0] == 0 = true, want false")
		}
		if len(second.Commands) == 0 {
			t.Fatal("mutating Reference snapshot changed retained state (check 3): len(second.Commands) == 0 = true, want false")
		}
	})

	t.Run("DiagnosticReport", func(t *testing.T) {
		t.Parallel()
		bad := cli.Definition[struct{}]{
			Name: "invalid-declaration",
			Declare: func(root *cli.CommandBuilder[struct{}]) {
				root.Arguments.Form(nil)
			},
		}
		proof := clitest.CompileFails(t, bad)
		first := proof.Report()
		if len(first.Diagnostics) == 0 {
			t.Fatalf("invalid DiagnosticReport premise: %+v", first)
		}
		first.Diagnostics[0].Suggestions = append(first.Diagnostics[0].Suggestions, "mutated")
		first.Diagnostics = append(first.Diagnostics, first.Diagnostics[0])
		second := proof.Report()
		if len(second.Diagnostics) != 1 || len(second.Diagnostics[0].Suggestions) != 0 {
			t.Fatalf("mutating DiagnosticReport snapshot changed retained state: %+v", second)
		}
	})

	t.Run("ResponseFile", func(t *testing.T) {
		t.Parallel()
		request := cli.ResponseFileRequest{
			Path: "root",
		}
		files := clitest.ResponseFiles{
			Loads: map[cli.ResponseFileRequest]cli.ResponseFile{
				request: {
					Key:     "root",
					Content: []byte("content"),
				},
			},
		}
		access := files.Access()
		ctx := t.Context()
		first, err := access.Load(ctx, request)
		if err != nil {
			t.Fatal("invalid ResponseFile premise (check 1): err is non-nil, want nil")
		}
		if string(first.Content) != "content" {
			t.Fatal("invalid ResponseFile premise (check 2): string(first.Content) != \"content\" = true, want false")
		}

		first.Content[0] = 'X'
		secondAccess := files.Access()
		second, err := secondAccess.Load(ctx, request)
		if err != nil {
			t.Fatal("mutating ResponseFile snapshot changed retained state (check 1): err is non-nil, want nil")
		}
		if string(second.Content) != "content" {
			t.Fatal("mutating ResponseFile snapshot changed retained state (check 2): string(second.Content) != \"content\" = true, want false")
		}
	})

	t.Run("CompletionContribution", func(t *testing.T) {
		t.Parallel()
		request := cli.ResponseFileCompletionRequest{
			Path: "root",
		}
		files := clitest.ResponseFiles{
			Completions: map[cli.ResponseFileCompletionRequest]cli.CompletionContribution{
				request: {
					Candidates: []cli.CompletionCandidate{{
						Value:       "candidate",
						Replacement: []string{"candidate"},
					}},
					Native: &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativePaths,
					},
				},
			},
		}
		access := files.Access()
		ctx := t.Context()
		first, err := access.Complete(ctx, request)
		if err != nil {
			t.Fatal("invalid CompletionContribution premise (check 1): err is non-nil, want nil")
		}
		if len(first.Candidates) != 1 {
			t.Fatalf("invalid CompletionContribution premise (check 2): len(first.Candidates) = %d, want %d", len(first.Candidates), 1)
		}
		if first.Native == nil {
			t.Fatal("invalid CompletionContribution premise (check 3): first.Native is nil, want non-nil")
		}

		first.Candidates[0].Replacement[0] = "mutated"
		first.Native.Kind = cli.CompletionNativeEnvironmentVariables
		secondAccess := files.Access()
		second, err := secondAccess.Complete(ctx, request)
		if err != nil {
			t.Fatal("mutating CompletionContribution snapshot changed retained state (check 1): err is non-nil, want nil")
		}
		if second.Candidates[0].Replacement[0] != "candidate" {
			t.Fatal("mutating CompletionContribution snapshot changed retained state (check 2): second.Candidates[0].Replacement[0] != \"candidate\" = true, want false")
		}
		if second.Native.Kind != cli.CompletionNativePaths {
			t.Fatalf("mutating CompletionContribution snapshot changed retained state (check 3): second.Native.Kind = %v, want %v", second.Native.Kind, cli.CompletionNativePaths)
		}
	})

	t.Run("Localization", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "localized",
			Localization: cli.Localization{
				DefaultLocale: "en",
				Bundles: []cli.TranslationBundle{{
					Locale:       "fr",
					Translations: cli.Translations{"static": "translated"},
				}},
			},
		}
		localized := clitest.Compile(t, definition)
		schema := clitest.Schema(localized)
		first := schema.Schema().Localization
		if len(first.Bundles) != 1 || first.Bundles[0].Translations["static"] != "translated" {
			t.Fatalf("invalid Localization premise: %+v", first)
		}
		first.Bundles[0].Translations["static"] = "mutated"
		localizedSchema := clitest.Schema(localized)
		second := localizedSchema.Schema().Localization
		if second.Bundles[0].Translations["static"] != "translated" {
			t.Fatalf("mutating Localization snapshot changed retained state: %+v", second)
		}
	})
}

func nativeCompletionRoot(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct{ Item string }
	definition := cli.Definition[config]{
		Name: "native-root",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "alpha",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Item).CompleteBy(complete).FallbackTo(cli.CompletionNativeDirectories).Long("item")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"--item", "b"},
		Cursor: cli.CompletionCursor{
			Argument: 1,
			Byte:     1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Native: cli.CompletionNativeCapabilities{
					Directories: true,
				},
			},
		},
	}
	return clitest.Complete(ctx, app, request)
}

// Compilation checks the public shapes retained by handwritten snapshots.
// A changed field or nested record requires a new ownership decision. Provider
// interfaces, callbacks, native signal identities and time.Time retain their
// own contracts. Public behavior tests independently check mutable storage.
var (
	_ struct {
		Args                   []string
		Env                    cli.Env
		WorkingDirectory       string
		ResponseFiles          cli.ResponseFileAccess
		Defaults               []cli.DefaultProvider
		Facts                  []cli.FactProvider
		SignalHostCapabilities cli.SignalHostCapabilities
		Locale                 cli.Locale
		Limits                 cli.AnalysisLimits
	} = cli.InspectionRequest{}
	_ struct {
		Args             []string
		ObservedInput    *cli.CompletionInputObservation
		Cursor           cli.CompletionCursor
		Trigger          cli.CompletionTrigger
		Env              cli.Env
		WorkingDirectory string
		ResponseFiles    cli.ResponseFileAccess
		Defaults         []cli.DefaultProvider
		Facts            []cli.FactProvider
		Locale           cli.Locale
		Visibility       cli.CompletionVisibility
		Client           cli.CompletionClient
		Limits           cli.AnalysisLimits
		Limit            int
	} = cli.CompletionRequest{}
	_ struct {
		Words           []cli.CompletionObservedWord
		Topology        cli.CompletionArgvTopology
		ExactArgvPrefix int
		Cursor          cli.CompletionObservedCursor
	} = cli.CompletionInputObservation{}
	_ struct {
		Value    string
		Fidelity cli.CompletionInputFidelity
	} = cli.CompletionObservedWord{}
	_ struct {
		Word  int
		Byte  int
		Space cli.CompletionCursorSpace
	} = cli.CompletionObservedCursor{}
	_ struct {
		Argument int
		Byte     int
	} = cli.CompletionCursor{}
	_ struct {
		Kind      cli.CompletionTriggerKind
		Character rune
	} = cli.CompletionTrigger{}
	_ struct {
		Name  string
		Value string
	} = cli.EnvEntry{}
	_ struct {
		Load     cli.ResponseFileLoader
		Complete cli.ResponseFileCompleter
	} = cli.ResponseFileAccess{}
	_ struct {
		Diagnostics   int
		ResponseFiles cli.ResponseFileLimits
	} = cli.AnalysisLimits{}
	_ struct {
		Depth             int
		SourceBytes       int
		TotalSourceBytes  int
		TotalTokens       int
		TokenBytes        int
		IncludeReferences int
	} = cli.ResponseFileLimits{}
	_ struct {
		Name         string
		Version      string
		Shell        cli.CompletionShell
		Match        cli.CompletionMatchOptions
		Ranking      cli.CompletionRankingMode
		Capabilities cli.CompletionClientCapabilities
	} = cli.CompletionClient{}
	_ struct {
		Family  cli.ShellFamily
		Version string
	} = cli.CompletionShell{}
	_ struct {
		Mode             cli.CompletionMatchMode
		Case             cli.CompletionCaseMode
		Fields           []cli.CompletionMatchField
		IgnoreDiacritics bool
	} = cli.CompletionMatchOptions{}
	_ struct {
		Descriptions     bool
		Details          bool
		Groups           bool
		CandidateKinds   bool
		MatchRanges      bool
		CommitCharacters bool
		Messages         bool
		Delegation       bool
		Native           cli.CompletionNativeCapabilities
		RefreshOnInput   bool
	} = cli.CompletionClientCapabilities{}
	_ struct {
		FileExtensions       bool
		DirectoryRoot        bool
		Paths                bool
		Files                bool
		Directories          bool
		Executables          bool
		Users                bool
		Hosts                bool
		EnvironmentVariables bool
	} = cli.CompletionNativeCapabilities{}
	_ struct {
		Locale     cli.Locale
		Visibility cli.ReferenceVisibility
		Order      cli.ReferenceOrder
		Release    string
	} = cli.ReferenceOptions{}
	_ struct {
		RequireCompleteLocales         []cli.Locale
		RequireExactLocales            []cli.Locale
		RuntimeSources                 []string
		RejectUnreferencedTranslations bool
		RejectSharedSources            bool
		AllowedSharedSources           []string
	} = clitest.LocalizationPolicy{}
	_ struct {
		Signal       int
		Classes      cli.SignalClass
		Reserved     bool
		Capabilities cli.SignalSourceCapabilities
		Fidelity     cli.SignalSourceDeliveryFidelity
	} = cli.SignalDescriptor[int]{}
	_ struct {
		ProcessID int
		UserID    int
		Code      int
	} = cli.SignalSender{}
	_ struct {
		Signal     int
		Origin     cli.SignalOrigin
		Sender     *cli.SignalSender
		ObservedAt time.Time
	} = cli.SignalNotification[int]{}
	_ struct {
		Kind         cli.SignalSubscriptionEventKind
		Revision     cli.SignalWatchRevision
		Notification cli.SignalNotification[int]
		Err          error
	} = cli.SignalSubscriptionEvent[int]{}
	_ struct {
		Revision cli.SignalWatchRevision
		Signals  []int
	} = clitest.SignalWatchState[int]{}
)
