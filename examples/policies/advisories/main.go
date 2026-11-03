package main

import (
	"context"
	"fmt"
	"os"

	"github.com/abstractionsinc/commandment/cli"
)

type approachConfig struct {
	Target   string
	Reckless bool
	Quiet    bool
}

var definition = cli.Definition[struct{}]{
	Name: "alienctl",
	Declare: func(cb *cli.CommandBuilder[struct{}]) {
		cmd := cli.Command[approachConfig]{
			Name: "approach",
			Declare: func(cb *cli.CommandBuilder[approachConfig]) {
				target := cb.Arguments.String(&cb.Config.Target, "target")
				reckless := cb.Flags.Bool(&cb.Config.Reckless).Occurrences(cli.Count.Optional())
				reckless.Long("reckless")
				quiet := cb.Flags.Bool(&cb.Config.Quiet).Occurrences(cli.Count.Optional())
				quiet.Long("quiet")

				advisory := cli.Advisory{
					Code:     "reckless-approach",
					Severity: cli.NoticeSeverityWarning,
					Message:  "reckless approach enabled",
				}
				cb.Advisory.When(cb.When.Equal(reckless, true), advisory).Subject(target)
				cb.Notice.SuppressWhen(cb.When.Equal(quiet, true), cli.NoticeMatch{
					AdvisoryCode: advisory.Code,
				})
			},
			Run: func(_ context.Context, cfg *approachConfig) error {
				fmt.Printf("approaching %s\n", cfg.Target)
				return nil
			},
		}
		cb.Subcommands.Command(cmd)
	},
}

func main() {
	app, err := cli.Compile(definition)
	if err != nil {
		_ = cli.WriteError(os.Stderr, err)
		os.Exit(1)
	}
	notify := func(_ context.Context, notice cli.Notice) error {
		if notice.AdvisoryCode != "reckless-approach" || len(notice.AdvisorySubjects) != 1 {
			return nil
		}
		target, ok := notice.AdvisorySubjects[0].State.Representation()
		if !ok || target.Redacted {
			return nil
		}
		if _, err := fmt.Fprintf(os.Stderr, "warning: reckless approach to %s\n", target.Text); err != nil {
			return fmt.Errorf("write advisory: %w", err)
		}
		return nil
	}
	request := cli.RunRequest{
		Args:   os.Args[1:],
		Notify: notify,
	}
	if err := app.Run(context.Background(), request); err != nil {
		_ = cli.WriteError(os.Stderr, err)
		os.Exit(cli.ExitCode(err))
	}
}
