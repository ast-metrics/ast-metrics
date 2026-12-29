"""Run with python3 -m unittest discover gallery."""
from pathlib import Path
import re
import tempfile
import unittest

from catalog import HERE, catalog, revisions, snapshot
from zipfile import ZipFile


class GalleryTests(unittest.TestCase):
    def test_published_projects(self):
        projects = catalog()
        self.assertEqual(len(projects), len({p["slug"] for p in projects}))
        for project in projects:
            with self.subTest(slug=project["slug"]):
                versions = project["versions"]
                self.assertEqual(len(versions), 2)
                self.assertNotEqual(versions[0]["commit"], versions[1]["commit"])
                for version in versions:
                    self.assertRegex(version["commit"], r"^[0-9a-f]{40}$")
                    self.assertGreater(version["files"], 0)
                    self.assertGreater(version["incoming"], 0)
                    self.assertLess(version["incoming"], version["nodes"])
                    self.assertIn("#?view=", version["focus"])

    def test_report_assets(self):
        local = re.compile(rb'(?:src|href)="([\w.+/-]+\.(?:html|js|webp|png))(?:[?#][^"]*)?"')
        for project in catalog():
            slug = project["slug"]
            with self.subTest(slug=slug), ZipFile(HERE / "reports" / (slug + ".zip")) as bundle:
                self.assertEqual(bundle.comment, revisions(project))
                names = set(bundle.namelist())
                for release in ("earlier", "later"):
                    for page in ("index", "architecture", "architecture-map", "explorer", "testquality", "metrics", "dependencies"):
                        self.assertIn(f"{release}/{page}.html", names)
                for name in names:
                    if not name.endswith(".html"):
                        continue
                    data = bundle.read(name)
                    for link in local.findall(data):
                        if link != b"../../index.html":
                            self.assertIn(name.split("/")[0] + "/" + link.decode(), names, name)

    def test_duplicate_links_and_self_imports(self):
        with tempfile.TemporaryDirectory() as root:
            path = Path(root) / "map.html"
            path.write_text('''<script id="data" type="application/json">{"home":"root",
                "files":[], "views":{"root":{"nodes":[{"label":"A","id":"a"},
                {"label":"B","id":"b & c"}], "lines":[{"from":0,"to":1},
                {"from":0,"to":1},{"from":0,"to":0}]}}}</script>''')
            result = snapshot(path)
            self.assertEqual(result["incoming"], 1)
            self.assertEqual(result["links"], 1)
            self.assertEqual(result["focus"], "#?view=root&from=b+%26+c")
