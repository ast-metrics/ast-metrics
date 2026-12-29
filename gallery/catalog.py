"""Read the pinned offline exports. No downloads or analysis during MkDocs builds."""
from collections import Counter
import json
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
                focus=path.name + "#?" + query, hub=xs[hub], xs=xs,
                arcs="".join(arcs[0]), highlight="".join(arcs[1]))


def catalog():
    projects = json.loads((HERE / "projects.json").read_text(encoding="utf-8"))
    for project in projects:
        folder = HERE.parent / "docs/gallery" / project["slug"]
        diff = (folder / "change.html").read_text(encoding="utf-8")
        for version, filename in zip(project["versions"], ("before.html", "map.html")):
            if version["commit"] not in diff:
                raise ValueError(f"{folder}: comparison does not match the pinned revisions")
            version.update(snapshot(folder / filename), filename=filename)
    return projects


def on_page_context(context, page, **kwargs):
    if page.file.src_uri == "gallery/index.md":
        context["projects"] = catalog()
    return context
