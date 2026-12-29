"""Read the pinned offline exports. No downloads or analysis during MkDocs builds."""
from collections import Counter
import json
import re
import shutil
from zipfile import Path as ArchivePath, ZipFile
from pathlib import Path
from urllib.parse import urlencode

HERE = Path(__file__).resolve().parent


def snapshot(path):
    html = path.read_text(encoding="utf-8")
    data = json.loads(html.split('<script id="data" type="application/json">', 1)[1]
                     .split('</script>', 1)[0])
    view = data["views"][data["home"]]
    nodes = view["nodes"]
    edges = sorted({(line["from"], line["to"]) for line in view["lines"] or []
                    if line["from"] != line["to"]})
    incoming = Counter(target for _, target in edges)
    # Keep the map's own order. A tie is resolved by the first node on the map.
    hub = max(range(len(nodes)), key=lambda i: incoming[i])
    query = urlencode({"view": data["home"], "from": nodes[hub]["id"]})
    step = 312 / max(len(nodes) - 1, 1)
    xs = [round(14 + i * step) for i in range(len(nodes))]
    arcs = [[], []]
    for src, dst in edges:
        x, y = xs[src], xs[dst]
        height = round(126 * (abs(x - y) / 312) ** .65)
        arcs[dst == hub].append(f"M{x} 112c0 -{height} {y-x} -{height} {y-x} 0")
    return dict(files=len(data["files"]), nodes=len(nodes), links=len(edges),
                label=nodes[hub]["label"], incoming=incoming[hub],
                focus="#?" + query, hub=xs[hub], xs=xs,
                arcs="".join(arcs[0]), highlight="".join(arcs[1]))


def catalog():
    projects = json.loads((HERE / "projects.json").read_text(encoding="utf-8"))
    for project in projects:
        folder = HERE.parent / "docs/gallery" / project["slug"]
        diff = (folder / "change.html").read_text(encoding="utf-8")
        with ZipFile(HERE / "reports" / (project["slug"] + ".zip")) as bundle:
            for version, release in zip(project["versions"], ("earlier", "later")):
                if version["commit"] not in diff:
                    raise ValueError(f"{folder}: comparison does not match the pinned revisions")
                # Keep the exact tag for source links, shorten package-prefixed tags on cards.
                version["display_tag"] = re.sub(r"^.*[-@](?=v?\d+\.)", "", version["tag"])
                # Use the embedded map's component IDs for deep links into the report.
                version.update(snapshot(ArchivePath(bundle, f"{release}/architecture-map.html")))
    return projects


def on_page_context(context, page, **kwargs):
    if page.file.src_uri == "gallery/index.md":
        context["projects"] = catalog()
    return context


def publish_reports(project, destination):
    """Expand only regular report assets under the chosen project directory."""
    slug = project["slug"]
    with ZipFile(HERE / "reports" / (slug + ".zip")) as bundle:
        if bundle.comment != revisions(project):
            raise ValueError(f"{slug}: regenerate reports for the pinned releases")
        for release in ("earlier", "later"):
            for name in ("index.html", "architecture.html", "metrics.html", "explorer.html", "data/data_All.js"):
                bundle.getinfo(f"{release}/{name}")
        for entry in bundle.infolist():
            if not re.fullmatch(r"(earlier|later)/(?:[\w.+-]+\.html|data/[\w.+-]+\.js|images/[\w.-]+\.(?:png|webp))", entry.filename):
                raise ValueError(f"Unexpected report asset {entry.filename}")
            path = destination / entry.filename
            path.parent.mkdir(parents=True, exist_ok=True)
            with bundle.open(entry) as source, path.open("wb") as target:
                shutil.copyfileobj(source, target)


def revisions(project):
    return " ".join(v["commit"] for v in project["versions"]).encode()


def on_post_build(config, **kwargs):
    for project in json.loads((HERE / "projects.json").read_text()):
        publish_reports(project, Path(config["site_dir"]) / "gallery" / project["slug"])
