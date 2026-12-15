// Package shelltest proves generated Commandment shell completion through a real
// shell editor. Use it when the contract under test includes generated shell
// integration, shell syntax, editor behavior, or another fact that cli.Complete
// and clitest.Complete cannot prove without a real shell process.
//
// A Target combines a Commandment shell-completion provider with Runtime process
// discovery, required callback-scoped Setup preparation, and observation interpretation.
// Prepare declares a native editor completion boundary; the engine holds that
// boundary while it captures presentation and verifies the exchange.
// Complete drives one editor interaction and returns the interpreted result.
// CompleteForGenerationTarget is the narrower variant for a test that must select
// an explicit shell completion generation target for generation compatibility
// rather than using default production generation. The verified runtime version
// is proof input; it is not the completion generation target.
//
// Setup and Observation values supplied to callbacks are scoped to those callbacks
// and must not be retained. Runtime process ownership, PTY/editor interaction,
// generated integration files, settlement, and cleanup remain package concerns;
// application completion semantics remain owned by package cli. Use clitest for
// semantic completion expectations that do not require a real shell.
package shelltest
