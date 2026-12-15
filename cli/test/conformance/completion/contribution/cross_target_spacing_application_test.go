package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCompletionCrossTargetApplicationSpacing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		firstNative  bool
		secondNative bool
		reverse      bool
		override     bool
		reject       bool
	}{
		{name: "independent items"},
		{name: "reverse spacing", reverse: true},
		{name: "explicit item override", override: true},
		{name: "first native", firstNative: true},
		{name: "second native", secondNative: true},
		{name: "conflicting native", firstNative: true, secondNative: true, reject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ First, Second string }
			firstSpacing, secondSpacing := cli.CompletionSpacingAppendSpace, cli.CompletionSpacingNoSpace
			if tc.reverse {
				firstSpacing, secondSpacing = secondSpacing, firstSpacing
			}
			first := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{Value: "value-first"}},
					Spacing:    firstSpacing,
				}
				if tc.firstNative {
					contribution.Native = &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeFiles,
						Mode: cli.CompletionNativeAlways,
					}
				}
				return contribution, nil
			}
			second := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				candidate := cli.CompletionCandidate{Value: "value-second"}
				if tc.override {
					candidate.Spacing = firstSpacing
				}
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{candidate},
					Spacing:    secondSpacing,
				}
				if tc.secondNative {
					contribution.Native = &cli.CompletionNativeIntent{
						Kind: cli.CompletionNativeDirectories,
						Mode: cli.CompletionNativeAlways,
					}
				}
				return contribution, nil
			}
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					firstValue := root.Values.String(&root.Config.First)
					secondValue := root.Values.String(&root.Config.Second)
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(firstValue, "first").CompleteBy(first)
					})
					root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
						form.ValueFor(secondValue, "second").CompleteBy(second)
					})
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{
				Args:   []string{"value-"},
				Cursor: cli.CompletionCursor{Argument: 0, Byte: 6},
				Client: cli.CompletionClient{
					Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix},
					Capabilities: cli.CompletionClientCapabilities{
						Native: cli.CompletionNativeCapabilities{Files: true, Directories: true},
					},
				},
			}
			result, err := app.Complete(t.Context(), request)
			if tc.reject {
				if err == nil || !result.Partial || len(result.Items) != 1 || result.Items[0].Value != "value-first" || len(result.NativeRequests) != 1 || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
					t.Fatalf("result = %+v, error = %v; want only first contribution with incompatibility diagnostic", result, err)
				}
			} else if err != nil || result.Partial || len(result.Items) != 2 {
				t.Fatalf("result = %+v, error = %v; want both contributions", result, err)
			}
			for _, item := range result.Items {
				effective := item.Spacing
				if effective == cli.CompletionSpacingDefault {
					effective = result.Spacing
				}
				want := firstSpacing
				if item.Value == "value-second" && !tc.override {
					want = secondSpacing
				}
				if effective != want {
					t.Fatalf("effective spacing for %s = %v, want %v", item.Value, effective, want)
				}
			}
			if tc.firstNative || tc.secondNative {
				want := firstSpacing
				if !tc.firstNative {
					want = secondSpacing
				}
				if len(result.NativeRequests) != 1 || result.Spacing != want {
					t.Fatalf("native requests = %+v, spacing = %v; want one request with spacing %v", result.NativeRequests, result.Spacing, want)
				}
			}
		})
	}
}
