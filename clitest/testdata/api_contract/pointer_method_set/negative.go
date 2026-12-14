package main

import (
	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// ResponseFileRequests is controlled through a pointer: its recorder methods
// have pointer receivers. The value form must not satisfy the method set.
func main() {
	var _ interface {
		Loads() []cli.ResponseFileRequest
	} = clitest.ResponseFileRequests{}
}
