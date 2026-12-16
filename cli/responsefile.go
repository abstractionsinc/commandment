package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"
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

var (
	errResponseFileInvalidUTF8           = errors.New("invalid UTF-8")
	errResponseFileBOMOutsideStart       = errors.New("BOM outside byte offset zero")
	errResponseFileNUL                   = errors.New("NUL in response file")
	errResponseFileTerminalBackslash     = errors.New("terminal unpaired backslash")
	errResponseFileUnterminatedQuote     = errors.New("unterminated quote")
	errResponseFileNilExpansionSession   = errors.New("nil response-file expansion session")
	errResponseFileEmptyPath             = errors.New("empty response-file path")
	errResponseFileEmptyLogicalSourceKey = errors.New("empty logical source key")
	errResponseFileContradictorySnapshot = errors.New("contradictory snapshot for logical source key")
	errInvalidResponseExpansion          = errors.New("invocation: invalid response expansion")
	errInvalidResponseIncludeAncestry    = errors.New("invocation: invalid response include ancestry")
)

var errResponseFileUnrepresentable = errors.New("response-file expansion exceeds representable size")

var errInvalidResponseFileLimits = errors.New("invocation: invalid response-file limits")

type responseExpansionValidationKind uint8

const (
	responseExpansionInvalidSource responseExpansionValidationKind = iota
	responseExpansionInvalidSourceIndex
	responseExpansionInvalidSpan
)

type responseExpansionValidationError struct {
	kind  responseExpansionValidationKind
	index int
}

func (e responseExpansionValidationError) Error() string {
	switch e.kind {
	case responseExpansionInvalidSource:
		return fmt.Sprintf("invocation: invalid response expansion source %d", e.index)
	case responseExpansionInvalidSourceIndex:
		return fmt.Sprintf("invocation: invalid response expansion source index %d", e.index)
	case responseExpansionInvalidSpan:
		return fmt.Sprintf("invocation: invalid response expansion span at entry %d", e.index)
	default:
		return "invocation: invalid response expansion"
	}
}

func validateResponseFileLimits(limits ResponseFileLimits) error {
	if limits.Depth < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.SourceBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TotalSourceBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TotalTokens < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TokenBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.IncludeReferences < 0 {
		return errInvalidResponseFileLimits
	}
	return nil
}

type responseFileSnapshot struct {
	Key         string
	Revision    string
	Location    string
	IncludeBase string
	Content     []byte
	Sensitive   bool
}

func cloneResponseFileSnapshot(snapshot responseFileSnapshot) responseFileSnapshot {
	snapshot.Content = append([]byte(nil), snapshot.Content...)
	return snapshot
}

type analysisResponseFileLoad func(context.Context, string, string) (responseFileSnapshot, error)

type responseFileErrorKind uint8

const (
	responseFileErrorInvalid responseFileErrorKind = iota
	responseFileErrorAccessUnavailable
	responseFileErrorLoad
	responseFileErrorText
	responseFileErrorSource
	responseFileErrorCycle
	responseFileErrorLimit
	responseFileErrorCancellation
)

type responseFileError struct {
	Kind  responseFileErrorKind
	Path  string
	Key   string
	Limit string
	Err   error

	source *responseFileFailureSource

	event responseFailureEvent
}

// responseFileFailureSource is detached diagnostic source context retained from
// an acquired response snapshot. It is not accepted lexical output and does not
// commit a failed include prefix into the operation.
type responseFileFailureSource struct {
	identity  provenanceKey
	Key       string
	Revision  string
	Location  string
	Content   []byte
	Sensitive bool
	Start     int
	End       int
}

// ownedResponseFileError follows only the response argument's own error carrier.
// Host causes never authorize a new frontend classification.
func ownedResponseFileError(err error) (*responseFileError, bool) {
	if expansion, ok := err.(*responseArgumentExpansionError); ok { //nolint:errorlint // Exact argument owner.
		err = expansion.err
	}
	failure, ok := err.(*responseFileError) //nolint:errorlint // Exact source owner.
	return failure, ok
}

func responseFileFailureSourceOf(err error) (responseFileFailureSource, bool) {
	responseErr, ok := ownedResponseFileError(err)
	if !ok || responseErr.source == nil {
		return responseFileFailureSource{}, false
	}
	result := *responseErr.source
	result.Content = append([]byte(nil), responseErr.source.Content...)
	return result, true
}

func (e *responseFileError) Error() string {
	if e == nil {
		return "response-file analysis failed"
	}
	switch e.Kind {
	case responseFileErrorAccessUnavailable:
		return "response-file access unavailable"
	case responseFileErrorLoad:
		return "response-file load failed"
	case responseFileErrorText:
		return "invalid response-file text"
	case responseFileErrorSource:
		return "invalid response-file source"
	case responseFileErrorCycle:
		return "response-file cycle"
	case responseFileErrorLimit:
		return "response-file limit exceeded"
	case responseFileErrorCancellation:
		return "response-file expansion canceled"
	default:
		return "response-file analysis failed"
	}
}

func (e *responseFileError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type responseLexeme struct {
	coordinates      inputByteMap
	Text             string
	Start            int
	End              int
	escapedLeadingAt bool
}

type responseReference struct {
	Path string
	Base string
}

// recognizeResponseToken applies include-marker semantics after token decoding.
// escapedLeadingAt records private lexical escape intent from the response-file
// decoder. The returned literal is meaningful only when include is false.
func recognizeResponseToken(text string, escapedLeadingAt bool) (string, string, bool) {
	if escapedLeadingAt {
		return "", text, false
	}
	if len(text) < 2 || text[0] != '@' {
		return "", text, false
	}
	if text[1] == '@' {
		return "", text[1:], false
	}
	return text[1:], "", true
}

// recognizeResponseArgument applies the same marker semantics to a prepared
// argv token. A leading backslash is the explicit literal-at escape at this
// boundary because argv has no retained lexer escape metadata.
func recognizeResponseArgument(text string) (string, string, bool) {
	if len(text) >= 2 && text[0] == '\\' && text[1] == '@' {
		return "", text[1:], false
	}
	return recognizeResponseToken(text, false)
}

func decodeResponseFile(content []byte) ([]responseLexeme, *responseFileError) {
	if !utf8.Valid(content) {
		failure := &responseFileError{
			Kind: responseFileErrorText,
			Err:  errResponseFileInvalidUTF8,
		}
		return nil, failure
	}
	var startOffset int
	if bytes.HasPrefix(content, []byte{0xef, 0xbb, 0xbf}) {
		startOffset = 3
	}

	var lexemes []responseLexeme
	var token []byte
	var coordinates inputByteMap
	appendBytes := func(start, end int) {
		coordinates.append(len(token), start, end-start)
		token = append(token, content[start:end]...)
	}
	tokenStart := -1
	var escapedLeadingAt bool
	quote := byte(0)
	lineOnlyWhitespace := true

	finish := func(end int) {
		if tokenStart < 0 {
			return
		}
		lexeme := responseLexeme{
			Text:             string(token),
			coordinates:      coordinates,
			Start:            tokenStart,
			End:              end,
			escapedLeadingAt: escapedLeadingAt,
		}
		lexemes = append(lexemes, lexeme)
		token = token[:0]
		coordinates = inputByteMap{}
		tokenStart = -1
		escapedLeadingAt = false
	}

	for i := startOffset; i < len(content); {
		if i != 0 && i+3 <= len(content) && bytes.Equal(content[i:i+3], []byte{0xef, 0xbb, 0xbf}) {
			failure := &responseFileError{
				Kind: responseFileErrorText,
				Err:  errResponseFileBOMOutsideStart,
			}
			return nil, failure
		}
		r, size := utf8.DecodeRune(content[i:])
		if r == 0 {
			failure := &responseFileError{
				Kind: responseFileErrorText,
				Err:  errResponseFileNUL,
			}
			return nil, failure
		}

		switch {
		case quote == '\'':
			if r == '\'' {
				quote = 0
				lineOnlyWhitespace = false
				i += size
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			appendBytes(i, i+size)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					appendBytes(i+size, i+size+1)
					i++
				}
				lineOnlyWhitespace = true
			} else {
				lineOnlyWhitespace = false
			}
			i += size
			continue
		case r == '\\':
			next := i + size
			if next >= len(content) {
				failure := &responseFileError{
					Kind: responseFileErrorText,
					Err:  errResponseFileTerminalBackslash,
				}
				return nil, failure
			}
			nextRune, nextSize := utf8.DecodeRune(content[next:])
			if nextRune == '\r' || nextRune == '\n' {
				if nextRune == '\r' && next+nextSize < len(content) && content[next+nextSize] == '\n' {
					nextSize++
				}
				i = next + nextSize
				lineOnlyWhitespace = true
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			if len(token) == 0 && nextRune == '@' {
				escapedLeadingAt = true
			}
			appendBytes(next, next+nextSize)
			lineOnlyWhitespace = false
			i = next + nextSize
			continue
		case quote == '"':
			if r == '"' {
				quote = 0
				lineOnlyWhitespace = false
				i += size
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			appendBytes(i, i+size)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					appendBytes(i+size, i+size+1)
					i++
				}
				lineOnlyWhitespace = true
			} else {
				lineOnlyWhitespace = false
			}
			i += size
			continue
		}

		switch r {
		case '\'', '"':
			if tokenStart < 0 {
				tokenStart = i
				coordinates.emptyBoundary = i + size
				coordinates.hasEmptyBoundary = true
			}
			quote = content[i]
			lineOnlyWhitespace = false
			i += size
		case '#':
			if lineOnlyWhitespace {
				finish(i)
				for i < len(content) {
					r, size = utf8.DecodeRune(content[i:])
					if r == '\n' {
						i += size
						break
					}
					if r == '\r' {
						i += size
						if i < len(content) && content[i] == '\n' {
							i++
						}
						break
					}
					i += size
				}
				lineOnlyWhitespace = true
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			appendBytes(i, i+size)
			lineOnlyWhitespace = false
			i += size
		case ' ', '\t':
			finish(i)
			i += size
		case '\n', '\r':
			finish(i)
			if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
				i++
			}
			i += size
			lineOnlyWhitespace = true
		default:
			if tokenStart < 0 {
				tokenStart = i
			}
			appendBytes(i, i+size)
			lineOnlyWhitespace = false
			i += size
		}
	}
	if quote != 0 {
		failure := &responseFileError{
			Kind: responseFileErrorText,
			Err:  errResponseFileUnterminatedQuote,
		}
		return nil, failure
	}
	finish(len(content))
	return lexemes, nil
}

// responseSource contains immutable source data shared by every occurrence
// and continuation that accepts the same logical snapshot.
type responseSource struct {
	snapshot responseFileSnapshot
	revision string
	lexemes  []responseLexeme
	failure  *responseFileError
}

type responseExpansionSource struct {
	*responseSource

	identity provenanceKey
}

type responseExpansionEntry struct {
	occurrence    inputOccurrenceIdentity
	coordinates   inputByteMap
	decodedSkip   int
	sourceIndex   int
	start         int
	end           int
	text          string
	spelling      string
	include       bool
	parentInclude int
}

type responseExpansion struct {
	sources []responseExpansionSource
	entries []responseExpansionEntry
	commit  *responseExpansionSessionCommit
}

type responseExpansionSessionCommit struct {
	session   *responseFileSession
	committed bool
}

// responseAcquisitionOccurrence identifies one authored response occurrence.
// The root form names an actual argv occurrence; the nested form names the
// containing acquisition and accepting entry range.
type responseAcquisitionOccurrence struct {
	root   inputOccurrenceIdentity
	parent *responseAcquisition
	start  int
	end    int
}

type responseAcquisitionKey struct {
	occurrence responseAcquisitionOccurrence
	path       string
	base       string
}

// responseAcquisition retains one host acquisition. The ledger protects the
// successful token charges; each continuation still owns recognition and
// provenance.
type responseAcquisition struct {
	snapshot      responseFileSnapshot
	err           error
	chargedTokens []uint64
}

// responseFailureEvent identifies one failed acquisition or lexical admission.
// A token index of -1 identifies frame admission, not a decoded token.
type responseFailureEvent struct {
	acquisition *responseAcquisition
	token       int
	kind        responseFileErrorKind
	limit       string
}

func responseEventFailure(err error, acquisition *responseAcquisition, token int) error {
	if failure, ok := err.(*responseFileError); ok { //nolint:errorlint // Exact response owner.
		failure.event = responseFailureEvent{
			acquisition: acquisition,
			token:       token,
			kind:        failure.Kind,
			limit:       failure.Limit,
		}
	}
	return err
}

// responseAcquisitionLedger owns operation-wide acquisition, snapshot equality,
// and successful budget charges. Forked sessions share this ledger, not their
// accepted provenance or interpretation.
type responseAcquisitionLedger struct {
	mu           sync.Mutex
	values       map[responseAcquisitionKey]*responseAcquisition
	sources      map[string]*responseSource
	uniqueBytes  int
	tokenCount   int
	includeCount int
}

func (l *responseAcquisitionLedger) tokenCountValue() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokenCount
}

func (l *responseAcquisitionLedger) chargeToken(acquisition *responseAcquisition, index, count int, limits ResponseFileLimits, path string) (inputOccurrenceIdentity, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if acquisition.chargedTokens != nil && acquisition.chargedTokens[index] != 0 {
		occurrence := inputOccurrenceIdentity{
			serial:   acquisition.chargedTokens[index],
			response: true,
		}
		return occurrence, nil
	}
	if err := responseTokenCountError(limits, path, l.tokenCount); err != nil {
		return inputOccurrenceIdentity{}, err
	}
	if acquisition.chargedTokens == nil {
		acquisition.chargedTokens = make([]uint64, count)
	}
	l.tokenCount++
	if l.tokenCount <= 0 {
		panic("cli: response token identity exhausted")
	}
	serial := uint64(l.tokenCount)
	acquisition.chargedTokens[index] = serial
	occurrence := inputOccurrenceIdentity{
		serial:   serial,
		response: true,
	}
	return occurrence, nil
}

func (l *responseAcquisitionLedger) acquire(ctx context.Context, load analysisResponseFileLoad, key responseAcquisitionKey, limits ResponseFileLimits) *responseAcquisition {
	l.mu.Lock()
	defer l.mu.Unlock()
	if receipt := l.values[key]; receipt != nil {
		return receipt
	}
	receipt := &responseAcquisition{}
	l.values[key] = receipt
	switch {
	case limits.IncludeReferences > 0 && l.includeCount >= limits.IncludeReferences:
		receipt.err = responseLimitError(key.path, "include-references")
	case l.includeCount == math.MaxInt:
		receipt.err = responseUnrepresentable(key.path)
	default:
		l.includeCount++
		receipt.snapshot, receipt.err = load(ctx, key.path, key.base)
		if receipt.err == nil {
			if prior := l.sources[receipt.snapshot.Key]; prior != nil && sameResponseSnapshot(prior.snapshot, receipt.snapshot) {
				receipt.snapshot = prior.snapshot
			} else {
				receipt.snapshot = cloneResponseFileSnapshot(receipt.snapshot)
			}
		}
	}
	return receipt
}

// acceptSource checks operation-wide snapshot equality and unique bytes.
// Only a successful charge installs source data. Decoding is independent of
// grammar and can be retained once; failure context is attached by the branch.
func (l *responseAcquisitionLedger) acceptSource(snapshot responseFileSnapshot, limits ResponseFileLimits, path string) (*responseSource, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if accepted := l.sources[snapshot.Key]; accepted != nil {
		if !sameResponseSnapshot(accepted.snapshot, snapshot) {
			failure := &responseFileError{
				Kind: responseFileErrorSource,
				Path: path,
				Key:  snapshot.Key,
				Err:  errResponseFileContradictorySnapshot,
			}
			return nil, failure
		}
		return accepted, nil
	}
	content := len(snapshot.Content)
	limit := limits.TotalSourceBytes
	if limit > 0 && (l.uniqueBytes > limit || content > limit-l.uniqueBytes) {
		return nil, responseLimitError(path, "total-source-bytes")
	}
	if content > math.MaxInt-l.uniqueBytes {
		return nil, responseUnrepresentable(path)
	}
	revision := snapshot.Revision
	if revision == "" {
		revision = exactContentRevision(snapshot.Content)
	}
	lexemes, failure := decodeResponseFile(snapshot.Content)
	source := &responseSource{
		snapshot: snapshot,
		revision: revision,
		lexemes:  lexemes,
		failure:  failure,
	}
	if l.sources == nil {
		l.sources = make(map[string]*responseSource)
	}
	l.sources[snapshot.Key] = source
	l.uniqueBytes += content
	return source, nil
}

// responseFileSession couples the operation's physical response ledger to
// this branch's accepted source identities. Staged identities enter the
// branch only through commit.
type responseFileSession struct {
	limits ResponseFileLimits

	acquisitions *responseAcquisitionLedger
	provenance   map[string]provenanceKey
}

type responseExpansionState struct {
	load       analysisResponseFileLoad
	ledger     *responseAcquisitionLedger
	occurrence responseAcquisitionOccurrence
	session    *responseFileSession

	sources     []responseExpansionSource
	sourceByKey map[string]int
	active      map[string]struct{}
	entries     []responseExpansionEntry
}

// prepareResponseFileSession creates one empty operation-lifetime
// response-file accounting session.
func prepareResponseFileSession(limits ResponseFileLimits) *responseFileSession {
	session := &responseFileSession{
		limits: limits,
		acquisitions: &responseAcquisitionLedger{
			values: make(map[responseAcquisitionKey]*responseAcquisition),
		},
		provenance: make(map[string]provenanceKey),
	}
	return session
}

func (s *responseFileSession) prepareExpansion(ctx context.Context, load analysisResponseFileLoad, reference responseReference) (*responseExpansionState, error) {
	if s == nil {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileNilExpansionSession,
		}
		return nil, failure
	}
	if ctx == nil {
		failure := &responseFileError{
			Kind: responseFileErrorCancellation,
			Err:  context.Canceled,
		}
		return nil, failure
	}
	if reference.Path == "" {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileEmptyPath,
		}
		return nil, failure
	}
	if load == nil {
		failure := &responseFileError{
			Kind: responseFileErrorAccessUnavailable,
			Path: reference.Path,
		}
		return nil, failure
	}
	state := &responseExpansionState{
		load:        load,
		ledger:      s.acquisitions,
		session:     s,
		sourceByKey: make(map[string]int),
		active:      make(map[string]struct{}),
	}
	return state, nil
}

func (s *responseExpansionState) expansion() responseExpansion {
	result := responseExpansion{
		sources: append([]responseExpansionSource(nil), s.sources...),
		entries: append([]responseExpansionEntry(nil), s.entries...),
		commit: &responseExpansionSessionCommit{
			session: s.session,
		},
	}
	return result
}

// commit accepts one successfully staged response frame into the operation
// session. The caller must commit canonical operation argv/source/origin state
// before calling Commit; rejected frames are discarded by omitting this call.
func (s *responseFileSession) commit(expansion responseExpansion) {
	commit := expansion.commit
	if s == nil {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit == nil {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit.session != s {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit.committed {
		panic("invocation: invalid response-file expansion session commit")
	}
	for _, source := range expansion.sources {
		if source.identity.scope == nil || source.identity.id == 0 {
			panic("cli: response source lacks accepted provenance")
		}
		if accepted, ok := s.provenance[source.snapshot.Key]; ok {
			if accepted != source.identity {
				panic("cli: accepted response source identity changed")
			}
			continue
		}
		s.provenance[source.snapshot.Key] = source.identity
	}
	commit.committed = true
}

// responseExpansionFrame is one active response source and its next lexical entry.
// The explicit stack lets valid acyclic response inputs exceed Go call-stack depth
// without changing grammar recognition or include-order source acquisition.
type responseExpansionFrame struct {
	acquisition   *responseAcquisition
	path          string
	key           string
	sourceIndex   int
	parentInclude int
	lexemes       []responseLexeme
	next          int
}

// nextEntry performs response lexical recognition and budget acceptance. The
// consumer decides when to request the next entry, after advancing grammar.
func (s *responseExpansionState) nextEntry(ctx context.Context, frame *responseExpansionFrame, scanner *grammarScanner) (responseExpansionEntry, error) {
	if err := checkResponseCancellation(ctx, frame.path); err != nil {
		if frame.parentInclude >= 0 {
			entry := s.entries[frame.parentInclude]
			s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		}
		return responseExpansionEntry{}, err
	}
	index := frame.next
	lexeme := frame.lexemes[index]
	frame.next++
	childPath, literal, include := scanner.recognizeResponseInput(lexeme.Text, true, lexeme.escapedLeadingAt)
	entry := responseExpansionEntry{
		sourceIndex:   frame.sourceIndex,
		start:         lexeme.Start,
		end:           lexeme.End,
		parentInclude: frame.parentInclude,
	}
	if err := responseEntryAdmissionError(s.session.limits, frame.path, literal, include, len(s.entries), 0); err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		failure := responseEventFailure(err, frame.acquisition, index)
		return responseExpansionEntry{}, failure
	}
	if include {
		entry.text = childPath
		entry.spelling = lexeme.Text
		entry.include = true
		return entry, nil
	}
	occurrence, err := s.ledger.chargeToken(frame.acquisition, index, len(frame.lexemes), s.session.limits, frame.path)
	if err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		failure := responseEventFailure(err, frame.acquisition, index)
		return responseExpansionEntry{}, failure
	}
	// Recognition either preserves the decoded text or removes one literal-at marker.
	skip := len(lexeme.Text) - len(literal)
	if skip < 0 || lexeme.Text[skip:] != literal {
		panic("cli: response recognition changed decoded byte ownership")
	}
	entry.occurrence = occurrence
	entry.text = literal
	entry.coordinates = lexeme.coordinates
	entry.decodedSkip = skip
	return entry, nil
}

// responseEntryAdmissionError is the pure admission policy shared by actual
// expansion and established-only shortcut Help recognition. Includes consume
// entry representation but not the decoded ordinary-token allowance.
func responseEntryAdmissionError(limits ResponseFileLimits, path, literal string, include bool, entries, tokens int) error {
	if entries == math.MaxInt {
		return responseUnrepresentable(path)
	}
	if include {
		return nil
	}
	if limits.TokenBytes > 0 && len(literal) > limits.TokenBytes {
		return responseLimitError(path, "token-bytes")
	}
	return responseTokenCountError(limits, path, tokens)
}

func responseTokenCountError(limits ResponseFileLimits, path string, tokens int) error {
	if limits.TotalTokens > 0 && tokens >= limits.TotalTokens {
		return responseLimitError(path, "total-tokens")
	}
	if tokens == math.MaxInt {
		return responseUnrepresentable(path)
	}
	return nil
}

func (s *responseExpansionState) openChild(ctx context.Context, frame responseExpansionFrame, entry responseExpansionEntry, depth, entryIndex int) (responseExpansionFrame, error) {
	if depth == math.MaxInt {
		err := responseUnrepresentable(frame.path)
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		return responseExpansionFrame{}, err
	}
	s.occurrence = responseAcquisitionOccurrence{
		parent: frame.acquisition,
		start:  entry.start,
		end:    entry.end,
	}
	child, err := s.openFrame(ctx, entry.text, s.sources[frame.sourceIndex].snapshot.IncludeBase, depth+1, entryIndex)
	if err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
	}
	return child, err
}

// openFrame revalidates every loader result, including an already seen key.
// Equal snapshots reuse accepted provenance and decoded lexemes, never a loader callback.
func (s *responseExpansionState) openFrame(ctx context.Context, path, base string, depth, parentInclude int) (responseExpansionFrame, error) {
	if err := checkResponseCancellation(ctx, path); err != nil {
		return responseExpansionFrame{}, err
	}
	limits := s.session.limits
	if limits.Depth > 0 && depth > limits.Depth {
		return responseExpansionFrame{}, responseLimitError(path, "depth")
	}
	key := responseAcquisitionKey{
		occurrence: s.occurrence,
		path:       path,
		base:       base,
	}
	if key.occurrence.parent == nil && !key.occurrence.root.valid() {
		panic("missing acquisition occurrence")
	}
	acquisition := s.ledger.acquire(ctx, s.load, key, limits)
	snapshot, err := acquisition.snapshot, acquisition.err
	mark := func(err error) error {
		return responseEventFailure(err, acquisition, -1)
	}
	if err != nil {
		if canceled, ok := err.(*responseFileError); ok { //nolint:errorlint // Exact acquisition-owned cancellation.
			failure := *canceled
			return responseExpansionFrame{}, mark(&failure)
		}
		if exactErrorIdentity(err, errResponseFileSourceBytesExceeded) {
			limit := "source-bytes"
			if limits.TotalSourceBytes > 0 &&
				(limits.SourceBytes == 0 || limits.TotalSourceBytes < limits.SourceBytes) {
				limit = "total-source-bytes"
			}
			limitFailure := responseLimitError(path, limit)
			return responseExpansionFrame{}, mark(limitFailure)
		}
		failure := &responseFileError{
			Kind: responseFileErrorLoad,
			Path: path,
			Err:  err,
		}
		return responseExpansionFrame{}, mark(failure)
	}
	if err := checkResponseCancellation(ctx, path); err != nil {
		return responseExpansionFrame{}, err
	}
	if snapshot.Key == "" {
		failure := &responseFileError{
			Kind: responseFileErrorSource,
			Path: path,
			Err:  errResponseFileEmptyLogicalSourceKey,
		}
		return responseExpansionFrame{}, mark(failure)
	}
	if limits.SourceBytes > 0 && len(snapshot.Content) > limits.SourceBytes {
		sourceBytesFailure := responseLimitError(path, "source-bytes")
		return responseExpansionFrame{}, mark(sourceBytesFailure)
	}
	if _, cycle := s.active[snapshot.Key]; cycle {
		failure := &responseFileError{
			Kind: responseFileErrorCycle,
			Path: path,
			Key:  snapshot.Key,
		}
		return responseExpansionFrame{}, mark(failure)
	}

	data, err := s.ledger.acceptSource(snapshot, limits, path)
	if err != nil {
		return responseExpansionFrame{}, mark(err)
	}
	sourceIndex, err := s.addSource(path, data)
	if err != nil {
		return responseExpansionFrame{}, mark(err)
	}
	if data.failure != nil {
		failure := *data.failure
		failure.Path = path
		failure.Key = snapshot.Key
		s.attachFailureSource(&failure, sourceIndex, 0, len(snapshot.Content))
		return responseExpansionFrame{}, mark(&failure)
	}
	s.active[snapshot.Key] = struct{}{}
	frame := responseExpansionFrame{
		acquisition:   acquisition,
		path:          path,
		key:           snapshot.Key,
		sourceIndex:   sourceIndex,
		parentInclude: parentInclude,
		lexemes:       data.lexemes,
	}
	return frame, nil
}

// addSource establishes the branch-local source index. The ledger has
// already established snapshot equality; no branch repeats that decision.
func (s *responseExpansionState) addSource(path string, source *responseSource) (int, error) {
	key := source.snapshot.Key
	if index, ok := s.sourceByKey[key]; ok {
		return index, nil
	}
	if len(s.sources) == math.MaxInt {
		return 0, responseUnrepresentable(path)
	}
	index := len(s.sources)
	s.sources = append(s.sources, responseExpansionSource{
		responseSource: source,
		identity:       s.session.provenance[key],
	})
	s.sourceByKey[key] = index
	return index, nil
}

func responseUnrepresentable(path string) error {
	failure := &responseFileError{
		Kind: responseFileErrorInvalid,
		Path: path,
		Err:  errResponseFileUnrepresentable,
	}
	return failure
}

func (s *responseExpansionState) attachFailureSource(err error, sourceIndex, start, end int) {
	responseErr, ok := err.(*responseFileError) //nolint:errorlint // Exact source error.
	if !ok {
		return
	}
	if responseErr.source != nil {
		return
	}
	if sourceIndex < 0 || sourceIndex >= len(s.sources) {
		return
	}
	source := s.sources[sourceIndex]
	if start < 0 || end < start || end > len(source.snapshot.Content) {
		return
	}
	responseErr.source = &responseFileFailureSource{
		identity:  source.identity,
		Key:       source.snapshot.Key,
		Revision:  source.revision,
		Location:  source.snapshot.Location,
		Content:   append([]byte(nil), source.snapshot.Content...),
		Sensitive: source.snapshot.Sensitive,
		Start:     start,
		End:       end,
	}
}

func checkResponseCancellation(ctx context.Context, path string) error {
	select {
	case <-ctx.Done():
		cause := context.Cause(ctx)
		if cause == nil {
			cause = ctx.Err()
		}
		result := &responseFileError{
			Kind: responseFileErrorCancellation,
			Path: path,
			Err:  cause,
		}

		return result
	default:
		return nil
	}
}

func responseLimitError(path, limit string) error {
	result := &responseFileError{
		Kind:  responseFileErrorLimit,
		Path:  path,
		Limit: limit,
	}

	return result
}

func sameResponseSnapshot(left, right responseFileSnapshot) bool {
	return left.Key == right.Key &&
		left.Revision == right.Revision &&
		left.Location == right.Location &&
		left.IncludeBase == right.IncludeBase &&
		left.Sensitive == right.Sensitive &&
		bytes.Equal(left.Content, right.Content)
}

func exactContentRevision(content []byte) string {
	digest := sha256.Sum256(content)
	encoded := hex.EncodeToString(digest[:])
	return "sha256:" + encoded
}

func (e responseExpansion) Valid() bool {
	return len(e.sources) > 0
}

// TokenTexts returns the detached flattened token text produced by a staged
// expansion. It exposes no source/origin identity and does not commit the
// expansion session; Completion uses it only for speculative grammar branches.
func (e responseExpansion) TokenTexts() []string {
	if !e.Valid() {
		return nil
	}
	result := make([]string, 0, len(e.entries))
	for _, entry := range e.entries {
		if entry.include {
			continue
		}
		result = append(result, entry.text)
	}
	return result
}

func validateResponseExpansion(expansion responseExpansion) error {
	if !expansion.Valid() {
		return errInvalidResponseExpansion
	}
	for index, source := range expansion.sources {
		if source.responseSource == nil || source.snapshot.Key == "" || source.revision == "" {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSource,
				index: index,
			}
			return failure
		}
	}
	for index, entry := range expansion.entries {
		if entry.sourceIndex < 0 || entry.sourceIndex >= len(expansion.sources) {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSourceIndex,
				index: entry.sourceIndex,
			}
			return failure
		}
		if entry.start < 0 || entry.end < entry.start ||
			entry.end > len(expansion.sources[entry.sourceIndex].snapshot.Content) {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSpan,
				index: index,
			}
			return failure
		}
		if entry.parentInclude >= 0 {
			if entry.parentInclude >= index || !expansion.entries[entry.parentInclude].include {
				return errInvalidResponseIncludeAncestry
			}
		}
	}
	return nil
}

type responseArgumentExpansionError struct {
	argument  int
	prefix    grammarPrefixResult
	hasPrefix bool
	err       error
}

func (e *responseArgumentExpansionError) Error() string {
	if e == nil || e.err == nil {
		return "response argument expansion failed"
	}
	return e.err.Error()
}

func (e *responseArgumentExpansionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func responseExpansionFailureArgument(err error) (int, bool) {
	expansionErr, ok := err.(*responseArgumentExpansionError) //nolint:errorlint // Exact expansion-owned error.
	if !ok {
		return 0, false
	}
	return expansionErr.argument, true
}

func responseExpansionFailurePrefix(err error) (grammarPrefixResult, bool) {
	expansionErr, ok := err.(*responseArgumentExpansionError) //nolint:errorlint // Exact expansion-owned error.
	if !ok || !expansionErr.hasPrefix {
		return grammarPrefixResult{}, false
	}
	return expansionErr.prefix, true
}

// recognizeResponseInput asks the canonical scanner about response semantics
// only for input whose interpretation would change. Ordinary tokens advance
// the selector grammar without a preliminary dialect-settlement effect.
func (s *grammarScanner) recognizeResponseInput(text string, decoded, escaped bool) (string, string, bool) {
	var path, literal string
	var include bool
	if decoded {
		path, literal, include = recognizeResponseToken(text, escaped)
	} else {
		path, literal, include = recognizeResponseArgument(text)
	}
	if (include || literal != text) && s.responseRecognitionEnabled(text) {
		return path, literal, include
	}
	return "", text, false
}

func (b *branch) forkResponse(operation *invocation) *branch {
	if b == nil || operation == nil {
		panic("cli: invalid response analysis parent")
	}
	if operation.analysis != b {
		panic("cli: response fork lost current analysis authority")
	}

	b.work.freezeForResponse()
	return b.forkDetached()
}

// Retain a quiescent accepted prefix without transferring authority.
func (b *branch) forkDetached() *branch {
	b.assertSettledResponseFork()

	ids := b.ids.fork()
	model := b.model.fork()
	callbacks := cloneDeclarationCallbacks(b.callbacks)
	provenance := b.provenance.fork()
	responses := b.responses.fork()
	shortcuts := b.shortcuts.fork()
	child := &branch{
		ids:              ids,
		model:            model,
		callbacks:        callbacks,
		provenance:       provenance,
		responses:        responses,
		shortcuts:        shortcuts,
		args:             append([]string(nil), b.args...),
		valueSupplies:    append([]valueSupply(nil), b.valueSupplies...),
		dependencyValues: valueAnalysis{},
		candidateIDs:     b.candidateIDs,
		conversions:      b.conversions,
		producers:        b.producers,
		supplyErr:        b.supplyErr,
	}
	child.supplies = b.supplies.fork()
	b.providers.forkInto(&child.providers)
	b.domains.forkInto(&child.domains)
	child.dependencyValues = cloneValueAnalysis(b.dependencyValues)
	child.valueFailures = b.valueFailures.fork()
	// Grammar indexes are derived from the accepted model; a branch builds its own.

	return child
}

func (b *branch) assertSettledResponseFork() {
	if b == nil || !b.work.quiescent() {
		panic("cli: response fork requires settled analysis")
	}
	if len(b.pendingDestinationAcceptances) != 0 {
		panic("cli: authoritative response parent has unpublished destination acceptance")
	}
	b.providers.assertSettledForResponse()
	b.domains.assertSettledForResponse()
}

// publishResponse makes one fully settled child authoritative and publishes its
// deferred destination bindings as part of the same operation transition.
func (op *invocation) publishResponse(parent, child *branch) {
	if op == nil {
		panic("cli: invalid response commit")
	}
	if parent == nil {
		panic("cli: invalid response commit")
	}
	if child == nil {
		panic("cli: invalid response commit")
	}
	if parent == child {
		panic("cli: invalid response commit")
	}
	if !child.work.quiescent() {
		panic("cli: invalid response commit")
	}

	if op.analysis != parent {
		panic("cli: response publication lost its parent authority")
	}

	destinations := child.pendingDestinationAcceptances
	for _, destination := range destinations {
		destination.validate()
	}
	child.pendingDestinationAcceptances = nil
	op.analysis = child
	for _, acceptance := range destinations {
		acceptance.publish()
	}
}

func (id operationIDs) fork() operationIDs {
	declaration := *id.mustState()
	inputs := *id.inputs

	identities := &declaration
	ds := operationIDs{
		declarationIdentities: identities,
		inputs:                &inputs,
	}
	return ds
}

func (m *model) fork() *model {
	if m == nil {
		panic("cli: nil effective model")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// Both sides of the fork share the same indexed maps. Either side must
	// detach before its next publication, not only the child.
	m.sharedIndexes = true
	// Accepted publication records are immutable. Share their existing prefix,
	// but fence capacity on both sides so an append cannot modify that prefix.
	m.providers = slices.Clip(m.providers)
	m.domains = slices.Clip(m.domains)
	child := &model{
		base:          m.base,
		providers:     m.providers,
		domains:       m.domains,
		sharedIndexes: true,
		indexes:       m.indexes,
	}
	return child
}

func (p invocationProvenance) fork() invocationProvenance {
	clusterOrigins := maps.Clone(p.clusterOrigins)
	argumentBindings := slices.Clone(p.argumentBindings)
	child := invocationProvenance{
		clusterOrigins:       clusterOrigins,
		sources:              append([]inputSourceRecord(nil), p.sources...),
		origins:              append([]inputOriginRecord(nil), p.origins...),
		argumentSource:       p.argumentSource,
		environmentSource:    p.environmentSource,
		argumentBindings:     argumentBindings,
		environmentOrigins:   append([]originRef(nil), p.environmentOrigins...),
		responseIncludes:     append([]responseIncludeObservation(nil), p.responseIncludes...),
		shortcutInputEntries: make(map[InputSourceID][]string, len(p.shortcutInputEntries)),
	}
	for index := range child.origins {
		child.origins[index].parents = append([]InputOriginID(nil), p.origins[index].parents...)
	}
	for source, entries := range p.shortcutInputEntries {
		child.shortcutInputEntries[source] = append([]string(nil), entries...)
	}
	if p.shortcutInputEntries == nil {
		child.shortcutInputEntries = nil
	}

	return child
}

func (s *responseFileSession) fork() *responseFileSession {
	if s == nil {
		panic("cli: nil response-file session")
	}

	provenance := maps.Clone(s.provenance)
	child := &responseFileSession{
		limits:       s.limits,
		acquisitions: s.acquisitions,
		provenance:   provenance,
	}

	return child
}

func (s shortcutState) fork() shortcutState {
	child := shortcutState{
		defaults: make([]shortcutDefaultContribution, len(s.defaults)),
		enabled:  s.enabled,
	}
	for index, contribution := range s.defaults {
		child.defaults[index] = contribution
		child.defaults[index].Default = contribution.Default.snapshot()
	}
	if s.defaults == nil {
		child.defaults = nil
	}

	return child
}

func (s *supplies) fork() supplies {
	child := supplies{
		defaults:     append([]DefaultProvider(nil), s.defaults...),
		facts:        append([]FactProvider(nil), s.facts...),
		factDone:     make(map[CommandID]struct{}, len(s.factDone)),
		defaultsDone: s.defaultsDone,
		order:        s.order,
	}
	maps.Copy(child.factDone, s.factDone)
	if s.factDone == nil {
		child.factDone = nil
	}

	return child
}

//nolint:dupl // Provider and dynamic-domain slots are distinct typed semantic owners with intentionally parallel fork rules.
func (s *providerState) forkInto(child *providerState) {
	if s == nil || child == nil {
		panic("cli: invalid provider response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.namespaces != nil {
		child.namespaces = make(map[CommandID]*providerNamespaceSlot, len(s.namespaces))
	}
	for command, slot := range s.namespaces {
		if slot == nil {
			panic("cli: nil provider response-fork slot")
		}
		slot.mu.Lock()
		switch slot.phase {
		case providerSlotUnstarted:
			child.namespaces[command] = &providerNamespaceSlot{}
		case providerSlotSettled:
			done := make(chan struct{})
			close(done)
			outcome := slot.outcome.clone()
			child.namespaces[command] = &providerNamespaceSlot{
				phase:      providerSlotSettled,
				done:       done,
				outcome:    outcome,
				panicked:   slot.panicked,
				panicValue: slot.panicValue,
			}
		case providerSlotRunning:
			slot.mu.Unlock()
			panic("cli: running provider slot during response fork")
		default:
			slot.mu.Unlock()
			panic("cli: invalid provider slot during response fork")
		}
		slot.mu.Unlock()
	}
}

func (s *providerState) assertSettledForResponse() {
	if s == nil {
		panic("cli: nil provider response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, slot := range s.namespaces {
		if slot == nil {
			panic("cli: nil provider response-fork slot")
		}
		slot.mu.Lock()
		phase := slot.phase
		slot.mu.Unlock()
		if phase == providerSlotRunning {
			panic("cli: running provider slot during response fork")
		}
	}
}

//nolint:dupl // Provider and dynamic-domain slots are distinct typed semantic owners with intentionally parallel fork rules.
func (s *dynamicDomainState) forkInto(child *dynamicDomainState) {
	if s == nil || child == nil {
		panic("cli: invalid dynamic-domain response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.slots != nil {
		child.slots = make(map[int]*dynamicDomainSlot, len(s.slots))
	}
	for index, slot := range s.slots {
		if slot == nil {
			panic("cli: nil dynamic-domain response-fork slot")
		}
		slot.mu.Lock()
		switch slot.phase {
		case dynamicDomainSlotUnstarted:
			child.slots[index] = &dynamicDomainSlot{}
		case dynamicDomainSlotSettled:
			done := make(chan struct{})
			close(done)
			outcome := slot.outcome.clone()
			child.slots[index] = &dynamicDomainSlot{
				phase:      dynamicDomainSlotSettled,
				done:       done,
				outcome:    outcome,
				panicked:   slot.panicked,
				panicValue: slot.panicValue,
			}
		case dynamicDomainSlotRunning:
			slot.mu.Unlock()
			panic("cli: running dynamic-domain slot during response fork")
		default:
			slot.mu.Unlock()
			panic("cli: invalid dynamic-domain slot during response fork")
		}
		slot.mu.Unlock()
	}
}

func (s *dynamicDomainState) assertSettledForResponse() {
	if s == nil {
		panic("cli: nil dynamic-domain response-fork state")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, slot := range s.slots {
		if slot == nil {
			panic("cli: nil dynamic-domain response-fork slot")
		}
		slot.mu.Lock()
		phase := slot.phase
		slot.mu.Unlock()
		if phase == dynamicDomainSlotRunning {
			panic("cli: running dynamic-domain slot during response fork")
		}
	}
}

var errInvalidArgumentRewrite = errors.New("invocation: invalid argument rewrite")

// responseIncludeObservation is an operation-local lexical observation for one
// successfully recognized include directive. BeforeArgument is the position in
// the current flattened grammar-input view immediately before which the include
// occurred; it is projection metadata, not a flattened-argv public artifact.
type responseIncludeObservation struct {
	Spelling       string
	Origin         originRef
	BeforeArgument int
}

// rewriteArgument changes one prepared lexical entry without changing its
// provenance. The selected command dialect must already permit the rewrite.
func (b *branch) rewriteArgument(index int, text string) error {
	if b == nil {
		return errInvalidArgumentRewrite
	}
	if index < 0 || index >= len(b.args) {
		return errInvalidArgumentRewrite
	}
	previous := b.args[index]
	skip := len(previous) - len(text)
	if skip < 0 || previous[skip:] != text {
		return errInvalidArgumentRewrite
	}
	binding := b.provenance.argumentBindings[index]
	origin := binding.origin
	record := &b.provenance.origins[int(origin.id.value)-1]
	if record.occurrence != binding.occurrence {
		b.args[index] = text
		return nil
	}
	if record.decoded != nil {
		prior := *record.decoded
		prior.text = text
		prior.skip += skip
		record.decoded = &prior
	} else {
		var coordinates inputByteMap
		coordinates.append(0, record.span.Start, len(previous))
		record.decoded = &decodedInputOrigin{
			text:  text,
			skip:  skip,
			bytes: coordinates,
		}
	}
	b.args[index] = text
	return nil
}

// responsePrefixPublication admits accepted lexical entries into an isolated
// branch before recognition can demand their values. It holds the untouched
// suffix outside the visible prefix until the complete frame is accepted.
type responsePrefixPublication struct {
	operation        *invocation
	branch           *branch
	index            int
	originalIncludes int
	suffix           []string
	suffixBindings   []scannerInputBinding
	admittedSources  int
}

func prepareResponsePrefixPublication(operation *invocation, branch *branch, index int, spelling string, parent originRef) *responsePrefixPublication {
	result := &responsePrefixPublication{
		operation:        operation,
		branch:           branch,
		index:            index,
		originalIncludes: len(branch.provenance.responseIncludes),
		suffix:           branch.args[index+1:],
		suffixBindings:   branch.provenance.argumentBindings[index+1:],
	}
	branch.args = branch.args[:index:index]
	branch.provenance.argumentBindings = branch.provenance.argumentBindings[:index:index]
	observation := responseIncludeObservation{
		Spelling:       spelling,
		Origin:         parent,
		BeforeArgument: index,
	}
	branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
	return result
}

func (p *responsePrefixPublication) admitSources(sources []responseExpansionSource) {
	for index := p.admittedSources; index < len(sources); index++ {
		source := &sources[index]
		if source.identity.scope == nil {
			source.identity = p.branch.addResponseSource(*source)
			continue
		}
		id := InputSourceID{
			value: source.identity.id,
		}
		record, ok := p.branch.sourceRecord(id)
		if !ok || record.scope != source.identity.scope {
			panic("invocation: foreign response source identity")
		}
	}
	p.admittedSources = len(sources)
}

func (p *responsePrefixPublication) accept(sources []responseExpansionSource, parent originRef, entry responseExpansionEntry) originRef {
	p.admitSources(sources)
	branch := p.branch
	source := sources[entry.sourceIndex]
	sensitive := source.snapshot.Sensitive
	if !sensitive {
		sensitive = branch.originSensitive(parent.id)
	}
	ref := sourceRef{
		operation: p.operation,
		id: InputSourceID{
			value: source.identity.id,
		},
	}
	span := spanRef{
		Source: ref,
		Entry:  -1,
		Start:  entry.start,
		End:    entry.end,
	}
	origin := branch.addOriginForOccurrence(p.operation, span, []originRef{parent}, sensitive, entry.occurrence)
	if entry.include {
		observation := responseIncludeObservation{
			Spelling:       entry.spelling,
			Origin:         origin,
			BeforeArgument: len(branch.args),
		}
		branch.provenance.responseIncludes = append(branch.provenance.responseIncludes, observation)
		return origin
	}
	record := &branch.provenance.origins[int(origin.id.value)-1]
	record.decoded = &decodedInputOrigin{
		text:  entry.text,
		skip:  entry.decodedSkip,
		bytes: entry.coordinates,
	}
	branch.args = append(branch.args, entry.text)
	scannerBinding := admittedScannerBinding(origin)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, scannerBinding)
	return origin
}

func (p *responsePrefixPublication) finish(sources []responseExpansionSource) int {
	p.admitSources(sources)
	branch := p.branch
	produced := len(branch.args) - p.index
	delta := produced - 1
	for index := range p.originalIncludes {
		observation := &branch.provenance.responseIncludes[index]
		if observation.BeforeArgument > p.index {
			observation.BeforeArgument += delta
		}
	}
	branch.args = append(branch.args, p.suffix...)
	branch.provenance.argumentBindings = append(branch.provenance.argumentBindings, p.suffixBindings...)
	return produced
}

// ResponseIncludes returns the successful include observations in lexical commit
// order. The returned slice is detached from operation mutation.
func (op *invocation) ResponseIncludes() []responseIncludeObservation {
	if op == nil {
		return nil
	}
	return append([]responseIncludeObservation(nil), op.analysis.provenance.responseIncludes...)
}
