package conformance

import (
	"bytes"
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProfileResponseRecognitionPrecedesOrdinaryAdmission(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile, Gate, Local string
		V, W                 bool
	}
	for _, test := range []struct {
		name    string
		args    []string
		export  bool
		loads   int
		common  bool
		content string
	}{
		{name: "direct", args: []string{"completion", "fish"}, export: true},
		{name: "explicit enabling", args: []string{"--profile", "b", "@export"}, export: true, loads: 1},
		{name: "assigned enabling", args: []string{"--profile=b", "@export"}, export: true, loads: 1},
		{name: "default enabling", args: []string{"@export"}, export: true, loads: 1},
		{name: "single fixed prefix", args: []string{"-v", "@export"}, export: true, loads: 1},
		{name: "completed cluster", args: []string{"-vw", "@export"}, export: true, loads: 1},
		{name: "cluster direct", args: []string{"-vw", "completion", "fish"}, export: true},
		{name: "cluster explicit enabled", args: []string{"--profile=b", "-vw", "@export"}, export: true, loads: 1},
		{name: "cluster explicit disabled", args: []string{"--profile=a", "-vw", "@export"}},
		{name: "explicit disabling", args: []string{"--profile", "a", "@export"}},
		{name: "common response supplies selector", args: []string{"@export"}, export: true, loads: 1, common: true, content: "--profile a --local x completion fish"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			computed, loaded, ran := 0, 0, 0
			definition := cli.Definition[config]{Name: "tool", ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}}, Declare: func(root *cli.CommandBuilder[config]) {
				root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
				root.Flags.Bool(&root.Config.V).Short('v').FixedValue(true)
				root.Flags.Bool(&root.Config.W).Short('w').FixedValue(true)
				if test.common {
					root.Dialect.ResponseFiles(true)
				}
				gate := root.Values.String(&root.Config.Gate)
				root.Values.ComputedDefault(gate, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { computed++; return "closed", nil }))
				root.AvailableWhen(root.When.Equal(gate, "open"))
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("a", "a"); b.Value("b", "b") })
				profile := root.Values.Value(&root.Config.Profile, domain)
				root.Values.Default(profile, "b")
				root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
				root.Profiles.Switch(profile, func(c *cli.GrammarProfileCases[config, string]) {
					c.Case("a", func(b *cli.CommandBuilder[config]) {
						b.Dialect.ResponseFiles(test.common)
						b.Flags.String(&b.Config.Local).Long("local")
					})
					c.Case("b", func(b *cli.CommandBuilder[config]) { b.Dialect.ResponseFiles(true) })
				})
			}, Run: func(context.Context, *config) error { ran++; return nil }}
			app := clitest.Compile(t, definition)
			want, err := app.ShellCompletionScript(cli.Shell.Fish)
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loaded++
				content := test.content
				if content == "" {
					content = "completion fish"
				}
				return cli.ResponseFile{Key: "export", Content: []byte(content)}, nil
			}
			request := cli.RunRequest{Args: test.args, Stdout: &output, ResponseFiles: cli.ResponseFileAccess{Load: load}}
			err = app.Run(t.Context(), request)
			if loaded != test.loads || ran != 0 {
				t.Fatalf("loads=%d runs=%d", loaded, ran)
			}
			if test.export {
				if err != nil || output.String() != want || computed != 0 {
					t.Fatalf("export=%t computed=%d error=%v", output.String() == want, computed, err)
				}
			} else if err == nil || output.Len() != 0 {
				t.Fatalf("disabled response entered export: %v", err)
			}
		})
	}
}
