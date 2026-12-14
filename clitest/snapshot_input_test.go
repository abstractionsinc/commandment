package clitest_test

import (
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Compilation checks the public shapes retained by handwritten snapshots.
// A changed field or nested record requires a new ownership decision. Provider
// interfaces, callbacks, native signal identities and time.Time retain their
// own contracts. Public behavior tests independently check mutable storage.
var (
	_ struct {
		Args                   []string
		Env                    cli.Env
		WorkingDirectory       string
		ResponseFiles          cli.ResponseFileAccess
		Defaults               []cli.DefaultProvider
		Facts                  []cli.FactProvider
		SignalHostCapabilities cli.SignalHostCapabilities
		Locale                 cli.Locale
		Limits                 cli.AnalysisLimits
	} = cli.InspectionRequest{}
	_ struct {
		Args             []string
		ObservedInput    *cli.CompletionInputObservation
		Cursor           cli.CompletionCursor
		Trigger          cli.CompletionTrigger
		Env              cli.Env
		WorkingDirectory string
		ResponseFiles    cli.ResponseFileAccess
		Defaults         []cli.DefaultProvider
		Facts            []cli.FactProvider
		Locale           cli.Locale
		Visibility       cli.CompletionVisibility
		Client           cli.CompletionClient
		Limits           cli.AnalysisLimits
		Limit            int
	} = cli.CompletionRequest{}
	_ struct {
		Words           []cli.CompletionObservedWord
		Topology        cli.CompletionArgvTopology
		ExactArgvPrefix int
		Cursor          cli.CompletionObservedCursor
	} = cli.CompletionInputObservation{}
	_ struct {
		Value    string
		Fidelity cli.CompletionInputFidelity
	} = cli.CompletionObservedWord{}
	_ struct {
		Word  int
		Byte  int
		Space cli.CompletionCursorSpace
	} = cli.CompletionObservedCursor{}
	_ struct {
		Argument int
		Byte     int
	} = cli.CompletionCursor{}
	_ struct {
		Kind      cli.CompletionTriggerKind
		Character rune
	} = cli.CompletionTrigger{}
	_ struct {
		Name  string
		Value string
	} = cli.EnvEntry{}
	_ struct {
		Load     cli.ResponseFileLoader
		Complete cli.ResponseFileCompleter
	} = cli.ResponseFileAccess{}
	_ struct {
		Diagnostics   int
		ResponseFiles cli.ResponseFileLimits
	} = cli.AnalysisLimits{}
	_ struct {
		Depth             int
		SourceBytes       int
		TotalSourceBytes  int
		TotalTokens       int
		TokenBytes        int
		IncludeReferences int
	} = cli.ResponseFileLimits{}
	_ struct {
		Name         string
		Version      string
		Shell        cli.CompletionShell
		Match        cli.CompletionMatchOptions
		Ranking      cli.CompletionRankingMode
		Capabilities cli.CompletionClientCapabilities
	} = cli.CompletionClient{}
	_ struct {
		Family  cli.ShellFamily
		Version string
	} = cli.CompletionShell{}
	_ struct {
		Mode             cli.CompletionMatchMode
		Case             cli.CompletionCaseMode
		Fields           []cli.CompletionMatchField
		IgnoreDiacritics bool
	} = cli.CompletionMatchOptions{}
	_ struct {
		Descriptions     bool
		Details          bool
		Groups           bool
		CandidateKinds   bool
		MatchRanges      bool
		CommitCharacters bool
		Messages         bool
		Delegation       bool
		Native           cli.CompletionNativeCapabilities
		RefreshOnInput   bool
	} = cli.CompletionClientCapabilities{}
	_ struct {
		Paths                bool
		Files                bool
		Directories          bool
		Executables          bool
		Users                bool
		Hosts                bool
		EnvironmentVariables bool
	} = cli.CompletionNativeCapabilities{}
	_ struct {
		Locale     cli.Locale
		Visibility cli.ReferenceVisibility
		Order      cli.ReferenceOrder
		Release    string
	} = cli.ReferenceOptions{}
	_ struct {
		RequireCompleteLocales         []cli.Locale
		RequireExactLocales            []cli.Locale
		RuntimeSources                 []string
		RejectUnreferencedTranslations bool
		RejectSharedSources            bool
		AllowedSharedSources           []string
	} = clitest.LocalizationPolicy{}
	_ struct {
		Signal       int
		Classes      cli.SignalClass
		Reserved     bool
		Capabilities cli.SignalSourceCapabilities
		Fidelity     cli.SignalSourceDeliveryFidelity
	} = cli.SignalDescriptor[int]{}
	_ struct {
		ProcessID int
		UserID    int
		Code      int
	} = cli.SignalSender{}
	_ struct {
		Signal     int
		Origin     cli.SignalOrigin
		Sender     *cli.SignalSender
		ObservedAt time.Time
	} = cli.SignalNotification[int]{}
	_ struct {
		Kind         cli.SignalSubscriptionEventKind
		Revision     cli.SignalWatchRevision
		Notification cli.SignalNotification[int]
		Err          error
	} = cli.SignalSubscriptionEvent[int]{}
	_ struct {
		Revision cli.SignalWatchRevision
		Signals  []int
	} = clitest.SignalWatchState[int]{}
)
