package cli

import (
	"context"
	"errors"
	"unicode/utf8"
)

// ResponseFileAccess supplies operation-scoped host capabilities for response files.
// Load is required only when analysis actually encounters an include; Complete is
// optional and supports virtual/non-filesystem response-source namespaces.
type ResponseFileAccess struct {
	Load     ResponseFileLoader
	Complete ResponseFileCompleter
}

// ResponseFileLoader acquires one logical response source for request. It runs with the
// Commandment operation context; accepted Content is snapshotted by expansion
// before later analysis can observe host mutation.
type ResponseFileLoader func(context.Context, ResponseFileRequest) (ResponseFile, error)

// ResponseFileRequest identifies one decoded include path and its resolution base.
// Top-level relative paths use the invocation working directory as Base; nested
// relative paths use the containing source's IncludeBase.
type ResponseFileRequest struct {
	Path string
	Base string
}

// ResponseFile is one host-provided logical response-source snapshot. Key is required
// operation-local cycle/snapshot identity; Revision is an optional opaque stable
// revision; Location is presentation metadata; IncludeBase resolves nested includes;
// Content is exact bytes; Sensitive enters monotonic input redaction.
type ResponseFile struct {
	Key         string
	Revision    InputRevision
	Location    string
	IncludeBase string
	Content     []byte
	Sensitive   bool
}

// ResponseFileCompleter completes an incomplete response-source path without loading
// it. Its contribution uses the ordinary completion model and failure rules.
type ResponseFileCompleter func(context.Context, ResponseFileCompletionRequest) (CompletionContribution, error)

// ResponseFileCompletionRequest describes the path portion of an incomplete response
// reference. Cursor and Replace are byte coordinates within Path; negative Cursor,
// replacement coordinates, or Limit values are invalid callback input.
type ResponseFileCompletionRequest struct {
	Path    string
	Base    string
	Cursor  int
	Replace CompletionRange
	Trigger CompletionTrigger
	Limit   int
}

// ResponseFileLimits bounds response-source expansion when an application selects
// a positive ceiling. Zero imposes no limit for that dimension; negative values
// make invocation input invalid. Unrestricted input may exhaust host resources.
type ResponseFileLimits struct {
	Depth             int
	SourceBytes       int
	TotalSourceBytes  int
	TotalTokens       int
	TokenBytes        int
	IncludeReferences int
}

// responseFileAcquisitionLimit selects only application-positive acquisition
// ceilings. TotalSourceBytes contributes its full value because an already
// accepted logical source cannot be identified until after its callback returns.
func responseFileAcquisitionLimit(limits ResponseFileLimits) int {
	selected := limits.SourceBytes
	selectedIsTighter := selected != 0 && selected <= limits.TotalSourceBytes
	if limits.TotalSourceBytes > 0 && !selectedIsTighter {
		selected = limits.TotalSourceBytes
	}
	return selected
}

func responseFileLoad(access ResponseFileAccess, sourceBytes int) analysisResponseFileLoad {
	if access.Load == nil {
		return nil
	}
	return func(ctx context.Context, path, base string) (responseFileSnapshot, error) {
		request := ResponseFileRequest{
			Path: path,
			Base: base,
		}
		var file ResponseFile
		var err error
		file, err = access.Load(ctx, request)
		if err != nil {
			// The callback result establishes classification independently of
			// ambient cancellation. Only a bare redundant acknowledgment may
			// be replaced by the operation cancellation outcome.
			if ctx.Err() != nil && redundantCancellationValue(ctx, err) {
				return responseFileSnapshot{}, checkResponseCancellation(ctx, path)
			}
			if callbackReturnedCancellation(ctx, err) {
				failure := &responseFileError{
					Kind: responseFileErrorCancellation,
					Path: path,
					Err:  err,
				}
				return responseFileSnapshot{}, failure
			}
			failure := responseFileCallbackError{
				cause: err,
			}
			return responseFileSnapshot{}, failure
		}
		// A successful callback after cancellation is not an admitted snapshot.
		if ctx.Err() != nil {
			return responseFileSnapshot{}, checkResponseCancellation(ctx, path)
		}
		if sourceBytes > 0 && len(file.Content) > sourceBytes {
			return responseFileSnapshot{}, errResponseFileSourceBytesExceeded
		}
		snapshot := responseFileSnapshot{
			Key:         file.Key,
			Revision:    file.Revision.value,
			Location:    file.Location,
			IncludeBase: file.IncludeBase,
			Content:     file.Content,
			Sensitive:   file.Sensitive,
		}
		return snapshot, nil
	}
}

type responseFileCallbackError struct{ cause error }

func (e responseFileCallbackError) Error() string { return e.cause.Error() }
func (e responseFileCallbackError) Unwrap() error { return e.cause }

var errInvalidResponseFileCompletion = errors.New("cli: invalid response-file completion")

func responseFileComplete(ctx context.Context, access ResponseFileAccess, request ResponseFileCompletionRequest) (CompletionContribution, error) {
	if ctx == nil {
		return CompletionContribution{}, errInvalidResponseFileCompletion
	}
	if request.Cursor < 0 || request.Cursor > len(request.Path) {
		return CompletionContribution{}, errInvalidResponseFileCompletion
	}
	if request.Replace.Start < 0 || request.Replace.End < request.Replace.Start || request.Replace.End > len(request.Path) {
		return CompletionContribution{}, errInvalidResponseFileCompletion
	}
	if request.Limit < 0 {
		return CompletionContribution{}, errInvalidResponseFileCompletion
	}
	if access.Complete == nil {
		return CompletionContribution{}, nil
	}
	contribution, err := access.Complete(ctx, request)
	if err != nil {
		failure := responseFileCallbackError{
			cause: err,
		}
		return CompletionContribution{}, failure
	}
	// The immediate contribution consumer owns admission and detachment,
	// just as for typed callbacks. Do not copy or normalize the draft here.
	return contribution, nil
}

// An unsuccessful response transaction cannot discard failures established
// in the accepted prefix. Do not publish observations from its rejected child.
func acceptedResponseFailure(operation *invocation, err error) error {
	var grammar *grammarResult
	if prefix, ok := responseExpansionFailurePrefix(err); ok {
		grammar = &prefix.Grammar
	}
	grammarFailures := operation.establishedGrammarFailures(grammar)
	responseFailure := responseFileDiagnosticFailure(operation, err)
	return joinOrdered(grammarFailures, responseFailure)
}

func responseFileDiagnosticFailure(operation *invocation, err error) error {
	responseErr, ok := ownedResponseFileError(err)
	if !ok {
		return err
	}
	if operation != nil && responseErr.event.acquisition != nil {
		operation.responseFailureMu.Lock()
		defer operation.responseFailureMu.Unlock()
		if prior := operation.responseFailures[responseErr.event]; prior != nil {
			return prior
		}
	}
	code := responseFileDiagnosticCode(responseErr.Kind)
	if code == "" {
		return err
	}
	message := responseErr.Error()
	projectedDiagnostic := diagnostic{
		Code:             string(code),
		Message:          message,
		FrameworkMessage: true,
	}
	if responseErr.Kind == responseFileErrorLimit {
		projectedDiagnostic.Reason = responseErr.Limit
	}
	presentation := operation.FrameworkPresentation()
	failurePayload := payload{
		Diagnostics:  []diagnostic{projectedDiagnostic},
		Presentation: presentation,
	}
	if failureSource, ok := responseFileFailureSourceOf(err); ok {
		text := string(failureSource.Content)
		id := sourceID(failureSource.identity.id)
		if id == 0 {
			id = 1
		}
		projectSource := source{
			scope:     failureSource.identity.scope,
			ID:        id,
			Kind:      InputKindResponseFile,
			Revision:  failureSource.Revision,
			Key:       failureSource.Key,
			Location:  failureSource.Location,
			Sensitive: failureSource.Sensitive,
			FlatText:  &text,
		}
		startPosition := responseFilePosition(failureSource.Content, failureSource.Start)
		endPosition := responseFilePosition(failureSource.Content, failureSource.End)
		span := span{
			Source: id,
			Entry:  -1,
			Start:  startPosition,
			End:    endPosition,
		}
		failurePayload.Sources = map[sourceID]source{id: projectSource}
		failurePayload.Diagnostics[0].Source = id
		failurePayload.Diagnostics[0].Span = &span
		failurePayload.Diagnostics[0].Sensitive = failureSource.Sensitive
	}
	failure := retainDiagnosticFailure(failurePayload, err)
	if operation != nil && responseErr.event.acquisition != nil {
		if operation.responseFailures == nil {
			operation.responseFailures = make(map[responseFailureEvent]error)
		}
		operation.responseFailures[responseErr.event] = failure
	}
	return failure
}

func responseFilePosition(content []byte, offset int) analysisPosition {
	position := analysisPosition{
		Offset: offset,
	}
	if offset < 0 || offset > len(content) {
		return position
	}
	if !utf8.Valid(content) {
		return position
	}
	line, column := 1, 1
	for index := 0; index < offset; {
		r, size := utf8.DecodeRune(content[index:])
		if index+size > offset {
			return position
		}
		switch r {
		case '\r':
			line++
			column = 1
			if index+size < offset && content[index+size] == '\n' {
				index += size + 1
				continue
			}
		case '\n':
			line++
			column = 1
		default:
			column++
		}
		index += size
	}
	position.Line = line
	position.Column = column
	return position
}

func responseFileDiagnosticCode(kind responseFileErrorKind) DiagnosticCode {
	switch kind {
	case responseFileErrorAccessUnavailable:
		return DiagnosticResponseFileAccessUnavailable
	case responseFileErrorLoad:
		return DiagnosticResponseFileLoadFailure
	case responseFileErrorText:
		return DiagnosticInvalidResponseFile
	case responseFileErrorSource:
		return DiagnosticInvalidResponseFileSource
	case responseFileErrorCycle:
		return DiagnosticResponseFileCycle
	case responseFileErrorLimit:
		return DiagnosticResponseFileLimitExceeded
	case responseFileErrorCancellation:
		return DiagnosticResponseFileCancellation
	default:
		return ""
	}
}
