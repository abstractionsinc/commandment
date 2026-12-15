package conformance

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderWarningsFollowTheSelectedHelpEntry(t *testing.T) {
	t.Parallel()
	calls := 0
	run := func(context.Context, *struct{}) error {
		calls++
		return nil
	}
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		batch.Warning("prefs.decode", "unknown field")
		batch.WarningFor("get", "prefs.collision", "get is reserved")
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help").Placement(cli.FlagPlacementSubtree)
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			get := cli.Command[struct{}]{
				Name: "get",
				Run:  run,
			}
			list := cli.Command[struct{}]{
				Name: "list",
				Run:  run,
			}
			root.Subcommands.Command(get)
			root.Subcommands.Command(list)
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	for _, arg := range []string{"--help", "--unknown"} {
		request := cli.InspectionRequest{Args: []string{"get", arg}}
		result, err := app.Inspect(t.Context(), request)
		if (err != nil) != (arg == "--unknown") {
			t.Fatalf("Inspect(%q) error = %v", arg, err)
		}
		if len(result.Notices) != 2 {
			t.Fatalf("Inspect(%q) notices = %v, want two warnings", arg, result.Notices)
		}
		for i, notice := range result.Notices {
			if notice.Code != cli.NoticeProviderWarning || notice.WarningIndex != i {
				t.Fatalf("warning %d = %+v", i, notice)
			}
			if _, ok := result.CommandProviders[notice.Provider]; !ok {
				t.Fatalf("warning %d has no producing provider", i)
			}
		}
	}

	var messages []string
	var stdout, stderr bytes.Buffer
	notify := func(_ context.Context, notice cli.Notice) error {
		messages = append(messages, notice.Message)
		return nil
	}
	for _, name := range []string{"list", "get"} {
		request := cli.RunRequest{
			Args:   []string{name, "--help"},
			Notify: notify,
			Stdout: &stdout,
			Stderr: &stderr,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"unknown field", "unknown field", "get is reserved"}
	if !slices.Equal(messages, want) || stderr.Len() != 0 || calls != 0 || stdout.Len() == 0 {
		t.Fatalf("warnings=%q stderr=%q calls=%d help bytes=%d, want %q only via Notify and Help without execution", messages, stderr.String(), calls, stdout.Len(), want)
	}
}

func TestProviderWarningsWriteToStderrWithoutNotify(t *testing.T) {
	t.Parallel()
	provide := func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
		batch.Warning("prefs.decode", "unknown field")
		return nil
	}
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			get := cli.Command[struct{}]{
				Name: "get",
				Run:  func(context.Context, *struct{}) error { return nil },
			}
			root.Subcommands.Command(get)
			root.Subcommands.CommandsFrom(provide)
		},
	}
	app := clitest.Compile(t, definition)
	var stderr bytes.Buffer
	request := cli.RunRequest{
		Args:   []string{"get"},
		Stderr: &stderr,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if stderr.String() != "unknown field\n" {
		t.Fatalf("stderr=%q, want %q", stderr.String(), "unknown field\n")
	}
}
