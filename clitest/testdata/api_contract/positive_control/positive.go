package main

import (
	"io"
	"strings"

	"github.com/abstractionsinc/commandment/clitest"
)

// This package is the positive compile control for the API contract gate. The
// closed markers, pointer method set and generic locator constraint admit these
// ordinary forms. It must keep compiling while the named negative fixtures
// above it must keep failing for their exact reasons.
func main() {
	var _ io.Reader = strings.NewReader("positive")
	var _ clitest.SchemaExpectation = clitest.RootCommand().Exists()
	var _ clitest.InspectionExpectation = clitest.InspectionReady()
	_ = clitest.ResponseFileRequests{}
	_, _ = clitest.SignalSource[int](clitest.SignalSourceOptions[int]{})
}
