# Explore dependencies offline

Open the architecture HTML file in a browser. The diagram and search work without a server.

- Choose **Group by folder** for an overview when the map has several levels. Use **Detailed map** to separate nested components again. Two folders can import each other even if no individual files form a cycle.
- Enter a component in **From** and press Enter. **Look inside** opens its subcomponents. **Browse files** lists the analyzed paths and line counts. Filter by any part of a path. Select a path to copy it into your editor's file search.
- Enter a second component in **To** to find a shortest chain of imports on this map. The first component depends on the second. Each step includes example imports. **Show path only** hides unrelated components. Swap the endpoints to check the reverse direction.
- Copy the URL to return to a selection. To share it, send the same HTML file and the part of the URL starting with #. A local file URL alone only works on your machine.
- Press Escape to clear a selection, then again to return to the parent map.

A dependency path describes imports between components. It does not show a runtime call chain. Unresolved imports and files excluded from the analysis can leave gaps. Historical snapshots do not borrow the current revision's file list.

Review paths and repository information before publishing an HTML report. The file browser includes relative paths and sizes without embedding source bodies.
