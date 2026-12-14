package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestTokenOwnershipRetainsProducerCoordinates(t *testing.T) {
	t.Parallel()
	type config struct {
		Tags   []string
		Number int
		Secret string
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "serve",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Flags.Strings(&child.Config.Tags).Occurrences(cli.Count.ZeroOrMore()).ValuesPerOccurrence(cli.Count.Exactly(3)).Long("tag")
					child.Flags.Int(&child.Config.Number).Long("number")
					child.Flags.ValueFor(child.Values.String(&child.Config.Secret).Sensitive()).Long("secret")
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.Command("serve")
	tag := root.Flag("--tag")
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"serve", "--tag", "a", "b", "c", "--tag", "d", "e", "two"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid token premise (check 1): err is non-nil, want nil")
	}
	if len(observed.Tokens) != 9 {
		t.Fatal("invalid token premise (check 2): len(observed.Tokens) != 9 = true, want false")
	}

	last := observed.Tokens[8]
	if last.Role != cli.TokenRoleFlagValue {
		t.Fatal("invalid token ownership premise (check 1): last.Role != cli.TokenRoleFlagValue = true, want false")
	}
	if last.Text != "two" {
		t.Fatal("invalid token ownership premise (check 2): last.Text != \"two\" = true, want false")
	}
	if last.OccurrenceIndex != 1 {
		t.Fatalf("invalid token ownership premise (check 3): last.OccurrenceIndex = %v, want %v", last.OccurrenceIndex, 1)
	}
	if last.ElementIndex != 2 {
		t.Fatalf("invalid token ownership premise (check 4): last.ElementIndex = %v, want %v", last.ElementIndex, 2)
	}
	if last.DelegatedIndex != -1 {
		t.Fatal("invalid token ownership premise (check 5): last.DelegatedIndex != -1 = true, want false")
	}
	if last.Declaration.Kind != cli.DeclarationKindFlagSpelling {
		t.Fatalf("invalid token ownership premise (check 6): last.Declaration.Kind = %v, want %v", last.Declaration.Kind, cli.DeclarationKindFlagSpelling)
	}
	if observed.Tokens[5].Match != cli.NameMatchKindExact {
		t.Fatal("invalid token ownership premise (check 7): observed.Tokens[5].Match != cli.NameMatchKindExact = true, want false")
	}

	token := clitest.TokenAt(8)
	// The public TokenOwner grammar also accepts FlagByID, but the accepted
	// producer publishes flag tokens with a FlagSpelling declaration, never a
	// bare Flag declaration. Keep the raw premise so a future producer change
	// prompts a positive FlagByID owner control instead of silently passing.
	for _, observedToken := range observed.Tokens {
		if observedToken.Declaration.Kind == cli.DeclarationKindFlag {
			t.Fatal("producer now publishes a bare Flag declaration token; add the FlagByID token-owner positive")
		}
	}
	expectations := []clitest.InspectionExpectation{
		token.Text("two"),
		token.Role(cli.TokenRoleFlagValue),
		token.OwnedBy(root),
		token.OwnedBy(tag.Spelling("--tag")),
		token.OwnedBy(tag.Value()),
		token.MatchedSpelling("--tag"),
		clitest.TokenAt(5).Match(cli.NameMatchKindExact),
		token.FlagValueForm(cli.FlagValueFormSeparate),
		token.OccurrenceIndex(1),
		token.ElementIndex(2),
		token.DelegatedIndex(-1),
	}
	proof.Require(t, expectations...)
	invalidRequest := cli.InspectionRequest{
		Args: []string{"serve", "--unknown"},
	}
	invalid := clitest.Inspect(ctx, app, invalidRequest)
	invalidObserved, err := invalid.Inspection()
	if err == nil {
		t.Fatal("invalid rejection premise (check 1): err is nil, want non-nil")
	}
	if len(invalidObserved.Tokens) != 2 {
		t.Fatal("invalid rejection premise (check 2): len(invalidObserved.Tokens) != 2 = true, want false")
	}

	rejected := clitest.TokenAt(1)
	invalid.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnknownFlag).Present()), rejected.RejectedWith(cli.DiagnosticUnknownFlag))
	protectedRequest := cli.InspectionRequest{
		Args: []string{"serve", "--secret", "token-observed-secret"},
	}
	protected := clitest.Inspect(ctx, app, protectedRequest)
	protectedArtifact, err := protected.Inspection()
	if err != nil {
		t.Fatal("invalid protected token premise: count (check 1): err is non-nil, want nil")
	}
	if len(protectedArtifact.Tokens) != 3 {
		t.Fatal("invalid protected token premise: count (check 2): len(protectedArtifact.Tokens) != 3 = true, want false")
	}
	if !protectedArtifact.Tokens[2].Redacted {
		t.Fatal("invalid protected token premise: count (check 3): protectedArtifact.Tokens[2].Redacted = false, want true")
	}
	if protectedArtifact.Tokens[2].Text != "" {
		t.Fatal("invalid protected token premise: count (check 4): protectedArtifact.Tokens[2].Text != \"\" = true, want false")
	}

	protectedToken := clitest.TokenAt(2)
	protected.Require(t, protectedToken.Redacted(), protectedToken.Role(cli.TokenRoleFlagValue), protectedToken.OwnedBy(root.Flag("--secret").Spelling("--secret")))
}

// Every supported produced token-owner kind resolves through its exact public
// identity. Action entries and argument terms are the two owner families not
// covered by the command/flag/spelling/destination fixture above.
func TestTokenOwnerResolvesActionEntryAndArgumentTerm(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.String(&root.Config.Value, "value")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--help"},
	}
	help := clitest.Inspect(ctx, app, request)
	helpInspection, err := help.Inspection()
	if err != nil {
		t.Fatalf("help action inspection: %v", err)
	}
	var actionFound bool
	for index, token := range helpInspection.Tokens {
		if token.Declaration.Kind != cli.DeclarationKindActionEntry || token.Declaration.ActionEntry == 0 {
			continue
		}
		actionFound = true
		help.Require(t, clitest.TokenAt(index).OwnedBy(clitest.ActionEntryByID(token.Declaration.ActionEntry)))
	}
	if !actionFound {
		t.Fatal("help invocation did not produce an action-entry owned token")
	}
	argumentRequest := cli.InspectionRequest{
		Args: []string{"value"},
	}
	argument := clitest.Inspect(ctx, app, argumentRequest)
	argumentInspection, err := argument.Inspection()
	if err != nil {
		t.Fatalf("argument inspection: %v", err)
	}
	var termFound bool
	for index, token := range argumentInspection.Tokens {
		if token.Declaration.Kind != cli.DeclarationKindArgumentTerm || token.Declaration.ArgumentTerm == 0 {
			continue
		}
		termFound = true
		argument.Require(t, clitest.TokenAt(index).OwnedBy(clitest.ArgumentTermByID(token.Declaration.ArgumentTerm)))
	}
	if !termFound {
		t.Fatal("positional invocation did not produce an argument-term owned token")
	}
}
