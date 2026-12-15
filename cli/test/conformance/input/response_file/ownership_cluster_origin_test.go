package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestClusterPhysicalOrigin(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.ResponseFiles(true)
		b.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
		b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
		b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
	}}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct {
		name          string
		args          []string
		raw           string
		kind          cli.InputKind
		first, second int
	}{
		{"argv", []string{"-ab"}, "", cli.InputKindArguments, 1, 2},
		{"plain response", []string{"@file"}, "-ab", cli.InputKindResponseFile, 1, 2},
		{"quoted response", []string{"@file"}, "\"-ab\"", cli.InputKindResponseFile, 2, 3},
		{"escaped response", []string{"@file"}, "-a\\b", cli.InputKindResponseFile, 1, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Inspect panic: %v", r)
				}
			}()
			request := cli.InspectionRequest{Args: tc.args, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "file", Content: []byte(tc.raw)}, nil
			}}}
			in, err := app.Inspect(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, token := range in.Tokens {
				var start int
				switch token.Text {
				case "-a":
					start = tc.first
				case "-b":
					start = tc.second
				default:
					continue
				}
				found++
				origin, ok := in.Origins[token.Origin]
				if !ok {
					t.Error("missing cluster member origin")
					continue
				}
				src, ok := in.Sources[origin.Span.Source]
				if !ok || src.Kind != tc.kind || origin.Span.Start.Offset != start || origin.Span.End.Offset != start+1 || len(origin.Parents) != 1 {
					t.Errorf("token=%q origin=%+v source=%+v want %d..%d", token.Text, origin, src, start, start+1)
				}
				if tc.kind == cli.InputKindResponseFile && origin.Span.Entry != -1 {
					t.Errorf("response span entry=%d", origin.Span.Entry)
				}
			}
			if found != 2 {
				t.Errorf("found=%d tokens=%+v", found, in.Tokens)
			}
		})
	}
}
