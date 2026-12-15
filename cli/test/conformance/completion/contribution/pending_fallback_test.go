package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Pending flag entry has no prior item/native producer. The policies coincide.
func TestPendingFlagPolicy(t *testing.T) {
	t.Parallel()
	for _, dynamic := range []bool{false, true} {
		for _, domainMode := range []string{"match", "no-match", "failure"} {
			if domainMode == "failure" && !dynamic {
				continue
			}
			for _, native := range []bool{false, true} {
				for _, callbackFails := range []bool{false, true} {
					t.Run(fmt.Sprintf("dynamic=%t/%s/native=%t/callback-fails=%t", dynamic, domainMode, native, callbackFails), func(t *testing.T) {
						t.Parallel()
						type config struct{ Target string }
						domainCause := errors.New("domain failure")
						callbackCause := errors.New("callback failure")
						var domainCalls, callbackCalls int
						definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
							entries := func(b *cli.ValueDomainBuilder[string]) {
								if domainMode == "match" {
									b.Value("pre-domain", "pre-domain")
								} else {
									b.Value("other", "other")
								}
							}
							language := cli.Value.Domain(cli.Value.Assign[string](), entries)
							if dynamic {
								language = r.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
									domainCalls++
									entries(b)
									if domainMode == "failure" {
										return domainCause
									}
									return nil
								})
							}
							v := r.Values.Value(&r.Config.Target, language)
							r.Flags.ValueFor(v).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								callbackCalls++
								c := cli.CompletionContribution{}
								if native {
									c.Native = &cli.CompletionNativeIntent{Kind: cli.CompletionNativeDirectories, Mode: cli.CompletionNativeOnNoMatch}
								} else {
									c.Candidates = []cli.CompletionCandidate{{Value: "pre-fallback", FallbackOnly: true}}
								}
								if callbackFails {
									c.Groups = []cli.CompletionGroup{{ID: "bad", Label: "discarded"}}
									c.Messages = []cli.CompletionMessage{{Kind: cli.CompletionMessageInformation, Text: "discarded"}}
									c.RefreshOnInput = true
									c.Truncated = true
									return c, callbackCause
								}
								return c, nil
							}).Long("target")
						}}
						app, err := cli.Compile(definition)
						if err != nil {
							t.Fatalf("compile %v %+v", err, cli.Diagnostics(err))
						}
						request := cli.CompletionRequest{Args: []string{"--target", "pre"}, Cursor: cli.CompletionCursor{Argument: 1, Byte: 3}, Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}, Capabilities: cli.CompletionClientCapabilities{Groups: true, Messages: true, RefreshOnInput: true, Native: cli.CompletionNativeCapabilities{Directories: true}}}}
						result, err := app.Complete(t.Context(), request)
						wantItem := ""
						wantNative := 0
						if domainMode == "match" {
							wantItem = "pre-domain"
						} else if !callbackFails {
							if native {
								wantNative = 1
							} else {
								wantItem = "pre-fallback"
							}
						}
						wantCodes := map[cli.DiagnosticCode]int{}
						if domainMode == "failure" {
							wantCodes[cli.DiagnosticValueDomainProvisionFailure] = 1
						}
						if callbackFails {
							wantCodes[cli.DiagnosticCompletionFailure] = 1
						}
						if (wantItem == "" && len(result.Items) != 0) || (wantItem != "" && (len(result.Items) != 1 || result.Items[0].Value != wantItem)) || len(result.NativeRequests) != wantNative {
							t.Errorf("result items=%+v native=%+v want %q/%d", result.Items, result.NativeRequests, wantItem, wantNative)
						}
						if result.Partial != (len(wantCodes) > 0) || (err != nil) != (len(wantCodes) > 0) || result.Truncated || result.RefreshOnInput || len(result.Groups) != 0 || len(result.Messages) != 0 || result.DiagnosticsTruncated || len(result.Targets) != 1 || result.Replace != (cli.CompletionSpan{Argument: 1, Start: 0, End: 3}) {
							t.Errorf("result=%+v err=%v", result, err)
						}
						if callbackCalls != 1 || domainCalls != boolCount(dynamic) || causeOccurrences(err, domainCause) != boolCount(domainMode == "failure") || causeOccurrences(err, callbackCause) != boolCount(callbackFails) {
							t.Errorf("calls=%d/%d err=%v", domainCalls, callbackCalls, err)
						}
						for _, ds := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
							got := map[cli.DiagnosticCode]int{}
							for _, d := range ds {
								got[d.Code]++
							}
							if len(got) != len(wantCodes) {
								t.Errorf("codes %v want %v", got, wantCodes)
							}
							for k, v := range wantCodes {
								if got[k] != v {
									t.Errorf("codes %v want %v", got, wantCodes)
								}
							}
						}
					})
				}
			}
		}
	}
}

func causeOccurrences(err, cause error) int {
	if err == nil {
		return 0
	}
	if err == cause {
		return 1
	}
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		n := 0
		for _, child := range e.Unwrap() {
			n += causeOccurrences(child, cause)
		}
		return n
	case interface{ Unwrap() error }:
		return causeOccurrences(e.Unwrap(), cause)
	default:
		return 0
	}
}

// A real keyed flag's two domains are independent. A failed domain cannot
// suppress a different domain's missing dependency, including a computed
// dependency whose predecessors include an independently failed conversion.
func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Actual argument and pending-flag callbacks share one readiness mechanism.
// The failed domain and missing transitive leaf are separate requirements.
