# Continuous integration and releases

The [CI workflow](../.github/workflows/ci.yaml) runs on pushes and pull requests
targeting master, main or develop. It also serves the release workflow. With
Go workspace overrides disabled, Linux and macOS jobs test Go 1.26 and 1.27.
They check module consistency, vet, race tests, installation and local documentation
links. Go 1.27 jobs also run golangci-lint, govulncheck and the 95% statement
coverage check for every Go package on each supported branch and release tag.

The [release workflow](../.github/workflows/release.yaml) starts on a pushed tag
matching `v*`. Its verification stage includes the per-package threshold from
[ADR 0004](adr/0004-95-percent-test-coverage-requirement.md). Before tagging,
rehearse a native repair on generated books with the pinned library and follow
the [testing guide](TESTING.md).

The artifact jobs build for macOS arm64 and amd64, Linux amd64 and Windows amd64.
Each runner checks the target. For a `v*` tag, it also checks that the new
binary prints exactly `ebm version <tag>` when given `--version`, including
the tag's leading `v`. A mismatch stops that job before upload and blocks
release publication. Branch and pull request builds skip this comparison.

Each runner validates a sample EPUB, scans the binary and records a SHA-256
digest. The release publishing job downloads the tested
artifacts, checks their digests and attaches the binaries and `SHA256SUMS`
to the GitHub release. Only that job has repository write access.

A tag can exist while jobs are queued or after a failure. Confirm the publishing
job succeeded before describing the assets as released. A successful build on
another operating system does not enable in-place repair there.
