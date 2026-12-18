import test from 'node:test';
import assert from 'node:assert/strict';
import {
	addEdge,
	addNode,
	canConnect,
	normalizeDefinition,
	removeNode,
	updateNode
} from './workflow-flow.js';

test('normalizes legacy steps into a chain of nodes and edges', () => {
	const def = normalizeDefinition({
		trigger: { source: 'src_1', conditions: [] },
		steps: [
			{ type: 'filter', conditions: [{ field: 'data.a', operator: 'equals', value: 'b' }] },
			{ type: 'deliver', destination: 'dst_1' }
		]
	});
	assert.equal(def.nodes.length, 2);
	assert.equal(def.edges.length, 2);
	assert.equal(def.edges[0].from, 'trigger');
	assert.equal(def.edges[1].to, def.nodes[1].id);
	assert.ok(def.nodes.every((n) => typeof n.x === 'number' && typeof n.y === 'number'));
});

test('fan-out and fan-in connections are allowed, cycles and duplicates are not', () => {
	let def = normalizeDefinition({ trigger: { source: '', conditions: [] }, nodes: [], edges: [] });
	const a = addNode(def, 'transform', 300, 120);
	def = a.def;
	const b = addNode(def, 'deliver', 600, 60);
	def = b.def;
	const c = addNode(def, 'deliver', 600, 200);
	def = c.def;
	const e1 = addEdge(def, 'trigger', a.id);
	assert.equal(e1.error, '');
	def = e1.def;
	def = addEdge(def, a.id, b.id).def;
	def = addEdge(def, a.id, c.id).def;
	assert.equal(def.edges.length, 3, 'one node fans out to many');
	assert.ok(canConnect(def, b.id, a.id) !== '', 'cycle must be rejected');
	assert.ok(addEdge(def, a.id, b.id).error !== '', 'duplicate edge rejected');
	const merged = addEdge(def, b.id, c.id);
	def = merged.def;
	assert.equal(merged.error, '');
	assert.equal(def.edges.filter((e) => e.to === c.id).length, 2, 'many nodes merge into one');
});

test('removing a node drops its edges and updateNode patches triggers too', () => {
	const a = addNode(normalizeDefinition({ trigger: { source: '', conditions: [] }, nodes: [], edges: [] }), 'filter', 300, 100);
	let def = addEdge(a.def, 'trigger', a.id).def;
	def = removeNode(def, a.id);
	assert.equal(def.nodes.length, 0);
	assert.equal(def.edges.length, 0);
	const t = updateNode(def, 'trigger', { conditions: [{ field: 'data.x', operator: 'exists' }] });
	assert.equal(t.trigger.conditions.length, 1);
});
