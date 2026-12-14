package main

import "github.com/abstractionsinc/commandment/clitest"

// A CommandLocator is not a DeclarationIdentityLocator. ResolveDeclaration's
// generic constraint must reject it at compile time.
func main() {
	_ = clitest.ResolveDeclaration[clitest.CommandLocator]
}
