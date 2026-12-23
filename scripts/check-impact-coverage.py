#!/usr/bin/env python3
"""Compare impact suggestions with measured execution of Go's math/big tests."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile


def profile(exe, folder, pattern):
    target = exe.parent / "coverage.out"
    run = subprocess.run([exe, "-test.short", "-test.run", pattern, "-test.coverprofile", target],
                   cwd=folder, text=True, capture_output=True, timeout=120)
    if run.returncode:
        raise RuntimeError(run.stdout + run.stderr)
    hits = set()
    sources = set()
    for line in target.read_text().splitlines()[1:]:
        block, _, count = line.split()
        name = Path(block.split(":")[0]).name
        sources.add(name)
        if int(count):
            hits.add((name, block))
    return sources, hits


def observe(exe, package):
    folder = Path(package["Dir"])
    subprocess.run(["go", "test", "-cover", "-c", "-o", exe, "math/big"], check=True)
    names = set(subprocess.check_output(["go", "test", "-list", "^Test", "math/big"], text=True).splitlines())
    sources, baseline = profile(exe, folder, "^$")
    observed = {}
    for test in sorted(package["TestGoFiles"]):
        functions = re.findall(r"^func (Test\w*)\s*\(", (folder / test).read_text(), re.M)
        selected = sorted(names.intersection(functions))
        if selected:
            _, hits = profile(exe, folder, "^(" + "|".join(selected) + ")$")
            observed[test] = sorted({name for name, _ in hits - baseline})
    if not observed or not sources:
        raise RuntimeError("no test files or coverage data")
    return sorted(sources), observed


def measure(binary, root, sources, observed):
    matched, extra, missed = [], [], []
    env = dict(os.environ, GIT_CEILING_DIRECTORIES=str(root.parent))
    for name in sources:
        args = [binary, "impact", "--root", root, "--format", "json", name]
        report = json.loads(subprocess.check_output(args, env=env))
        suggested = {t["file"] for t in report["tests"]}
        for test, covered in observed.items():
            if name in covered:
                (matched if test in suggested else missed).append([name, test])
            elif test in suggested:
                extra.append([name, test])
    return {"binary": binary.name, "matched": len(matched),
            "unobserved": len(extra), "missed": len(missed),
            "missedPairs": missed, "unobservedPairs": extra}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binaries", type=Path, nargs="+")
    args = parser.parse_args()
    goroot = subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()
    os.environ["GOROOT"] = goroot
    os.environ["PATH"] = str(Path(goroot) / "bin") + os.pathsep + os.environ["PATH"]
    package = json.loads(subprocess.check_output(["go", "list", "-json", "math/big"]))
    with tempfile.TemporaryDirectory() as work:
        sources, observed = observe(Path(work) / "big.test", package)
        root = Path(work) / "src"
        root.mkdir()
        (root / "go.mod").write_text("module math/big\n\ngo 1.22\n")
        for name in package["GoFiles"] + package["TestGoFiles"]:
            shutil.copyfile(Path(package["Dir"]) / name, root / name)
        results = [measure(b.resolve(strict=True), root, sources, observed) for b in args.binaries]
    print(json.dumps({"go": subprocess.check_output(["go", "version"], text=True).strip(),
                      "package": "math/big", "sources": sources, "observed": observed,
                      "results": results}, indent=2))


if __name__ == "__main__":
    main()
