//go:build windows

package shelltest

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const boundaryHelperPath = boundaryDirectory + `\gate.exe`

type fileAttributeTagInfo struct {
	attributes uint32
	reparseTag uint32
}

type fileDispositionInfo struct {
	deleteFile byte
}

type fileCaseSensitiveInfo struct {
	flags uint32
}

func prepareWorkspace(workspace string) (result error) {
	root, err := openRoot(workspace)
	if err != nil {
		failure := workspaceError{
			operation: openWorkspace,
			cause:     err,
		}
		return failure
	}
	defer func() {
		if err := windows.CloseHandle(root); err != nil {
			failure := workspaceError{
				operation: closeWorkspace,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	if err := rejectReparsePoint(root); err != nil {
		return err
	}
	return nil
}

func createWorkspaceFile(workspace, relative string, source io.Reader) error {
	materialize := func(parent windows.Handle, name string) error {
		return materializeLeaf(parent, name, relative, source, dataFile)
	}
	return withWorkspaceParent(workspace, relative, materialize)
}

func ensureWorkspaceDirectory(workspace, relative string) error {
	operation := func(parent windows.Handle, name string) error {
		handle, err := openDirectoryChild(parent, name)
		if objectMissing(err) {
			handle, err = createDirectoryChild(parent, name)
		}
		if err != nil {
			failure := workspaceError{
				operation: prepareStartupPath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		reparseErr := rejectReparsePoint(handle)
		if reparseErr != nil {
			reparseErr = workspaceError{
				operation: prepareStartupPath,
				path:      relative,
				cause:     reparseErr,
			}
		}
		closeErr := windows.CloseHandle(handle)
		if closeErr != nil {
			closeErr = workspaceError{
				operation: closeWorkspaceDirectory,
				path:      relative,
				cause:     closeErr,
			}
		}
		if reparseErr != nil && closeErr != nil {
			return errors.Join(reparseErr, closeErr)
		}
		if reparseErr != nil {
			return reparseErr
		}
		return closeErr
	}
	return withWorkspaceParent(workspace, relative, operation)
}

func replaceWorkspaceFile(workspace, relative string) error {
	operation := func(parent windows.Handle, name string) error {
		handle, err := openFileChild(parent, name)
		if err == nil {
			if err := rejectReparsePoint(handle); err != nil {
				failure := workspaceError{
					operation: prepareStartupPath,
					path:      relative,
					cause:     err,
				}
				closeErr := windows.CloseHandle(handle)
				if closeErr != nil {
					closeErr = workspaceError{
						operation: closePathForRemoval,
						path:      relative,
						cause:     closeErr,
					}
					return errors.Join(failure, closeErr)
				}
				return failure
			}
			deleteErr := markForDeletion(handle)
			if deleteErr != nil {
				deleteErr = workspaceError{
					operation: prepareStartupPath,
					path:      relative,
					cause:     deleteErr,
				}
			}
			closeErr := windows.CloseHandle(handle)
			if closeErr != nil {
				closeErr = workspaceError{
					operation: closePathForRemoval,
					path:      relative,
					cause:     closeErr,
				}
			}
			if deleteErr != nil && closeErr != nil {
				return errors.Join(deleteErr, closeErr)
			}
			if deleteErr != nil {
				return deleteErr
			}
			if closeErr != nil {
				return closeErr
			}
		} else if !objectMissing(err) {
			failure := workspaceError{
				operation: prepareStartupPath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		source := bytes.NewReader(nil)
		return materializeLeaf(parent, name, relative, source, dataFile)
	}
	return withWorkspaceParent(workspace, relative, operation)
}

func copyWorkspaceExecutable(workspace, relative, source string) (result error) {
	input, err := os.Open(source) // #nosec G304 -- source is os.Executable(), not caller-authored workspace input.
	if err != nil {
		failure := workspaceError{
			operation: openHelperSource,
			cause:     err,
		}
		return failure
	}
	defer func() {
		if err := input.Close(); err != nil {
			failure := workspaceError{
				operation: closeHelperSource,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	operation := func(parent windows.Handle, name string) error {
		return materializeLeaf(parent, name, relative, input, helperExecutable)
	}
	return withWorkspaceParent(workspace, relative, operation)
}

// materializeLeaf owns the exclusive-create, content, sync, close and
// rollback transaction for one contained leaf on Windows. The duplicate
// rollback handle survives an output Close that reports failure.
func materializeLeaf(parent windows.Handle, name, relative string, source io.Reader, kind leafKind) (result error) {
	handle, err := createFileChild(parent, name)
	if err != nil {
		failure := leafError{
			operation: createLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	file := os.NewFile(uintptr(handle), name)
	if file == nil {
		removeErr := markForDeletion(handle)
		closeErr := windows.CloseHandle(handle)
		failure := leafError{
			operation: adoptLeaf,
			kind:      kind,
			path:      relative,
		}
		if removeErr == nil && closeErr == nil {
			return failure
		}
		if removeErr != nil {
			removeErr = workspaceError{
				operation: rollbackWorkspaceLeaf,
				path:      relative,
				cause:     removeErr,
			}
		}
		if closeErr != nil {
			closeErr = leafError{
				operation: closeLeaf,
				kind:      kind,
				path:      relative,
				cause:     closeErr,
			}
		}
		return errors.Join(failure, removeErr, closeErr)
	}
	rollback, err := duplicateRollbackHandle(handle)
	if err != nil {
		removeErr := markForDeletion(handle)
		closeErr := file.Close()
		failure := workspaceError{
			operation: retainRollbackHandle,
			path:      relative,
			cause:     err,
		}
		if removeErr == nil && closeErr == nil {
			return failure
		}
		if removeErr != nil {
			removeErr = workspaceError{
				operation: rollbackWorkspaceLeaf,
				path:      relative,
				cause:     removeErr,
			}
		}
		if closeErr != nil {
			closeErr = leafError{
				operation: closeLeaf,
				kind:      kind,
				path:      relative,
				cause:     closeErr,
			}
		}
		return errors.Join(failure, removeErr, closeErr)
	}
	remove := true
	defer func() {
		var failures []error
		if remove {
			if err := markForDeletion(rollback); err != nil {
				failure := workspaceError{
					operation: rollbackWorkspaceLeaf,
					path:      relative,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		if err := windows.CloseHandle(rollback); err != nil {
			failure := workspaceError{
				operation: releaseRollbackHandle,
				path:      relative,
				cause:     err,
			}
			failures = append(failures, failure)
		}
		if file != nil {
			if err := file.Close(); err != nil {
				failure := leafError{
					operation: closeLeaf,
					kind:      kind,
					path:      relative,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		if len(failures) != 0 {
			causes := make([]error, 1+len(failures))
			causes[0] = result
			copy(causes[1:], failures)
			result = errors.Join(causes...)
		}
	}()
	if _, err := io.Copy(file, source); err != nil {
		failure := leafError{
			operation: writeLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	if err := file.Sync(); err != nil {
		failure := leafError{
			operation: flushLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	err = file.Close()
	file = nil
	if err != nil {
		failure := leafError{
			operation: closeLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	remove = false
	return nil
}

// DuplicateHandle keeps rollback's deletion capability alive independently
// of os.File.Close, including when Close reports failure after releasing its
// original kernel handle. The duplicate is always explicitly closed.
func duplicateRollbackHandle(handle windows.Handle) (windows.Handle, error) {
	var rollback windows.Handle
	process := windows.CurrentProcess()
	if err := windows.DuplicateHandle(process, handle, process, &rollback, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return 0, err //nolint:wrapcheck // Leaf transaction owns rollback-handle acquisition failure.
	}
	return rollback, nil
}

func removeWorkspaceFile(workspace, relative string) error {
	return removePath(workspace, relative, openFileChild)
}

func removeWorkspaceDirectory(workspace, relative string) error {
	return removePath(workspace, relative, openDirectoryChild)
}

func removePath(workspace, relative string, open func(windows.Handle, string) (windows.Handle, error)) error {
	remove := func(parent windows.Handle, name string) (result error) {
		handle, err := open(parent, name)
		if err != nil {
			failure := workspaceError{
				operation: openPathForRemoval,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		defer func() {
			if err := windows.CloseHandle(handle); err != nil {
				failure := workspaceError{
					operation: closePathForRemoval,
					path:      relative,
					cause:     err,
				}
				result = errors.Join(result, failure)
			}
		}()
		if err := markForDeletion(handle); err != nil {
			failure := workspaceError{
				operation: removeWorkspacePath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		return nil
	}
	return withWorkspaceParent(workspace, relative, remove)
}

func withWorkspaceParent(workspace, relative string, operation func(windows.Handle, string) error) (result error) {
	root, err := openRoot(workspace)
	if err != nil {
		failure := workspaceError{
			operation: openWorkspace,
			cause:     err,
		}
		return failure
	}
	var owned []windows.Handle
	defer func() {
		var failures []error
		for _, handle := range slices.Backward(owned) {
			if err := windows.CloseHandle(handle); err != nil {
				failure := workspaceError{
					operation: closeWorkspaceDirectory,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		if err := windows.CloseHandle(root); err != nil {
			failure := workspaceError{
				operation: closeWorkspace,
				cause:     err,
			}
			failures = append(failures, failure)
		}
		if len(failures) != 0 {
			causes := make([]error, 1+len(failures))
			causes[0] = result
			copy(causes[1:], failures)
			result = errors.Join(causes...)
		}
	}()
	if err := rejectReparsePoint(root); err != nil {
		return err
	}

	clean := filepath.Clean(relative)
	parts := strings.Split(clean, string(filepath.Separator))
	leaf := parts[len(parts)-1]
	if leaf == "" {
		return errEmptyWorkspacePath
	}
	parent := root
	owned = make([]windows.Handle, 0, len(parts)-1)

	for _, component := range parts[:len(parts)-1] {
		directory, openErr := openDirectoryChild(parent, component)
		if openErr != nil {
			if !objectMissing(openErr) {
				failure := workspaceError{
					operation: openWorkspaceDirectory,
					path:      component,
					cause:     openErr,
				}
				return failure
			}
			directory, openErr = createDirectoryChild(parent, component)
			if openErr != nil {
				failure := workspaceError{
					operation: createWorkspaceDirectory,
					path:      component,
					cause:     openErr,
				}
				return failure
			}
		}
		if err := rejectReparsePoint(directory); err != nil {
			closeErr := windows.CloseHandle(directory)
			if closeErr == nil {
				return err
			}
			failure := workspaceError{
				operation: closeWorkspaceDirectory,
				path:      component,
				cause:     closeErr,
			}
			return errors.Join(err, failure)
		}
		owned = append(owned, directory)
		parent = directory
	}

	return operation(parent, leaf)
}

func openRoot(workspace string) (windows.Handle, error) {
	path := filepath.Clean(workspace)
	if tail, ok := strings.CutPrefix(path, `\\`); ok {
		path = `\??\UNC\` + tail
	} else {
		path = `\??\` + path
	}
	name, err := windows.NewNTUnicodeString(path)
	if err != nil {
		return 0, err //nolint:wrapcheck // Contained path owner adds the path and operation subject.
	}
	attributes, err := objectAttributes(0, name)
	if err != nil {
		return 0, err
	}
	return ntOpenDirectory(&attributes, windows.FILE_OPEN)
}

func openFileChild(parent windows.Handle, name string) (windows.Handle, error) {
	attributes, err := childAttributes(parent, name)
	if err != nil {
		return 0, err
	}
	return ntOpenFile(&attributes, windows.FILE_OPEN)
}

func openDirectoryChild(parent windows.Handle, name string) (windows.Handle, error) {
	attributes, err := childAttributes(parent, name)
	if err != nil {
		return 0, err
	}
	return ntOpenDirectory(&attributes, windows.FILE_OPEN)
}

func createFileChild(parent windows.Handle, name string) (windows.Handle, error) {
	return createChild(parent, name, ntOpenFile)
}

func createDirectoryChild(parent windows.Handle, name string) (windows.Handle, error) {
	return createChild(parent, name, ntOpenDirectory)
}

func childAttributes(parent windows.Handle, name string) (windows.OBJECT_ATTRIBUTES, error) {
	objectName, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return windows.OBJECT_ATTRIBUTES{}, err //nolint:wrapcheck // Contained path owner adds path and operation.
	}
	return objectAttributes(parent, objectName)
}

func createChild(parent windows.Handle, name string, open func(*windows.OBJECT_ATTRIBUTES, uint32) (windows.Handle, error)) (windows.Handle, error) {
	attributes, err := childAttributes(parent, name)
	if err != nil {
		return 0, err
	}
	handle, err := open(&attributes, windows.FILE_CREATE)
	if err != nil {
		return 0, err
	}
	if err := rejectReparsePoint(handle); err != nil {
		closeErr := windows.CloseHandle(handle)
		if closeErr != nil {
			closeErr = workspaceError{
				operation: closeWorkspaceChild,
				path:      name,
				cause:     closeErr,
			}
		}
		return 0, errors.Join(err, closeErr)
	}
	return handle, nil
}

func objectAttributes(parent windows.Handle, name *windows.NTUnicodeString) (windows.OBJECT_ATTRIBUTES, error) {
	flags := uint32(windows.OBJ_DONT_REPARSE)
	if parent == 0 {
		flags |= windows.OBJ_CASE_INSENSITIVE
	} else {
		caseSensitive, err := directoryCaseSensitive(parent)
		if err != nil {
			return windows.OBJECT_ATTRIBUTES{}, err
		}
		if !caseSensitive {
			flags |= windows.OBJ_CASE_INSENSITIVE
		}
	}
	attributes := windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: parent,
		ObjectName:    name,
		Attributes:    flags,
	}
	return attributes, nil
}

func directoryCaseSensitive(handle windows.Handle) (bool, error) {
	var info fileCaseSensitiveInfo
	// #nosec G103 -- Win32 fills this typed case-sensitivity record.
	if err := windows.GetFileInformationByHandleEx(handle, windows.FileCaseSensitiveInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		failure := workspaceError{
			operation: inspectWorkspaceCase,
			cause:     err,
		}
		return false, failure
	}
	return info.flags&windows.FILE_CS_FLAG_CASE_SENSITIVE_DIR != 0, nil
}

func ntOpenFile(attributes *windows.OBJECT_ATTRIBUTES, disposition uint32) (windows.Handle, error) {
	options := uint32(windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_NON_DIRECTORY_FILE)
	return ntOpenObject(attributes, windows.FILE_ATTRIBUTE_NORMAL, 0, disposition, options)
}

func ntOpenDirectory(attributes *windows.OBJECT_ATTRIBUTES, disposition uint32) (windows.Handle, error) {
	options := uint32(windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT | windows.FILE_DIRECTORY_FILE)
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	return ntOpenObject(attributes, windows.FILE_ATTRIBUTE_DIRECTORY, share, disposition, options)
}

func ntOpenObject(attributes *windows.OBJECT_ATTRIBUTES, fileAttributes, share, disposition, options uint32) (windows.Handle, error) {
	access := uint32(windows.FILE_GENERIC_READ | windows.FILE_GENERIC_WRITE | windows.DELETE)
	var status windows.IO_STATUS_BLOCK
	var handle windows.Handle
	var allocation int64
	err := windows.NtCreateFile(&handle, access, attributes, &status, &allocation, fileAttributes, share, disposition, options, 0, 0)
	if err != nil {
		return 0, err //nolint:wrapcheck // Native status is classified by the contained path owner.
	}
	return handle, nil
}

func rejectReparsePoint(handle windows.Handle) error {
	var info fileAttributeTagInfo
	// #nosec G103 -- Win32 fills this typed reparse-tag record.
	if err := windows.GetFileInformationByHandleEx(handle, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		failure := workspaceError{
			operation: inspectWorkspaceObject,
			cause:     err,
		}
		return failure
	}
	if info.attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errWorkspaceReparsePoint
	}
	return nil
}

func objectMissing(err error) bool {
	status, ok := errors.AsType[windows.NTStatus](err)
	if !ok {
		return false
	}
	return status == windows.STATUS_OBJECT_NAME_NOT_FOUND || status == windows.STATUS_OBJECT_PATH_NOT_FOUND
}

func markForDeletion(handle windows.Handle) error {
	info := fileDispositionInfo{
		deleteFile: 1,
	}
	// #nosec G103 -- Win32 consumes the typed disposition record.
	//nolint:wrapcheck // Leaf transaction owns deletion and rollback classification.
	return windows.SetFileInformationByHandle(handle, windows.FileDispositionInfo, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
}

var errWorkspaceReparsePoint = errors.New("shelltest: workspace path contains a reparse point")
