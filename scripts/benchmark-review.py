#!/usr/bin/env python3
"""Compare review binaries on exactly the same Git snapshot (Python 3.9+, Linux/macOS)."""
import argparse
import hashlib
import json
import math
import os
from pathlib import Path
import platform
import statistics
import subprocess
import sys
import tempfile
import time


def git(root, *args):
    return subprocess.check_output(["git", "-C", root, *args])


def measure(binary, root, html=None):
    # wait4 reports the peak for this invocation, not the maximum of all runs.
    args = (["analyze", "--report-summary=false", f"--report-html={html}", "internal"]
            if html else ["review", "--base", "HEAD", "--format", "json", "internal"])
    with tempfile.TemporaryFile() as output:
        start = time.perf_counter()
        with subprocess.Popen([binary, *args],
                              cwd=root, stdout=output) as child:
            _, status, usage = os.wait4(child.pid, 0)
            child.returncode = os.waitstatus_to_exitcode(status)
            elapsed = time.perf_counter() - start
            if child.returncode:
                raise RuntimeError(f"{binary} exited with {child.returncode}")
        output.seek(0)
        result = None if html else json.load(output)
    rss = usage.ru_maxrss / (1024**2 if sys.platform == "darwin" else 1024)
    return result, {"seconds": round(elapsed, 6), "rss_mib": round(rss, 2)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binaries", type=Path, nargs="+")
    parser.add_argument("--ref", default="HEAD")
    parser.add_argument("--runs", type=int, default=5, help="warm runs per case and binary")
    args = parser.parse_args()
    if args.runs < 1:
        parser.error("--runs must be positive")
    if not Path("internal").is_dir():
        parser.error("run this script from the root of the AST Metrics repository")
    binaries = [p.resolve(strict=True) for p in args.binaries]
    revision = git(".", "rev-parse", "--verify", args.ref + "^{commit}").decode().strip()
    report = {"revision": revision, "machine": platform.platform(),
              "cpus": os.cpu_count(), "git": git(".", "--version").decode().strip(),
              "gomaxprocs": os.getenv("GOMAXPROCS"), "cases": []}
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        archive = git(".", "archive", revision, "internal", "go.mod", "go.sum")
        subprocess.run(["tar", "-xf", "-"], cwd=root, input=archive, check=True)
        git(root, "init", "-q", "-b", "main")
        git(root, "add", "-f", "internal", "go.mod", "go.sum")
        git(root, "-c", "user.name=Benchmark", "-c", "user.email=bench@example.invalid",
            "-c", "commit.gpgsign=false", "commit", "-qm", "snapshot")
        paths = sorted(p for p in (root / "internal").rglob("*.go") if not p.name.endswith("_test.go"))
        if len(paths) < 10:
            parser.error("snapshot needs ten production Go files")
        report["go_files"] = len(list((root / "internal").rglob("*.go")))
        previous = 0
        for count in (0, 1, 10):
            for i in range(previous, count):
                with paths[i].open("a") as source:
                    source.write(f"\nfunc BenchChange{i}(n int) int {{\n")
                    for n in range(12):
                        source.write(f"if n == {n} {{ return {n} }}\n")
                    source.write("return -1\n}\n")
            previous = count
            expected = None
            samples = [[] for _ in binaries]
            for run in range(args.runs + 1):
                order = range(len(binaries))
                for i in (order if run % 2 == 0 else reversed(order)):
                    result, sample = measure(binaries[i], root)
                    if expected is None:
                        expected = result
                    if result != expected or result["summary"]["filesChanged"] != count:
                        raise RuntimeError(f"review mismatch: {binaries[i]}, {count} edits, run {run}")
                    samples[i].append(sample)
            for binary, rows in zip(binaries, samples):
                times = sorted(row["seconds"] for row in rows[1:])
                case = {"edits": count, "binary": str(binary),
                        "sha256": hashlib.sha256(binary.read_bytes()).hexdigest(),
                        "first": rows[0], "warm": rows[1:], "median_s": statistics.median(times),
                        "p95_s": times[math.ceil(.95 * len(times))-1],
                        "peak_mib": max(row["rss_mib"] for row in rows),
                        "summary": expected["summary"]}
                report["cases"].append(case)
                print(f"{binary.name} {count} edits: {case['median_s']:.3f}s median", file=sys.stderr)
        report["html"] = []
        for binary in binaries:
            with tempfile.TemporaryDirectory() as html:
                _, metrics = measure(binary, root, html)
                metrics["bytes"] = sum(f.stat().st_size for f in Path(html).rglob("*") if f.is_file())
                metrics["binary"] = str(binary)
                report["html"].append(metrics)
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
