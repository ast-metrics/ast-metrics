"""Refresh a pinned project locally. No downloads run during site builds."""
import argparse
import json
from pathlib import Path
import shutil
import subprocess
import tempfile

from bundle import pack
from catalog import HERE, snapshot


def run(root, *args):
    return subprocess.check_output(args, cwd=root, text=True).strip()


def refresh(project, binary):
    with tempfile.TemporaryDirectory() as work:
        root = Path(work) / project["slug"]
        root.mkdir()
        run(root, "git", "init", "-q")
        old, new = project["versions"]
        refs = [f"refs/tags/{v['tag']}:refs/tags/{v['tag']}" for v in (old, new)]
        run(root, "git", "fetch", "--depth=1", "--no-tags",
            f"https://github.com/{project['repo']}.git", *refs)
        output = Path(work) / "reports"
        output.mkdir()
        for version, filename in [(new, "map.html"), (old, "before.html")]:
            sha = run(root, "git", "rev-parse", "--verify", "refs/tags/" + version["tag"] + "^{commit}")
            if sha != version["commit"]:
                raise ValueError(f"{version['tag']} resolved to {sha}, expected {version['commit']}")
            run(root, "git", "-c", "advice.detachedHead=false", "checkout", "--detach", sha)
            run(root, binary, "arch", "-o", output / filename)
            snapshot(output / filename)
            release = "later" if filename == "map.html" else "earlier"
            with tempfile.TemporaryDirectory() as temp:
                source = Path(temp) / project["slug"]
                source.mkdir()
                archive = Path(temp) / "source.tar"
                run(root, "git", "archive", "-o", archive, sha)
                shutil.unpack_archive(archive, source, filter="data")
                for path in source.rglob("*"):
                    if path.is_symlink():
                        path.unlink()
                (output / (release + ".root")).write_text(str(source))
                run(source, binary, "analyze", "--report-summary=false",
                    f"--report-html={output / release}", ".")
        pack(project, output)
        run(root, binary, "arch", "--since", old["tag"], "--to", new["tag"],
            "-o", output / "change.html")
        dest = HERE.parent / "docs/gallery" / project["slug"]
        dest.mkdir(exist_ok=True)
        for report in output.glob("*.html"):
            (dest / report.name).write_bytes(report.read_bytes().rstrip() + b"\n")


if __name__ == "__main__":
    projects = json.loads((HERE / "projects.json").read_text())
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("project", choices=["all"] + [p["slug"] for p in projects])
    parser.add_argument("--binary", default="ast-metrics", help="AST Metrics v0.46.0 executable")
    args = parser.parse_args()
    binary = shutil.which(args.binary)
    if not binary:
        parser.error("Provide an executable with --binary")
    for project in projects:
        if args.project in ("all", project["slug"]):
            print("Refreshing", project["name"], flush=True)
            refresh(project, str(Path(binary).resolve()))
