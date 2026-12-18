// Pure helpers for the n8n-style node/edge workflow builder.
// Definition JSON shape: { trigger, nodes: GraphNode[], edges: GraphEdge[] }.
// Legacy linear definitions { trigger, steps } are converted to a chain.

export const NODE_W = 236;
export const NODE_H = 44;
export const SWITCH_ROW_H = 26;

let seq = 0;
export function newId(prefix = 'n') {
	seq += 1;
	return `${prefix}_${Date.now().toString(36)}${seq.toString(36)}`;
}

export function emptyDefinition() {
	return { trigger: { source: '', conditions: [], x: 48, y: 168 }, nodes: [], edges: [] };
}

function clone(x) {
	return JSON.parse(JSON.stringify(x ?? {}));
}

// normalizeDefinition accepts either stored graph shape or legacy steps and
// always returns an editable graph with positions.
export function normalizeDefinition(raw) {
	if (!raw || typeof raw !== 'object') return emptyDefinition();
	if (Array.isArray(raw.nodes)) {
		const def = {
			trigger: {
				source: raw.trigger?.source ?? '',
				conditions: Array.isArray(raw.trigger?.conditions) ? clone(raw.trigger.conditions) : [],
				x: typeof raw.trigger?.x === 'number' ? raw.trigger.x : 48,
				y: typeof raw.trigger?.y === 'number' ? raw.trigger.y : 168
			},
			nodes: raw.nodes.map((n) => ({
				...clone(n),
				x: typeof n.x === 'number' && n.x !== 0 ? n.x : 48,
				y: typeof n.y === 'number' && n.y !== 0 ? n.y : 120
			})),
			edges: Array.isArray(raw.edges) ? raw.edges.map((e) => ({ ...clone(e), id: e.id || newId('e') })) : []
		};
		if (def.nodes.some((n) => n.x === 48 && n.y === 120) && def.nodes.length === 1 && !def.edges.length) {
			return autoLayout(def);
		}
		return def;
	}
	const def = {
		trigger: {
			source: raw.trigger?.source ?? '',
			conditions: Array.isArray(raw.trigger?.conditions) ? clone(raw.trigger.conditions) : [],
			x: 48,
			y: 168
		},
		nodes: [],
		edges: []
	};
	const chain = (steps, from, branch) => {
		let prev = from;
		let first = true;
		for (const s of steps ?? []) {
			const id = newId('n');
			const node = { id, type: s.type, x: 0, y: 0, label: s.label ?? '' };
			if (s.type === 'filter') node.conditions = clone(s.conditions ?? []);
			if (s.type === 'transform') node.ops = clone(s.ops ?? []);
			if (s.type === 'deliver') node.destination = s.destination ?? '';
			if (s.type === 'delay') node.duration_ms = s.duration_ms ?? 60000;
			if (s.type === 'switch') {
				node.cases = (s.cases ?? []).map((c) => ({ when: clone(c.when ?? []) }));
			}
			def.nodes.push(node);
			def.edges.push({ id: newId('e'), from: prev, to: id, ...(first && branch ? { branch } : {}) });
			first = false;
			prev = id;
			if (s.type === 'switch') {
				(s.cases ?? []).forEach((c, ci) => {
					chain(c.steps ?? [], id, `case:${ci}`);
				});
				if ((s.default ?? []).length) chain(s.default, id, 'default');
			}
		}
		return prev;
	};
	chain(raw.steps ?? [], 'trigger', '');
	return autoLayout(def);
}

export function nodeHeight(node) {
	if (!node) return NODE_H;
	if (node.type !== 'switch') return NODE_H;
	return NODE_H + Math.max(1, node.cases?.length ?? 0) * SWITCH_ROW_H;
}

export function outPortY(node, branch = '') {
	if (node?.type === 'switch') {
		const cases = node.cases ?? [];
		const idx = branch === 'default' ? cases.length : Math.max(0, Number(String(branch).split(':')[1] ?? 0));
		return node.y + NODE_H + idx * SWITCH_ROW_H + SWITCH_ROW_H / 2;
	}
	return node.y + NODE_H / 2;
}

export function autoLayout(def) {
	const next = clone(def);
	if (!next.trigger) next.trigger = { source: '', conditions: [] };
	if (!Array.isArray(next.nodes)) next.nodes = [];
	if (!Array.isArray(next.edges)) next.edges = [];
	const depth = { trigger: 0 };
	const order = next.nodes.map((n) => n.id);
	let changed = true;
	let guard = 0;
	while (changed && guard++ < 100) {
		changed = false;
		for (const e of next.edges) {
			if (e.from === 'trigger' || depth[e.from] !== undefined) {
				const d = e.from === 'trigger' ? 0 : depth[e.from];
				const nd = d + 1;
				if (depth[e.to] === undefined || nd > depth[e.to]) {
					if (depth[e.to] !== undefined && nd <= 3) continue;
					depth[e.to] = nd;
					changed = true;
				}
			}
		}
	}
	// BFS-shortest depth instead of longest (clean columns for diamonds)
	const short = { trigger: 0 };
	const queue = ['trigger'];
	while (queue.length) {
		const cur = queue.shift();
		for (const e of next.edges) {
			if (e.from === cur && short[e.to] === undefined) {
				short[e.to] = short[cur] + 1;
				queue.push(e.to);
			}
		}
	}
	const cols = {};
	for (const id of order) {
		const d = short[id] ?? 1;
		(cols[d] ??= []).push(id);
	}
	next.trigger.x = 48;
	next.trigger.y = Math.max(80, 80 + Math.floor(((cols[1]?.length ?? 1) - 1) / 2) * 116);
	const colKeys = Object.keys(cols)
		.map(Number)
		.sort((a, b) => a - b);
	for (const d of colKeys) {
		const ids = cols[d];
		const total = ids.length;
		ids.forEach((id, row) => {
			const n = next.nodes.find((x) => x.id === id);
			if (!n) return;
			n.x = 48 + d * 296;
			n.y = Math.max(60, 80 + (row - (total - 1) / 2) * 116 + 80);
		});
	}
	// nodes unreachable in BFS (shouldn't happen in valid graphs) get a row
	let extra = 0;
	for (const n of next.nodes) {
		if (short[n.id] === undefined) {
			n.x = 48 + 296;
			n.y = 80 + extra * 116;
			extra++;
		}
	}
	return next;
}

export function nodeDefaults(type) {
	switch (type) {
		case 'filter':
			return { type, conditions: [{ field: 'data.status', operator: 'equals', value: '' }] };
		case 'transform':
			return { type, ops: [{ op: 'set', field: '', value: '' }] };
		case 'deliver':
			return { type, destination: '' };
		case 'delay':
			return { type, duration_ms: 60000 };
		case 'switch':
			return { type, cases: [{ when: [{ field: '', operator: 'equals', value: '' }] }] };
		default:
			throw new Error(`unknown node type ${type}`);
	}
}

export function addNode(def, type, x, y) {
	const next = clone(def);
	const node = {
		id: newId('n'),
		...nodeDefaults(type),
		label: '',
		x: Math.max(8, Math.round(x)),
		y: Math.max(8, Math.round(y))
	};
	next.nodes.push(node);
	return { def: next, id: node.id };
}

export function duplicateNode(def, id) {
	const next = clone(def);
	const src = next.nodes.find((n) => n.id === id);
	if (!src) return next;
	const copy = { ...clone(src), id: newId('n'), x: src.x + 36, y: src.y + 48 };
	next.nodes.push(copy);
	return next;
}

export function updateNode(def, id, patch) {
	const next = clone(def);
	if (id === 'trigger') {
		next.trigger = { ...next.trigger, ...patch };
		return next;
	}
	const idx = next.nodes.findIndex((n) => n.id === id);
	if (idx >= 0) next.nodes[idx] = { ...next.nodes[idx], ...patch };
	return next;
}

export function removeNode(def, id) {
	const next = clone(def);
	next.nodes = next.nodes.filter((n) => n.id !== id);
	next.edges = next.edges.filter((e) => e.from !== id && e.to !== id);
	return next;
}

export function canConnect(def, from, to, branch = '') {
	if (!to || to === 'trigger') return 'Nodes can only connect to another node, not the trigger.';
	if (from === to) return 'A node cannot connect to itself.';
	if (!def.nodes.some((n) => n.id === to)) return 'Target node does not exist.';
	if (from !== 'trigger' && !def.nodes.some((n) => n.id === from)) return 'Source node does not exist.';
	const src = from === 'trigger' ? null : def.nodes.find((n) => n.id === from);
	if (src?.type === 'switch' && !branch) return 'Pick a switch branch port to connect.';
	if (src && src.type !== 'switch' && branch) return 'Only switch outputs have branches.';
	if (def.edges.some((e) => e.from === from && e.to === to && (e.branch ?? '') === (branch ?? ''))) {
		return 'That connection already exists.';
	}
	if (from !== 'trigger') {
		const adj = {};
		for (const e of def.edges) {
			if (e.from === 'trigger') continue;
			(adj[e.from] ??= []).push(e.to);
		}
		const stack = [to];
		const seen = new Set();
		while (stack.length) {
			const cur = stack.pop();
			if (cur === from) return 'That connection would create a cycle.';
			if (seen.has(cur)) continue;
			seen.add(cur);
			for (const nxt of adj[cur] ?? []) stack.push(nxt);
		}
	}
	return '';
}

export function addEdge(def, from, to, branch = '') {
	const err = canConnect(def, from, to, branch);
	if (err) return { def, error: err, id: '' };
	const next = clone(def);
	const edge = { id: newId('e'), from, to, ...(branch ? { branch } : {}) };
	next.edges.push(edge);
	return { def: next, error: '', id: edge.id };
}

export function updateEdge(def, id, patch) {
	const next = clone(def);
	const idx = next.edges.findIndex((e) => e.id === id);
	if (idx >= 0) next.edges[idx] = { ...next.edges[idx], ...patch };
	if (next.edges[idx] && !next.edges[idx].branch) delete next.edges[idx].branch;
	return next;
}

export function removeEdge(def, id) {
	const next = clone(def);
	next.edges = next.edges.filter((e) => e.id !== id);
	return next;
}

export function findNode(def, id) {
	if (id === 'trigger') {
		return { id: 'trigger', type: 'trigger', x: def.trigger?.x ?? 48, y: def.trigger?.y ?? 168, label: '' };
	}
	return def.nodes.find((n) => n.id === id) ?? null;
}

export function branchList(node) {
	if (!node || node.type !== 'switch') return [];
	const out = (node.cases ?? []).map((_, i) => ({
		value: `case:${i}`,
		label: `Case ${i + 1}`
	}));
	out.push({ value: 'default', label: 'Default' });
	return out;
}

export function graphBounds(def) {
	let maxX = 760;
	let maxY = 460;
	const consider = (n) => {
		if (!n) return;
		maxX = Math.max(maxX, n.x + NODE_W + 80);
		maxY = Math.max(maxY, n.y + nodeHeight(n) + 80);
	};
	consider({ x: def.trigger?.x ?? 48, y: def.trigger?.y ?? 168, type: 'trigger' });
	for (const n of def.nodes ?? []) consider(n);
	return { w: Math.round(maxX), h: Math.round(maxY) };
}

export const NODE_LABELS = {
	trigger: 'Trigger',
	filter: 'Filter',
	transform: 'Transform',
	deliver: 'Deliver',
	delay: 'Delay',
	switch: 'Switch'
};
