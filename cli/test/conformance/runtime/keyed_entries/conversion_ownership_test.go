package conformance

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestBuiltinClassification(t *testing.T) {
	t.Parallel()
	type config struct {
		N int
		M map[int]int
		U map[uint]bool
	}
	huge := strings.Repeat("9", 40)
	for _, tc := range []struct {
		name  string
		args  []string
		env   cli.Env
		valid bool
	}{
		{"scalar valid", []string{"--number", "7"}, nil, true},
		{"keyed valid", []string{"--map", "3=7"}, nil, true},
		{"scalar invalid", []string{"--number", "bad"}, nil, false},
		{"scalar overflow", []string{"--number", huge}, nil, false},
		{"key invalid", []string{"--map", "bad=1"}, nil, false},
		{"value invalid", []string{"--map", "3=bad"}, nil, false},
		{"key overflow", []string{"--map", huge + "=1"}, nil, false},
		{"value overflow", []string{"--map", "3=" + huge}, nil, false},
		{"custom key", []string{"--custom", "bad:1"}, nil, false},
		{"custom value", []string{"--custom", "3:bad"}, nil, false},
		{"assigned", []string{"--map=3=bad"}, nil, false},
		{"environment key", nil, cli.Env{{Name: "MAP", Value: "bad=1"}}, false},
		{"environment value", nil, cli.Env{{Name: "MAP", Value: "3=bad"}}, false},
		{"unsigned", []string{"--boolmap=-1=true"}, nil, false},
		{"boolean", []string{"--boolmap", "1=maybe"}, nil, false},
		{"batch atomic", []string{"--map", "3=7", "--map", "4=bad"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var seen config
			calls := 0
			definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Run: func(_ context.Context, c *config) error {
				calls++
				seen = *c
				return nil
			}, Declare: func(b *cli.CommandBuilder[config]) {
				m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.Int(), cli.Value.Int()))
				b.Flags.Keyed(m).Long("map")
				b.Flags.KeyedEntries(m, func(text string) ([]cli.KeyedEntryText, error) {
					k, v, _ := strings.Cut(text, ":")
					return []cli.KeyedEntryText{{Key: k, Value: v, HasValue: true}}, nil
				}).Long("custom")
				b.Values.Environment(m, "MAP").KeyedEntries(",")
				u := b.Values.Keyed(&b.Config.U, cli.Value.Keyed(cli.Value.Uint(), cli.Value.Bool()))
				b.Flags.Keyed(u).Long("boolmap")
				b.Flags.Int(&b.Config.N).Long("number")
			}}
			app := clitest.Compile(t, definition)
			if !tc.valid {
				requireRejectedConversion(t, app, tc.args, tc.env)
				if calls != 0 {
					t.Fatalf("invalid batch executed the handler %d times", calls)
				}
				return
			}
			request := cli.RunRequest{Args: tc.args, Env: tc.env}
			err := app.Run(t.Context(), request)
			if err != nil || calls != 1 {
				t.Fatalf("valid: %v calls=%d", err, calls)
			}
			if tc.name == "keyed valid" && !maps.Equal(seen.M, map[int]int{3: 7}) {
				t.Fatalf("map=%v", seen.M)
			}
		})
	}
}

// requireRejectedConversion asserts one rejected builtin conversion batch keeps
// its diagnostics and leaves no effective candidate.
func requireRejectedConversion(t *testing.T, app cli.Application, args []string, env cli.Env) {
	t.Helper()
	request := cli.RunRequest{Args: args, Env: env}
	err := app.Run(t.Context(), request)
	if err == nil {
		t.Fatal("invalid batch was accepted")
	}
	for _, d := range cli.Diagnostics(err).Diagnostics {
		if d.Code != cli.DiagnosticInvalidValue || d.Rejection != nil {
			t.Errorf("Run diagnostic code=%v rejection=%v", d.Code, d.Rejection)
		}
	}
	inspectionRequest := cli.InspectionRequest{Args: args, Env: env}
	in, err := app.Inspect(t.Context(), inspectionRequest)
	if err == nil || len(in.Diagnostics) != 1 {
		t.Fatalf("Inspect error=%v diagnostics=%v", err, in.Diagnostics)
	}
	d := in.Diagnostics[0]
	if d.Code != cli.DiagnosticInvalidValue || d.Rejection != nil || len(d.Origins) == 0 || d.InputSource == (cli.InputSourceID{}) {
		t.Errorf("Inspect diagnostic code=%v rejection=%v origins=%v source=%v", d.Code, d.Rejection, d.Origins, d.InputSource)
	}
	for _, c := range in.ValueCandidates {
		if c.Disposition == cli.ValueCandidateDispositionEffective {
			t.Errorf("invalid batch published effective candidate %+v", c)
		}
	}
}

func TestDecompositionDemand(t *testing.T) {
	t.Parallel()
	type config struct {
		M    map[string]int
		Mode string
	}
	for _, domainCount := range []int{0, 1} {
		for _, failing := range []bool{false, true} {
			t.Run(fmt.Sprintf("domains=%d/fail=%v", domainCount, failing), func(t *testing.T) {
				t.Parallel()
				var parses []string
				domains, handlers := 0, 0
				cause := errors.New("decompose failed")
				definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Run: func(_ context.Context, c *config) error {
					handlers++
					if !maps.Equal(c.M, map[string]int{"first": 7, "second": 8}) {
						t.Errorf("Run map=%v", c.M)
					}
					return nil
				}, Declare: func(b *cli.CommandBuilder[config]) {
					m := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
					b.Flags.KeyedEntries(m, func(text string) ([]cli.KeyedEntryText, error) {
						parses = append(parses, text)
						if failing {
							return nil, cause
						}
						k, v, _ := strings.Cut(text, ":")
						return []cli.KeyedEntryText{{Key: k, Value: v, HasValue: true}}, nil
					}).Long("map")
					if domainCount != 0 {
						d := b.Values.Domain(func(_ context.Context, _ *config, deps cli.Dependencies, out *cli.ValueDomainBuilder[string]) error {
							domains++
							v, ok := deps.Get(m)
							if !ok || !maps.Equal(v, map[string]int{"first": 7, "second": 8}) {
								t.Errorf("dependency=%v ok=%v", v, ok)
							}
							out.Value("ok", "mode")
							return nil
						}, m)
						b.Flags.Value(&b.Config.Mode, d).Long("mode")
					}
				}}
				app := clitest.Compile(t, definition)
				args := []string{"--map", "first:7", "--map", "second:8"}
				if failing {
					args = []string{"--map", "first:7"}
				}
				if domainCount != 0 {
					args = append(args, "--mode", "ok")
				}
				for range 2 {
					parses = nil
					domains = 0
					handlers = 0
					err := app.Run(t.Context(), cli.RunRequest{Args: args})
					if failing {
						if !errors.Is(err, cause) || domains != 0 || handlers != 0 {
							t.Fatalf("failure %v domains=%d handlers=%d", err, domains, handlers)
						}
						if !slices.Equal(parses, []string{"first:7"}) {
							t.Errorf("failure parsed %v", parses)
						}
						continue
					}
					if err != nil || handlers != 1 || domainCount != 0 && domains != 1 {
						t.Fatalf("error %v domains=%d handlers=%d", err, domains, handlers)
					}
					if !slices.Equal(parses, []string{"first:7", "second:8"}) {
						t.Errorf("parses=%v", parses)
					}
				}
			})
		}
	}
}
