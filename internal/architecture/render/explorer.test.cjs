// Run with node --test internal/architecture/render/explorer.test.cjs
const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const explorer = {};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'explorer.js'), 'utf8'), explorer);

test('paths follow imports, handle cycles and return a shortest chain', () => {
  const edges = [[0, 1], [1, 0], [1, 2], [2, 3], [0, 4], [4, 3]].map(([from, to]) => ({from, to}));
  assert.deepEqual([...explorer.dependencyPath(edges, 0, 3)], [4, 5]);
  assert.equal(explorer.dependencyPath(edges, 3, 0), null);
  assert.equal(explorer.dependencyPath(edges, 0, 5), null);
  assert.deepEqual([...explorer.dependencyPath(edges, 0, 0)], []);
});

test('component lookup preserves exact names and rejects ambiguous fragments', () => {
  const nodes = ['api', 'api/orders', 'lib/cart'].map(label => ({label}));
  assert.equal(explorer.componentIndex(nodes, 'api'), 0);
  assert.equal(explorer.componentIndex(nodes, '  CART '), 2);
  assert.equal(explorer.componentIndex(nodes, 'ap'), -2);
  assert.equal(explorer.componentIndex(nodes, ''), -1);
  assert.equal(explorer.componentIndex(nodes, 'missing'), -1);
});
