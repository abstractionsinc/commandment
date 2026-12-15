//go:build windows

package shelltest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	captureReleaseExitCode = 0xe0099556
	captureResultLimit     = 1 << 20
)

// captureHeld is a controller-owned capture process.
// It attaches a direct child to the same HPCON while the editor is held.
// Its actual native exit status and every owned handle release are checked.
func (p *terminalProcess) captureHeld(ctx context.Context, _ string, authorize func(context.Context) error) ([]string, error) {
	if err := context.Cause(ctx); err != nil {
		failure := nativeCaptureError{
			operation: captureContext,
			cause:     err,
		}
		return nil, failure
	}
	source, err := os.Executable()
	if err != nil {
		failure := nativeCaptureError{
			operation: resolveCaptureExecutable,
			cause:     err,
		}
		return nil, failure
	}
	relative := filepath.FromSlash(captureExecutablePath)
	if err := copyWorkspaceExecutable(p.workspace, relative, source); err != nil {
		return nil, err
	}
	bootstrap := relative + bootstrapSuffix
	contents := strings.NewReader(captureBootstrap)
	if err := createWorkspaceFile(p.workspace, bootstrap, contents); err != nil {
		return nil, err
	}
	executable := filepath.Join(p.workspace, relative)
	if err := p.runCaptureChild(ctx, executable, authorize); err != nil {
		return nil, err
	}
	var data []byte
	readResult := func(parent windows.Handle, leaf string) error {
		h, err := openFileChild(parent, leaf)
		if err != nil {
			failure := nativeCaptureError{
				operation: openCaptureResult,
				cause:     err,
			}
			return failure
		}
		if err := rejectReparsePoint(h); err != nil {
			closeErr := windows.CloseHandle(h)
			if closeErr != nil {
				closeErr = nativeCaptureError{
					operation: closeCaptureResult,
					cause:     closeErr,
				}
				return errors.Join(err, closeErr)
			}
			return err
		}
		file := os.NewFile(uintptr(h), leaf)
		if file == nil {
			closeErr := windows.CloseHandle(h)
			if closeErr == nil {
				return errCaptureResultAdoption
			}
			closeErr = nativeCaptureError{
				operation: closeCaptureResult,
				cause:     closeErr,
			}
			return errors.Join(errCaptureResultAdoption, closeErr)
		}
		reader := io.LimitReader(file, captureResultLimit+1)
		data, err = io.ReadAll(reader)
		closeErr := file.Close()
		if err != nil {
			err = nativeCaptureError{
				operation: readCaptureResult,
				cause:     err,
			}
		}
		if closeErr != nil {
			closeErr = nativeCaptureError{
				operation: closeCaptureResult,
				cause:     closeErr,
			}
		}
		if err == nil {
			return closeErr
		}
		if closeErr == nil {
			return err
		}
		return errors.Join(err, closeErr)
	}
	resultPath := filepath.FromSlash(captureResultPath)
	err = withWorkspaceParent(p.workspace, resultPath, readResult)
	if err != nil {
		return nil, err
	}
	if len(data) > captureResultLimit {
		return nil, errCaptureResultLimit
	}
	var lines []string
	if err := json.Unmarshal(data, &lines); err != nil {
		failure := nativeCaptureError{
			operation: decodeCaptureResult,
			cause:     err,
		}
		return nil, failure
	}
	if len(lines) > terminalRows {
		return nil, errCaptureRowsLimit
	}
	return lines, nil
}

func (p *terminalProcess) runCaptureChild(ctx context.Context, executable string, authorize func(context.Context) error) (result error) {
	if err := context.Cause(ctx); err != nil {
		failure := nativeCaptureError{
			operation: captureContext,
			cause:     err,
		}
		return failure
	}
	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		failure := nativeCaptureError{
			operation: allocateCaptureAttributes,
			cause:     err,
		}
		return failure
	}
	defer attributes.Delete()
	// #nosec G103 -- Win32 requires the address and size of the typed ConPTY handle.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, unsafe.Pointer(&p.console), unsafe.Sizeof(p.console)); err != nil {
		failure := nativeCaptureError{
			operation: attachCaptureConsole,
			cause:     err,
		}
		return failure
	}
	path, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		failure := nativeCaptureError{
			operation: encodeCaptureExecutable,
			cause:     err,
		}
		return failure
	}
	commandLine := windows.ComposeCommandLine([]string{executable})
	argv, err := windows.UTF16FromString(commandLine)
	if err != nil {
		failure := nativeCaptureError{
			operation: encodeCaptureCommandLine,
			cause:     err,
		}
		return failure
	}
	dir, err := windows.UTF16PtrFromString(p.workspace)
	if err != nil {
		failure := nativeCaptureError{
			operation: encodeCaptureWorkspace,
			cause:     err,
		}
		return failure
	}
	attributeList := attributes.List()
	infoSize := uint32(unsafe.Sizeof(windows.StartupInfoEx{}))
	startupInfo := windows.StartupInfo{
		Cb: infoSize,
	}
	startup := windows.StartupInfoEx{
		StartupInfo:             startupInfo,
		ProcThreadAttributeList: attributeList,
	}
	var info windows.ProcessInformation
	if err := windows.CreateProcess(path, &argv[0], nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_SUSPENDED, nil, dir, &startup.StartupInfo, &info); err != nil {
		failure := nativeCaptureError{
			operation: startCaptureChild,
			cause:     err,
		}
		return failure
	}
	child := ownWindowsProcess(info.Process)
	child.startObservation()
	thread := info.Thread
	defer func() {
		// Independent capture release never destroys the editor's job. A
		// failed release returns bounded failure with eventual disposal owned
		// by the capture child's observer, not an abandoned native handle.
		releaseErr := child.requestTermination(captureReleaseExitCode)
		var threadCloseErr error
		if thread != 0 {
			threadCloseErr = windows.CloseHandle(thread)
			thread = 0
			if threadCloseErr != nil {
				threadCloseErr = nativeCaptureError{
					operation: releaseCaptureThread,
					cause:     threadCloseErr,
				}
			}
		}
		child.finishRelease()
		cleanup := context.WithoutCancel(ctx)
		settlementCtx, cancel := context.WithTimeout(cleanup, terminalCleanupTimeout)
		defer cancel()
		settled := child.awaitSettlement(settlementCtx)
		_, observationErr := child.observation()
		if !settled {
			cause := context.Cause(settlementCtx)
			failure := nativeCaptureError{
				operation: settleCaptureChild,
				cause:     cause,
			}
			result = errors.Join(result, releaseErr, threadCloseErr, observationErr, failure)
			return
		}
		exitErr := child.independentExit(captureReleaseExitCode, captureChildExit)
		result = errors.Join(result, releaseErr, threadCloseErr, observationErr, child.statusErr, child.settlementErr, exitErr)
	}()
	if err := windows.AssignProcessToJobObject(p.job, info.Process); err != nil {
		failure := nativeCaptureError{
			operation: assignCaptureJob,
			cause:     err,
		}
		return failure
	}
	if err := context.Cause(ctx); err != nil {
		failure := nativeCaptureError{
			operation: captureContext,
			cause:     err,
		}
		return failure
	}
	if err := authorize(ctx); err != nil {
		return err
	}
	if _, err := windows.ResumeThread(thread); err != nil {
		failure := nativeCaptureError{
			operation: resumeCaptureChild,
			cause:     err,
		}
		return failure
	}
	closeErr := windows.CloseHandle(thread)
	thread = 0
	if closeErr != nil {
		failure := nativeCaptureError{
			operation: releaseCaptureThread,
			cause:     closeErr,
		}
		return failure
	}
	waitCtx, cancel := context.WithTimeout(ctx, terminalWriteTimeout)
	defer cancel()
	if !awaitDone(waitCtx, child.observationDone) {
		cause := context.Cause(waitCtx)
		failure := nativeCaptureError{
			operation: waitCaptureChild,
			cause:     cause,
		}
		return failure
	}
	return nil // Deferred settlement transfers all actual native outcomes.
}

var (
	errCaptureResultAdoption = errors.New("shelltest: adopt native capture result")
	errCaptureResultLimit    = errors.New("shelltest: native capture result exceeds limit")
	errCaptureRowsLimit      = errors.New("shelltest: native capture result rows exceed limit")
)

type nativeCaptureOperation string

const (
	captureContext            nativeCaptureOperation = "native capture context"
	resolveCaptureExecutable  nativeCaptureOperation = "resolve native capture executable"
	openCaptureResult         nativeCaptureOperation = "open native capture result"
	readCaptureResult         nativeCaptureOperation = "read native capture result"
	closeCaptureResult        nativeCaptureOperation = "close native capture result"
	decodeCaptureResult       nativeCaptureOperation = "decode native capture result"
	allocateCaptureAttributes nativeCaptureOperation = "allocate native capture attributes"
	attachCaptureConsole      nativeCaptureOperation = "attach native capture console"
	encodeCaptureExecutable   nativeCaptureOperation = "encode native capture executable"
	encodeCaptureCommandLine  nativeCaptureOperation = "encode native capture command line"
	encodeCaptureWorkspace    nativeCaptureOperation = "encode native capture workspace"
	startCaptureChild         nativeCaptureOperation = "start native capture child"
	settleCaptureChild        nativeCaptureOperation = "settle native capture child"
	assignCaptureJob          nativeCaptureOperation = "assign native capture job"
	resumeCaptureChild        nativeCaptureOperation = "resume native capture child"
	releaseCaptureThread      nativeCaptureOperation = "release native capture thread"
	waitCaptureChild          nativeCaptureOperation = "wait native capture child"
)

type nativeCaptureError struct {
	operation nativeCaptureOperation
	cause     error
}

func (e nativeCaptureError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e nativeCaptureError) Unwrap() error { return e.cause }
