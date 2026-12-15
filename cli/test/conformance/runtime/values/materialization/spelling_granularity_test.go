package conformance

import (
	"context"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type spellingGranularityConfig struct {
	Seq []string
	Map map[string]string
}

// Token-language spellings contribute whole values, including fixed and implicit
// aggregates. Ordinary spellings retain their segment and entry-batch semantics.
func TestTypedSpellingGranularity(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"sequence", "keyed"} {
		for _, route := range []string{"ordinary", "token"} {
			for _, mode := range []string{"fixed", "implicit"} {
				t.Run(shape+"/"+route+"/"+mode, func(t *testing.T) {
					t.Parallel()
					runTypedSpellingGranularity(t, shape, route, mode)
				})
			}
		}
	}
}

func runTypedSpellingGranularity(t *testing.T, shape, route, mode string) {
	t.Helper()
	var result spellingGranularityConfig
	var parses int
	definition := cli.Definition[spellingGranularityConfig]{
		Name: "proof",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(b *cli.CommandBuilder[spellingGranularityConfig]) {
			if shape == "sequence" {
				d := b.Values.Sequence(&b.Config.Seq, cli.Value.String())
				b.Values.Default(d, []string{"base"})
				var f cli.FlagDeclaration[spellingGranularityConfig, []string]
				if route == "token" {
					f = b.Flags.Tokens(d, cli.TokenLanguage[[]string]{
						Name:   "whole",
						Count:  cli.Count.Exactly(1),
						Parse:  func(context.Context, []string) ([]string, error) { parses++; return nil, nil },
						Format: func(v []string) []string { return v },
					})
				} else {
					f = b.Flags.Sequence(d)
				}
				spelling := f.Long("v")
				if mode == "fixed" {
					spelling.FixedValue([]string{})
				} else {
					spelling.ImplicitValue([]string{})
				}
				return
			}
			d := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			b.Values.Default(d, map[string]string{"base": "old"})
			var f cli.FlagDeclaration[spellingGranularityConfig, map[string]string]
			if route == "token" {
				f = b.Flags.Tokens(d, cli.TokenLanguage[map[string]string]{
					Name:   "whole",
					Count:  cli.Count.Exactly(1),
					Parse:  func(context.Context, []string) (map[string]string, error) { parses++; return map[string]string{}, nil },
					Format: func(map[string]string) []string { return []string{"map"} },
				})
			} else {
				f = b.Flags.Keyed(d)
			}
			spelling := f.Long("v")
			if mode == "fixed" {
				spelling.FixedValue(map[string]string{"new": "value"})
			} else {
				spelling.ImplicitValue(map[string]string{"new": "value"})
			}
		},
		Run: func(_ context.Context, c *spellingGranularityConfig) error { result = *c; return nil },
	}
	app := compileSpellingGranularity(t, definition)
	request := cli.RunRequest{
		Args: []string{"--v"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if parses != 0 {
		t.Fatalf("fixed/implicit spelling parsed %d times", parses)
	}
	if shape == "sequence" {
		if route == "token" && len(result.Seq) != 0 {
			t.Fatalf("whole empty sequence: %v", result.Seq)
		}
		if route == "ordinary" && !reflect.DeepEqual(result.Seq, []string{"base"}) {
			t.Fatalf("empty segment: %v", result.Seq)
		}
		return
	}
	want := map[string]string{"new": "value"}
	if route == "ordinary" {
		want["base"] = "old"
	}
	if !reflect.DeepEqual(result.Map, want) {
		t.Fatalf("map=%v want=%v", result.Map, want)
	}
}

func compileSpellingGranularity[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	return app
}

// An implicit or fixed empty spelling preserves its producer granularity over a
// lower default, environment producer, and shortcut-generated occurrence: an
// ordinary empty aggregate contributes nothing while a whole token-language
// empty value selects its tier and clears the lower value.
func TestEmptySpellingGranularityOverLowerProducers(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"sequence", "keyed"} {
		for _, route := range []string{"ordinary", "token"} {
			for _, lower := range []string{"static", "environment"} {
				for _, trigger := range []string{"direct", "shortcut"} {
					t.Run(shape+"/"+route+"/"+lower+"/"+trigger, func(t *testing.T) {
						t.Parallel()
						runEmptySpellingGranularity(t, shape, route, lower, trigger)
					})
				}
			}
		}
	}
}

func runEmptySpellingGranularity(t *testing.T, shape, route, lower, trigger string) {
	t.Helper()
	var result spellingGranularityConfig
	parses := 0
	env := cli.Env(nil)
	declareOn := func(active *cli.CommandBuilder[spellingGranularityConfig]) {
		if shape == "sequence" {
			d := active.Values.Sequence(&active.Config.Seq, cli.Value.String())
			if lower == "static" {
				active.Values.Default(d, []string{"base"})
			} else {
				active.Values.Environment(d, "ITEMS").WholeSequence(",")
				env = cli.Env{{Name: "ITEMS", Value: "base"}}
			}
			var f cli.FlagDeclaration[spellingGranularityConfig, []string]
			if route == "token" {
				f = active.Flags.Tokens(d, cli.TokenLanguage[[]string]{
					Name:  "whole",
					Count: cli.Count.Exactly(1),
					Parse: func(context.Context, []string) ([]string, error) {
						parses++
						return []string{}, nil
					},
					Format: func(value []string) []string { return value },
				})
			} else {
				f = active.Flags.Sequence(d)
			}
			f.Long("v").ImplicitValue([]string{})
			return
		}
		d := active.Values.Keyed(&active.Config.Map, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
		if lower == "static" {
			active.Values.Default(d, map[string]string{"base": "old"})
		} else {
			active.Values.Environment(d, "MAP").WholeKeyed(",")
			env = cli.Env{{Name: "MAP", Value: "base=old"}}
		}
		var f cli.FlagDeclaration[spellingGranularityConfig, map[string]string]
		if route == "token" {
			f = active.Flags.Tokens(d, cli.TokenLanguage[map[string]string]{
				Name:  "whole",
				Count: cli.Count.Exactly(1),
				Parse: func(context.Context, []string) (map[string]string, error) {
					parses++
					return map[string]string{}, nil
				},
				Format: func(map[string]string) []string { return []string{"map"} },
			})
		} else {
			f = active.Flags.Keyed(d)
		}
		f.Long("v").ImplicitValue(map[string]string{})
	}
	var args []string
	definition := cli.Definition[spellingGranularityConfig]{
		Name: "proof",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[spellingGranularityConfig]) {
			if trigger == "direct" {
				declareOn(b)
				args = []string{"--v"}
				return
			}
			b.Subcommands.Command(cli.Command[spellingGranularityConfig]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[spellingGranularityConfig]) {
					declareOn(child)
					child.Shortcut(cli.CommandShortcut{Name: "quick", Args: []string{"--v"}})
				},
				Run: func(_ context.Context, c *spellingGranularityConfig) error { result = *c; return nil },
			})
			args = []string{"quick"}
		},
		Run: func(_ context.Context, c *spellingGranularityConfig) error { result = *c; return nil },
	}
	app := compileSpellingGranularity(t, definition)
	request := cli.RunRequest{Args: args, Env: env}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if parses != 0 {
		t.Fatalf("empty spelling parsed %d times", parses)
	}
	empty := route == "token"
	if shape == "sequence" {
		if empty != (len(result.Seq) == 0) {
			t.Fatalf("sequence=%v, whole-empty=%t", result.Seq, empty)
		}
		if !empty && !reflect.DeepEqual(result.Seq, []string{"base"}) {
			t.Fatalf("sequence=%v, want preserved lower value", result.Seq)
		}
		return
	}
	if empty {
		if len(result.Map) != 0 {
			t.Fatalf("map=%v, want whole empty replacement", result.Map)
		}
		return
	}
	want := map[string]string{"base": "old"}
	if !reflect.DeepEqual(result.Map, want) {
		t.Fatalf("map=%v want=%v", result.Map, want)
	}
}

// Explicit input selected by an implicit spelling replaces the implicit whole
// value and retains ordinary segment/entry granularity, while a token-language
// contribution parses once and replaces the complete destination.
func TestExplicitInputSpellingGranularity(t *testing.T) {
	t.Parallel()
	for _, shape := range []string{"sequence", "keyed"} {
		for _, route := range []string{"ordinary", "token"} {
			t.Run(shape+"/"+route, func(t *testing.T) {
				t.Parallel()
				runExplicitInputSpellingGranularity(t, shape, route)
			})
		}
	}
}

func runExplicitInputSpellingGranularity(t *testing.T, shape, route string) {
	t.Helper()
	var result spellingGranularityConfig
	parses := 0
	definition := cli.Definition[spellingGranularityConfig]{
		Name: "proof",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(b *cli.CommandBuilder[spellingGranularityConfig]) {
			if shape == "sequence" {
				d := b.Values.Sequence(&b.Config.Seq, cli.Value.String())
				b.Values.Default(d, []string{"base"})
				var f cli.FlagDeclaration[spellingGranularityConfig, []string]
				if route == "token" {
					f = b.Flags.Tokens(d, cli.TokenLanguage[[]string]{
						Name:  "whole",
						Count: cli.Count.Exactly(1),
						Parse: func(_ context.Context, tokens []string) ([]string, error) {
							parses++
							return []string{"parsed:" + tokens[0]}, nil
						},
						Format: func(value []string) []string { return value },
					})
				} else {
					f = b.Flags.Sequence(d)
				}
				f.Long("v").ImplicitValue([]string{}).ValueForms(cli.FlagValueFormAssigned)
				return
			}
			d := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			b.Values.Default(d, map[string]string{"base": "old"})
			var f cli.FlagDeclaration[spellingGranularityConfig, map[string]string]
			if route == "token" {
				f = b.Flags.Tokens(d, cli.TokenLanguage[map[string]string]{
					Name:  "whole",
					Count: cli.Count.Exactly(1),
					Parse: func(_ context.Context, tokens []string) (map[string]string, error) {
						parses++
						return map[string]string{"new": tokens[0]}, nil
					},
					Format: func(map[string]string) []string { return []string{"map"} },
				})
			} else {
				f = b.Flags.Keyed(d)
			}
			f.Long("v").ImplicitValue(map[string]string{}).ValueForms(cli.FlagValueFormAssigned)
		},
		Run: func(_ context.Context, c *spellingGranularityConfig) error { result = *c; return nil },
	}
	app := compileSpellingGranularity(t, definition)
	input := "--v=explicit"
	if shape == "keyed" {
		input = "--v=explicit=value"
	}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{input}}); err != nil {
		t.Fatal(err)
	}
	wantParses := 0
	if route == "token" {
		wantParses = 1
	}
	if parses != wantParses {
		t.Fatalf("parses=%d want=%d", parses, wantParses)
	}
	if shape == "sequence" {
		want := []string{"explicit"}
		if route == "token" {
			want = []string{"parsed:explicit"}
		}
		if !reflect.DeepEqual(result.Seq, want) {
			t.Fatalf("sequence=%v want=%v", result.Seq, want)
		}
		return
	}
	want := map[string]string{"new": "explicit=value"}
	if route == "ordinary" {
		want = map[string]string{"base": "old", "explicit": "value"}
	}
	if !reflect.DeepEqual(result.Map, want) {
		t.Fatalf("map=%v want=%v", result.Map, want)
	}
}

// Fixed and implicit aggregate spellings over a dynamic element domain retain
// canonical typed values at run time without demanding that domain from static
// artifacts.
func TestDynamicDomainSpellingGranularity(t *testing.T) {
	t.Parallel()
	type config struct {
		Seq []string
		Map map[string]string
	}
	for _, shape := range []string{"sequence", "keyed"} {
		for _, mode := range []string{"fixed", "implicit"} {
			t.Run(shape+"/"+mode, func(t *testing.T) {
				t.Parallel()
				calls := 0
				var result config
				definition := cli.Definition[config]{
					Name: "proof",
					Declare: func(b *cli.CommandBuilder[config]) {
						domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
							calls++
							d.Value("yes", "accepted")
							return nil
						})
						if shape == "sequence" {
							dest := b.Values.Sequence(&b.Config.Seq, domain)
							spelling := b.Flags.Sequence(dest).Long("v")
							switch mode {
							case "fixed":
								spelling.FixedValue([]string{"accepted"})
							case "implicit":
								spelling.ImplicitValue([]string{"accepted"})
							}
							return
						}
						dest := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), domain))
						spelling := b.Flags.Keyed(dest).Long("v")
						switch mode {
						case "fixed":
							spelling.FixedValue(map[string]string{"key": "accepted"})
						case "implicit":
							spelling.ImplicitValue(map[string]string{"key": "accepted"})
						}
					},
					Run: func(_ context.Context, c *config) error { result = *c; return nil },
				}
				app := compileSpellingGranularity(t, definition)
				schema := app.Schema()
				reference, err := app.Reference(cli.ReferenceOptions{})
				if err != nil {
					t.Fatal(err)
				}
				if calls != 0 || len(schema.FlagSpellings) == 0 || len(reference.FlagSpellings) == 0 {
					t.Fatalf("static artifacts demanded dynamic domain or lost spelling: calls=%d schema=%d reference=%d", calls, len(schema.FlagSpellings), len(reference.FlagSpellings))
				}
				if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--v"}}); err != nil {
					t.Fatal(err)
				}
				if calls != 1 {
					t.Fatalf("Run domain calls=%d, want one demanded domain", calls)
				}
				if shape == "sequence" {
					if !reflect.DeepEqual(result.Seq, []string{"accepted"}) {
						t.Fatalf("sequence=%v", result.Seq)
					}
					return
				}
				if !reflect.DeepEqual(result.Map, map[string]string{"key": "accepted"}) {
					t.Fatalf("map=%v", result.Map)
				}
			})
		}
	}
}
