//go:build windows

package shelltest

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const probeCancelExitCode = 0xe0099557

// The immutable OS procedure binding shares the module handle.
//
//nolint:gochecknoglobals // This is an OS binding, not operation state.
var (
	ntdll         = windows.NewLazySystemDLL("ntdll.dll")
	resumeProcess = ntdll.NewProc("NtResumeProcess")
)

type runtimeProbe struct {
	child    *windowsChild
	job      windows.Handle
	canceled bool
}

func configureProbeCommand(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_SUSPENDED,
	}
}

func (p *runtimeProbe) cancellationEstablished(ctx context.Context, err error) bool {
	if ctx.Err() == nil {
		return false
	}
	if !p.canceled {
		return false
	}
	if !p.child.terminationRequested {
		return false
	}
	if p.child.exitedFirst {
		return false
	}
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return false
	}
	return exit.ExitCode() == int(probeCancelExitCode)
}

func (p *runtimeProbe) adopt(ctx context.Context, command *exec.Cmd) error {
	p.child = ownWindowsCommand(command)
	p.child.startObservation()
	adopt := func(handle windows.Handle) error {
		job, err := windows.CreateJobObject(nil, nil)
		if err != nil {
			failure := probeResourceError{
				operation: createProbeJob,
				cause:     err,
			}
			return failure
		}
		p.job = job
		if err := windows.AssignProcessToJobObject(job, handle); err != nil {
			failure := probeResourceError{
				operation: assignProbeJob,
				cause:     err,
			}
			return failure
		}
		if cause := context.Cause(ctx); cause != nil {
			failure := probeResourceError{
				operation: resumeProbe,
				cause:     cause,
			}
			return failure
		}
		status, _, _ := resumeProcess.Call(uintptr(handle))
		if status != 0 {
			failure := probeResourceError{
				operation: resumeProbe,
				cause:     windows.NTStatus(status & math.MaxUint32),
			}
			return failure
		}
		return nil
	}
	return p.child.withHandle(adopt)
}

func (p *runtimeProbe) settle(ctx context.Context) (error, error) {
	p.canceled = !awaitDone(ctx, p.child.observationDone)
	return p.finish(ctx)
}

func (p *runtimeProbe) abort(ctx context.Context) error {
	runErr, releaseErr := p.finish(ctx)
	return errors.Join(runErr, releaseErr)
}

func (p *runtimeProbe) finish(ctx context.Context) (error, error) {
	releaseErr := p.child.requestTermination(probeCancelExitCode)
	var terminateErr, closeErr error
	if p.job != 0 {
		// Job containment is probe policy, independent of direct-child status.
		terminateErr = windows.TerminateJobObject(p.job, probeCancelExitCode)
		closeErr = windows.CloseHandle(p.job)
		p.job = 0
		if terminateErr != nil {
			terminateErr = probeResourceError{
				operation: terminateProbeJob,
				cause:     terminateErr,
			}
		}
		if closeErr != nil {
			closeErr = probeResourceError{
				operation: releaseProbeJob,
				cause:     closeErr,
			}
		}
	}
	p.child.finishRelease()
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
		return nil, errors.Join(releaseErr, terminateErr, closeErr, observationErr, settlementErr)
	}
	return p.child.settlementErr, errors.Join(releaseErr, terminateErr, closeErr, observationErr, p.child.statusErr)
}

func retryableProcessStart(error) bool { return false }
