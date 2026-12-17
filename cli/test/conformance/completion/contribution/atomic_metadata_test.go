package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// All three callbacks return valid local contributions. The middle draft
// cannot coexist with the first in two cases. Its metadata must not leak.
func TestAtomicContributionMetadata(t *testing.T) {
	t.Parallel()
	for _, conflict := range []string{"spacing", "range", "none"} {
		t.Run(conflict, func(t *testing.T) {
			t.Parallel()
			type config struct{ A, B, C string }
			var calls []string
			first := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{{Value: "pre-first", GroupID: "first"}},
				Groups:     []cli.CompletionGroup{{ID: "first", Label: "First", Priority: 1}},
				Messages:   []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "first message"}},
				Spacing:    cli.CompletionSpacingNoSpace,
				Native:     &cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}},
			}
			middle := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{{Value: "pre-middle", GroupID: "middle", Priority: 100}},
				Groups:     []cli.CompletionGroup{{ID: "middle", Label: "Middle", Priority: 2}},
				Messages:   []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "middle message"}},
				Spacing:    cli.CompletionSpacingNoSpace,
				Native:     &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Directory: "configs"},
				Truncated:  true, RefreshOnInput: true,
			}
			last := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{{Value: "pre-last", GroupID: "last", Spacing: cli.CompletionSpacingAppendSpace}},
				Groups:     []cli.CompletionGroup{{ID: "last", Label: "Last", Priority: 3}},
				Messages:   []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "last message"}},
				Spacing:    cli.CompletionSpacingNoSpace,
				Native:     &cli.CompletionNativeIntent{Kind: cli.CompletionNativeExecutables, Mode: cli.CompletionNativeAlways},
			}
			switch conflict {
			case "spacing":
				middle.Spacing = cli.CompletionSpacingDefault
			case "range":
				middle.Replace = &cli.CompletionRange{Start: 1, End: 3}
			}
			callback := func(name string, contribution cli.CompletionContribution) cli.ValueCompleter[config] {
				return func(_ context.Context, _ *config, req cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					calls = append(calls, name)
					if req.Text != "pre" || req.Cursor != 3 || req.Replace != (cli.CompletionRange{Start: 0, End: 3}) {
						t.Errorf("callback %s request=%+v", name, req)
					}
					return contribution, nil
				}
			}
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
				root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
					f.String(&f.Config.A, "first").CompleteBy(callback("first", first))
				})
				root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
					f.String(&f.Config.B, "middle").CompleteBy(callback("middle", middle))
				})
				root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
					f.String(&f.Config.C, "last").CompleteBy(callback("last", last))
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("invalid fixture: %v %+v", err, cli.Diagnostics(err))
			}
			request := cli.CompletionRequest{Args: []string{"pre"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 3}, Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}, Capabilities: cli.CompletionClientCapabilities{Groups: true, Messages: true, RefreshOnInput: true, Native: cli.CompletionNativeCapabilities{Files: true, Directories: true, Executables: true, FileExtensions: true, DirectoryRoot: true}}}}
			got, err := app.Complete(t.Context(), request)
			first.Native.Extensions[0] = ".json"
			if !slices.Equal(calls, []string{"first", "middle", "last"}) {
				t.Fatalf("calls=%v", calls)
			}
			if len(got.Targets) != 3 {
				t.Fatalf("targets=%+v", got.Targets)
			}
			for i, name := range []string{"first", "middle", "last"} {
				if got.Targets[i].Name != name {
					t.Errorf("target %d=%+v want %s", i, got.Targets[i], name)
				}
			}
			wantValues := []string{"pre-first", "pre-last"}
			wantIndexes := []int{0, 2}
			wantGroups := []cli.CompletionGroup{first.Groups[0], last.Groups[0]}
			wantMessages := []cli.CompletionMessage{first.Messages[0], last.Messages[0]}
			wantNative := []cli.CompletionNativeRequest{{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}, TargetIndex: 0}, {Kind: cli.CompletionNativeExecutables, Mode: cli.CompletionNativeAlways, TargetIndex: 2}}
			rejected := conflict != "none"
			if !rejected {
				wantValues = []string{"pre-first", "pre-middle", "pre-last"}
				wantIndexes = []int{0, 1, 2}
				wantGroups = []cli.CompletionGroup{first.Groups[0], middle.Groups[0], last.Groups[0]}
				wantMessages = []cli.CompletionMessage{first.Messages[0], middle.Messages[0], last.Messages[0]}
				wantNative = []cli.CompletionNativeRequest{{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways, Extensions: []string{".yaml", ".yml"}, TargetIndex: 0}, {Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeAlways, Directory: "configs", TargetIndex: 1}, {Kind: cli.CompletionNativeExecutables, Mode: cli.CompletionNativeAlways, TargetIndex: 2}}
			}
			if len(got.Items) != len(wantValues) {
				t.Fatalf("items=%+v", got.Items)
			}
			for i, item := range got.Items {
				wantSpacing := cli.CompletionSpacingDefault
				if wantIndexes[i] == 2 {
					wantSpacing = cli.CompletionSpacingAppendSpace
				}
				if item.Value != wantValues[i] || item.GroupID != wantGroups[i].ID || !slices.Equal(item.TargetIndexes, []int{wantIndexes[i]}) || item.Spacing != wantSpacing {
					t.Errorf("item[%d]=%+v want %s target %d group %s spacing %v", i, item, wantValues[i], wantIndexes[i], wantGroups[i].ID, wantSpacing)
				}
			}
			nativeEqual := slices.EqualFunc(got.NativeRequests, wantNative, func(got, want cli.CompletionNativeRequest) bool {
				return got.Kind == want.Kind && got.Mode == want.Mode &&
					got.TargetIndex == want.TargetIndex && got.Required == want.Required &&
					got.Conditional == want.Conditional && got.Directory == want.Directory &&
					slices.Equal(got.Extensions, want.Extensions)
			})
			if !slices.Equal(got.Groups, wantGroups) || !slices.Equal(got.Messages, wantMessages) || !nativeEqual {
				t.Errorf("groups=%+v messages=%+v native=%+v", got.Groups, got.Messages, got.NativeRequests)
			}
			if got.Replace != (cli.CompletionSpan{Argument: 0, Start: 0, End: 3}) || got.Spacing != cli.CompletionSpacingNoSpace || got.Partial != rejected || (err != nil) != rejected || got.Truncated == rejected || got.RefreshOnInput == rejected || got.DiagnosticsTruncated || got.Delegation != nil {
				t.Errorf("result=%+v error=%v", got, err)
			}
			if rejected {
				if len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
					t.Errorf("diagnostics=%+v", got.Diagnostics)
				}
				report := cli.Diagnostics(err)
				if report.Truncated || len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
					t.Errorf("report=%+v", report)
				}
			} else if len(got.Diagnostics) != 0 {
				t.Errorf("diagnostics=%+v", got.Diagnostics)
			}
		})
	}
}
