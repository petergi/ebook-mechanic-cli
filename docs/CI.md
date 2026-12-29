# Continuous integration and release checks

Pushes and pull requests targeting master, main or develop run standalone
checks with workspace overrides disabled. The test jobs cover Go 1.26 and
1.27 on Linux and macOS. They check modules, vet, race tests, installation
and local links. The newer Go jobs also run lint and dependency checks.

A version tag invokes that same workflow with the per-package coverage gate
enabled. Each target builds on a matching runner, validates a sample book,
checks the binary and records a SHA-256 digest. The publishing job downloads
those files, verifies the digests and attaches the binaries and checksums.
Only that job has write access. The release workflow does not rebuild the code.

The pinned library currently permits standalone validation only. Publishing
repair support requires a compatible library release, a tested dependency
update and a native repair rehearsal. Local workspace files stay untracked.

See [GitHub Actions security guidance](https://docs.github.com/en/actions/reference/security/secure-use)
and the [Go vulnerability checker](https://go.dev/doc/security/vuln/).
