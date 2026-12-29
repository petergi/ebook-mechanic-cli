"""Enforce ADR 0004 against exact statement counts for each Go package."""
from collections import defaultdict
from pathlib import Path
import subprocess
import tempfile


def main():
    packages = set(subprocess.check_output(
        ["go", "list", "./..."], text=True).splitlines())
    total = defaultdict(int)
    covered = defaultdict(int)
    with tempfile.TemporaryDirectory() as scratch:
        profile = Path(scratch, "coverage.out")
        subprocess.run(["go", "test", "-count=1", "-covermode=atomic",
                        f"-coverprofile={profile}", "./..."], check=True)
        for line in profile.read_text().splitlines()[1:]:
            filename, statements, hits = line.rsplit(" ", 2)
            package = filename.rsplit("/", 1)[0]
            total[package] += int(statements)
            if int(hits):
                covered[package] += int(statements)
    failures = []
    for package in sorted(packages):
        count = total[package]
        if not count or covered[package] * 100 < count * 95:
            failures.append(f"{package} ({covered[package]}/{count} statements)")
    if not packages or failures:
        raise SystemExit("Below 95% or missing coverage for " + ", ".join(failures))


if __name__ == "__main__":
    main()
