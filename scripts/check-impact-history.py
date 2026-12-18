#!/usr/bin/env python3
"""Compare static test suggestions with co-edits in AST Metrics' Go history."""
import argparse
import hashlib
import itertools
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile


def git(*args):
    return subprocess.check_output(["git", *args])


def candidates(revision):
    commits = git("rev-list", "--no-merges", revision, "--", "internal").decode().splitlines()
    for commit in commits:
        # Keep files present after the change, including the new side of moves.
        changes = git("diff-tree", "--root", "--no-commit-id", "--name-only",
                      "--no-renames", "--diff-filter=AM", "-r", "-z", commit, "--", "internal")
        files = [os.fsdecode(p) for p in changes.split(b"\0") if p.endswith(b".go")]
        tests = {p for p in files if p.endswith("_test.go")}
        sources = sorted(set(files) - tests)
        if sources and tests:
            yield commit, sources, tests


def export_go(commit, root):
    # No checkout, compilation, hooks or test execution in a historical tree.
    with tempfile.TemporaryFile() as output:
        subprocess.run(["git", "archive", "--format=tar", commit, "--", "*.go", "go.mod"],
                       check=True, stdout=output)
        output.seek(0)
        with tarfile.open(fileobj=output) as archive:
            for member in archive:
                if member.isfile():
                    archive.extract(member, root, filter="data")


def measure(binary, commit, sources, tests):
    with tempfile.TemporaryDirectory() as root:
        export_go(commit, root)
        for name in [*sources, *tests]:
            if not (Path(root) / name).is_file():
                raise RuntimeError(f"{commit}: missing archived file {name}")
        args = [binary, "impact", "--format", "json", "--root", root, *sources]
        # Keep the synthetic tree outside the parent Git repository even
        # if the caller points TMPDIR at a project directory.
        env = dict(os.environ, GIT_CEILING_DIRECTORIES=str(Path(root).parent))
        report = json.loads(subprocess.check_output(args, env=env))
    if report["targets"] != sources:
        raise RuntimeError(f"{commit}: incomplete source list")
    suggested = {item["file"]: item for item in report["tests"]}
    ranks = {item["file"]: index for index, item in enumerate(report["tests"], 1)}
    return {
        "commit": commit,
        "sources": sources,
        "suggestedCount": len(suggested),
        "suggestedSetSha256": hashlib.sha256(json.dumps(sorted(suggested)).encode()).hexdigest(),
        "matched": [dict(suggested[p], rank=ranks[p]) for p in suggested if p in tests],
        "missed": sorted(tests.difference(suggested)),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--ref", default="HEAD")
    parser.add_argument("--commits", type=int, default=20)
    parser.add_argument("--skip", type=int, default=0, help="skip the first N eligible commits")
    args = parser.parse_args()
    if args.skip < 0:
        parser.error("--skip cannot be negative")
    if args.commits < 1:
        parser.error("--commits must be positive")
    binary = args.binary.resolve(strict=True)
    ref = git("rev-parse", "--verify", "--end-of-options", args.ref + "^{commit}").decode().strip()
    cases = []
    for commit, sources, tests in itertools.islice(candidates(ref), args.skip, None):
        cases.append(measure(binary, commit, sources, tests))
        if len(cases) == args.commits:
            break
    if not cases:
        parser.error("no commits changed both Go sources and tests under internal/")
    print(json.dumps({
        "revision": ref, "skipped": args.skip, "commits": len(cases),
        "matched": sum(len(c["matched"]) for c in cases),
        "firstThree": sum(item["rank"] <= 3 for c in cases for item in c["matched"]),
        "firstTen": sum(item["rank"] <= 10 for c in cases for item in c["matched"]),
        "missed": sum(len(c["missed"]) for c in cases),
        "cases": cases,
    }, indent=2))


if __name__ == "__main__":
    main()
