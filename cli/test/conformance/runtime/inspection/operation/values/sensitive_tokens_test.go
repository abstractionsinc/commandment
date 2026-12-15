package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestInspectionTokenSensitivityUsesLexicalOwnership(t *testing.T) {
	t.Parallel()
	type config struct{ Secret, Plain, Spelling, Argument string }
	for _, test := range []struct {
		name     string
		args     []string
		response bool
	}{
		{"separate", []string{"--secret", "private-canary", "--plain", "public-canary", "--spelling", "private-spelling", "private-argument"}, false},
		{"assigned", []string{"--secret=private-canary", "--plain=public-canary", "--spelling=private-spelling", "private-argument"}, false},
		{"response", []string{"@input"}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				b.Flags.ValueFor(b.Values.String(&b.Config.Secret).Sensitive()).Long("secret")
				b.Flags.String(&b.Config.Plain).Long("plain")
				b.Flags.String(&b.Config.Spelling).Long("spelling").Sensitive()
				b.Arguments.String(&b.Config.Argument, "argument").Sensitive()
			}}
			app := clitest.Compile(t, definition)
			req := cli.InspectionRequest{Args: test.args}
			if test.response {
				req.ResponseFiles = cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
					return cli.ResponseFile{Key: "input", Content: []byte("--secret private-canary --plain public-canary --spelling private-spelling private-argument")}, nil
				}}
			}
			got, err := app.Inspect(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			redacted := 0
			public := false
			for _, token := range got.Tokens {
				if strings.Contains(token.Text, "private-") {
					t.Fatalf("private token disclosed: %+v", token)
				}
				if token.Redacted {
					redacted++
					if token.Text != "" {
						t.Fatalf("redacted text: %+v", token)
					}
				}
				if strings.Contains(token.Text, "public-canary") {
					public = !token.Redacted
				}
			}
			if redacted < 3 || !public {
				t.Fatalf("redacted=%d public=%t tokens=%+v", redacted, public, got.Tokens)
			}
		})
	}
}
