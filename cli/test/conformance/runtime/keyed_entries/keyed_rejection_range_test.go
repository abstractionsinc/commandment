package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestKeyedComponentRejectionRangesForFlagAndEnvironmentPrefix(t *testing.T) {
	t.Parallel()
	type config struct {
		Key   map[string]string
		Value map[string]string
	}
	keyCodec := cli.ValueCodec[string]{
		Name: "reject-key",
		Parse: func(string) (string, error) {
			return "", cli.Rejection.Message("audit-key", "key rejected", cli.Rejection.At(0, 1, 2))
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	valueCodec := cli.ValueCodec[string]{
		Name: "reject-value",
		Parse: func(string) (string, error) {
			return "", cli.Rejection.Message("audit-value", "value rejected", cli.Rejection.At(0, 1, 2))
		},
		Format:   func(value string) string { return value },
		Snapshot: cli.Value.Assign[string](),
	}
	definition := cli.Definition[config]{
		Name: "keyed-range",
		Declare: func(root *cli.CommandBuilder[config]) {
			keyDestination := root.Values.Keyed(&root.Config.Key, cli.Value.Keyed(keyCodec, cli.Value.String()))
			root.Flags.Keyed(keyDestination).Long("key")
			root.Values.EnvironmentPrefix(keyDestination, "KEY_")
			valueDestination := root.Values.Keyed(&root.Config.Value, cli.Value.Keyed(cli.Value.String(), valueCodec))
			root.Flags.Keyed(valueDestination).Long("value")
			root.Values.EnvironmentPrefix(valueDestination, "VAL_")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	for _, test := range []struct {
		name  string
		args  []string
		env   cli.Env
		code  cli.InputRejectionCode
		start int
		end   int
	}{
		{"flag key", []string{"--key", "abc=xyz"}, nil, "audit-key", 1, 2},
		{"flag value", []string{"--value", "abc=xyz"}, nil, "audit-value", 5, 6},
		{"prefix key", nil, cli.Env{{Name: "KEY_abc", Value: "xyz"}}, "audit-key", 5, 6},
		{"prefix value", nil, cli.Env{{Name: "VAL_abc", Value: "xyz"}}, "audit-value", 9, 10},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			request := cli.RunRequest{Args: test.args, Env: test.env}
			err := app.Run(t.Context(), request)
			if err == nil {
				t.Fatal("Run() error = nil")
			}
			report := cli.Diagnostics(err)
			var found bool
			for _, diagnostic := range report.Diagnostics {
				if diagnostic.Rejection == nil || diagnostic.Rejection.Code != test.code {
					continue
				}
				found = true
				if len(diagnostic.Rejection.Spans) != 1 {
					t.Fatalf("spans = %#v, want one", diagnostic.Rejection.Spans)
				}
				span := diagnostic.Rejection.Spans[0]
				if span.Start.Offset != test.start || span.End.Offset != test.end {
					t.Fatalf("span = [%d,%d), want [%d,%d)", span.Start.Offset, span.End.Offset, test.start, test.end)
				}
				if _, ok := report.Sources[span.Source]; !ok {
					t.Fatalf("span source %v missing from report sources=%#v", span.Source, report.Sources)
				}
			}
			if !found {
				t.Fatalf("diagnostic %q missing: %+v", test.code, report.Diagnostics)
			}
		})
	}
}
