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
		Run: func(_ context.Context, cfg *config) error {
			// Execution owns a mutable configuration. Its later changes must not
			// alter the finalized Notice subject snapshots.
			cfg.Verb = "handler-replacement"
			cfg.Secret = "handler-secret"
			return nil
		},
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

	// Use authored flag spelling identities as the oracle. Checking only two
	// nonzero IDs would accept an unrelated pair in the wrong subject order.
	schema := app.Schema()
	wantIDs := make(map[string]cli.ValueID)
	for _, spelling := range schema.FlagSpellings {
		if spelling.Spelling.Text != "--verb" && spelling.Spelling.Text != "--secret" {
			continue
		}
		flag, exists := schema.Flags[spelling.Flag]
		if !exists || flag.Command != schema.Root {
			t.Fatalf("subject flag relation = %#v, flag present=%t", spelling, exists)
		}
		wantIDs[spelling.Spelling.Text] = flag.Destination
	}
	if len(wantIDs) != 2 || wantIDs["--verb"] == 0 || wantIDs["--secret"] == 0 || wantIDs["--verb"] == wantIDs["--secret"] {
		t.Fatalf("unexpected authored subject IDs: %v", wantIDs)
	}
	wantSubjects := []cli.ValueID{wantIDs["--verb"], wantIDs["--secret"]}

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
	assertAdvisorySubjectRepresentations(t, delivered[0].AdvisorySubjects, wantSubjects)
	// The caller may reuse the request backing array after Run. The Notice
	// must retain the original resolved subject rather than that array.
	runRequest.Args[1] = "caller-replacement"
	runRequest.Args[3] = "caller-secret"
	assertAdvisorySubjectRepresentations(t, delivered[0].AdvisorySubjects, wantSubjects)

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
	assertAdvisorySubjectRepresentations(t, inspection.Notices[0].AdvisorySubjects, wantSubjects)
	inspectionRequest.Args[1] = "caller-replacement"
	inspectionRequest.Args[3] = "caller-secret"
	assertAdvisorySubjectRepresentations(t, inspection.Notices[0].AdvisorySubjects, wantSubjects)
}

func assertAdvisorySubjectRepresentations(t *testing.T, subjects []cli.AdvisorySubject, want []cli.ValueID) {
	t.Helper()
	if len(subjects) != 2 {
		t.Fatalf("advisory subjects = %d, want 2", len(subjects))
	}
	if subjects[0].Destination != want[0] || subjects[1].Destination != want[1] {
		t.Fatalf("advisory subject destinations = %#v, want authored order %v", subjects, want)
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

// A published Advisory subject retains its own semantic snapshot. Mutating the
// caller-owned arguments, the mutable execution configuration, or running a
// later invocation must not rewrite the earlier Notice.
func TestPublishedAdvisorySubjectDetachesFromCallerAndLaterInvocationMutation(t *testing.T) {
	t.Parallel()
	type config struct{ Verb string }
	definition := cli.Definition[config]{
		Name: "tool",
		Run: func(_ context.Context, cfg *config) error {
			cfg.Verb = "handler-replacement"
			return nil
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			verb := root.Values.String(&root.Config.Verb)
			root.Flags.ValueFor(verb).Long("verb")
			root.Advisory.Always(cli.Advisory{
				Code:     "unknown-verb",
				Severity: cli.NoticeSeverityWarning,
				Message:  "verb is not a known verb",
			}).Subject(verb)
		},
	}
	app := clitest.Compile(t, definition)
	want := advisorySubjectRepresentationText(t, app, "original-verb")

	var first []cli.Notice
	firstRequest := cli.RunRequest{
		Args: []string{"--verb", "original-verb"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			first = append(first, notice)
			return nil
		},
	}
	if err := app.Run(t.Context(), firstRequest); err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("first delivery count = %d, want 1", len(first))
	}
	assertAdvisorySubjectText(t, "published", first[0].AdvisorySubjects, want)
	firstRequest.Args[1] = "caller-replacement"
	assertAdvisorySubjectText(t, "after caller mutation", first[0].AdvisorySubjects, want)

	secondRequest := cli.RunRequest{Args: []string{"--verb", "later-verb"}}
	if err := app.Run(t.Context(), secondRequest); err != nil {
		t.Fatal(err)
	}
	assertAdvisorySubjectText(t, "after later invocation", first[0].AdvisorySubjects, want)
}

// Sensitive Advisory subjects expose redacted representation in both semantic
// inspection and host delivery channels, while an ordinary peer subject keeps
// its exact representation as the control.
func TestSensitiveAdvisorySubjectIsRedactedInInspectionAndDelivery(t *testing.T) {
	t.Parallel()
	type config struct {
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
			root.Advisory.Always(cli.Advisory{
				Code:     "redaction-check",
				Severity: cli.NoticeSeverityWarning,
				Message:  "redaction check",
			}).Subject(verb).Subject(secret)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var verbID, secretID cli.ValueID
	for _, flag := range schema.Flags {
		for _, spellingID := range flag.Spellings {
			spelling, ok := schema.FlagSpellings[spellingID]
			if !ok {
				continue
			}
			switch spelling.Spelling.Text {
			case "--verb":
				verbID = flag.Destination
			case "--secret":
				secretID = flag.Destination
			}
		}
	}
	if verbID == 0 || secretID == 0 || verbID == secretID {
		t.Fatalf("authored subject destinations = %v/%v", verbID, secretID)
	}
	check := func(label string, subjects []cli.AdvisorySubject) {
		t.Helper()
		if len(subjects) != 2 || subjects[0].Destination != verbID || subjects[1].Destination != secretID {
			t.Fatalf("%s subjects = %#v, want authored verb/secret order", label, subjects)
		}
		verb, ok := subjects[0].State.Representation()
		if !ok || verb.Redacted || verb.Text != "ordinary" || len(verb.Tokens) != 0 {
			t.Fatalf("%s ordinary subject = %#v, %v", label, verb, ok)
		}
		secret, ok := subjects[1].State.Representation()
		if !ok || !secret.Redacted || secret.Text != "" || len(secret.Tokens) != 0 {
			t.Fatalf("%s sensitive subject = %#v, %v; want redacted empty text/tokens", label, secret, ok)
		}
	}
	request := cli.InspectionRequest{
		Args: []string{"--verb", "ordinary", "--secret", "classified"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil || len(inspection.Notices) != 1 {
		t.Fatalf("Inspect() = %#v, %v, want one Advisory", inspection.Notices, err)
	}
	check("inspection", inspection.Notices[0].AdvisorySubjects)

	var delivered []cli.Notice
	runRequest := cli.RunRequest{
		Args: []string{"--verb", "ordinary", "--secret", "classified"},
		Notify: func(_ context.Context, notice cli.Notice) error {
			delivered = append(delivered, notice)
			return nil
		},
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 {
		t.Fatalf("delivery count = %d, want one", len(delivered))
	}
	check("delivery", delivered[0].AdvisorySubjects)
}

func advisorySubjectRepresentationText(t *testing.T, app cli.Application, verb string) string {
	t.Helper()
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--verb", verb}})
	if err != nil || len(inspection.Notices) != 1 || len(inspection.Notices[0].AdvisorySubjects) != 1 {
		t.Fatalf("Inspect(%q) = %#v, %v", verb, inspection.Notices, err)
	}
	representation, ok := inspection.Notices[0].AdvisorySubjects[0].State.Representation()
	if !ok || representation.Redacted || representation.Text != verb {
		t.Fatalf("subject representation = %#v, %v, want %q", representation, ok, verb)
	}
	return representation.Text
}

func assertAdvisorySubjectText(t *testing.T, label string, subjects []cli.AdvisorySubject, want string) {
	t.Helper()
	if len(subjects) != 1 {
		t.Fatalf("%s subjects = %#v, want one", label, subjects)
	}
	representation, ok := subjects[0].State.Representation()
	if !ok || representation.Redacted || representation.Text != want {
		t.Fatalf("%s representation = %#v, %v, want %q", label, representation, ok, want)
	}
}

// Missing optional subjects retain their authored destination and a finalized
// absent state without fabricating a resolved value in either public operation.
func TestAdvisoryMissingSubjectPreservesDestinationWithoutInventingState(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{
		Name: "missing-advisory",
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Flags.ValueFor(value).Occurrences(cli.Count.Optional()).Long("value")
			root.Advisory.Always(cli.Advisory{Code: "missing", Severity: cli.NoticeSeverityWarning, Message: "missing value"}).Subject(value)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var want cli.ValueID
	for _, flag := range schema.Flags {
		if flag.Command == schema.Root {
			want = flag.Destination
		}
	}
	if want == 0 {
		t.Fatal("missing subject has no authored destination")
	}
	check := func(label string, subjects []cli.AdvisorySubject) {
		t.Helper()
		if len(subjects) != 1 || subjects[0].Destination != want || subjects[0].State.State() != cli.ResolutionStateAbsent {
			t.Fatalf("%s subjects = %#v, want absent authored destination %v", label, subjects, want)
		}
		if representation, exists := subjects[0].State.Representation(); exists {
			t.Fatalf("%s synthesized unavailable representation: %#v", label, representation)
		}
	}
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil || len(inspection.Notices) != 1 {
		t.Fatalf("Inspect = %#v, error %v, want one Advisory", inspection.Notices, err)
	}
	check("Inspect", inspection.Notices[0].AdvisorySubjects)
	var delivered []cli.Notice
	request := cli.RunRequest{Notify: func(_ context.Context, notice cli.Notice) error {
		delivered = append(delivered, notice)
		return nil
	}}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 {
		t.Fatalf("Run delivered %d Notices, want one", len(delivered))
	}
	check("Run", delivered[0].AdvisorySubjects)
}

func TestAdvisoryMessageArgumentsUseFinalizedSafeSubjects(t *testing.T) {
	t.Parallel()
	type config struct{ Verb, Other, Secret string }
	definition := cli.Definition[config]{
		Name: "tool",
		Localization: cli.Localization{DefaultLocale: "en", Bundles: []cli.TranslationBundle{{
			Locale: "fr", Translations: cli.Translations{"verb {verb}; other {other}; secret {secret}": "verbe {verb}; autre {other}; secret {secret}"},
		}}},
		Declare: func(cb *cli.CommandBuilder[config]) {
			verb := cb.Values.String(&cb.Config.Verb)
			cb.Flags.ValueFor(verb).Long("verb")
			other := cb.Values.String(&cb.Config.Other)
			cb.Flags.ValueFor(other).Long("other")
			secret := cb.Values.String(&cb.Config.Secret)
			cb.Flags.ValueFor(secret).Long("secret").Sensitive()
			cb.Advisory.Always(cli.Advisory{Code: "unknown-verb", Severity: cli.NoticeSeverityWarning, Message: "verb {verb}; other {other}; secret {secret}"}).
				Subject(verb).Subject(other).Subject(secret).
				MessageArgument("verb", verb).MessageArgument("other", other).MessageArgument("secret", secret)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	args := []string{"--verb", "{other}", "--secret", "classified"}
	want := "verbe {other}; autre <unavailable>; secret <redacted>"
	request := cli.InspectionRequest{Args: args, Locale: "fr"}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(inspection.Notices) != 1 || inspection.Notices[0].Message != want {
		t.Fatalf("inspection notices = %+v, want one with message %q", inspection.Notices, want)
	}
	var delivered []cli.Notice
	err = app.Run(t.Context(), cli.RunRequest{Args: args, Locale: "fr", Notify: func(_ context.Context, notice cli.Notice) error {
		delivered = append(delivered, notice)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(delivered) != 1 || delivered[0].Message != want {
		t.Fatalf("delivered notices = %+v, want one with message %q", delivered, want)
	}
}
