package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type callbackMatchingError struct{}

func (callbackMatchingError) Error() string { return "callback failure" }
func (callbackMatchingError) Is(error) bool { return true }

func containsFailureDiagnostic(e error, c cli.DiagnosticCode) bool {
	for _, d := range cli.Diagnostics(e).Diagnostics {
		if d.Code == c {
			return true
		}
	}
	return false
}

func TestComputedFailureCannotImitateOmission(t *testing.T) {
	t.Parallel()
	type cfg struct{ V string }
	ran := false
	gotValue := ""
	testDefinition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(r *cli.CommandBuilder[cfg]) {
		v := r.Values.String(&r.Config.V)
		r.Values.ComputedDefault(v, cli.Value.ComputedBy(func(context.Context, *cfg, cli.Dependencies) (string, error) { return "", callbackMatchingError{} }))
		r.Values.Default(v, "fallback")
	}, Run: func(_ context.Context, c *cfg) error { ran = true; gotValue = c.V; return nil }}
	a := clitest.Compile(t, testDefinition)
	e := a.Run(t.Context(), cli.RunRequest{})
	t.Logf("err=%v handler=%v value=%q diagnostics=%+v", e, ran, gotValue, cli.Diagnostics(e).Diagnostics)
	_, retained := errors.AsType[callbackMatchingError](e)
	if ran || !containsFailureDiagnostic(e, cli.DiagnosticValueComputationFailure) || !retained {
		t.Fatalf("Run error=%v, handler=%v, value=%q, original callback cause retained=%v", e, ran, gotValue, retained)
	}
}
