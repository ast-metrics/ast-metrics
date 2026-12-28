// Return edge indexes so the highlighted route and the example imports
// always come from the same directed path, including in cyclic graphs.
function dependencyPath(lines, start, end) {
  const edges = new Map();
  lines.forEach(({from}, k) => {
    if (!edges.has(from)) edges.set(from, []);
    edges.get(from).push(k);
  });
  const queue = [start], via = new Map([[start, -1]]);
  for (const at of queue) {
    if (at === end) break;
    for (const k of edges.get(at) || []) {
      const next = lines[k].to;
      if (via.has(next)) continue;
      via.set(next, k);
      queue.push(next);
    }
  }
  if (!via.has(end)) return null;
  const path = [];
  for (let at = end; at !== start; at = lines[via.get(at)].from) path.push(via.get(at));
  return path.reverse();
}

function componentIndex(nodes, query) {
  // A text field turns the line breaks of a name into spaces.
  const flat = label => label.replace(/\s+/g, ' ').trim();
  const text = flat(query).toLowerCase();
  if (!text) return -1;
  const exact = nodes.findIndex(n => flat(n.label) === flat(query));
  if (exact >= 0) return exact;
  const matches = [];
  nodes.forEach((n, i) => { if (flat(n.label).toLowerCase().includes(text)) matches.push(i); });
  return matches.length === 1 ? matches[0] : matches.length ? -2 : -1;
}

function createExplorer() {
  const form = $('finder'), from = $('origin'), to = $('destination'), message = $('route-result');
  const isolate = $('isolate');
  let active = null;
  function isolatePath(enabled) {
    isolate.hidden = !active;
    isolate.textContent = enabled ? 'Show all components' : 'Show path only';
    isolate.setAttribute('aria-pressed', String(enabled));
    stage.querySelectorAll('[data-omit]').forEach(node => node.removeAttribute('data-omit'));
    if (enabled) {
      const visible = new Set(active.flatMap(k => [view.lines[k].from, view.lines[k].to]));
      tiles.forEach((tile, i) => tile.toggleAttribute('data-omit', !visible.has(i)));
      stage.querySelectorAll('.band,.row').forEach(el => {
        el.toggleAttribute('data-omit', !el.querySelector('.tile:not([data-omit])'));
      });
    }
  }
  function reset() {
    active = null;
    isolatePath(false);
    form.reset();
    message.textContent = '';
  }
  function prepare() {
    reset();
    form.hidden = glance || alone || current !== 'map' || !view.nodes.length;
    if (form.hidden) return;
    const labels = view.nodes.map(n => n.label).sort();
    $('components').replaceChildren(...labels.map(label => new Option(label, label)));
  }
  function remember(i, j) {
    if (form.hidden) return;
    const params = new URLSearchParams({ view: viewId });
    if (i !== undefined) params.set('from', view.nodes[i].id);
    if (lens !== 'layers') params.set('lens', lens);
    if (j !== undefined) params.set('to', view.nodes[j].id);
    if (isolate.getAttribute('aria-pressed') === 'true') params.set('only', '1');
    const hash = i === undefined && viewId ? '#' + encodeURIComponent(viewId) : '#?' + params;
    try { history.replaceState(null, '', hash); } catch { /* sandboxed preview */ }
    if (framed && !glance && !alone) parent.postMessage({architectureSelection: hash}, '*');
  }
  function picked(i) {
    reset();
    from.value = view.nodes[i].label;
    remember(i);
  }
  function trace(i, j, only = false) {
    selected = null;
    from.value = view.nodes[i].label;
    to.value = view.nodes[j].label;
    active = dependencyPath(view.lines, i, j);
    isolatePath(only && !!active?.length);
    remember(i, j);
    if (!active || !active.length) {
      message.textContent = i === j ? 'Choose two different components.' :
        'No path in this direction on this map. Try swapping the components.';
      active = null;
      isolatePath(false);
      overview();
      rest();
      return;
    }
    const names = [from.value, ...active.map(k => view.nodes[view.lines[k].to].label)];
    message.textContent = names.join(' → ');
    const steps = active.map(k => {
      const line = view.lines[k];
      return '<li><b>' + esc(view.nodes[line.from].label) + ' → ' + esc(view.nodes[line.to].label)
        + '</b><p>' + imports(line.imports) + '</p>' + samples(line) + '</li>';
    });
    panel.innerHTML = '<h2>Shortest dependency path</h2><ol class="route-steps">' + steps.join('') + '</ol>';
    panel.scrollTop = 0;
    show(active);
  }
  function find() {
    const i = componentIndex(view.nodes, from.value), j = componentIndex(view.nodes, to.value);
    const invalid = i < 0 ? from : to.value.trim() && j < 0 ? to : null;
    if (invalid) {
      const value = invalid === from ? i : j;
      clearSelection();
      message.textContent = value === -2 ? 'Several components match. Choose one from the list.' :
        'Choose a component on this map.';
      invalid.focus();
      return;
    }
    if (j < 0) {
      select(i);
      // In one column, the panel opens below the map, out of sight.
      message.textContent = view.nodes[i].label + ' is selected.';
      if (panel.getBoundingClientRect().top > innerHeight) panel.scrollIntoView({ block: 'start' });
    } else trace(i, j);
  }
  function clearSelection() {
    active = null;
    isolatePath(false);
    selected = null;
    remember();
    overview();
    rest();
  }
  function restore(params) {
    if (!params || !params.has('from') || form.hidden) return;
    const index = key => view.nodes.findIndex(n => n.id === params.get(key));
    const i = index('from'), j = index('to');
    if (i < 0 || (params.has('to') && j < 0)) {
      message.textContent = 'This selection is no longer available on this map.';
    } else if (j >= 0) trace(i, j, params.get('only') === '1');
    else select(i);
  }
  isolate.onclick = () => {
    if (!active) return;
    isolatePath(isolate.getAttribute('aria-pressed') !== 'true');
    remember(view.lines[active[0]].from, view.lines[active[active.length-1]].to);
    show(active);
  };
  form.onsubmit = e => { e.preventDefault(); find(); };
  $('reverse').onclick = () => {
    [from.value, to.value] = [to.value, from.value];
    if (from.value && to.value) find();
    else from.focus();
  };
  $('reset-route').onclick = () => { clear(); from.focus(); };
  return {prepare, reset, picked, remember, restore, path: () => active};
}

// Reuse the model's ownership, including loose files beside subdirectories.
// Build only the visible page of results, and only after opening the list.
function browseFiles(container, members) {
  container.insertAdjacentHTML('beforeend', '<input type="search" aria-label="Filter files by path" placeholder="Filter by path"><small role="status"></small><ul></ul><button class="pill">Show more files</button>');
  const input = container.querySelector('input'), list = container.querySelector('ul');
  const more = container.querySelector('button'), count = container.querySelector('small');
  let matches, shown;
  function append() {
    const next = matches.slice(shown, shown + 40);
    list.insertAdjacentHTML('beforeend', next.map(index => {
      const file = data.files[index];
      return '<li><code>' + esc(file.path) + '</code><small>' + file.lines + (file.lines === 1 ? ' line' : ' lines') + '</small></li>';
    }).join(''));
    shown += next.length;
    more.hidden = shown === matches.length;
    count.textContent = matches.length ? 'Showing ' + shown + ' of ' + matches.length : 'No matching files';
  }
  more.onclick = append;
  input.oninput = () => {
    const term = input.value.trim().toLowerCase();
    matches = term ? members.filter(i => data.files[i].path.toLowerCase().includes(term)) : members;
    list.replaceChildren();
    shown = 0;
    append();
  };
  input.oninput();
}
