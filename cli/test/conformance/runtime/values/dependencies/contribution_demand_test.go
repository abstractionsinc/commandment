package conformance

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderConversionAcrossResponseFrontier(t *testing.T) {
	t.Parallel()
	type config struct {
		Base string
		M    map[string]string
	}
	for _, kind := range []string{"scalar", "keyed"} {
		for _, route := range []string{"argv", "response-child", "response-all", "response-prefix"} {
			t.Run(kind+"/"+route, func(t *testing.T) {
				t.Parallel()
				var parsed []string
				providers, handlers, loads := 0, 0, 0
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.ResponseFiles(true)
					callback := func(_ context.Context, batch *cli.CommandBatch[config]) error {
						providers++
						batch.Command(cli.Command[struct{}]{Name: "child", Run: func(context.Context, *struct{}) error { handlers++; return nil }})
						return nil
					}
					if kind == "scalar" {
						codec := cli.ValueCodec[string]{Name: "base", Parse: func(s string) (string, error) { parsed = append(parsed, s); return s, nil }, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()}
						base := b.Values.Value(&b.Config.Base, codec)
						b.Flags.ValueFor(base).Long("base")
						b.Subcommands.CommandsFrom(callback, base)
					} else {
						m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
						b.Flags.KeyedEntries(m, func(s string) ([]cli.KeyedEntryText, error) {
							parsed = append(parsed, s)
							return []cli.KeyedEntryText{{Key: "k", Value: s, HasValue: true}}, nil
						}).Long("base")
						b.Subcommands.CommandsFrom(callback, m)
					}
				}}
				app := clitest.Compile(t, definition)
				args := []string{"--base", "owned", "child"}
				raw := ""
				switch route {
				case "response-child":
					args = []string{"--base", "owned", "@file"}
					raw = "child"
				case "response-all":
					args = []string{"@file"}
					raw = "--base owned child"
				case "response-prefix":
					args = []string{"@file", "child"}
					raw = "--base owned"
				}
				request := cli.RunRequest{Args: args, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					return cli.ResponseFile{Key: "file", Content: []byte(raw)}, nil
				}}}
				err := app.Run(t.Context(), request)
				if err != nil || providers != 1 || handlers != 1 || !slices.Equal(parsed, []string{"owned"}) {
					t.Errorf("Run=%v parsed=%v providers=%d handlers=%d loads=%d", err, parsed, providers, handlers, loads)
				}
			})
		}
	}
}

func TestProviderAndDomainSharedContribution(t *testing.T) { //nolint:tparallel // Subtests reset shared parse, domain, and provider call counters.
	t.Parallel()
	type config struct {
		M    map[string]int
		Mode string
	}
	var parses []string
	var values []string
	var providerCalls atomic.Int32
	definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *config) error { return nil }, Declare: func(b *cli.CommandBuilder[config]) {
		m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
		b.Flags.KeyedEntries(m, func(s string) ([]cli.KeyedEntryText, error) {
			parses = append(parses, s)
			k, v, _ := strings.Cut(s, ":")
			return []cli.KeyedEntryText{{Key: k, Value: v, HasValue: true}}, nil
		}).Long("map")
		for i := range 2 {
			index := i
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls.Add(1)
				batch.Command(cli.Command[struct{}]{Name: fmt.Sprintf("child%d", index)})
				return nil
			}, m)
		}
		domain := b.Values.Domain(func(_ context.Context, _ *config, d cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
			m, ok := d.Get(m)
			if !ok || !maps.Equal(m, map[string]int{"a": 1, "b": 2}) {
				t.Errorf("dependency=%v", m)
			}
			values = append(values, "domain")
			out.Value("ok", "ok")
			return nil
		}, m)
		b.Flags.Value(&b.Config.Mode, domain).Long("mode")
	}}
	app := clitest.Compile(t, definition)
	args := []string{"--map", "a:1", "--map", "b:2", "--mode", "ok"}
	// Run and Inspect are distinct operations. Both may demand namespace and
	// value domain; decomposition is still exactly once per occurrence in each.
	for _, op := range []string{"inspect", "run"} { //nolint:paralleltest // Shares callback counters reset per operation; parallel execution would race.
		t.Run(op, func(t *testing.T) {
			parses = nil
			values = nil
			providerCalls.Store(0)
			var err error
			if op == "inspect" {
				_, err = app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
			} else {
				err = app.Run(t.Context(), cli.RunRequest{Args: args})
			}
			if err != nil || !slices.Equal(parses, []string{"a:1", "b:2"}) || len(values) != 1 || providerCalls.Load() != 2 {
				t.Errorf("err=%v parses=%v domains=%v providers=%d", err, parses, values, providerCalls.Load())
			}
		})
	}
}
