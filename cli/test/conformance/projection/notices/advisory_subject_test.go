package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestAdvisorySubjectsProjectFinalDetachedValueState(t *testing.T) {
	t.Parallel()

	type config = struct {
		Verb   string
		Secret string
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			verb := root.Values.String(&root.Config.Verb)
			root.Flags.ValueFor(verb).Long("verb")
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
			advisory := cli.Advisory{
				Code:     "unknown-verb",
				Severity: cli.NoticeSeverityWarning,
				Message:  "verb is not a known verb",
			}
			root.Advisory.Always(advisory).Subject(verb).Subject(secret)
		},
	}
	app := clitest.Compile(t, definition)

	var delivered []cli.Notice
	runRequest := cli.RunRequest{
		Args: []string{"--verb", "frobnicate", "--secret", "classified"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, notice)
			return nil
		},
	}
	err := app.Run(t.Context(), runRequest)
	if err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 {
		t.Fatalf("delivered notices = %d, want 1", len(delivered))
	}
	assertAdvisorySubjectRepresentations(t, delivered[0].AdvisorySubjects)

	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--verb", "frobnicate", "--secret", "classified"},
	}
	inspection, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil {
		t.Fatal(err)
	}
	if len(inspection.Notices) != 1 {
		t.Fatalf("inspection notices = %d, want 1", len(inspection.Notices))
	}
	assertAdvisorySubjectRepresentations(t, inspection.Notices[0].AdvisorySubjects)
}

func assertAdvisorySubjectRepresentations(t *testing.T, subjects []cli.AdvisorySubject) {
	t.Helper()
	if len(subjects) != 2 {
		t.Fatalf("advisory subjects = %d, want 2", len(subjects))
	}
	if subjects[0].Destination == 0 || subjects[1].Destination == 0 || subjects[0].Destination == subjects[1].Destination {
		t.Fatalf("advisory subject destinations = %#v", subjects)
	}
	verb, ok := subjects[0].State.Representation()
	if !ok || verb.Redacted || verb.Text != "frobnicate" {
		t.Fatalf("verb representation = %#v, %v", verb, ok)
	}
	secret, ok := subjects[1].State.Representation()
	if !ok || !secret.Redacted || secret.Text != "" || len(secret.Tokens) != 0 {
		t.Fatalf("secret representation = %#v, %v", secret, ok)
	}
}

func TestSuppressedAdvisoryRetainsSubjectStateInInspectionButIsNotDelivered(t *testing.T) {
	t.Parallel()

	type config = struct {
		Verb  string
		Quiet bool
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			verb := root.Values.String(&root.Config.Verb)
			root.Flags.ValueFor(verb).Long("verb")
			quiet := root.Flags.Bool(&root.Config.Quiet).Occurrences(cli.Count.Optional())
			quiet.Long("quiet")
			advisory := cli.Advisory{
				Code:     "unknown-verb",
				Severity: cli.NoticeSeverityWarning,
				Message:  "verb is not a known verb",
			}
			root.Advisory.Always(advisory).Subject(verb)
			match := cli.NoticeMatch{
				AdvisoryCode: "unknown-verb",
			}
			root.Notice.SuppressWhen(root.When.Equal(quiet, true), match)
		},
	}
	app := clitest.Compile(t, definition)

	inspectionRequest := cli.InspectionRequest{
		Args: []string{"--verb", "frobnicate", "--quiet"},
	}
	inspection, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil {
		t.Fatal(err)
	}
	if len(inspection.Notices) != 1 || inspection.Notices[0].Suppression != cli.NoticeSuppressionSuppressed {
		t.Fatalf("inspection notices = %#v", inspection.Notices)
	}
	representation, ok := inspection.Notices[0].AdvisorySubjects[0].State.Representation()
	if !ok || representation.Text != "frobnicate" || representation.Redacted {
		t.Fatalf("suppressed subject representation = %#v, %v", representation, ok)
	}

	delivered := 0
	runRequest := cli.RunRequest{
		Args: []string{"--verb", "frobnicate", "--quiet"},
		Notify: func(context.Context, cli.Notice) error {
			delivered++
			return nil
		},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	if delivered != 0 {
		t.Fatalf("delivered suppressed notices = %d, want 0", delivered)
	}
}
