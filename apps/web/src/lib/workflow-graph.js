// Pure helpers for the visual workflow builder. The Definition JSON object
// (internal/workflow: trigger + ordered steps) stays the source of truth;
// buildGraph derives positioned nodes and labeled edges for the SVG canvas.
// A path addresses a step: [2] top-level, [4,'cases',0,'steps',1] nested,
// [4,'default',0] default-branch. Drag offsets are visual-only overrides.

export const ROW_H = 64;
export const INDENT_X = 48;

export const STEP_TYPES = [
	{ type: 'filter', label: 'Filter', hint: 'stop unless conditions hold' },
	{ type: 'transform', label: 'Transform', hint: 'reshape with ops' },
	{ type: 'deliver', label: 'Deliver', hint: 'send to a destination' },
	{ type: 'delay', label: 'Delay', hint: 'suspend for duration_ms' },
	{ type: 'switch', label: 'Switch', hint: 'first matching case wins' }
];

export function emptyStep(type) {
	switch (type) {
		case 'filter':
			return { type, conditions: [{ field: '', operator: 'equals', value: '' }] };
		case 'transform':
			return { type, ops: [{ op: 'set', field: '', value: '' }] };
		case 'deliver':
			return { type, destination: '' };
		case 'delay':
			return { type, duration_ms: 60000 };
		case 'switch':
			return { type, cases: [{ when: [], steps: [] }], default: [] };
		default:
			throw new Error(`unknown step type ${type}`);
	}
}

export function stepLabel(step, index) {
	switch (step.type) {
		case 'filter':
			return `filter · ${(step.conditions ?? []).length} condition(s)`;
		case 'transform':
			return `transform · ${(step.ops ?? []).length} op(s)`;
		case 'deliver':
			return `deliver → ${step.destination || '(pick destination)'}`;
		case 'delay':
			return `delay ${step.duration_ms ?? 0} ms`;
		case 'switch':
			return `switch · ${(step.cases ?? []).length} case(s)`;
		default:
			return `#${index} · unknown ${step.type}`;
	}
}

// buildGraph flattens the definition into rows: trigger first, then steps in
// order; switch cases and default render as indented child rows beneath their
// parent. Edges link consecutive rows; switch parents link to each branch
// head with a case label.
export function buildGraph(def) {
	const nodes = [];
	const edges = [];
	let y = 0;
	const push = (node) => {
		node.y = y * ROW_H;
		y += 1;
		nodes.push(node);
		return node.id;
	};
	const trig = push({
		id: 'trigger',
		kind: 'trigger',
		path: null,
		label: `trigger · ${def.trigger?.source || 'any source'}`,
		depth: 0
	});
	let prev = trig;
	const walk = (steps, depth, parentId, branchLabel, basePath) => {
		let first = true;
		for (let i = 0; i < (steps ?? []).length; i++) {
			const step = steps[i];
			const id = `${parentId}/${i}`;
			const path = [...basePath, i];
			const node = push({ id, kind: step.type, path, label: stepLabel(step, i), depth });
			if (first && branchLabel !== undefined) {
				edges.push({ from: parentId, to: id, label: branchLabel });
			} else {
				edges.push({ from: prev, to: id, label: '' });
			}
			first = false;
			prev = id;
			if (step.type === 'switch') {
				(step.cases ?? []).forEach((c, ci) => {
					const keep = prev;
					walk(c.steps, depth + 1, `${id}/case${ci}`, `case ${ci}`, [...path, 'cases', ci, 'steps']);
					prev = keep;
				});
				if ((step.default ?? []).length) {
					const keep = prev;
					walk(step.default, depth + 1, `${id}/default`, 'default', [...path, 'default']);
					prev = keep;
				}
			}
		}
	};
	walk(def.steps ?? [], 0, 'root', undefined, []);
	for (const n of nodes) n.x = n.depth * INDENT_X;
	return { nodes, edges };
}

export function getStep(def, path) {
	let cur = { steps: def.steps };
	for (const p of path) {
		if (p === 'cases' || p === 'steps' || p === 'default') {
			cur = cur[p];
		} else if (Array.isArray(cur)) {
			cur = cur[p];
		} else {
			cur = cur.steps[p];
		}
	}
	return cur;
}

// setStep returns a new definition with the addressed step replaced.
export function setStep(def, path, step) {
	const clone = JSON.parse(JSON.stringify(def));
	const parentPath = path.slice(0, -1);
	const last = path[path.length - 1];
	let parent = { steps: clone.steps };
	for (const p of parentPath) {
		if (p === 'cases' || p === 'steps' || p === 'default') parent = parent[p];
		else if (Array.isArray(parent)) parent = parent[p];
		else parent = parent.steps[p];
	}
	if (Array.isArray(parent)) parent[last] = step;
	else parent.steps[last] = step;
	return clone;
}

export function removeStep(def, path) {
	const clone = JSON.parse(JSON.stringify(def));
	const parentPath = path.slice(0, -1);
	const last = path[path.length - 1];
	let parent = { steps: clone.steps };
	for (const p of parentPath) {
		if (p === 'cases' || p === 'steps' || p === 'default') parent = parent[p];
		else if (Array.isArray(parent)) parent = parent[p];
		else parent = parent.steps[p];
	}
	const arr = Array.isArray(parent) ? parent : parent.steps;
	arr.splice(last, 1);
	return clone;
}

// moveStep swaps a step with its sibling; dir is -1 (up) or +1 (down).
// Out-of-range moves are no-ops returning an equal definition.
export function moveStep(def, path, dir) {
	const clone = JSON.parse(JSON.stringify(def));
	const parentPath = path.slice(0, -1);
	const last = path[path.length - 1];
	let parent = { steps: clone.steps };
	for (const p of parentPath) {
		if (p === 'cases' || p === 'steps' || p === 'default') parent = parent[p];
		else if (Array.isArray(parent)) parent = parent[p];
		else parent = parent.steps[p];
	}
	const arr = Array.isArray(parent) ? parent : parent.steps;
	const j = last + dir;
	if (last < 0 || last >= arr.length || j < 0 || j >= arr.length) return clone;
	[arr[last], arr[j]] = [arr[j], arr[last]];
	return clone;
}

// appendStep adds a step: path [] appends top-level; a switch node path
// appends to its first case (creating one when absent).
export function appendStep(def, path, step) {
	const clone = JSON.parse(JSON.stringify(def));
	if (path.length === 0) {
		clone.steps = [...(clone.steps ?? []), step];
		return clone;
	}
	const target = getStep(clone, path);
	if (target.type !== 'switch') throw new Error('can only append inside a switch');
	target.cases = target.cases ?? [];
	if (!target.cases.length) target.cases.push({ when: [], steps: [] });
	target.cases[0].steps.push(step);
	return clone;
}
