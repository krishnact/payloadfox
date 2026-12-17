import test from 'node:test';
import assert from 'node:assert/strict';
import {
	ROW_H,
	STEP_TYPES,
	appendStep,
	buildGraph,
	emptyStep,
	getStep,
	moveStep,
	removeStep,
	setStep,
	stepLabel
} from './workflow-graph.js';

const def = () => ({
	trigger: { source: 'src_1', conditions: [] },
	steps: [
		{ type: 'filter', conditions: [{ field: 'a', operator: 'equals', value: 'b' }] },
		{
			type: 'switch',
			cases: [{ when: [], steps: [{ type: 'deliver', destination: 'dst_1' }] }],
			default: [{ type: 'delay', duration_ms: 1000 }]
		},
		{ type: 'deliver', destination: 'dst_2' }
	]
});

test('layout orders nodes top-down with trigger first', () => {
	const { nodes, edges } = buildGraph(def());
	assert.equal(nodes[0].id, 'trigger');
	assert.deepEqual(
		nodes.map((n) => n.id),
		['trigger', 'root/0', 'root/1', 'root/1/case0/0', 'root/1/default/0', 'root/2']
	);
	nodes.forEach((n, i) => assert.equal(n.y, i * ROW_H));
	assert.equal(edges.length, nodes.length - 1);
});

test('switch branches get labeled edges and indented x', () => {
	const { nodes, edges } = buildGraph(def());
	const byId = Object.fromEntries(nodes.map((n) => [n.id, n]));
	assert.ok(byId['root/1/case0/0'].x > byId['root/1'].x);
	const labels = edges.map((e) => e.label).filter(Boolean).sort();
	assert.deepEqual(labels, ['case 0', 'default']);
});

test('stepLabel summarizes each type', () => {
	assert.match(stepLabel({ type: 'deliver', destination: 'd' }), /d/);
	assert.match(stepLabel({ type: 'delay', duration_ms: 5 }), /5 ms/);
	assert.match(stepLabel({ type: 'nope' }, 3), /unknown/);
});

test('emptyStep templates validate per type', () => {
	for (const { type } of STEP_TYPES) {
		assert.equal(emptyStep(type).type, type);
	}
	assert.throws(() => emptyStep('nope'), /unknown step type/);
});

test('get/set/remove/move address nested steps', () => {
	const d = def();
	assert.equal(getStep(d, [1, 'cases', 0, 'steps', 0]).destination, 'dst_1');
	const moved = moveStep(d, [0], 1);
	assert.equal(moved.steps[0].type, 'switch');
	assert.equal(moved.steps[1].type, 'filter');
	assert.equal(moveStep(d, [0], -1).steps[0].type, 'filter'); // clamped no-op
	const replaced = setStep(d, [2], { type: 'deliver', destination: 'dst_9' });
	assert.equal(replaced.steps[2].destination, 'dst_9');
	assert.equal(d.steps[2].destination, 'dst_2'); // original untouched
	const removed = removeStep(d, [1, 'default', 0]);
	assert.equal(removed.steps[1].default.length, 0);
});

test('appendStep targets top level or first switch case', () => {
	const d = appendStep(def(), [], { type: 'delay', duration_ms: 1 });
	assert.equal(d.steps.length, 4);
	const d2 = appendStep(def(), [1], { type: 'filter', conditions: [] });
	assert.equal(d2.steps[1].cases[0].steps.length, 2);
	assert.throws(() => appendStep(def(), [0], { type: 'delay' }), /switch/);
});
