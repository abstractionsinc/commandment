package shelltest

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/abstractionsinc/commandment/cli"
)

const adapterWordLimit = 65_536

type adapterCodec uint8

const (
	unknownCodec adapterCodec = iota
	jsonCodec
	recordsCodec
)

type adapterMatching uint8

const (
	prefixMatching adapterMatching = iota + 1
	valuePrefixMatching
	clientMatching
)

type adapterRequest struct {
	responseCodec adapterCodec
	shell         cli.CompletionShell
	input         cli.CompletionInputObservation
	matching      adapterMatching
	capabilities  cli.CompletionClientCapabilities
}

type adapterItem struct {
	value            string
	replacement      []string
	spacing          cli.CompletionSpacing
	displayText      string
	description      string
	detail           string
	kind             cli.CompletionCandidateKind
	group            string
	matchRanges      []cli.CompletionRange
	commitCharacters []string
}

type adapterResponse struct {
	failed     bool
	replace    cli.CompletionSpan
	spacing    cli.CompletionSpacing
	items      []adapterItem
	groups     []cli.CompletionGroup
	messages   []cli.CompletionMessage
	native     []cli.CompletionNativeRequest
	delegation *cli.CompletionDelegation
}

func parseArgvPrefix(raw string) (int, bool) {
	digits, negative := strings.CutPrefix(raw, "-")
	if negative && digits == "0" {
		return 0, false
	}
	if !canonicalDigits(digits) {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return value, true
}

func parseIndex(raw string) (int, bool) {
	if !canonicalDigits(raw) {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, false
	}
	return value, true
}

func canonicalDigits(text string) bool {
	if text == "0" {
		return true
	}
	if text == "" {
		return false
	}
	if text[0] < '1' || text[0] > '9' {
		return false
	}
	for _, r := range text[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func decodeAdapterRequest(input []byte) (adapterRequest, error) {
	prelude, payload, ok := bytes.Cut(input, []byte{'\n'})
	if !ok {
		return adapterRequest{}, errMissingAdapterPrelude
	}
	codec := parseCodec(string(prelude))
	var request adapterRequest
	var err error
	switch codec {
	case jsonCodec:
		request, err = decodeJSONRequest(payload)
	case recordsCodec:
		request, err = decodeRecordsRequest(payload)
	default:
		return adapterRequest{}, errInvalidAdapterPrelude
	}
	if err != nil {
		return adapterRequest{}, err
	}
	if request.responseCodec == unknownCodec {
		request.responseCodec = codec
	}
	if codec == recordsCodec {
		if !utf8.ValidString(string(request.shell.Family)) {
			return adapterRequest{}, errInvalidShellIdentity
		}
		if !utf8.ValidString(request.shell.Version) {
			return adapterRequest{}, errInvalidShellIdentity
		}
	}
	cursor := request.input.Cursor
	if cursor.Word >= len(request.input.Words) {
		return adapterRequest{}, errInvalidAdapterCursor
	}
	word := request.input.Words[cursor.Word]
	if cursor.Byte > len(word.Value) {
		return adapterRequest{}, errInvalidAdapterCursor
	}
	switch request.input.Topology {
	case cli.CompletionArgvTopologyUnknown:
		// Successful codec decoding establishes a known topology.
	case cli.CompletionArgvTopologyExact:
		request.input.ExactArgvPrefix = len(request.input.Words)
	case cli.CompletionArgvTopologyPrefixExact:
		if request.input.ExactArgvPrefix < 0 || request.input.ExactArgvPrefix > len(request.input.Words) {
			return adapterRequest{}, errInvalidExactPrefix
		}
	case cli.CompletionArgvTopologyUncertain:
		if request.input.ExactArgvPrefix != 0 {
			return adapterRequest{}, errInvalidUncertainTopology
		}
	}
	if cursor.Space == cli.CompletionCursorSpaceArgumentBytes {
		if cursor.Word >= request.input.ExactArgvPrefix {
			return adapterRequest{}, errInvalidArgumentCursor
		}
		if word.Fidelity != cli.CompletionInputFidelityExact {
			return adapterRequest{}, errInvalidArgumentCursor
		}
	}
	return request, nil
}

func (r adapterRequest) completionRequest(environ []string, workingDirectory string) (cli.CompletionRequest, error) {
	env, err := cli.EnvFromEnviron(environ)
	if err != nil {
		failure := adapterEnvironmentError{
			cause: err,
		}
		return cli.CompletionRequest{}, failure
	}
	match := cli.CompletionMatchOptions{
		Mode: cli.CompletionMatchModePrefix,
		Case: cli.CompletionCaseSmart,
	}
	switch r.matching {
	case prefixMatching:
	case valuePrefixMatching:
		match.Fields = []cli.CompletionMatchField{cli.CompletionMatchFieldValue}
	case clientMatching:
		match.Mode = cli.CompletionMatchModeUnfiltered
		match.Fields = []cli.CompletionMatchField{cli.CompletionMatchFieldValue}
	default:
		panic("shelltest: invalid admitted shell completion matching mode")
	}
	// The decoder owns the words. This synchronous exchange transfers them
	// to Completion; no other bridge consumer retains or reuses the input.
	responseFiles := cli.ResponseFileAccess{
		Load: loadResponseFile,
	}
	trigger := cli.CompletionTrigger{
		Kind: cli.CompletionTriggerInvoked,
	}
	client := cli.CompletionClient{
		Name:         string(r.shell.Family),
		Version:      r.shell.Version,
		Shell:        r.shell,
		Match:        match,
		Ranking:      cli.CompletionRankingModeRelevance,
		Capabilities: r.capabilities,
	}
	request := cli.CompletionRequest{
		ObservedInput:    &r.input,
		Trigger:          trigger,
		Env:              env,
		WorkingDirectory: workingDirectory,
		ResponseFiles:    responseFiles,
		Visibility:       cli.CompletionVisibilityPublic,
		Client:           client,
	}
	return request, nil
}

// The detached Completion belongs to this handler through encoding. Project
// only the admitted wire fields without manufacturing another ownership copy.
func (r adapterRequest) response(completion cli.Completion, failed bool) adapterResponse {
	var items []adapterItem
	if len(completion.Items) != 0 {
		items = make([]adapterItem, len(completion.Items))
	}
	for index, item := range completion.Items {
		projected := adapterItem{
			value:       item.Value,
			replacement: item.Replacement,
			spacing:     item.Spacing,
			displayText: item.DisplayText,
		}
		if r.capabilities.Descriptions {
			projected.description = item.Description
		}
		if r.capabilities.Details {
			projected.detail = item.Detail
		}
		if r.capabilities.Groups {
			projected.group = item.GroupID
		}
		if r.capabilities.CandidateKinds {
			projected.kind = item.Kind
		}
		if r.capabilities.MatchRanges {
			projected.matchRanges = item.Match.Ranges
		}
		if r.capabilities.CommitCharacters && len(item.CommitCharacters) != 0 {
			projected.commitCharacters = make([]string, len(item.CommitCharacters))
			for i, character := range item.CommitCharacters {
				projected.commitCharacters[i] = string(character)
			}
		}
		items[index] = projected
	}
	response := adapterResponse{
		failed:  failed,
		replace: completion.Replace,
		spacing: completion.Spacing,
		items:   items,
	}
	if r.capabilities.Groups {
		response.groups = completion.Groups
	}
	if r.capabilities.Messages {
		response.messages = completion.Messages
	}
	for _, native := range completion.NativeRequests {
		if allowsNative(r.capabilities.Native, native.Kind) && (len(native.Extensions) == 0 || r.capabilities.Native.FileExtensions) && (native.Directory == "" || r.capabilities.Native.DirectoryRoot) {
			response.native = append(response.native, native)
		}
	}
	if r.capabilities.Delegation {
		response.delegation = completion.Delegation
	}
	return response
}

// encode owns the complete bounded frame. No codec publishes
// a prefix to the transport. A failed encoding discards the whole frame.
func (r adapterResponse) encode(codec adapterCodec) ([]byte, error) {
	writer := boundedWriter{
		limit: bridgeResponseFrameLimit,
	}
	var err error
	switch codec {
	case jsonCodec:
		err = r.encodeJSON(&writer)
	case recordsCodec:
		err = r.encodeRecords(&writer)
	default:
		err = errInvalidResponseEncoding
	}
	if err != nil {
		return nil, err
	}
	return writer.bytes()
}

func allowsNative(capabilities cli.CompletionNativeCapabilities, kind cli.CompletionNativeKind) bool {
	switch kind {
	case cli.CompletionNativePaths:
		return capabilities.Paths
	case cli.CompletionNativeFiles:
		return capabilities.Files
	case cli.CompletionNativeDirectories:
		return capabilities.Directories
	case cli.CompletionNativeExecutables:
		return capabilities.Executables
	case cli.CompletionNativeUsers:
		return capabilities.Users
	case cli.CompletionNativeHosts:
		return capabilities.Hosts
	case cli.CompletionNativeEnvironmentVariables:
		return capabilities.EnvironmentVariables
	default:
		return false
	}
}

func applyCapability(capabilities *cli.CompletionClientCapabilities, token string) {
	switch token {
	case "descriptions":
		capabilities.Descriptions = true
	case "details":
		capabilities.Details = true
	case "groups":
		capabilities.Groups = true
	case "candidate-kinds":
		capabilities.CandidateKinds = true
	case "match-ranges":
		capabilities.MatchRanges = true
	case "commit-characters":
		capabilities.CommitCharacters = true
	case "messages":
		capabilities.Messages = true
	case "delegation":
		capabilities.Delegation = true
	}
}

func applyNativeCapability(capabilities *cli.CompletionNativeCapabilities, token string) {
	switch token {
	case "file-extensions":
		capabilities.FileExtensions = true
	case "directory-root":
		capabilities.DirectoryRoot = true
	case "paths":
		capabilities.Paths = true
	case "files":
		capabilities.Files = true
	case "directories":
		capabilities.Directories = true
	case "executables":
		capabilities.Executables = true
	case "users":
		capabilities.Users = true
	case "hosts":
		capabilities.Hosts = true
	case "environment-variables":
		capabilities.EnvironmentVariables = true
	}
}

func parseCodec(token string) adapterCodec {
	switch token {
	case "json":
		return jsonCodec
	case "records":
		return recordsCodec
	default:
		return unknownCodec
	}
}

func parseTopology(token string) (cli.CompletionArgvTopology, bool) {
	switch token {
	case "exact":
		return cli.CompletionArgvTopologyExact, true
	case "prefix-exact":
		return cli.CompletionArgvTopologyPrefixExact, true
	case "uncertain":
		return cli.CompletionArgvTopologyUncertain, true
	default:
		return cli.CompletionArgvTopologyUnknown, false
	}
}

func parseFidelity(token string) (cli.CompletionInputFidelity, bool) {
	switch token {
	case "exact":
		return cli.CompletionInputFidelityExact, true
	case "lexical":
		return cli.CompletionInputFidelityLexical, true
	case "expanded":
		return cli.CompletionInputFidelityExpanded, true
	default:
		return cli.CompletionInputFidelityUnknown, false
	}
}

func parseCursorSpace(token string) (cli.CompletionCursorSpace, bool) {
	switch token {
	case "argument-bytes":
		return cli.CompletionCursorSpaceArgumentBytes, true
	case "observed-word-bytes":
		return cli.CompletionCursorSpaceObservedWordBytes, true
	default:
		return cli.CompletionCursorSpaceUnknown, false
	}
}

func parseMatching(token string) (adapterMatching, bool) {
	switch token {
	case "prefix":
		return prefixMatching, true
	case "value-prefix":
		return valuePrefixMatching, true
	case "client":
		return clientMatching, true
	default:
		return 0, false
	}
}

var errInvalidAdapterProtocol = errors.New("shelltest: invalid shell completion adapter protocol")

var (
	errInvalidAdapterCursor    = errors.New("shelltest: invalid shell completion cursor")
	errMissingAdapterPrelude   = errors.New("shelltest: decode shell completion prelude")
	errInvalidAdapterPrelude   = errors.New("shelltest: invalid shell completion prelude")
	errInvalidResponseEncoding = errors.New("shelltest: invalid shell completion response encoding")
	errInvalidShellIdentity    = errors.New("shelltest: invalid shell completion shell identity")

	errInvalidExactPrefix       = errors.New("shelltest: invalid shell completion exact argv prefix")
	errInvalidUncertainTopology = errors.New("shelltest: invalid uncertain shell completion topology")
	errInvalidArgumentCursor    = errors.New("shelltest: invalid argument-byte shell completion cursor")
	errActivationMismatch       = errors.New("shelltest: completion activation value mismatch")
)

type adapterEnvironmentError struct {
	cause error
}

func (e adapterEnvironmentError) Error() string {
	return failureText("invalid completion process environment", "", e.cause)
}

func (e adapterEnvironmentError) Unwrap() error { return e.cause }
