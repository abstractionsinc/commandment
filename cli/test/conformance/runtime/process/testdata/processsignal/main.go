package main

import (
	"context"
	"fmt"
	"os"

	"github.com/abstractionsinc/commandment/cli"
)

const (
	signalReadyMarker       = "COMMANDMENT_PROCESS_SIGNAL_READY"
	unexpectedReturnCode    = 86
	infrastructureErrorCode = 85
)

func main() {
	if len(os.Args) < 2 {
		_, _ = fmt.Fprintln(os.Stderr, "missing processsignal mode")
		os.Exit(infrastructureErrorCode)
	}
	mode := os.Args[1]
	os.Args = []string{"tool"}
	switch mode {
	case "abort":
		runAbort(context.Background())
	case "reraise":
		runReraise(context.Background())
	default:
		_, _ = fmt.Fprintf(os.Stderr, "unknown processsignal mode %q\n", mode)
		os.Exit(infrastructureErrorCode)
	}
}

func runAbort(ctx context.Context) {
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Interrupt().During(cli.SignalPhaseExecution).Each()
			action := root.Signals.Action.Abort(23)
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
		_, _ = fmt.Fprintf(os.Stderr, "compile abort app: %v\n", err)
		os.Exit(infrastructureErrorCode)
	}
	if err := app.RunFromProcess(ctx); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "RunFromProcess returned after terminal Abort: %v\n", err)
		os.Exit(unexpectedReturnCode)
	}
	_, _ = fmt.Fprintln(os.Stderr, "RunFromProcess returned nil after terminal Abort")
	os.Exit(unexpectedReturnCode)
}
