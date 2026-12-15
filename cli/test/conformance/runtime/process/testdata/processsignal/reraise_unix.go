//go:build !windows

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/abstractionsinc/commandment/cli"
)

func runReraise(ctx context.Context) {
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Terminate().During(cli.SignalPhaseExecution).Each()
			action := root.Signals.Action.Reraise()
			root.Signals.Policy(matcher, action)
		},
		Run: func(runCtx context.Context, _ *struct{}) error {
			if _, err := fmt.Fprintln(os.Stdout, signalReadyMarker); err != nil {
				return fmt.Errorf("write child readiness: %w", err)
			}
			<-runCtx.Done()
			return runCtx.Err()
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "compile reraise app: %v\n", err)
		os.Exit(infrastructureErrorCode)
	}
	if err := app.RunFromProcess(ctx); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "RunFromProcess returned after terminal Reraise: %v\n", err)
		os.Exit(unexpectedReturnCode)
	}
	_, _ = fmt.Fprintln(os.Stderr, "RunFromProcess returned nil after terminal Reraise")
	os.Exit(unexpectedReturnCode)
}
