//go:build !windows

package shelltest

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

type runtimeProbe struct{ child *unixChild }

func configureProbeCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

func (p *runtimeProbe) cancellationEstablished(ctx context.Context, err error) bool {
	// Unix native status does not identify the sender of a signal. A
	// cancellation request cannot replace an independently observed status.
	cause := ctx.Err()
	return cause != nil && errors.Is(err, cause)
}

func (p *runtimeProbe) adopt(_ context.Context, command *exec.Cmd) error {
	p.child = ownUnixCommand(command)
	p.child.startObservation()
	return nil
}

func (p *runtimeProbe) settle(ctx context.Context) (error, error) {
	awaitDone(ctx, p.child.observationDone)
	return p.finish(ctx)
}

func (p *runtimeProbe) abort(ctx context.Context) error {
	runErr, releaseErr := p.finish(ctx)
	return errors.Join(runErr, releaseErr)
}

func (p *runtimeProbe) finish(ctx context.Context) (error, error) {
	releaseErr := p.child.terminate()
	detached := context.WithoutCancel(ctx)
	settlementCtx, cancel := context.WithTimeout(detached, probeSettlementLimit)
	defer cancel()
	settled := p.child.awaitSettlement(settlementCtx)
	_, observationErr := p.child.observation()
	if !settled {
		cause := context.Cause(settlementCtx)
		settlementErr := probeResourceError{
			operation: waitProbeSettlement,
			cause:     cause,
		}
		return nil, errors.Join(observationErr, releaseErr, settlementErr)
	}
	return p.child.waitErr, errors.Join(observationErr, releaseErr)
}
