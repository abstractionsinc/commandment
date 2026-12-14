package main

import "github.com/abstractionsinc/commandment/clitest"

// []int does not satisfy the comparable constraint of SignalSource. This file
// must fail at generic instantiation.
func main() {
	_ = clitest.SignalSource[[]int]
}
