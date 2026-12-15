package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestMalformedKeyedInputReachesSettlement(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
		root.Flags.Keyed(labels).Long("label")
		root.Flags.Keyed(labels).DelimitedBy(",").Long("labels")
		root.Values.Environment(labels, "LABELS").KeyedEntries(",")
		root.Flags.Tokens(labels, cli.TokenLanguage[map[string]string]{Name: "whole", Count: cli.Count.Exactly(1), Parse: func(context.Context, []string) (map[string]string, error) { return map[string]string{"ok": "yes"}, nil }, Format: func(map[string]string) []string { return []string{"ok=yes"} }}).Long("whole")
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)
	tests := []struct {
		name   string
		args   []string
		env    cli.Env
		offset int
		valid  bool
	}{
		{name: "separate", args: []string{"--label", "a"}, offset: 1},
		{name: "assigned", args: []string{"--label=a"}, offset: 9},
		{name: "delimited", args: []string{"--labels", "good=yes,a"}, offset: 10},
		{name: "environment", env: cli.Env{{Name: "LABELS", Value: "good=yes,a"}}, offset: 17},
		{name: "whole suppresses malformed environment", args: []string{"--whole", "ok=yes"}, env: cli.Env{{Name: "LABELS", Value: "a"}}, valid: true},
		{name: "explicit empty value", args: []string{"--label", "a="}, valid: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request := cli.InspectionRequest{Args: test.args, Env: test.env}
			in, err := app.Inspect(t.Context(), request)
			if test.valid {
				requireReadyKeyedInspection(t, test.env, in, err)
			} else {
				requireRejectedKeyedInspection(t, in, err, test.offset)
			}
			runRequest := cli.RunRequest{Args: test.args, Env: test.env}
			runErr := app.Run(t.Context(), runRequest)
			if (runErr == nil) != test.valid {
				t.Fatalf("Run error=%v", runErr)
			}
		})
	}
}

// requireReadyKeyedInspection asserts the accepted inspection shape for a valid
// keyed input batch, including its optional suppressed environment occurrence.
func requireReadyKeyedInspection(t *testing.T, env cli.Env, in cli.Inspection, err error) {
	t.Helper()
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("valid: status=%v err=%v", in.Status, err)
	}
	if env == nil {
		return
	}
	suppressed := false
	for _, candidate := range in.ValueCandidates {
		suppressed = suppressed || candidate.Disposition == cli.ValueCandidateDispositionSuppressed
	}
	if !suppressed {
		t.Fatal("missing suppressed occurrence")
	}
}

// requireRejectedKeyedInspection asserts the rejected inspection shape and the
// exact insertion range for one malformed keyed entry.
func requireRejectedKeyedInspection(t *testing.T, in cli.Inspection, err error, offset int) {
	t.Helper()
	if err == nil || in.Status != cli.InspectionStatusRejected || len(in.Diagnostics) != 1 || len(in.ValueCandidates) != 1 {
		t.Fatalf("invalid input: status=%v err=%v candidates=%v", in.Status, err, in.ValueCandidates)
	}
	for _, d := range []cli.Diagnostic{in.Diagnostics[0], cli.Diagnostics(err).Diagnostics[0]} {
		if d.Code != cli.DiagnosticInvalidValue || d.Rejection == nil || len(d.Rejection.Spans) != 1 {
			t.Fatalf("structured rejection=%+v", d)
		}
		span := d.Rejection.Spans[0]
		if span.Start.Offset != offset || span.End.Offset != offset {
			t.Fatalf("range=%+v want insertion at %d", span, offset)
		}
	}
	for _, c := range in.ValueCandidates {
		if c.Disposition != cli.ValueCandidateDispositionRejected {
			t.Fatalf("candidate=%+v", c)
		}
	}
}
