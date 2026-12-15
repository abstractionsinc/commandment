package conformance

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestRejectedShortClusterPreservesSensitiveLexicalOwnership(t *testing.T) {
	t.Parallel()
	type config struct {
		A      bool
		Secret string
		Public string
	}
	const (
		public = "audit-public-canary"
		secret = "audit-cluster-secret-90214" //nolint:gosec // Deliberate non-credential canary proves sensitive text redaction.
	)
	definition := cli.Definition[config]{
		Name: "cluster-sensitive",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			b.Flags.Bool(&b.Config.A).Occurrences(cli.Count.Optional()).Short('a')
			b.Flags.ValueFor(b.Values.String(&b.Config.Secret).Sensitive()).
				Short('s').
				ValueForms(cli.FlagValueFormAssigned)
			b.Flags.String(&b.Config.Public).Long("public")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	for _, test := range []struct {
		name string
		args []string
	}{
		{"accepted", []string{"--public", public, "-as=" + secret}},
		{"repeated separate token", []string{"-a", "-as=" + secret, "--public", public}},
		{"repeated same token", []string{"-aas=" + secret, "--public", public}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: test.args})
			if test.name == "accepted" && err != nil {
				t.Fatal(err)
			}
			diagnostics := in.Diagnostics
			if len(diagnostics) == 0 && err != nil {
				diagnostics = cli.Diagnostics(err).Diagnostics
			}
			redacted := 0
			for _, token := range in.Tokens {
				if strings.Contains(token.Text, secret) {
					t.Fatalf("sensitive cluster text disclosed: %#v", token)
				}
				if token.Redacted {
					redacted++
				}
			}
			if redacted == 0 {
				t.Fatalf("no redacted token: %#v", in.Tokens)
			}
			if strings.Contains(fmt.Sprintf("%+v", diagnostics), secret) {
				t.Fatalf("sensitive text in diagnostics: %#v", diagnostics)
			}
			if test.name != "accepted" {
				found := false
				for _, diagnostic := range diagnostics {
					if diagnostic.Code == cli.DiagnosticRepeatedFlag {
						found = true
					}
				}
				if !found {
					t.Fatalf("repeated-flag diagnostic missing: %#v", diagnostics)
				}
			}
			publicVisible := false
			for _, token := range in.Tokens {
				if !token.Redacted && strings.Contains(token.Text, public) {
					publicVisible = true
				}
			}
			if !publicVisible {
				t.Fatalf("nonsensitive public token not visible: %#v", in.Tokens)
			}
		})
	}
}
