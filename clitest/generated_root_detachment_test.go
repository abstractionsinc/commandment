package clitest_test

import (
	"context"
	"testing"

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
