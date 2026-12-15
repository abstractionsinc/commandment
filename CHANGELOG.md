# Changelog

Notable changes to Commandment are recorded here. Release notes describe
consumer-visible changes; they are not generated from commit messages.

## [Unreleased]

Changes intended for the next release belong under a dated version heading
before publication. The maintainer selects the version according to
[CONTRIBUTING.md](CONTRIBUTING.md#release-significance).

- Added local long spelling shadowing, immediate argument delegation, first-argument wrapper Help and longest executable subcommand selection.
- Added candidate-driven discovery, batch-scoped entry placement, nested shortcuts without injected input, targeted flag defaults and provider warnings.
- Added process-scoped defaults and notice handling through `RunProcess`. Exposed grammar settings and provider provenance in detached observations.

## [v1.0.0-rc.2] - 2026-10-25

- Expanded the README into an example-driven overview of the CLI programming model.
- Corrected CLI ownership across observable surfaces and preserved semantic relationships in default Help.
- Reduced repeated declaration record scans during CLI construction.

## [v1.0.0-rc.1] - 2026-10-20

- Published the initial Commandment release candidate with the `cli`, `clitest`, `clibench`, and `shelltest` packages.

[Unreleased]: https://github.com/abstractionsinc/commandment/compare/v1.0.0-rc.2...HEAD
[v1.0.0-rc.2]: https://github.com/abstractionsinc/commandment/compare/v1.0.0-rc.1...v1.0.0-rc.2
[v1.0.0-rc.1]: https://github.com/abstractionsinc/commandment/tree/v1.0.0-rc.1
