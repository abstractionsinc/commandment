package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestCompletionTargetReplacementComposition(t *testing.T) {
	t.Parallel()
	full := cli.CompletionRange{Start: 0, End: 2}
	suffix := cli.CompletionRange{Start: 1, End: 2}
	prefix := cli.CompletionRange{Start: 0, End: 1}
	files := cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeAlways}
	fallback := cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: cli.CompletionNativeOnNoMatch}
	candidate := func(value string, replace *cli.CompletionRange) cli.CompletionContribution {
		return cli.CompletionContribution{Replace: replace, Candidates: []cli.CompletionCandidate{{Value: value}}}
	}
	message := cli.CompletionMessage{Kind: cli.CompletionMessageInformation, Text: "no matching items"}
	for _, tc := range []struct {
		name                             string
		left, right                      cli.CompletionContribution
		filtered, native                 bool
		wantRange                        cli.CompletionRange
		wantValues, wantEdits            []string
		wantNative, wantMessage, invalid bool
	}{
		{name: "default both", left: candidate("A", nil), right: candidate("B", nil), wantRange: full, wantValues: []string{"A", "B"}, wantEdits: []string{"A", "B"}},
		{name: "suffix both", left: candidate("A", &suffix), right: candidate("B", &suffix), wantRange: suffix, wantValues: []string{"A", "B"}, wantEdits: []string{"xA", "xB"}},
		{name: "default then suffix", left: candidate("A", nil), right: candidate("B", &suffix), wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}, invalid: true},
		{name: "suffix then default", left: candidate("A", &suffix), right: candidate("B", nil), wantRange: suffix, wantValues: []string{"A"}, wantEdits: []string{"xA"}, invalid: true},
		{name: "explicit full then suffix", left: candidate("A", &full), right: candidate("B", &suffix), wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}, invalid: true},
		{name: "different nondefault", left: candidate("A", &suffix), right: candidate("B", &prefix), wantRange: suffix, wantValues: []string{"A"}, wantEdits: []string{"xA"}, invalid: true},
		{name: "empty span then default", left: cli.CompletionContribution{Replace: &suffix, Messages: []cli.CompletionMessage{message}}, right: candidate("B", nil), wantRange: full, wantValues: []string{"B"}, wantEdits: []string{"B"}, wantMessage: true},
		{name: "default then empty span", left: candidate("A", nil), right: cli.CompletionContribution{Replace: &suffix, Messages: []cli.CompletionMessage{message}}, wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}, wantMessage: true},
		{name: "filtered then default", left: candidate("other", &suffix), right: candidate("xy-B", nil), filtered: true, wantRange: full, wantValues: []string{"xy-B"}, wantEdits: []string{"xy-B"}},
		{name: "default then filtered", left: candidate("xy-A", nil), right: candidate("other", &suffix), filtered: true, wantRange: full, wantValues: []string{"xy-A"}, wantEdits: []string{"xy-A"}},
		{name: "native first", left: cli.CompletionContribution{Native: &files, Replace: &suffix}, right: candidate("B", nil), native: true, wantRange: suffix, wantNative: true, invalid: true},
		{name: "native second", left: candidate("A", nil), right: cli.CompletionContribution{Native: &files, Replace: &suffix}, native: true, wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}, invalid: true},
		{name: "unsupported native", left: candidate("A", nil), right: cli.CompletionContribution{Native: &files, Replace: &suffix}, wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}},
		{name: "target-local native fallback", left: candidate("A", nil), right: cli.CompletionContribution{Native: &fallback, Replace: &suffix}, native: true, wantRange: full, wantValues: []string{"A"}, wantEdits: []string{"A"}, invalid: true},
		{name: "matching native", left: candidate("A", &suffix), right: cli.CompletionContribution{Native: &files, Replace: &suffix}, native: true, wantRange: suffix, wantValues: []string{"A"}, wantEdits: []string{"xA"}, wantNative: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type config struct{ A, B string }
			calls := [2]int{}
			callback := func(index int, contribution cli.CompletionContribution) cli.ValueCompleter[config] {
				return func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					calls[index]++
					if request.Text != "xy" || request.Cursor != 2 || request.Replace != full {
						t.Errorf("request = %+v", request)
					}
					return contribution, nil
				}
			}
			definition := cli.Definition[config]{
				Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.String(&f.Config.A, "A").CompleteBy(callback(0, tc.left)) })
					root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.String(&f.Config.B, "B").CompleteBy(callback(1, tc.right)) })
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			mode := cli.CompletionMatchModeUnfiltered
			if tc.filtered {
				mode = cli.CompletionMatchModePrefix
			}
			completionRequest := cli.CompletionRequest{
				Args: []string{"xy"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 2},
				Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource, Match: cli.CompletionMatchOptions{Mode: mode}, Capabilities: cli.CompletionClientCapabilities{Messages: true, Native: cli.CompletionNativeCapabilities{Files: tc.native}}},
			}
			result, err := app.Complete(t.Context(), completionRequest)
			if calls != [2]int{1, 1} || len(result.Targets) != 2 {
				t.Fatalf("calls=%v targets=%v", calls, result.Targets)
			}
			if result.Replace != (cli.CompletionSpan{Argument: 0, Start: tc.wantRange.Start, End: tc.wantRange.End}) {
				t.Fatalf("span=%+v want=%+v", result.Replace, tc.wantRange)
			}
			values := make([]string, 0, len(result.Items))
			edits := make([]string, 0, len(result.Items))
			for _, item := range result.Items {
				values = append(values, item.Value)
				edits = append(edits, "xy"[:result.Replace.Start]+item.Value+"xy"[result.Replace.End:])
				wantTarget := 0
				if item.Value == "B" || item.Value == "xy-B" {
					wantTarget = 1
				}
				if !slices.Equal(item.TargetIndexes, []int{wantTarget}) {
					t.Errorf("item target=%v want=%d", item.TargetIndexes, wantTarget)
				}
			}
			if !slices.Equal(values, tc.wantValues) || !slices.Equal(edits, tc.wantEdits) {
				t.Errorf("values=%q edits=%q want=%q %q", values, edits, tc.wantValues, tc.wantEdits)
			}
			if (len(result.NativeRequests) == 1) != tc.wantNative || len(result.NativeRequests) > 1 || (len(result.Messages) == 1) != tc.wantMessage || len(result.Messages) > 1 {
				t.Errorf("native=%v messages=%v", result.NativeRequests, result.Messages)
			}
			if tc.wantNative {
				wantTarget := 0
				if tc.right.Native != nil {
					wantTarget = 1
				}
				if len(result.NativeRequests) != 1 || result.NativeRequests[0].TargetIndex != wantTarget || result.NativeRequests[0].Kind != cli.CompletionNativeFiles {
					t.Errorf("native=%v want target %d", result.NativeRequests, wantTarget)
				}
			}
			if tc.wantMessage && (len(result.Messages) != 1 || result.Messages[0] != message) {
				t.Errorf("messages=%v", result.Messages)
			}
			if result.Partial != tc.invalid || (err != nil) != tc.invalid || result.Truncated || result.DiagnosticsTruncated {
				t.Errorf("partial=%t error=%v truncated=%t diagnostic-truncated=%t", result.Partial, err, result.Truncated, result.DiagnosticsTruncated)
			}
			if tc.invalid {
				if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
					t.Errorf("diagnostics=%v", result.Diagnostics)
				}
			} else if len(result.Diagnostics) != 0 {
				t.Errorf("diagnostics=%v", result.Diagnostics)
			}
		})
	}
}

func TestCompletionDomainReplacementComposition(t *testing.T) {
	t.Parallel()
	full := cli.CompletionRange{Start: 0, End: 2}
	suffix := cli.CompletionRange{Start: 1, End: 2}
	for _, route := range []string{"argument", "flag"} {
		for _, source := range []string{"static", "dynamic"} {
			for _, tc := range []struct {
				name              string
				candidate         cli.CompletionCandidate
				replace           *cli.CompletionRange
				native            cli.CompletionNativeMode
				capability        bool
				invalid, accepted bool
			}{
				{name: "compatible", candidate: cli.CompletionCandidate{Value: "xy-A"}, accepted: true},
				{name: "explicit compatible", candidate: cli.CompletionCandidate{Value: "xy-A"}, replace: &full, accepted: true},
				{name: "incompatible", candidate: cli.CompletionCandidate{Value: "xy-A"}, replace: &suffix, invalid: true},
				{name: "filtered", candidate: cli.CompletionCandidate{Value: "other"}, replace: &suffix},
				{name: "suppressed fallback", candidate: cli.CompletionCandidate{Value: "xy-A", FallbackOnly: true}, replace: &suffix},
				{name: "suppressed native", candidate: cli.CompletionCandidate{Value: "other"}, replace: &suffix, native: cli.CompletionNativeOnNoMatch, capability: true},
				{name: "unsupported native", candidate: cli.CompletionCandidate{Value: "other"}, replace: &suffix, native: cli.CompletionNativeAlways},
				{name: "active native", candidate: cli.CompletionCandidate{Value: "other"}, replace: &suffix, native: cli.CompletionNativeAlways, capability: true, invalid: true},
				{name: "malformed filtered", candidate: cli.CompletionCandidate{Value: "other", Replacement: []string{}}, replace: &suffix, invalid: true},
			} {
				t.Run(route+"/"+source+"/"+tc.name, func(t *testing.T) {
					t.Parallel()
					type config struct{ Value string }
					calls, demands := 0, 0
					message := cli.CompletionMessage{Kind: cli.CompletionMessageInformation, Text: "callback metadata"}
					var callback cli.ValueCompleter[config] = func(_ context.Context, _ *config, req cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						calls++
						if req.Text != "xy" || req.Replace != full {
							t.Errorf("request=%+v", req)
						}
						contribution := cli.CompletionContribution{Replace: tc.replace, Candidates: []cli.CompletionCandidate{tc.candidate}, Messages: []cli.CompletionMessage{message}}
						if tc.native != cli.CompletionNativeModeUnknown {
							contribution.Native = &cli.CompletionNativeIntent{Kind: cli.CompletionNativeFiles, Mode: tc.native}
						}
						return contribution, nil
					}
					definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
						entries := func(domain *cli.ValueDomainBuilder[string]) { domain.Value("xy-domain", "xy-domain") }
						language := cli.Value.Domain(cli.Value.Assign[string](), entries)
						if source == "dynamic" {
							language = root.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, domain *cli.ValueDomainBuilder[string]) error {
								demands++
								entries(domain)
								return nil
							})
						}
						value := root.Values.Value(&root.Config.Value, language)
						if route == "flag" {
							root.Flags.ValueFor(value).CompleteBy(callback).Long("value")
						} else {
							root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.ValueFor(value, "value").CompleteBy(callback) })
						}
					}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatal(err)
					}
					args := []string{"xy"}
					if route == "flag" {
						args = []string{"--value", "xy"}
					}
					request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: 2}, Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}, Capabilities: cli.CompletionClientCapabilities{Messages: true, Native: cli.CompletionNativeCapabilities{Files: tc.capability}}}}
					result, err := app.Complete(t.Context(), request)
					wantDemands := 0
					if source == "dynamic" {
						wantDemands = 1
					}
					if calls != 1 || demands != wantDemands || len(result.Targets) != 1 {
						t.Fatalf("calls=%d demands=%d targets=%v", calls, demands, result.Targets)
					}
					if result.Replace != (cli.CompletionSpan{Argument: len(args) - 1, Start: 0, End: 2}) {
						t.Fatalf("span=%+v", result.Replace)
					}
					want := []string{"xy-domain"}
					if tc.accepted {
						want = append(want, "xy-A")
					}
					got := make([]string, 0, len(result.Items))
					for i, item := range result.Items {
						got = append(got, "xy"[:result.Replace.Start]+item.Value+"xy"[result.Replace.End:])
						if !slices.Equal(item.TargetIndexes, []int{0}) {
							t.Errorf("target=%v", item.TargetIndexes)
						}
						if i == 0 && (item.Declaration.Kind != cli.DeclarationKindValueDomainEntry || item.Declaration.ValueDomainEntry == 0) {
							t.Errorf("domain identity=%+v", item.Declaration)
						}
						if i > 0 && item.Declaration != (cli.DeclarationIdentity{}) {
							t.Errorf("callback identity=%+v", item.Declaration)
						}
					}
					if !slices.Equal(got, want) || len(result.NativeRequests) != 0 {
						t.Errorf("edits=%q want=%q native=%v", got, want, result.NativeRequests)
					}
					if result.Partial != tc.invalid || (err != nil) != tc.invalid || result.Truncated || result.DiagnosticsTruncated {
						t.Errorf("partial=%t error=%v truncated=%t diagnostics-truncated=%t", result.Partial, err, result.Truncated, result.DiagnosticsTruncated)
					}
					if tc.invalid {
						if len(result.Messages) != 0 || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution {
							t.Errorf("messages=%v diagnostics=%v", result.Messages, result.Diagnostics)
						}
					} else if !slices.Equal(result.Messages, []cli.CompletionMessage{message}) || len(result.Diagnostics) != 0 {
						t.Errorf("messages=%v diagnostics=%v", result.Messages, result.Diagnostics)
					}
				})
			}
		}
	}
}

// Framework syntax and literal items have the same edit authority as callback
// items. A structural replacement keeps its ordered entries and decoded edges.
func TestCompletionDeclarationReplacementComposition(t *testing.T) {
	t.Parallel()
	for _, owner := range []string{"command", "literal", "tokens"} {
		for _, narrowed := range []bool{false, true} {
			name := owner + "/default"
			if narrowed {
				name = owner + "/narrowed"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				type config struct{ A, B string }
				var calls, tokenCalls int
				definition := cli.Definition[config]{
					Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true},
					Declare: func(root *cli.CommandBuilder[config]) {
						switch owner {
						case "command":
							root.Subcommands.Command(cli.Command[struct{}]{Name: "xy-child"})
						case "literal":
							root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) { f.Literal("xy-literal") })
						case "tokens":
							pair := cli.TokenLanguage[string]{
								Name: "pair", Count: cli.Count.Exactly(2),
								Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
								Format: func(string) []string { return []string{"a", "b"} },
							}
							value := root.Values.String(&root.Config.B)
							root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
								f.Tokens(value, "pair", pair).CompleteTokensBy(func(_ context.Context, _ *config, req cli.TokenLanguageCompletionRequest) (cli.CompletionContribution, error) {
									tokenCalls++
									if req.Text != "xy" || req.Cursor != 2 || req.Replace != (cli.CompletionRange{Start: 0, End: 2}) || len(req.Tokens) != 0 {
										t.Errorf("token request=%+v", req)
									}
									return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "xy-tokens", Replacement: []string{"one", "two"}}}}, nil
								})
							})
						}
						root.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.String(&f.Config.A, "value").CompleteBy(func(_ context.Context, _ *config, req cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								calls++
								if req.Text != "xy" || req.Replace != (cli.CompletionRange{Start: 0, End: 2}) {
									t.Errorf("value request=%+v", req)
								}
								contribution := cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "xy-value", Replacement: []string{"", "tail"}}}}
								if narrowed {
									contribution.Replace = &cli.CompletionRange{Start: 1, End: 2}
								}
								return contribution, nil
							})
						})
					},
				}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				request := cli.CompletionRequest{
					Args: []string{"xy"}, Cursor: cli.CompletionCursor{Argument: 0, Byte: 2},
					Client: cli.CompletionClient{Ranking: cli.CompletionRankingModeSource, Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}},
				}
				result, err := app.Complete(t.Context(), request)
				wantFirst := "xy-" + owner
				if owner == "command" {
					wantFirst = "xy-child"
				}
				wantValues := []string{wantFirst}
				if !narrowed {
					wantValues = append(wantValues, "xy-value")
				}
				gotValues := make([]string, 0, len(result.Items))
				for _, item := range result.Items {
					gotValues = append(gotValues, item.Value)
					switch item.Value {
					case "xy-tokens":
						if !slices.Equal(item.Replacement, []string{"one", "two"}) {
							t.Errorf("token replacement=%q", item.Replacement)
						}
					case "xy-value":
						if !slices.Equal(item.Replacement, []string{"", "tail"}) {
							t.Errorf("value replacement=%q", item.Replacement)
						}
					case "xy-literal":
						if item.Declaration.Kind != cli.DeclarationKindArgumentTerm || item.Declaration.ArgumentTerm == 0 {
							t.Errorf("literal identity=%+v", item.Declaration)
						}
					case "xy-child":
						if item.Declaration.Kind != cli.DeclarationKindCommandEntry || item.Declaration.CommandEntry == 0 {
							t.Errorf("command identity=%+v", item.Declaration)
						}
					}
				}
				if calls != 1 || (owner == "tokens" && tokenCalls != 1) || !slices.Equal(gotValues, wantValues) || result.Replace != (cli.CompletionSpan{Argument: 0, Start: 0, End: 2}) {
					t.Errorf("calls=%d/%d items=%q want=%q span=%+v", calls, tokenCalls, gotValues, wantValues, result.Replace)
				}
				if result.Partial != narrowed || (err != nil) != narrowed || result.DiagnosticsTruncated || result.Truncated {
					t.Errorf("partial=%t error=%v diagnostics=%v", result.Partial, err, result.Diagnostics)
				}
				if narrowed && (len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticInvalidCompletionContribution) {
					t.Errorf("diagnostics=%v", result.Diagnostics)
				}
			})
		}
	}
}
