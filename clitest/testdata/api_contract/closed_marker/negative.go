package main

import "github.com/abstractionsinc/commandment/clitest"

type consumerExpectation struct{}

// The closed marker method is package-private, so this consumer type cannot
// implement SchemaExpectation. This file must fail to compile.
func main() {
	var _ clitest.SchemaExpectation = consumerExpectation{}
}
