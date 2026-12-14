package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestPlainAndSensitiveRejectionDiagnosticPremises(t *testing.T) {
	t.Parallel()

	t.Run("plain-rejection", func(t *testing.T) {
		t.Parallel()
		app := diagnosticRejectionApplication(t, false)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--code", "ZZ"},
		}
		proof := clitest.Inspect(ctx, app, request)
		inspection, err := proof.Inspection()
		if err == nil {
			t.Fatal("expected one real rejection diagnostic (check 1): err is nil, want non-nil")
		}
		if len(inspection.Diagnostics) != 1 {
			t.Fatalf("expected one real rejection diagnostic (check 2): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 1)
		}
		diagnostic := inspection.Diagnostics[0]
		if diagnostic.Sensitive {
			t.Fatal("fixture must expose a nonsensitive diagnostic with empty public reason (check 1): diagnostic.Sensitive = true, want false")
		}
		if diagnostic.Reason != "" {
			t.Fatal("fixture must expose a nonsensitive diagnostic with empty public reason (check 2): diagnostic.Reason != \"\" = true, want false")
		}
		proof.Require(t, clitest.FailsWith(clitest.DiagnosticAt(0).Present()))
	})

	t.Run("mixed-plain-and-sensitive", func(t *testing.T) {
		t.Parallel()
		app := nestedFailureMixedApplication(t)
		ctx := t.Context()
		request := cli.InspectionRequest{
			Args: []string{"--plain", "ZZ", "--secret", "YY"},
		}
		proof := clitest.Inspect(ctx, app, request)
		inspection, err := proof.Inspection()
		if err == nil {
			t.Fatal("expected two actual rejection diagnostics (check 1): err is nil, want non-nil")
		}
		if len(inspection.Diagnostics) != 2 {
			t.Fatalf("expected two actual rejection diagnostics (check 2): len(inspection.Diagnostics) = %d, want %d", len(inspection.Diagnostics), 2)
		}

		report := cli.Diagnostics(err)
		if report.Truncated {
			t.Fatal("expected complete retained error discovery (check 1): report.Truncated = true, want false")
		}
		if len(report.Diagnostics) != 2 {
			t.Fatalf("expected complete retained error discovery (check 2): len(report.Diagnostics) = %d, want %d", len(report.Diagnostics), 2)
		}

		plainIndex, secretIndex := -1, -1
		for index, diagnostic := range report.Diagnostics {
			if diagnostic.Sensitive && diagnostic.Rejection != nil {
				secretIndex = index
			} else if !diagnostic.Sensitive && diagnostic.Message == "actual-public-reason" && diagnostic.Reason == "" {
				plainIndex = index
			}
		}
		if plainIndex < 0 {
			t.Fatal("missing authoritative plain reason or protected rejection (check 1): plainIndex < 0 = true, want false")
		}
		if secretIndex < 0 {
			t.Fatal("missing authoritative plain reason or protected rejection (check 2): secretIndex < 0 = true, want false")
		}
		proof.Require(t, clitest.FailsWith(
			clitest.DiagnosticAt(plainIndex).Present(),
			clitest.DiagnosticAt(secretIndex).Present(),
		))
	})
}

func nestedFailureMixedApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct{ Plain, Secret string }
	parse := func(context.Context, []string) (string, error) {
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("A1", "B2")
		message := cli.Rejection.Message("plain-code", "actual-public-reason", rejectionSpan, expectedValues)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	format := func(value string) []string { return []string{value} }
	plain := cli.TokenLanguage[string]{
		Name:   "plain-code",
		Count:  cli.Count.Exactly(1),
		Parse:  parse,
		Format: format,
	}
	secretParse := func(context.Context, []string) (string, error) {
		rejectionSpan := cli.Rejection.At(0, 0, 2)
		expectedValues := cli.Rejection.Expected("SECRET-A", "SECRET-B")
		sensitivity := cli.Rejection.Sensitive()
		message := cli.Rejection.Message("secret-code", "protected actual reason", rejectionSpan, expectedValues, sensitivity)
		return "", message //nolint:wrapcheck // The token parser returns the structured input rejection directly.
	}
	secretFormat := func(value string) []string { return []string{value} }
	secret := cli.TokenLanguage[string]{
		Name:   "secret-code",
		Count:  cli.Count.Exactly(1),
		Parse:  secretParse,
		Format: secretFormat,
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[configuration]) {
			plainValue := root.Values.String(&root.Config.Plain)
			root.Flags.Tokens(plainValue, plain).Long("plain")
			secretValue := root.Values.String(&root.Config.Secret)
			root.Flags.Tokens(secretValue, secret).Long("secret")
		},
	}
	return clitest.Compile(t, definition)
}
