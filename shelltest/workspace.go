package shelltest

import "errors"

// Private filesystem modes used for every case-local workspace object.
const (
	privateDirectoryMode  = 0o700
	privateExecutableMode = 0o700
	privateFileMode       = 0o600
)

// A leaf's purpose determines its materialization diagnostics. Both native
// implementations own the same file and helper operations.
type leafKind string

const (
	dataFile         leafKind = "workspace file"
	helperExecutable leafKind = "helper executable"
)

// A leaf transaction owns the kind of object and the stage of a failure.
// The stage determines the diagnostic; callers do not construct messages.
type leafOperation uint8

const (
	createLeaf leafOperation = iota
	adoptLeaf
	writeLeaf
	flushLeaf
	closeLeaf
)

type leafError struct {
	operation leafOperation
	kind      leafKind
	path      string
	cause     error
}

func (e leafError) Error() string {
	var subject string
	switch e.operation {
	case createLeaf:
		subject = "create " + string(e.kind)
	case adoptLeaf:
		subject = "create " + string(e.kind) + " handle"
	case writeLeaf:
		if e.kind == helperExecutable {
			subject = "copy helper executable"
		} else {
			subject = "write workspace file"
		}
	case flushLeaf:
		subject = "flush " + string(e.kind)
	case closeLeaf:
		subject = "close " + string(e.kind)
	}
	return failureText(subject, e.path, e.cause)
}

func (e leafError) Unwrap() error { return e.cause }

var errEmptyWorkspacePath = errors.New("shelltest: invalid empty workspace path")

type workspaceOperation string

const (
	makeWorkspacePrivate     workspaceOperation = "make operation workspace private"
	prepareStartupPath       workspaceOperation = "prepare contained startup path"
	openHelperSource         workspaceOperation = "open helper executable source"
	closeHelperSource        workspaceOperation = "close helper executable source"
	openWorkspace            workspaceOperation = "open operation workspace"
	closeWorkspace           workspaceOperation = "close operation workspace"
	rollbackWorkspaceLeaf    workspaceOperation = "rollback workspace leaf"
	removeWorkspacePath      workspaceOperation = "remove workspace path"
	closeWorkspaceChild      workspaceOperation = "close workspace child"
	closeWorkspaceDirectory  workspaceOperation = "close workspace directory"
	createWorkspaceDirectory workspaceOperation = "create workspace directory"
	openWorkspaceDirectory   workspaceOperation = "open workspace directory"
	retainRollbackHandle     workspaceOperation = "retain workspace rollback handle"
	releaseRollbackHandle    workspaceOperation = "release workspace rollback handle"
	openPathForRemoval       workspaceOperation = "open workspace path for removal"
	closePathForRemoval      workspaceOperation = "close workspace path for removal"
	inspectWorkspaceCase     workspaceOperation = "inspect workspace directory case semantics"
	inspectWorkspaceObject   workspaceOperation = "inspect workspace filesystem object"
	createShellDirectory     workspaceOperation = "create deterministic shell directory"
	createShellStartupFile   workspaceOperation = "create deterministic shell startup file"
)

type workspaceError struct {
	operation workspaceOperation
	path      string
	cause     error
}

func (e workspaceError) Error() string {
	return failureText(string(e.operation), e.path, e.cause)
}

func (e workspaceError) Unwrap() error { return e.cause }
