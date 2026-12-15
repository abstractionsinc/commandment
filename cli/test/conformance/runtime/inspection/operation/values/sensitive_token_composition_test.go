package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Sensitivity composes across declaration ownership, response-source origin,
// and nested include ancestry. Safe spelling/ownership/destination facts remain
// observable while protected text and argument payload never reappear in the
// token projection.
func TestInspectionSensitiveTokensComposeDeclarationAndNestedOrigin(t *testing.T) {
	t.Parallel()
	type config struct {
		Secret   string
		Plain    string
		Argument string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.ResponseFiles(true)
			b.Flags.ValueFor(b.Values.String(&b.Config.Secret).Sensitive()).Long("secret").Sensitive()
			b.Flags.String(&b.Config.Plain).Long("plain")
			b.Arguments.String(&b.Config.Argument, "argument").Sensitive()
		},
	}
	app := clitest.Compile(t, definition)
	loads := map[string]int{}
	access := cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		loads[request.Path]++
		switch request.Path {
		case "outer":
			return cli.ResponseFile{
				Key:         "outer",
				Revision:    cli.Revision("outer-1"),
				Location:    "virtual:outer",
				IncludeBase: "virtual:dir",
				Content:     []byte("--secret private-canary --plain public-canary @inner"),
			}, nil
		case "inner":
			if request.Base != "virtual:dir" {
				t.Errorf("nested include base = %q, want virtual:dir", request.Base)
			}
			return cli.ResponseFile{
				Key:      "inner",
				Revision: cli.Revision("inner-2"),
				Location: "virtual:inner",
				Content:  []byte("private-argument"),
			}, nil
		default:
			return cli.ResponseFile{}, context.Canceled
		}
	}}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@outer"},
		ResponseFiles: access,
	}
	got, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if loads["outer"] != 1 || loads["inner"] != 1 {
		t.Fatalf("response loads = %v, want one each", loads)
	}
	secretFlag := inspectionFlagByText(t, got, "--secret")
	publicVisible := false
	secretValueTokens, secretSpellingTokens, argumentTokens, includeTokens := 0, 0, 0, 0
	for _, token := range got.Tokens {
		if strings.Contains(token.Text, "private-") {
			t.Fatalf("protected token text disclosed: %#v", token)
		}
		if token.Redacted && token.Text != "" {
			t.Fatalf("redacted token retained text: %#v", token)
		}
		if token.Role == cli.TokenRoleResponseFile {
			source := got.Sources[got.Origins[token.Origin].Span.Source]
			if source.Kind == cli.InputKindResponseFile {
				includeTokens++
				if token.Text != "@inner" || source.Key != "outer" {
					t.Fatalf("nested include token lost response provenance: %#v source=%#v", token, source)
				}
			}
		}
		if token.Role == cli.TokenRoleFlag && token.Declaration.Kind == cli.DeclarationKindFlagSpelling {
			if token.Declaration.FlagSpelling != 0 && got.FlagSpellings[token.Declaration.FlagSpelling].Flag == secretFlag.ID {
				secretSpellingTokens++
				if token.MatchedSpelling != "--secret" || token.Destination != secretFlag.Destination {
					t.Fatalf("secret spelling token lost safe identity: %#v", token)
				}
			}
		}
		if token.Destination == secretFlag.Destination && token.Role == cli.TokenRoleFlagValue {
			secretValueTokens++
			if !token.Redacted {
				t.Fatalf("secret value token not redacted: %#v", token)
			}
		}
		if token.Declaration.Kind == cli.DeclarationKindArgumentTerm {
			argumentTokens++
			if !token.Redacted || token.Declaration.Kind != cli.DeclarationKindArgumentTerm {
				t.Fatalf("sensitive argument token = %#v", token)
			}
			origin, ok := got.Origins[token.Origin]
			if !ok || len(origin.Parents) == 0 {
				t.Fatalf("nested argument token lost include ancestry: %#v", token)
			}
			parent := got.Origins[origin.Parents[0]]
			parentSource := got.Sources[parent.Span.Source]
			if parentSource.Kind != cli.InputKindResponseFile || parentSource.Key != "outer" {
				t.Fatalf("argument parent origin = %#v source = %#v", parent, parentSource)
			}
		}
		if !token.Redacted && strings.Contains(token.Text, "public-canary") {
			publicVisible = true
		}
	}
	if secretValueTokens != 1 || secretSpellingTokens != 1 || argumentTokens != 1 || includeTokens != 1 || !publicVisible {
		t.Fatalf("secret value/spelling=%d/%d argument=%d include=%d public=%t tokens=%+v", secretValueTokens, secretSpellingTokens, argumentTokens, includeTokens, publicVisible, got.Tokens)
	}
}

// A sensitive response source redacts every token originating in that source,
// including otherwise public spellings, while preserving safe lexical roles.
func TestInspectionSensitiveResponseSourceRedactsIngressTokens(t *testing.T) {
	t.Parallel()
	type config struct{ Plain bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.ResponseFiles(true)
			b.Flags.Bool(&b.Config.Plain).Long("plain")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"@source"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{Key: "source", Content: []byte("--plain"), Sensitive: true}, nil
		}},
	}
	got, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	flagTokens, redacted := 0, 0
	for _, token := range got.Tokens {
		if token.Role == cli.TokenRoleResponseFile {
			continue
		}
		if token.Text != "" {
			t.Fatalf("sensitive source published token text: %#v", token)
		}
		if token.Redacted {
			redacted++
		}
		if token.Role == cli.TokenRoleFlag && token.Declaration.Kind == cli.DeclarationKindFlagSpelling {
			flagTokens++
		}
	}
	if redacted != 1 || flagTokens != 1 {
		t.Fatalf("redacted=%d flag tokens=%d all=%+v", redacted, flagTokens, got.Tokens)
	}
}

func inspectionFlagByText(t *testing.T, in cli.Inspection, text string) cli.FlagInspection {
	t.Helper()
	for _, flag := range in.Flags {
		for _, id := range flag.Spellings {
			if in.FlagSpellings[id].Spelling.Text == text {
				return flag
			}
		}
	}
	t.Fatalf("flag spelling %q not inspected", text)
	return cli.FlagInspection{}
}
