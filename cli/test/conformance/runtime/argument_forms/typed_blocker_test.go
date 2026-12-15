package conformance

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A definite rejection removes form-specific blocking authority even when a
// different term has an operational failure. The latter must survive, and a
// separate still-viable blocked form must retain its own requirement.
func TestFailedRejectedFormTypedBlockerCustody(t *testing.T) {
	t.Parallel()
	permutations := [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}
	for _, order := range permutations {
		for _, liveBlocked := range []bool{false, true} {
			t.Run(fmt.Sprintf("order=%v/live=%t", order, liveBlocked), func(t *testing.T) {
				t.Parallel()
				type config struct{ A, B, DA, DB, Rejected, Failed, P0, P1, P2, Other0, Other1 string }
				cause := errors.New("independent parser failure")
				rejects, fails, domains, runs := 0, 0, 0, 0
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
					})
					if liveBlocked {
						r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
							f.ValueFor(db, "peer-domain")
							f.String(&f.Config.Other0, "other0")
							f.String(&f.Config.Other1, "other1")
						})
					}
					r.Arguments.Form(func(f *cli.ArgumentFormBuilder[config]) {
						f.String(&f.Config.P0, "p0")
						f.String(&f.Config.P1, "p1")
						f.String(&f.Config.P2, "p2")
					})
				}, Run: func(context.Context, *config) error { runs++; return nil }}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatalf("fixture: %v %+v", err, cli.Diagnostics(err))
				}
				for _, op := range []string{"Run", "Inspect"} {
					rejects, fails, domains, runs = 0, 0, 0, 0
					args := []string{"x", "y", "z"}
					switch op {
					case "Run":
						err = app.Run(t.Context(), cli.RunRequest{Args: args})
					case "Inspect":
						var in cli.Inspection
						in, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
						command := in.Commands[in.Selection.Command.Selected]
						if liveBlocked && in.ArgumentForms[command.ArgumentForms[1]].Outcome != cli.ArgumentFormOutcomeBlocked {
							t.Error("independent peer lost its blocked outcome")
						}
						selection := command.ArgumentFormSelection
						if selection.Selected != 0 || !slices.Equal(selection.Failed, []cli.ArgumentFormID{command.ArgumentForms[0]}) {
							t.Errorf("aggregate failed membership or selected form: %+v", selection)
						}
						var wantBlocked []cli.ArgumentFormID
						if liveBlocked {
							wantBlocked = []cli.ArgumentFormID{command.ArgumentForms[1]}
						}
						if !slices.Equal(selection.Blocked, wantBlocked) {
							t.Errorf("aggregate blocked membership: got %v want %v", selection.Blocked, wantBlocked)
						}
						if command.ArgumentFormSelection.Outcome != cli.ArgumentFormSelectionFailed || in.ArgumentForms[command.ArgumentForms[0]].Outcome != cli.ArgumentFormOutcomeFailed {
							t.Errorf("%s failed form classification: %+v", op, command.ArgumentFormSelection)
						}
					}
					if rejects != 1 || fails != 1 || domains != 0 || runs != 0 || !errors.Is(err, cause) {
						t.Fatalf("%s premise: callbacks=%d/%d/%d runs=%d err=%v", op, rejects, fails, domains, runs, err)
					}
					missing := []string{}
					facts := 0
					for _, d := range cli.Diagnostics(err).Diagnostics {
						if d.Code == cli.DiagnosticMissingFact {
							facts++
						}
						if d.Code == cli.DiagnosticMissingValue {
							missing = append(missing, d.Subject)
						}
					}

					if len(missing) != 0 {
						t.Errorf("%s rejected form published missing prerequisite: %v", op, missing)
					}
					wantFacts := 0
					if liveBlocked && op == "Run" {
						wantFacts = 1
					}
					if facts != wantFacts {
						t.Errorf("%s missing fact count = %d want %d", op, facts, wantFacts)
					}
				}
			})
		}
	}
}
