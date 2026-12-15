package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Key-only and explicit-empty entries remain distinct per typed key across
// tiers: a higher explicit empty suppresses only that key's lower key-only
// fallback, and a higher key-only contribution suppresses only that key's lower
// explicit empty.
func TestKeyOnlyAndExplicitEmptyResolvePerKeyAcrossTiers(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	for _, test := range []struct {
		name     string
		env      string
		args     []string
		expected map[string]string
	}{
		{
			name:     "higher explicit empty wins one key",
			env:      "a,c,b=",
			args:     []string{"--labels", "a="},
			expected: map[string]string{"a": "", "b": "", "c": "fallback"},
		},
		{
			name:     "higher key-only wins one key",
			env:      "a=,b=,c",
			args:     []string{"--labels", "a"},
			expected: map[string]string{"a": "fallback", "b": "", "c": "fallback"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got map[string]string
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					language := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).KeyOnly("fallback")
					labels := root.Values.Keyed(&root.Config.Labels, language)
					root.Values.Environment(labels, "LABELS").KeyedEntries(",")
					root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
				},
				Run: func(_ context.Context, c *config) error { got = c.Labels; return nil },
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{
				Args: test.args,
				Env:  cli.Env{{Name: "LABELS", Value: test.env}},
			}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatal(err)
			}
			if len(got) != len(test.expected) {
				t.Fatalf("labels=%v want=%v", got, test.expected)
			}
			for key, want := range test.expected {
				if value, present := got[key]; !present || value != want {
					t.Fatalf("labels[%q]=%q present=%t want=%q in %v", key, value, present, want, got)
				}
			}
		})
	}
}

// A whole replacement remains independent of key-only fallback: it clears the
// lower key-only and explicit-empty entries instead of merging with them.
func TestKeyOnlyBatchIsSuppressedByWholeReplacement(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	var got map[string]string
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).KeyOnly("fallback")
			labels := root.Values.Keyed(&root.Config.Labels, language)
			root.Values.Environment(labels, "LABELS").KeyedEntries(",")
			root.Flags.KeyedEntries(labels, splitKeyedEntries).Long("labels")
			root.Flags.Tokens(labels, cli.TokenLanguage[map[string]string]{
				Name:  "whole",
				Count: cli.Count.Exactly(1),
				Parse: func(context.Context, []string) (map[string]string, error) {
					return map[string]string{"new": "value"}, nil
				},
				Format: func(map[string]string) []string { return []string{"map"} },
			}).Long("whole")
		},
		Run: func(_ context.Context, c *config) error { got = c.Labels; return nil },
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"--whole", "map"},
		Env:  cli.Env{{Name: "LABELS", Value: "a,b="}},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["new"] != "value" {
		t.Fatalf("labels=%v, want whole replacement only", got)
	}
}

// Sensitive key-only and explicit-empty entries preserve typed key identity and
// presence while redacting value payloads.
func TestKeyOnlySensitiveCustomParserPreservesPresence(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	parse := func(text string) ([]cli.KeyedEntryText, error) {
		if text != "mixed" {
			return splitKeyedEntries(text)
		}
		return []cli.KeyedEntryText{
			{Key: "key-only"},
			{Key: "empty", Value: "", HasValue: true},
		}, nil
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			language := cli.Value.Keyed(cli.Value.String(), cli.Value.String()).KeyOnly("fallback")
			labels := root.Values.Keyed(&root.Config.Labels, language).Sensitive()
			root.Flags.KeyedEntries(labels, parse).Long("labels").Sensitive()
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--labels", "mixed"}})
	if err != nil {
		t.Fatal(err)
	}
	schema := app.Schema()
	value := inspection.Values[schema.Commands[schema.Root].Values[0]]
	if value.State != cli.ResolutionStateResolved || len(value.Entries) != 2 || !value.Sensitive {
		t.Fatalf("value=%+v", value)
	}
	entries := 0
	for _, reference := range value.Entries {
		candidate := inspection.ValueCandidates[reference.Candidate]
		if !candidate.Sensitive {
			t.Fatalf("candidate not sensitive: %+v", candidate)
		}
		entry := candidate.Entries[reference.Index]
		if !entry.Key.Sensitive || entry.Key.Representation == nil || !entry.Key.Representation.Redacted {
			t.Fatalf("sensitive key metadata lost: %+v", entry)
		}
		if !entry.Value.Sensitive || entry.Value.Representation == nil || !entry.Value.Representation.Redacted || entry.Value.Representation.Text != "" {
			t.Fatalf("sensitive keyed value leaked or lost metadata: %+v", entry)
		}
		entries++
	}
	if entries != 2 {
		t.Fatalf("preserved keyed entries=%d, want key-only and explicit-empty", entries)
	}
}

// Without a declared key-only value, a key-only entry is invalid rather than an
// implicit empty or absent value.
func TestKeyOnlyWithoutFallbackRejects(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
			root.Flags.KeyedEntries(labels, func(string) ([]cli.KeyedEntryText, error) {
				return []cli.KeyedEntryText{{Key: "key-only"}}, nil
			}).Long("labels")
		},
		Run: func(context.Context, *config) error { calls++; return nil },
	}
	app := clitest.Compile(t, definition)
	err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--labels", "value"}})
	if err == nil || calls != 0 {
		t.Fatalf("Run error=%v calls=%d, want rejection without key-only fallback", err, calls)
	}
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
}
