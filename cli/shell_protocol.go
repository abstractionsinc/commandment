package cli

import (
	"errors"
	"io"
	"slices"
	"unicode/utf8"
)

const (
	shellTokenDescriptions = "descriptions"
	shellTokenDetails      = "details"
	shellTokenGroups       = "groups"
	shellTokenMessages     = "messages"
	shellTokenClient       = "client"
)

var errInvalidShellCompletionAdapter = errors.New("cli: invalid shell completion adapter protocol")

type shellProtocolOperation string

const (
	shellReadRequest    shellProtocolOperation = "read request"
	shellEncodeJSON     shellProtocolOperation = "encode JSON response"
	shellWriteJSON      shellProtocolOperation = "write JSON response"
	shellWriteRecords   shellProtocolOperation = "write Records response"
	shellEncodeResponse shellProtocolOperation = "encode response"
)

type shellProtocolError struct {
	operation shellProtocolOperation
	cause     error
}

func (e *shellProtocolError) Error() string {
	text := errInvalidShellCompletionAdapter.Error()
	if e.operation != "" {
		text += ": " + string(e.operation)
	}
	if e.cause != nil {
		text += ": " + e.cause.Error()
	}
	return text
}

func (*shellProtocolError) Is(target error) bool {
	return target == errInvalidShellCompletionAdapter
}

func (e *shellProtocolError) Unwrap() error { return e.cause }

type shellCodec string

const (
	shellCodecRecords shellCodec = "records"
	shellCodecJSON    shellCodec = "json"
)

type shellMatching uint8

const (
	shellMatchingPrefix shellMatching = iota + 1
	shellMatchingValuePrefix
	shellMatchingClient
)

const (
	shellTokenDelegation           = "delegation"
	shellTokenPaths                = "paths"
	shellTokenFiles                = "files"
	shellTokenDirectories          = "directories"
	shellTokenExecutables          = "executables"
	shellTokenUsers                = "users"
	shellTokenHosts                = "hosts"
	shellTokenEnvironmentVariables = "environment-variables"
	shellTokenExact                = "exact"
	shellTokenPrefixExact          = "prefix-exact"
	shellTokenUncertain            = "uncertain"
	shellTokenLexical              = "lexical"
	shellTokenExpanded             = "expanded"
	shellTokenArgumentBytes        = "argument-bytes"
	shellTokenObservedWordBytes    = "observed-word-bytes"
	shellTokenPrefix               = "prefix"
	shellTokenUnknown              = "unknown"
)

type shellRequest struct {
	responseCodec shellCodec
	shellFamily   string
	shellVersion  string
	input         CompletionInputObservation
	matching      shellMatching
	capabilities  CompletionClientCapabilities
}

func (r shellRequest) completionRequest() CompletionRequest {
	match := CompletionMatchOptions{
		Mode: CompletionMatchModePrefix,
		Case: CompletionCaseSmart,
	}
	switch r.matching {
	case shellMatchingPrefix:
	case shellMatchingValuePrefix:
		match.Fields = []CompletionMatchField{CompletionMatchFieldValue}
	case shellMatchingClient:
		match.Mode = CompletionMatchModeUnfiltered
		match.Fields = []CompletionMatchField{CompletionMatchFieldValue}
	}
	observation := r.input
	observation.Words = append([]CompletionObservedWord(nil), r.input.Words...)
	shell := CompletionShell{
		Family:  ShellFamily(r.shellFamily),
		Version: r.shellVersion,
	}
	client := CompletionClient{
		Name:         r.shellFamily,
		Version:      r.shellVersion,
		Shell:        shell,
		Match:        match,
		Ranking:      CompletionRankingModeRelevance,
		Capabilities: r.capabilities,
	}
	trigger := CompletionTrigger{
		Kind: CompletionTriggerInvoked,
	}
	result := CompletionRequest{
		ObservedInput: &observation,
		Trigger:       trigger,
		Visibility:    CompletionVisibilityPublic,
		Client:        client,
		Limit:         0,
	}

	return result
}

type shellItem struct {
	Value            string
	Replacement      []string
	Spacing          CompletionSpacing
	DisplayText      string
	Description      string
	Detail           string
	Kind             CompletionCandidateKind
	Group            string
	MatchRanges      []CompletionRange
	CommitCharacters []string
}

type shellResponse struct {
	Failed     bool
	Replace    CompletionSpan
	Spacing    CompletionSpacing
	Items      []shellItem
	Groups     []CompletionGroup
	Messages   []CompletionMessage
	Native     []CompletionNativeRequest
	Delegation *CompletionDelegation
}

func projectShellResponse(completion Completion, failed bool, capabilities CompletionClientCapabilities) shellResponse {
	response := shellResponse{
		Failed:  failed,
		Replace: completion.Replace,
		Spacing: completion.Spacing,
		Items:   make([]shellItem, 0, len(completion.Items)),
	}
	for _, item := range completion.Items {
		projected := shellItem{
			Value:       item.Value,
			Spacing:     item.Spacing,
			DisplayText: item.DisplayText,
		}
		projected.Replacement = slices.Clone(item.Replacement)
		if capabilities.Descriptions {
			projected.Description = item.Description
		}
		if capabilities.Details {
			projected.Detail = item.Detail
		}
		if capabilities.Groups {
			projected.Group = item.GroupID
		}
		if capabilities.CandidateKinds {
			projected.Kind = item.Kind
		}
		if capabilities.MatchRanges {
			projected.MatchRanges = append([]CompletionRange(nil), item.Match.Ranges...)
		}
		if capabilities.CommitCharacters {
			projected.CommitCharacters = make([]string, 0, len(item.CommitCharacters))
			for _, character := range item.CommitCharacters {
				projected.CommitCharacters = append(projected.CommitCharacters, string(character))
			}
		}
		response.Items = append(response.Items, projected)
	}
	if capabilities.Groups {
		response.Groups = append([]CompletionGroup(nil), completion.Groups...)
	}
	if capabilities.Messages {
		response.Messages = append([]CompletionMessage(nil), completion.Messages...)
	}
	for _, native := range completion.NativeRequests {
		if completionNativeSupported(capabilities.Native, native.Kind) && nativeFiltersSupported(capabilities.Native, native.Extensions, native.Directory) {
			response.Native = append(response.Native, native)
		}
	}
	if capabilities.Delegation && completion.Delegation != nil {
		copyDelegation := *completion.Delegation
		copyDelegation.Args = append([]string(nil), completion.Delegation.Args...)
		response.Delegation = &copyDelegation
	}
	return response
}

func (c shellCodec) decode(reader io.Reader) (shellRequest, error) {
	if reader == nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	var request shellRequest
	var err error
	switch c {
	case shellCodecJSON:
		request, err = decodeJSON(reader)
	case shellCodecRecords:
		request, err = decodeRecords(reader)
	default:
		err = errInvalidShellCompletionAdapter
	}
	if err != nil {
		return shellRequest{}, err
	}
	if request.responseCodec == "" {
		request.responseCodec = c
	}
	if request.responseCodec != shellCodecJSON &&
		request.responseCodec != shellCodecRecords {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if request.shellFamily == "" {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if !utf8.ValidString(request.shellFamily) {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if !utf8.ValidString(request.shellVersion) {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	if request.matching == 0 {
		request.matching = shellMatchingPrefix
	}
	observed := CompletionRequest{
		ObservedInput: &request.input,
	}
	if _, _, err := completionAnalysisInput(observed); err != nil {
		return shellRequest{}, errInvalidShellCompletionAdapter
	}
	return request, nil
}

func (c shellCodec) encode(writer io.Writer, response shellResponse) error {
	if writer == nil {
		return errInvalidShellCompletionAdapter
	}
	switch c {
	case shellCodecJSON:
		return encodeJSON(writer, response)
	case shellCodecRecords:
		return writeRecords(writer, response)
	default:
		return errInvalidShellCompletionAdapter
	}
}

func applyShellCapabilities(capabilities *CompletionClientCapabilities, presentation, native []string) {
	for _, token := range presentation {
		switch token {
		case shellTokenDescriptions:
			capabilities.Descriptions = true
		case shellTokenDetails:
			capabilities.Details = true
		case shellTokenGroups:
			capabilities.Groups = true
		case "candidate-kinds":
			capabilities.CandidateKinds = true
		case "match-ranges":
			capabilities.MatchRanges = true
		case "commit-characters":
			capabilities.CommitCharacters = true
		case shellTokenMessages:
			capabilities.Messages = true
		case shellTokenDelegation:
			capabilities.Delegation = true
		}
	}
	for _, token := range native {
		switch token {
		case "file-extensions":
			capabilities.Native.FileExtensions = true
		case "directory-root":
			capabilities.Native.DirectoryRoot = true
		case shellTokenPaths:
			capabilities.Native.Paths = true
		case shellTokenFiles:
			capabilities.Native.Files = true
		case shellTokenDirectories:
			capabilities.Native.Directories = true
		case shellTokenExecutables:
			capabilities.Native.Executables = true
		case shellTokenUsers:
			capabilities.Native.Users = true
		case shellTokenHosts:
			capabilities.Native.Hosts = true
		case shellTokenEnvironmentVariables:
			capabilities.Native.EnvironmentVariables = true
		}
	}
}

func parseShellCodec(token string) (shellCodec, bool) {
	switch token {
	case string(shellCodecRecords):
		return shellCodecRecords, true
	case string(shellCodecJSON):
		return shellCodecJSON, true
	default:
		return "", false
	}
}

func parseTopology(token string) (CompletionArgvTopology, bool) {
	switch token {
	case shellTokenExact:
		return CompletionArgvTopologyExact, true
	case shellTokenPrefixExact:
		return CompletionArgvTopologyPrefixExact, true
	case shellTokenUncertain:
		return CompletionArgvTopologyUncertain, true
	default:
		return CompletionArgvTopologyUnknown, false
	}
}

func parseFidelity(token string) (CompletionInputFidelity, bool) {
	switch token {
	case shellTokenExact:
		return CompletionInputFidelityExact, true
	case shellTokenLexical:
		return CompletionInputFidelityLexical, true
	case shellTokenExpanded:
		return CompletionInputFidelityExpanded, true
	default:
		return CompletionInputFidelityUnknown, false
	}
}

func parseCursorSpace(token string) (CompletionCursorSpace, bool) {
	switch token {
	case shellTokenArgumentBytes:
		return CompletionCursorSpaceArgumentBytes, true
	case shellTokenObservedWordBytes:
		return CompletionCursorSpaceObservedWordBytes, true
	default:
		return CompletionCursorSpaceUnknown, false
	}
}

func parseMatching(token string) (shellMatching, bool) {
	switch token {
	case shellTokenPrefix:
		return shellMatchingPrefix, true
	case "value-prefix":
		return shellMatchingValuePrefix, true
	case shellTokenClient:
		return shellMatchingClient, true
	default:
		return 0, false
	}
}

func spacingToken(value CompletionSpacing) (string, bool) {
	switch value {
	case CompletionSpacingDefault:
		return "default", true
	case CompletionSpacingAppendSpace:
		return "append-space", true
	case CompletionSpacingNoSpace:
		return "no-space", true
	default:
		return "", false
	}
}

func candidateKindToken(value CompletionCandidateKind) (string, bool) {
	switch value {
	case CompletionCandidateUnknown:
		return shellTokenUnknown, true
	case CompletionCandidateValue,
		CompletionCandidateCommand,
		CompletionCandidateCommandAlias,
		CompletionCandidateCommandShortcut,
		CompletionCandidateAction,
		CompletionCandidateFlag,
		CompletionCandidateKeyword,
		CompletionCandidateFile,
		CompletionCandidateDirectory,
		CompletionCandidateExecutable,
		CompletionCandidateResource,
		CompletionCandidateNamespace,
		CompletionCandidateUser,
		CompletionCandidateHost,
		CompletionCandidateEnvironmentVariable,
		CompletionCandidateURL:
		return string(value), true
	default:
		return "", false
	}
}

func messageKindToken(value CompletionMessageKind) (string, bool) {
	switch value {
	case CompletionMessageUnknown:
		return shellTokenUnknown, true
	case CompletionMessageInformation:
		return "information", true
	case CompletionMessageWarning:
		return "warning", true
	case CompletionMessageError:
		return "error", true
	default:
		return "", false
	}
}

func nativeKindToken(value CompletionNativeKind) (string, bool) {
	switch value {
	case CompletionNativeUnknown:
		return shellTokenUnknown, true
	case CompletionNativePaths:
		return shellTokenPaths, true
	case CompletionNativeFiles:
		return shellTokenFiles, true
	case CompletionNativeDirectories:
		return shellTokenDirectories, true
	case CompletionNativeExecutables:
		return shellTokenExecutables, true
	case CompletionNativeUsers:
		return shellTokenUsers, true
	case CompletionNativeHosts:
		return shellTokenHosts, true
	case CompletionNativeEnvironmentVariables:
		return shellTokenEnvironmentVariables, true
	default:
		return "", false
	}
}
