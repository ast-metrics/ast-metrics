"""Pack both native HTML reports, omitting temporary paths and duplicate data."""
from html import escape
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

from catalog import HERE, revisions


def pack(project, folder):
    slug = project["slug"]
    path = HERE / "reports" / (slug + ".zip")
    with ZipFile(path.with_suffix(".tmp"), "w") as archive:
        archive.comment = revisions(project)
        for release, version in zip(("earlier", "later"), project["versions"]):
            root = (folder / (release + ".root")).read_text().strip().encode()
            report = folder / release
            data = report / "data/data_All.js"
            combined = data.read_bytes()
            aliases = [p for p in data.parent.glob("data_*.js")
                       if p != data and p.read_bytes() == combined]
            label = escape(project["name"] + " " + version["tag"])
            back = "../../index.html?release=" + release
            for asset in sorted(report.rglob("*")):
                if not asset.is_file() or asset in aliases:
                    continue
                content = asset.read_bytes()
                if asset.suffix in (".html", ".js"):
                    content = content.replace(root + b"/", b"").replace(root, slug.encode())
                    if b"/tmp/tmp." in content or b"/home/" in content:
                        raise ValueError(f"Check local paths in {asset}")
                if asset.suffix == ".html":
                    # Keep WebGL rendering, with a Canvas fallback on machines without it.
                    content = content.replace(b"pixi.js@7.3.3/dist/pixi.min.js",
                                              b"pixi.js-legacy@7.3.3/dist/pixi-legacy.min.js")
                    for alias in aliases:
                        content = content.replace(b"data/" + alias.name.encode(), b"data/data_All.js")
                    content = content.replace(b"<title>", f"<title>{label} · ".encode(), 1)
                    content = content.replace(b'<!-- Navigation. Grouped', (
                        f'<a href="{back}" class="block mb-4 text-sm">← Gallery<br>'
                        f'<strong>{label}</strong></a>\n<!-- Navigation. Grouped').encode(), 1)
                name = release + "/" + asset.relative_to(report).as_posix()
                archive.writestr(ZipInfo(name), content, compress_type=ZIP_DEFLATED)
    path.with_suffix(".tmp").replace(path)
