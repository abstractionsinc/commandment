package processspec

import (
	"context"

	"github.com/abstractionsinc/commandment/cli"
)

// SignalPipelineDefinition returns the shared signal-pipeline application
// declaration used by both the parent schema control and the process host.
func SignalPipelineDefinition(onRun func() error) cli.Definition[struct{}] {
	return cli.Definition[struct{}]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			matcher := root.Signals.Match.Interrupt().During(cli.SignalPhaseExecution).Each()
			action := root.Signals.Action.Ignore()
			root.Signals.Policy(matcher, action)
		},
		Run: func(context.Context, *struct{}) error {
			if onRun != nil {
				return onRun()
			}
			return nil
		},
	}
}
