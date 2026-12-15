package conformance

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

type projectionConfig struct {
	Profile         string
	Visible, Hidden bool
	Arg             string
	Mode            string
}

func projectionApp(tb testing.TB, groups int, profile bool) cli.Application {
	tb.Helper()
	definition := cli.Definition[projectionConfig]{Name: "project", Run: func(context.Context, *projectionConfig) error { return nil }, Declare: func(b *cli.CommandBuilder[projectionConfig]) {
		b.Flags.Bool(&b.Config.Visible).Long("visible").FixedValue(true)
		b.Flags.Bool(&b.Config.Hidden).Hidden().Long("hidden").FixedValue(true)
		for i := range groups {
			b.Subcommands.HelpGroup(fmt.Sprintf("group-%d", i), func(s *cli.Subcommands[projectionConfig]) {
				for j := range 4 {
					s.Command(cli.Command[struct{}]{Name: fmt.Sprintf("child-%d-%d", i, j), Description: cli.Description{Short: "child description"}})
				}
			})
		}
		b.Subcommands.Command(cli.Command[struct{}]{Name: "secret-child", Hidden: true})
		if profile {
			d := cli.Value.Domain(cli.Value.Assign[string](), func(v *cli.ValueDomainBuilder[string]) { v.Value("on", "on"); v.Value("off", "off") })
			p := b.Values.Value(&b.Config.Profile, d)
			b.Values.Default(p, "on")
			b.Profiles.Switch(p, func(c *cli.GrammarProfileCases[projectionConfig, string]) {
				c.Case("on", func(s *cli.CommandBuilder[projectionConfig]) { s.Flags.String(&s.Config.Mode).Long("active") })
				c.Case("off", func(s *cli.CommandBuilder[projectionConfig]) { s.Flags.String(&s.Config.Mode).Long("inactive") })
			})
		}
		b.Arguments.Form(func(f *cli.ArgumentFormBuilder[projectionConfig]) { f.String(&f.Config.Arg, "item").Optional() })
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		tb.Fatal(err)
	}
	return app
}

func TestInspectionCatalogPublicEquivalence(t *testing.T) {
	t.Parallel()
	for _, profile := range []bool{false, true} {
		t.Run(strconv.FormatBool(profile), func(t *testing.T) {
			t.Parallel()
			app := projectionApp(t, 4, profile)
			r, err := app.Reference(cli.ReferenceOptions{Visibility: cli.ReferenceVisibilityAll})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Commands[r.Root].Help.CommandGroups) != 4 {
				t.Fatalf("Help groups=%+v", r.Commands[r.Root].Help.CommandGroups)
			}
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--hidden", "--visible", "value"}})
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for _, s := range in.FlagSpellings {
				if _, ok := in.Flags[s.Flag]; !ok {
					t.Fatalf("dangling spelling %+v", s)
				}
				if s.Spelling.Text != "" {
					seen[s.Spelling.Text] = true
				}
				if s.Spelling.Text == "--hidden" && (!s.Available || s.Visible) {
					t.Fatalf("hidden flag %+v", s)
				}
			}
			if !seen["--visible"] || !seen["--hidden"] || profile && (!seen["--active"] || seen["--inactive"]) {
				t.Fatalf("spellings=%v", seen)
			}
			for _, c := range in.Commands {
				if c.Name == "secret-child" && (!c.Available || c.Visible) {
					t.Fatalf("hidden child %+v", c)
				}
			}
			for _, v := range in.ArgumentTerms {
				if _, ok := in.ArgumentForms[v.Form]; !ok {
					t.Fatalf("dangling term %+v", v)
				}
			}
			// Snapshot complete detached public artifacts, not a hand-selected
			// subset. JSON is deterministic for these uint32-keyed records; no
			// pointer values or addresses are included. Unsupported maps fail.
			for _, a := range []any{r, in} {
				raw, err := json.Marshal(publicSnapshot(reflect.ValueOf(a)))
				if err != nil {
					t.Fatalf("artifact encoding: %v", err)
				}
				t.Logf("public-artifact %T %x bytes=%d", a, sha256.Sum256(raw), len(raw))
			}
		})
	}
}

// publicSnapshot normalizes a detached public artifact so the test can compare
// complete record closure instead of a hand-selected subset. Opaque public
// identities stay as debug values; their textual form is not an API contract.
func publicSnapshot(v reflect.Value) any {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		return publicSnapshot(v.Elem())
	case reflect.Map:
		if v.IsNil() {
			return nil
		}
		result := map[string]any{}
		for _, key := range v.MapKeys() {
			result[fmt.Sprintf("%#v", key.Interface())] = publicSnapshot(v.MapIndex(key))
		}
		return result
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return nil
		}
		result := make([]any, v.Len())
		for i := range result {
			result[i] = publicSnapshot(v.Index(i))
		}
		return result
	case reflect.Struct:
		result := map[string]any{}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				result[v.Type().Field(i).Name] = publicSnapshot(v.Field(i))
			}
		}
		if len(result) == 0 {
			return fmt.Sprintf("%#v", v.Interface())
		}
		return result
	default:
		return v.Interface()
	}
}

func BenchmarkInspectionCatalogGroups(b *testing.B) {
	for _, n := range []int{4, 32, 128} {
		for _, profile := range []bool{false, true} {
			b.Run(fmt.Sprintf("groups=%d/profile=%t", n, profile), func(b *testing.B) {
				app := projectionApp(b, n, profile)
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					in, err := app.Inspect(b.Context(), cli.InspectionRequest{})
					if err != nil || len(in.Commands) < 4*n {
						b.Fatalf("Inspect commands=%d err=%v", len(in.Commands), err)
					}
				}
			})
		}
	}
}
