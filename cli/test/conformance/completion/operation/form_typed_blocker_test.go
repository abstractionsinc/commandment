package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestFailedRejectedCompletionTypedBlockerCustody(t *testing.T) {
	t.Parallel()
	for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for _, liveBlocked := range []bool{false, true} {
			for _, cursor := range []int{0, 3} {
				t.Run(fmt.Sprintf("order=%v/live=%t/cursor=%d", order, liveBlocked, cursor), func(t *testing.T) {
					t.Parallel()
					type config struct{ A, B, DA, DB, Rejected, Failed, T0, T1, P0, P1, P2, P3, Other0, Other1 string }
					cause := errors.New("independent parser failure")
					rejects, fails, domains, completers := 0, 0, 0, 0
					definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
						a, b := r.Values.String(&r.Config.A), r.Facts.Require(&r.Config.B)
						r.Flags.ValueFor(a).Long("a")

						makeDomain := func(dest *string, dep cli.Destination[config, string]) cli.Destination[config, string] {
							return r.Values.Value(dest, r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
								domains++
								t.Error("blocked domain ran")
								return nil
							}, dep))
						}
						da, db := makeDomain(&r.Config.DA, a), makeDomain(&r.Config.DB, b)
						reject := r.Values.Value(&r.Config.Rejected, cli.ValueCodec[string]{Name: "reject", Parse: func(string) (string, error) {
							rejects++
							return "", cli.Rejection.Message("reject", "definite rejection")
						}, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()})
						fail := r.Values.Value(&r.Config.Failed, cli.ValueCodec[string]{Name: "fail", Parse: func(string) (string, error) { fails++; return "", cause }, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()})
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							if cursor == 0 {
								f.String(&f.Config.T0, "t0")
							}
							for _, i := range order {
								switch i {
								case 0:
									f.ValueFor(da, "domain")
								case 1:
									f.ValueFor(reject, "reject")
								case 2:
									f.ValueFor(fail, "fail")
								}
							}
							if cursor == 3 {
								f.String(&f.Config.T0, "t0")
							}
						})
						if liveBlocked {
							r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
								if cursor == 0 {
									f.String(&f.Config.T1, "t1")
								}
								f.ValueFor(db, "peer-domain")
								f.String(&f.Config.Other0, "other0")
								f.String(&f.Config.Other1, "other1")
								if cursor == 3 {
									f.String(&f.Config.T1, "t1")
								}
							})
						}
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
								completers++
								return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "target"}}}, nil
							}
							if cursor == 0 {
								f.String(&f.Config.P0, "p0").CompleteBy(complete)
							} else {
								f.String(&f.Config.P0, "p0")
							}
							f.String(&f.Config.P1, "p1")
							f.String(&f.Config.P2, "p2")
							if cursor == 3 {
								f.String(&f.Config.P3, "p3").CompleteBy(complete)
							} else {
								f.String(&f.Config.P3, "p3")
							}
						})
					}}
					app, err := cli.Compile(definition)
					if err != nil {
						t.Fatalf("fixture: %v %+v", err, cli.Diagnostics(err))
					}
					args := []string{"x", "y", "z"}
					if cursor == 0 {
						args = append([]string{"ta"}, args...)
					} else {
						args = append(args, "ta")
					}
					request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: cursor, Byte: 2}}
					result, err := app.Complete(t.Context(), request)
					if rejects != 1 || fails != 1 || domains != 0 || completers != 1 || !errors.Is(err, cause) || !result.Partial || len(result.Items) != 1 || result.Items[0].Value != "target" {
						t.Fatalf("premise: callbacks=%d/%d/%d/%d partial=%t items=%+v err=%v", rejects, fails, domains, completers, result.Partial, result.Items, err)
					}
					missing := 0
					facts := 0
					for _, d := range result.Diagnostics {
						if d.Code == cli.DiagnosticMissingFact {
							facts++
						}
						if d.Code == cli.DiagnosticMissingValue {
							missing++
						}
					}
					want := 0
					if liveBlocked {
						want = 1
					}
					if missing != 0 || facts != want {
						t.Errorf("missing value count=%d want=0, missing fact count=%d want=%d", missing, facts, want)
					}
				})
			}
		}
	}
}
