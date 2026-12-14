package main

import (
	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A static localization expectation is not an Inspection expectation. Go typing
// must reject this prohibited operation-applicability assignment.
func main() {
	var _ clitest.InspectionExpectation = clitest.LocalizationExactly(cli.Localization{})
}
