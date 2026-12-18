<script>
	import { onMount, tick } from 'svelte';
	import { wf, inv } from '$lib/api.js';
	import { CONNECTORS, WORKFLOW_NODE_TYPES } from '$lib/connector-schemas.js';
	import {
		NODE_W,
		NODE_H,
		NODE_LABELS,
		autoLayout,
		addEdge,
		addNode,
		branchList,
		duplicateNode,
		emptyDefinition,
		findNode,
		graphBounds,
		normalizeDefinition,
		outPortY,
		removeEdge,
		removeNode,
		updateEdge,
		updateNode
	} from '$lib/workflow-flow.js';
	import Icon from '$lib/components/Icon.svelte';
	import SearchSelect from '$lib/components/SearchSelect.svelte';
	import ConditionBuilder from '$lib/components/ConditionBuilder.svelte';
	import TransformEditor from '$lib/components/TransformEditor.svelte';
	import SelectMenu from '$lib/components/SelectMenu.svelte';
	import CopyButton from '$lib/components/CopyButton.svelte';

	export let data;
	const id = data.id;

	let meta = null;
	let def = emptyDefinition();
	let selected = null;
	let zoom = 1;
	let canvasScroll;
	let stageEl;

	let sources = [];
	let destinations = [];
	let versions = [];
	let executions = [];
	let errors = [];
	let msg = '';
	let msgTimer = 0;
	let err = '';
	let verInput = '';
	let testPayload = '{\n  "order_id": "ORDER-123",\n  "status": "paid",\n  "gross_amount": "150000"\n}';
	let testType = 'payment.settlement';
	let testSubject = '';
	let testOut = null;
	let testing = false;
	let saving = false;
	let runState = {};
	let flowingEdges = [];
	let runActiveEdges = [];
	let runToken = 0;
	let runningTest = false;
	let inspectorTab = 'config';
	let lastRunMs = 0;

	let dragInfo = null;
	let connecting = null;
	let panInfo = null;
	let panning = false;

	$: sourceOptions = [
		{ value: '', label: 'Any source', sublabel: 'trigger fires for every source in this environment', icon: 'bolt', color: '#a83427' },
		...sources.map((s) => ({
			value: s.public_key,
			label: s.name,
			sublabel: `${s.source_type} · ${s.endpoint_key}`,
			icon: s.source_type === 'webhook' ? 'webhook' : 'globe',
			color: '#a83427'
		}))
	];
	$: destOptions = destinations.map((d) => ({
			value: d.public_key,
			label: d.name,
			sublabel: `${CONNECTORS[d.destination_type]?.label ?? d.destination_type}${d.target_summary ? ' · ' + d.target_summary : ''}`,
			icon: d.destination_type,
			color: '#276b43'
		}));
	$: destByKey = (() => {
		const m = {};
		for (const d of destinations) {
			m[d.public_key] = d;
			m[d.id] = d;
		}
		return m;
	})();

	$: triggerPseudo = {
		id: 'trigger',
		type: 'trigger',
		x: def.trigger?.x ?? 48,
		y: def.trigger?.y ?? 168,
		source: def.trigger?.source ?? '',
		conditions: def.trigger?.conditions ?? []
	};
	$: bounds = graphBounds(def);
	$: edgesGeo = computeEdges(def, triggerPseudo);
	$: selectedNode =
		selected?.type === 'node'
			? selected.id === 'trigger'
				? triggerPseudo
				: def.nodes.find((n) => n.id === selected.id) ?? null
			: null;
	$: selectedEdge =
		selected?.type === 'edge' ? def.edges.find((e) => e.id === selected.id) ?? null : null;
	$: selectedEdgeSrc =
		selectedEdge?.from === 'trigger'
			? triggerPseudo
			: selectedEdge
				? def.nodes.find((n) => n.id === selectedEdge.from) ?? null
				: null;
	$: traceById = Object.fromEntries((testOut?.trace ?? []).map((t) => [t.id, t]));

	function flash(text) {
		msg = text;
		clearTimeout(msgTimer);
		msgTimer = setTimeout(() => {
			if (msg === text) msg = '';
		}, 2600);
	}
	async function call(fn, okMsg) {
		err = '';
		msg = '';
		try {
			const out = await fn();
			if (okMsg) flash(okMsg);
			return out;
		} catch (e) {
			err = e.message;
			return null;
		}
	}

	async function load() {
		const m = await call(() => wf.get(id), 'loaded');
		if (m) {
			meta = m;
			const raw = m.active_definition ?? m.latest_definition;
			def = raw ? normalizeDefinition(raw) : emptyDefinition();
		}
		versions = (await call(() => wf.versions(id)))?.data ?? versions;
		executions = (await call(() => wf.executions(id)))?.data ?? executions;
		if (versions.length && !verInput) verInput = String(versions[0].version);
		try {
			const [s, d] = await Promise.all([inv.listSources(), inv.listDestinations()]);
			sources = s?.data ?? [];
			destinations = d?.data ?? [];
		} catch {
			/* non-fatal: canvas still editable */
		}
	}

	onMount(async () => {
		await load();
		await tick();
		fitView();
		window.addEventListener('keydown', onWindowKey);
		return () => window.removeEventListener('keydown', onWindowKey);
	});

	function fitView() {
		if (!canvasScroll) return;
		const cw = canvasScroll.clientWidth - 28;
		const ch = canvasScroll.clientHeight - 28;
		const z = Math.min(1, cw / bounds.w, ch / bounds.h);
		zoom = Math.max(0.45, Math.round(z * 100) / 100);
		tick().then(() => {
			if (canvasScroll) {
				canvasScroll.scrollLeft = 0;
				canvasScroll.scrollTop = 0;
			}
		});
	}

	// background drag pans the canvas; a click without movement clears selection
	function startPan(e) {
		if (e.button !== 0) return;
		if (e.target.closest?.('.node') || e.target.closest?.('.port')) return;
		panInfo = { x: e.clientX, y: e.clientY, sl: canvasScroll?.scrollLeft ?? 0, st: canvasScroll?.scrollTop ?? 0, moved: false };
		panning = true;
		window.addEventListener('pointermove', onPanMove);
		window.addEventListener('pointerup', onPanUp);
	}
	function onPanMove(e) {
		if (!panInfo || !canvasScroll) return;
		const dx = e.clientX - panInfo.x;
		const dy = e.clientY - panInfo.y;
		if (Math.abs(dx) + Math.abs(dy) > 3) panInfo.moved = true;
		canvasScroll.scrollLeft = panInfo.sl - dx;
		canvasScroll.scrollTop = panInfo.st - dy;
	}
	function onPanUp() {
		if (panInfo && !panInfo.moved) {
			selected = null;
			connecting = null;
		}
		panInfo = null;
		panning = false;
		window.removeEventListener('pointermove', onPanMove);
		window.removeEventListener('pointerup', onPanUp);
	}

	function onWindowKey(e) {
		if (e.key === 'Escape') {
			if (connecting) {
				connecting = null;
				e.preventDefault();
			} else if (selected) {
				selected = null;
			}
			return;
		}
		if (e.key === 'Delete' || e.key === 'Backspace') {
			const tag = (e.target?.tagName || '').toLowerCase();
			if (tag === 'input' || tag === 'textarea' || tag === 'select' || e.target?.isContentEditable) return;
			if (selected?.type === 'edge') {
				def = removeEdge(def, selected.id);
				selected = null;
				e.preventDefault();
			} else if (selected?.type === 'node' && selected.id !== 'trigger') {
				def = removeNode(def, selected.id);
				selected = null;
				e.preventDefault();
			}
		}
	}

	function computeEdges(d, trig) {
		const out = [];
		const allEdges = d.edges ?? [];
		for (let idx = 0; idx < allEdges.length; idx++) {
			const e = allEdges[idx];
			const src = e.from === 'trigger' ? trig : d.nodes.find((n) => n.id === e.from);
			const dst = d.nodes.find((n) => n.id === e.to);
			if (!src || !dst) continue;
			const sx = src.x + NODE_W;
			const sy = e.from === 'trigger' ? src.y + NODE_H / 2 : outPortY(src, e.branch || '');
			const tx = dst.x;
			const ty = dst.y + NODE_H / 2;
			const dx = Math.max(42, Math.abs(tx - sx) * 0.45);
			const path = `M ${sx} ${sy} C ${sx + dx} ${sy}, ${tx - dx} ${ty}, ${tx} ${ty}`;
			let label = '';
			if (e.branch && src.type === 'switch') {
				const cases = src.cases ?? [];
				label = e.branch === 'default' ? 'Default' : `Case ${Number(e.branch.split(':')[1]) + 1}`;
				if (Number(e.branch.split(':')[1]) >= cases.length && e.branch !== 'default') label = 'case ?';
			}
			out.push({
				idx,
				edge: e,
				path,
				sx,
				sy,
				tx,
				ty,
				label,
				labelX: sx + 22,
				labelY: sy - 8
			});
		}
		return out;
	}

	function connectPreview() {
		if (!connecting || !stageEl) return '';
		const src = connecting.from === 'trigger' ? triggerPseudo : def.nodes.find((n) => n.id === connecting.from);
		if (!src) return '';
		const sx = src.x + NODE_W;
		const sy = connecting.from === 'trigger' ? src.y + NODE_H / 2 : outPortY(src, connecting.branch || '');
		const tx = connecting.x;
		const ty = connecting.y;
		const dx = Math.max(36, Math.abs(tx - sx) * 0.45);
		return `M ${sx} ${sy} C ${sx + dx} ${sy}, ${tx - dx} ${ty}, ${tx} ${ty}`;
	}

	function pointInStage(e) {
		if (!stageEl) return { x: 0, y: 0 };
		const r = stageEl.getBoundingClientRect();
		return { x: (e.clientX - r.left) / zoom, y: (e.clientY - r.top) / zoom };
	}

	// ---------- selection ----------
	function selectNode(nodeId) {
		if (connecting) {
			completeConnect(nodeId);
			return;
		}
		selected = { type: 'node', id: nodeId };
		if (inspectorTab === 'data' && !traceById[nodeId]) inspectorTab = 'config';
	}
	function selectEdge(edgeId) {
		if (connecting) {
			connecting = null;
			return;
		}
		selected = { type: 'edge', id: edgeId };
		inspectorTab = 'config';
	}
	function jumpToTrace(t) {
		selected = { type: 'node', id: t.id };
		inspectorTab = 'data';
	}

	// ---------- node dragging ----------
	function startNodeDrag(e, nodeId) {
		if (e.button !== 0 || connecting) return;
		e.stopPropagation();
		const n = findNode(def, nodeId);
		if (!n) return;
		dragInfo = { id: nodeId, x0: e.clientX, y0: e.clientY, baseX: n.x, baseY: n.y, moved: false };
		window.addEventListener('pointermove', onNodeDragMove);
		window.addEventListener('pointerup', onNodeDragUp);
	}
	function onNodeDragMove(e) {
		if (!dragInfo) return;
		const dx = (e.clientX - dragInfo.x0) / zoom;
		const dy = (e.clientY - dragInfo.y0) / zoom;
		if (!dragInfo.moved && Math.abs(dx) + Math.abs(dy) > 3) dragInfo.moved = true;
		if (dragInfo.moved) {
			const x = Math.max(0, Math.round(dragInfo.baseX + dx));
			const y = Math.max(0, Math.round(dragInfo.baseY + dy));
			def = updateNode(def, dragInfo.id, { x, y });
		}
	}
	function onNodeDragUp() {
		if (dragInfo && !dragInfo.moved) selectNode(dragInfo.id);
		dragInfo = null;
		window.removeEventListener('pointermove', onNodeDragMove);
		window.removeEventListener('pointerup', onNodeDragUp);
	}

	// ---------- ports / edges ----------
	function startConnect(e, from, branch = '') {
		if (e.button !== 0) return;
		e.stopPropagation();
		e.preventDefault();
		const p = pointInStage(e);
		connecting = { from, branch, x: p.x, y: p.y, x0: e.clientX, y0: e.clientY, moved: false };
		window.addEventListener('pointermove', onConnectMove);
		window.addEventListener('pointerup', onConnectUp);
	}
	function onConnectMove(e) {
		if (!connecting) return;
		if (Math.hypot(e.clientX - connecting.x0, e.clientY - connecting.y0) > 4) connecting.moved = true;
		const p = pointInStage(e);
		connecting = { ...connecting, x: p.x, y: p.y };
	}
	function onConnectUp(e) {
		window.removeEventListener('pointermove', onConnectMove);
		window.removeEventListener('pointerup', onConnectUp);
		if (!connecting) return;
		const el = document.elementFromPoint(e.clientX, e.clientY);
		const inEl = el?.closest?.('[data-input-node]');
		if (inEl) {
			completeConnect(inEl.getAttribute('data-input-node'));
			return;
		}
		const nodeEl = el?.closest?.('[data-node-id]');
		if (nodeEl) {
			const to = nodeEl.getAttribute('data-node-id');
			if (to && to !== 'trigger') completeConnect(to);
			return;
		}
		if (!connecting.moved) {
			// click-to-connect mode stays armed; next click on a node/input port completes
			return;
		}
		connecting = null;
	}
	function completeConnect(toNodeId) {
		if (!connecting) return;
		const from = connecting.from;
		const branch = connecting.branch || '';
		connecting = null;
		const res = addEdge(def, from, toNodeId, branch);
		if (res.error) {
			err = res.error;
			flash('');
			return;
		}
		err = '';
		def = res.def;
		selected = { type: 'edge', id: res.id };
	}
	function onInputPortDown(e, nodeId) {
		if (connecting) {
			e.stopPropagation();
			e.preventDefault();
			completeConnect(nodeId);
		}
	}

	// ---------- palette / drop ----------
	function onPaletteDragStart(e, type) {
		e.dataTransfer.setData('application/x-pf-node', type);
		e.dataTransfer.setData('text/plain', type);
		e.dataTransfer.effectAllowed = 'copy';
	}
	function onCanvasDrop(e) {
		e.preventDefault();
		const type = e.dataTransfer.getData('application/x-pf-node') || e.dataTransfer.getData('text/plain');
		if (!WORKFLOW_NODE_TYPES.some((t) => t.type === type)) return;
		const p = pointInStage(e);
		addNodeAt(type, p.x - NODE_W / 2, p.y - 22);
	}
	function addNodeAt(type, x, y) {
		const res = addNode(def, type, x, y);
		def = res.def;
		selected = { type: 'node', id: res.id };
		err = '';
	}
	function quickAdd(type) {
		const maxY = def.nodes.reduce((m, n) => Math.max(m, n.y), 60);
		const baseX = def.nodes.length ? Math.min(...def.nodes.map((n) => n.x)) : 344;
		addNodeAt(type, baseX + 36, maxY + 100);
	}

	// ---------- inspector updates ----------
	function patchNode(patch) {
		if (!selectedNode) return;
		def = updateNode(def, selectedNode.id, patch);
	}
	function patchTrigger(patch) {
		def = updateNode(def, 'trigger', patch);
	}
	function triggerConditions(c) {
		def = updateNode(def, 'trigger', { conditions: c });
	}
	function nodeConditions(c) {
		patchNode({ conditions: c });
	}
	function nodeOps(o) {
		patchNode({ ops: o });
	}
	function switchCases(node) {
		return node.cases ?? [];
	}
	function setCaseWhen(node, ci, when) {
		const cases = (node.cases ?? []).map((c, i) => (i === ci ? { when } : { ...c }));
		patchNode({ cases });
	}
	function addCase(node) {
		patchNode({ cases: [...(node.cases ?? []), { when: [{ field: '', operator: 'equals', value: '' }] }] });
	}
	function removeCase(node, ci) {
		patchNode({ cases: (node.cases ?? []).filter((_, i) => i !== ci) });
	}
	function delayUnit(ms) {
		if (!ms) return 's';
		if (ms % 3600000 === 0) return 'h';
		if (ms % 60000 === 0) return 'm';
		if (ms % 1000 === 0) return 's';
		return 'ms';
	}
	function delayValue(ms) {
		const f = { ms: 1, s: 1000, m: 60000, h: 3600000 }[delayUnit(ms)];
		return Math.round((ms || 0) / f);
	}
	function setDelay(node, value, unit) {
		const f = { ms: 1, s: 1000, m: 60000, h: 3600000 }[unit] ?? 1000;
		patchNode({ duration_ms: Math.max(1, Math.round(Number(value || 0) * f)) });
	}
	function nodeSummary(n) {
		if (!n) return '';
		switch (n.type) {
			case 'filter':
				return `${n.conditions?.length ?? 0} condition${(n.conditions?.length ?? 0) === 1 ? '' : 's'}`;
			case 'transform':
				return `${n.ops?.length ?? 0} op${(n.ops?.length ?? 0) === 1 ? '' : 's'}`;
			case 'deliver': {
				const d = destByKey[n.destination];
				return d ? `→ ${d.name}` : n.destination ? `→ ${n.destination}` : 'pick a destination';
			}
			case 'delay':
				return formatMs(n.duration_ms ?? 0);
			case 'switch':
				return `${n.cases?.length ?? 0} case${(n.cases?.length ?? 0) === 1 ? '' : 's'}`;
			default:
				return NODE_LABELS[n.type] ?? n.type;
		}
	}
	function formatMs(ms) {
		if (ms >= 3600000 && ms % 3600000 === 0) return `${ms / 3600000}h`;
		if (ms >= 60000 && ms % 60000 === 0) return `${ms / 60000}m`;
		if (ms >= 1000 && ms % 1000 === 0) return `${ms / 1000}s`;
		return `${ms}ms`;
	}
	function branchName(branch) {
		if (!branch) return '';
		return branch === 'default' ? 'Default' : `Case ${Number(branch.split(':')[1]) + 1}`;
	}

	// ---------- actions ----------
	async function validate() {
		const out = await call(() => wf.validate(id, def), 'validated');
		errors = out?.errors ?? [];
		if (out?.valid) flash('definition is valid');
	}
	async function save() {
		saving = true;
		const out = await call(() => wf.draft(id, def), 'draft saved');
		saving = false;
		if (out) {
			verInput = String(out.version);
			versions = (await wf.versions(id))?.data ?? versions;
		}
	}
	async function publish() {
		const v = Number(verInput);
		if (!v) {
			err = 'save a draft first, then publish that version';
			return;
		}
		const out = await call(() => wf.publish(id, v), 'published');
		if (out) {
			meta = await wf.get(id);
			versions = (await wf.versions(id))?.data ?? versions;
		}
	}
	async function rollback() {
		const v = Number(verInput);
		if (!v) {
			err = 'choose a published version first';
			return;
		}
		const out = await call(() => wf.rollback(id, v), 'rolled back');
		if (out) {
			meta = await wf.get(id);
			versions = (await wf.versions(id))?.data ?? versions;
			const raw = meta.active_definition ?? meta.latest_definition;
			if (raw) def = normalizeDefinition(raw);
		}
	}
	function sleep(ms) {
		return new Promise((r) => setTimeout(r, ms));
	}
	function cancelTestRun() {
		runToken += 1;
		runningTest = false;
		flowingEdges = [];
	}
	async function testRun() {
		err = '';
		let payload;
		try {
			payload = JSON.parse(testPayload || '{}');
		} catch (e) {
			err = 'sample payload must be valid JSON';
			return;
		}
		cancelTestRun();
		const my = runToken;
		testing = true;
		testOut = null;
		runState = {};
		runActiveEdges = [];
		lastRunMs = 0;
		const out = await call(() => wf.test(id, payload, testType, testSubject, def));
		testing = false;
		if (my !== runToken) return;
		if (out) {
			testOut = out;
			await animateTrace(out, my);
			if (my === runToken) flash('live test complete');
		}
	}
	async function animateTrace(out, my) {
		const trace = out.trace ?? [];
		const active = new Set(out.active_edges ?? []);
		runActiveEdges = [...active];
		runState = {};
		flowingEdges = [];
		runningTest = true;
		inspectorTab = 'config';
		const t0 = performance.now();
		for (const step of trace) {
			if (my !== runToken) return;
			if (step.status === 'skipped') continue;
			const incoming = def.edges
				.map((e, idx) => ({ e, idx }))
				.filter((x) => x.e.to === step.id && active.has(x.idx))
				.map((x) => x.idx);
			if (incoming.length) {
				flowingEdges = incoming;
				await sleep(400);
				if (my !== runToken) return;
			}
			runState = { ...runState, [step.id]: 'running' };
			await sleep(step.id === 'trigger' ? 240 : 320);
			if (my !== runToken) return;
			runState = { ...runState, [step.id]: step.status };
			flowingEdges = [];
			await sleep(step.status === 'filtered' || step.id === 'trigger' ? 150 : 280);
		}
		if (my !== runToken) return;
		const skipped = {};
		for (const step of trace) if (step.status === 'skipped') skipped[step.id] = 'skipped';
		runState = { ...runState, ...skipped };
		flowingEdges = [];
		runningTest = false;
		lastRunMs = Math.round(performance.now() - t0);
	}
	function traceLabel(t) {
		if (!t) return '';
		if (t.id === 'trigger') return 'Trigger';
		if (t.label) return t.label;
		const n = def.nodes.find((x) => x.id === t.id);
		if (!n) return NODE_LABELS[t.type] ?? t.type;
		if (n.type === 'deliver') {
			const d = destByKey[n.destination];
			return d ? d.name : NODE_LABELS.deliver;
		}
		return nodeSummary(n) || NODE_LABELS[n.type];
	}
	function peekTrace(obj) {
		if (!obj || typeof obj !== 'object') return '';
		const keys = Object.keys(obj).slice(0, 3);
		return keys
			.map((k) => `${k}=${typeof obj[k] === 'object' ? JSON.stringify(obj[k]) : String(obj[k])}`)
			.join(' · ')
			.slice(0, 46);
	}
	function statusClass(status) {
		return status === 'ok' || status === 'running' || status === 'filtered' || status === 'failed' || status === 'skipped'
			? status
			: 'idle';
	}
	function destLabel(ref) {
		const d = destByKey[ref];
		return d ? d.name : ref;
	}
	function selectVersion(e) {
		verInput = e.currentTarget.value;
	}
</script>

<svelte:window on:keydown={onWindowKey} />

<div class="page-head">
	<div>
		<h1>Workflow builder</h1>
		<p class="lead">
			{#if meta}{meta.name} · {meta.status} · active v{meta.active_version ?? '—'}{:else}Load a workflow to edit its canvas.{/if}
		</p>
	</div>
	<div class="head-actions">
		<button class="ghost small" on:click={load}><Icon name="overview" size={12} /> Reload</button>
		<button class="ghost small" on:click={() => { def = autoLayout(def); selected = null; flash('layout tidied'); }}>
			<Icon name="workflow" size={12} /> Auto layout
		</button>
		<button on:click={validate}>Validate</button>
		<button class="primary" on:click={save} disabled={saving}><Icon name="save" size={13} /> {saving ? 'Saving…' : 'Save draft'}</button>
	</div>
</div>

{#if err}<p class="status-bad">{err}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}
{#if errors.length}
	<div class="panel errors-panel">
		<strong>Validation issues</strong>
		<ul>{#each errors as e}<li class="status-bad">{e}</li>{/each}</ul>
	</div>
{/if}

<div class="builder">
	<div class="canvas-col">
		<div class="panel canvas-panel">
			<div class="canvas-head">
				<div class="palette" aria-label="Add node">
					<span class="palette-label">Drag onto canvas or click to add</span>
					{#each WORKFLOW_NODE_TYPES as t}
						<button
							type="button"
							class="palette-btn"
							draggable="true"
							on:dragstart={(e) => onPaletteDragStart(e, t.type)}
							on:click={() => quickAdd(t.type)}
							title={t.hint}
						>
							<Icon name={t.type} size={14} />
							<span>{t.label}</span>
						</button>
					{/each}
				</div>
				<div class="zoom">
					<button type="button" class="ghost small" on:click={() => (zoom = Math.max(0.4, +(zoom - 0.1).toFixed(2)))} aria-label="Zoom out">−</button>
					<span class="zoom-n">{Math.round(zoom * 100)}%</span>
					<button type="button" class="ghost small" on:click={() => (zoom = Math.min(1.5, +(zoom + 0.1).toFixed(2)))} aria-label="Zoom in">+</button>
					<button type="button" class="ghost small" on:click={fitView}>Fit</button>
					<button type="button" class="ghost small" on:click={() => (zoom = 1)}>100%</button>
				</div>
			</div>

			<div class="live-bar">
				<span class="live-title"><Icon name="play" size={12} /> Live test</span>
				<div class="live-field">
					<label for="wf-type">Event type</label>
					<input id="wf-type" type="text" bind:value={testType} />
				</div>
				<div class="live-field">
					<label for="wf-subject">Subject</label>
					<input id="wf-subject" type="text" placeholder="optional" bind:value={testSubject} />
				</div>
				<details class="payload-pop">
					<summary><Icon name="workflow" size={12} /> Payload</summary>
					<div class="payload-pop-body">
						<label for="wf-payload">Sample payload (JSON)</label>
						<textarea id="wf-payload" rows="9" bind:value={testPayload}></textarea>
						<p class="hint">Fields like <code>data.status</code> on nodes resolve against this payload (<code>status</code> at its root is <code>data.status</code>).</p>
					</div>
				</details>
				<button class="primary live-run" on:click={testRun} disabled={testing || runningTest}>
					<Icon name="play" size={13} /> {testing || runningTest ? 'Testing…' : 'Run live test'}
				</button>
				{#if runningTest}<span class="live-running">animating data flow…</span>{/if}
			</div>

			<div
				class="canvas-scroll"
				class:connecting
				class:panning
				bind:this={canvasScroll}
				on:dragover={(e) => e.preventDefault()}
				on:drop={onCanvasDrop}
				on:pointerdown={startPan}
				role="application"
				aria-label="Workflow canvas — drag nodes, drag from output ports to input ports to connect"
			>
				<div class="stage-sizer" style={`width:${bounds.w * zoom}px;height:${bounds.h * zoom}px;`}>
					<div
						class="stage"
						bind:this={stageEl}
						style={`width:${bounds.w}px;height:${bounds.h}px;transform:scale(${zoom});`}
					>
						<svg class="edges" width={bounds.w} height={bounds.h} aria-hidden="true">
							<defs>
								<marker id="pf-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
									<path d="M 0 1 L 10 5 L 0 9 z" fill="var(--ink)" />
								</marker>
								<marker id="pf-arrow-sel" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
									<path d="M 0 1 L 10 5 L 0 9 z" fill="var(--red-bright)" />
								</marker>
								<marker id="pf-arrow-active" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
									<path d="M 0 1 L 10 5 L 0 9 z" fill="var(--blue)" />
								</marker>
							</defs>
							{#each edgesGeo as g (g.edge.id)}
								{@const edgeOn = runActiveEdges.includes(g.idx)}
								{@const edgeFlow = flowingEdges.includes(g.idx)}
								<g class="edge-group" class:sel={selectedEdge?.id === g.edge.id} class:active={edgeOn} class:flowing={edgeFlow}>
									<path class="edge-hit" d={g.path} on:click={(e) => { e.stopPropagation(); selectEdge(g.edge.id); }} />
									<path
										class="edge-line"
										d={g.path}
										marker-end={selectedEdge?.id === g.edge.id
											? 'url(#pf-arrow-sel)'
											: edgeOn
												? 'url(#pf-arrow-active)'
												: 'url(#pf-arrow)'}
									/>
									{#if edgeFlow}
										<circle class="edge-spark" r="4.5">
											<animateMotion dur="0.38s" path={g.path} fill="freeze" repeatCount="1" />
										</circle>
									{/if}
									{#if g.label}
										<text class="edge-label" x={g.labelX} y={g.labelY}>{g.label}</text>
									{/if}
								</g>
							{/each}
							{#if connecting}
								<path class="edge-line connecting-line" d={connectPreview()} />
							{/if}
						</svg>

						<!-- Trigger node -->
						<div
							class={`node node-trigger run-${statusClass(runState.trigger)}`}
							data-node-id="trigger"
							class:selected={selected?.type === 'node' && selected.id === 'trigger'}
							style={`left:${triggerPseudo.x}px;top:${triggerPseudo.y}px;width:${NODE_W}px;`}
							on:click={() => selectNode('trigger')}
						>
							<div class="node-head" on:pointerdown={(e) => startNodeDrag(e, 'trigger')}>
								<Icon name="trigger" size={15} />
								<div class="node-title">
									<span class="node-kind">Trigger</span>
									<strong>{sourceOptions.find((o) => o.value === triggerPseudo.source)?.label ?? 'Any source'}</strong>
								</div>
								{#if runState.trigger}
									<span class="run-badge {statusClass(runState.trigger)}">{runState.trigger === 'running' ? '…' : runState.trigger}</span>
								{/if}
								<span class="node-pill">{triggerPseudo.conditions.length} cond</span>
							</div>
							<div class="node-sub">
								{triggerPseudo.conditions.length ? triggerPseudo.conditions.map((c) => `${c.field} ${c.operator}`).join(' · ') : 'matches every event'}
							</div>
							{#if runState.trigger && traceById.trigger}
								<div class="node-peek">
									{runState.trigger === 'running'
										? 'receiving event…'
										: runState.trigger === 'filtered'
											? 'trigger filtered'
											: peekTrace(traceById.trigger.input)}
								</div>
							{/if}
							<button type="button" class="port out" title="Drag to connect" aria-label="Trigger output" on:pointerdown={(e) => startConnect(e, 'trigger')} on:click|stopPropagation on:pointerup={(e) => e.stopPropagation()}></button>
						</div>

						{#each def.nodes as n (n.id)}
							<div
								class={`node node-${n.type} run-${statusClass(runState[n.id])}`}
								data-node-id={n.id}
								class:selected={selected?.type === 'node' && selected.id === n.id}
								style={`left:${n.x}px;top:${n.y}px;width:${NODE_W}px;`}
								on:click={() => selectNode(n.id)}
							>
								{#if connecting}
									<button type="button" class="port in" data-input-node={n.id} aria-label="Connect to node" on:pointerdown={(e) => onInputPortDown(e, n.id)} on:click|stopPropagation={() => completeConnect(n.id)}></button>
								{:else}
									<button type="button" class="port in" data-input-node={n.id} aria-label="Input" on:pointerdown={(e) => onInputPortDown(e, n.id)} on:click|stopPropagation={() => selectNode(n.id)}></button>
								{/if}
								<div class="node-head" on:pointerdown={(e) => startNodeDrag(e, n.id)}>
									<Icon name={n.type} size={15} />
									<div class="node-title">
										<span class="node-kind">{NODE_LABELS[n.type]}</span>
										<strong>{n.label || nodeSummary(n)}</strong>
									</div>
									{#if runState[n.id]}
										<span class="run-badge {statusClass(runState[n.id])}">{runState[n.id] === 'running' ? '…' : runState[n.id]}</span>
									{/if}
								</div>
								{#if n.type !== 'switch'}
									<div class="node-sub">{n.type === 'filter' || n.type === 'transform' || n.type === 'deliver' || n.type === 'delay' ? nodeSummary(n) : ''}</div>
									<button type="button" class="port out" title="Drag to connect" aria-label="Output" on:pointerdown={(e) => startConnect(e, n.id)} on:click|stopPropagation on:pointerup={(e) => e.stopPropagation()}></button>
								{:else}
									<div class="switch-rows">
										{#each branchList(n) as b}
											<div class="branch-row">
												<span>{b.label}</span>
												<button type="button" class="port branch" title={`Connect ${b.label}`} aria-label={b.label} on:pointerdown={(e) => startConnect(e, n.id, b.value)} on:click|stopPropagation on:pointerup={(e) => e.stopPropagation()}></button>
											</div>
										{/each}
									</div>
								{/if}
								{#if runState[n.id]}
									<div class="node-peek">
										{runState[n.id] === 'running'
											? 'processing…'
											: runState[n.id] === 'skipped'
												? 'not reached on this run'
												: runState[n.id] === 'filtered'
													? 'filtered — branch stopped'
													: runState[n.id] === 'failed'
														? 'failed — see data'
														: peekTrace(traceById[n.id]?.output ?? traceById[n.id]?.input)}
									</div>
								{/if}
							</div>
						{/each}
					</div>
				</div>
			</div>
			<div class="canvas-foot">
				<span>Drag a node header to move · drag from the right port to a left port to connect · click an edge to edit or delete · Delete removes selection</span>
				{#if connecting}<button class="ghost small" on:click={() => (connecting = null)}>Cancel connection (Esc)</button>{/if}
			</div>
		</div>

		{#if testOut}
			<div class="panel test-panel" class:running={runningTest}>
				<div class="test-head">
					<div>
						<strong>Live test result</strong>
						<span class="hint" style="margin: 0">Per-step trace from the last run. Click a step to inspect its data in the inspector.</span>
					</div>
					<div class="toolbar">
						<span class="lamp {testOut.matched ? 'green' : 'amber'}">{testOut.matched ? 'trigger matched' : 'trigger filtered'}</span>
						{#if testOut.version}<span class="pill">v{testOut.version}</span>{/if}
						{#if lastRunMs}<span class="pill">run {lastRunMs} ms</span>{/if}
					</div>
				</div>
				{#if testOut.error}<p class="status-bad">{testOut.error}</p>{/if}
				{#if testOut.trace?.length}
					<div class="trace-strip">
						{#each testOut.trace as t (t.id)}
							<button
								type="button"
								class="trace-step {statusClass(runState[t.id])}"
								class:active={runState[t.id] === 'running' || flowingEdges.length > 0}
								on:click={() => jumpToTrace(t)}
								title={t.detail || ''}
							>
								<span class="ts-icon"><Icon name={t.id === 'trigger' ? 'trigger' : t.type} size={13} /></span>
								<span class="ts-text">
									<strong>{traceLabel(t)}</strong>
									<em>{runState[t.id] ?? t.status}</em>
								</span>
							</button>
						{/each}
					</div>
				{/if}
				{#if testOut.would_deliver?.length}
					<div class="would">
						<span class="muted">Would deliver to:</span>
						{#each testOut.would_deliver as ref}
							<span class="would-item"><Icon name={destByKey[ref]?.destination_type ?? 'deliver'} size={13} /> {destLabel(ref)}</span>
						{/each}
					</div>
				{/if}
				{#if testOut.preview}
					<details class="final-preview" open>
						<summary>Final output data</summary>
						<pre class="preview">{JSON.stringify(testOut.preview, null, 2)}</pre>
					</details>
				{/if}
			</div>
		{/if}
	</div>

	<aside class="inspector-col">
		<div class="panel inspector">
			{#if selectedEdge}
				<div class="insp-head">
					<div class="insp-title">
						<Icon name="link" size={17} badge />
						<div>
							<strong>Connection</strong>
							<span class="muted">{selectedEdgeSrc?.type ? NODE_LABELS[selectedEdgeSrc.type] : 'Trigger'} → {NODE_LABELS[def.nodes.find((n) => n.id === selectedEdge.to)?.type] ?? 'node'}</span>
						</div>
					</div>
					<button class="danger small" on:click={() => { def = removeEdge(def, selectedEdge.id); selected = null; }}><Icon name="trash" size={12} /> Delete</button>
				</div>
				{#if selectedEdgeSrc?.type === 'switch'}
					<div class="field">
						<label for="edge-branch">Switch branch</label>
						<SelectMenu
							id="edge-branch"
							value={selectedEdge.branch ?? 'default'}
							options={branchList(selectedEdgeSrc).map((b) => ({ value: b.value, label: b.label }))}
							onchange={(v) => (def = updateEdge(def, selectedEdge.id, { branch: v }))}
						/>
					</div>
				{/if}
				<p class="hint">This edge carries the event from the source node to the target node. Multiple edges out of one node fan out to parallel branches; multiple edges into one node merge the flow.</p>
			{:else if selectedNode}
				<div class="insp-head">
					<div class="insp-title">
						<Icon name={selectedNode.type === 'trigger' ? 'trigger' : selectedNode.type} size={17} badge />
						<div>
							<strong>{NODE_LABELS[selectedNode.type] ?? selectedNode.type}</strong>
							<span class="muted">{inspectorTab === 'data' ? 'Data from last test' : 'Node configuration'}</span>
						</div>
					</div>
					{#if selectedNode.id !== 'trigger'}
						<div class="toolbar">
							<button class="ghost small" title="Duplicate node" on:click={() => { def = duplicateNode(def, selectedNode.id); }}>Duplicate</button>
							<button class="danger small" title="Delete node" on:click={() => { def = removeNode(def, selectedNode.id); selected = null; }}><Icon name="trash" size={12} /></button>
						</div>
					{/if}
				</div>

				{#if traceById[selectedNode.id]}
					<div class="insp-tabs" role="tablist">
						<button type="button" role="tab" aria-selected={inspectorTab === 'config'} class:on={inspectorTab === 'config'} on:click={() => (inspectorTab = 'config')}>
							Config
						</button>
						<button type="button" role="tab" aria-selected={inspectorTab === 'data'} class:on={inspectorTab === 'data'} on:click={() => (inspectorTab = 'data')}>
							Data <span class="tab-dot {traceById[selectedNode.id].status}"></span>
						</button>
					</div>
				{/if}

				{#if inspectorTab === 'data' && traceById[selectedNode.id]}
					{@const tr = traceById[selectedNode.id]}
					<div class="data-panel">
						<div class="data-head">
							<span class="lamp {tr.status === 'ok' ? 'green' : tr.status === 'filtered' ? 'amber' : tr.status === 'failed' ? 'red' : 'grey'}">{tr.status}</span>
							{#if tr.detail}<span class="data-detail">{tr.detail}</span>{/if}
						</div>
						{#if tr.deliveries?.length}
							<div class="data-dels">
								<span class="muted">Deliveries</span>
								{#each tr.deliveries as d}
									<span class="pill green"><Icon name={destByKey[d]?.destination_type ?? 'deliver'} size={12} /> {destLabel(d)}</span>
								{/each}
							</div>
						{/if}
						{#if tr.input}
							<div class="data-block">
								<div class="db-head">
									<span>Input data</span>
									<CopyButton text={JSON.stringify(tr.input, null, 2)} label="Copy" small />
								</div>
								<pre class="data-json">{JSON.stringify(tr.input, null, 2)}</pre>
							</div>
						{/if}
						{#if tr.output}
							<div class="data-block">
								<div class="db-head">
									<span>{tr.type === 'transform' ? 'Output after transform' : 'Output data'}</span>
									<CopyButton text={JSON.stringify(tr.output, null, 2)} label="Copy" small />
								</div>
								<pre class="data-json">{JSON.stringify(tr.output, null, 2)}</pre>
							</div>
						{/if}
						{#if !tr.input && !tr.output}
							<p class="hint">No data reached this node in the last test run.</p>
						{/if}
					</div>
				{:else if selectedNode.type === 'trigger'}
					<div class="field">
						<label for="trig-source">Which source triggers this workflow?</label>
						<SearchSelect
							id="trig-source"
							value={triggerPseudo.source}
							options={sourceOptions}
							placeholder="Pick a source or any source…"
							searchPlaceholder="Search sources…"
							onchange={(v) => patchTrigger({ source: v })}
						/>
					</div>
					<div class="field">
						<label>Trigger conditions</label>
						<p class="hint" style="margin-top: 0">All conditions must match. Fields: <code>event_type</code>, <code>subject</code>, <code>source</code>, or payload paths like <code>data.status</code>.</p>
						<ConditionBuilder compact conditions={triggerPseudo.conditions} onchange={triggerConditions} />
					</div>
				{:else if selectedNode.type === 'filter'}
					<div class="field">
						<label for="node-label">Label (optional)</label>
						<input id="node-label" type="text" placeholder="Only paid invoices" value={selectedNode.label ?? ''} on:input={(e) => patchNode({ label: e.currentTarget.value })} />
					</div>
					<div class="field">
						<label>Keep events where…</label>
						<ConditionBuilder compact conditions={selectedNode.conditions ?? []} onchange={nodeConditions} />
					</div>
					<p class="hint">If the condition fails, this branch stops — sibling branches from the same node keep running.</p>
				{:else if selectedNode.type === 'transform'}
					<div class="field">
						<label for="node-label">Label (optional)</label>
						<input id="node-label" type="text" placeholder="Shape ledger payload" value={selectedNode.label ?? ''} on:input={(e) => patchNode({ label: e.currentTarget.value })} />
					</div>
					<TransformEditor ops={selectedNode.ops ?? []} onchange={nodeOps} />
				{:else if selectedNode.type === 'deliver'}
					<div class="field">
						<label for="node-label">Label (optional)</label>
						<input id="node-label" type="text" placeholder="Deliver to ledger" value={selectedNode.label ?? ''} on:input={(e) => patchNode({ label: e.currentTarget.value })} />
					</div>
					<div class="field">
						<label for="node-dest">Destination</label>
						{#if destOptions.length}
							<SearchSelect
								id="node-dest"
								value={selectedNode.destination ?? ''}
								options={destOptions}
								placeholder="Choose a destination…"
								searchPlaceholder="Search destinations…"
								onchange={(v) => patchNode({ destination: v })}
							/>
						{:else}
							<div class="inline-empty">No destinations yet. <a href="/destinations">Add one</a> first.</div>
						{/if}
					</div>
					<p class="hint">Delivers the current working payload (after any upstream transforms) to this destination. Add another Deliver node or fan out from an upstream node to deliver to more targets.</p>
				{:else if selectedNode.type === 'delay'}
					<div class="field">
						<label for="node-label">Label (optional)</label>
						<input id="node-label" type="text" placeholder="Wait before retry" value={selectedNode.label ?? ''} on:input={(e) => patchNode({ label: e.currentTarget.value })} />
					</div>
					<div class="form-row">
						<div class="field">
							<label for="delay-val">Wait</label>
							<input id="delay-val" type="number" min="1" value={delayValue(selectedNode.duration_ms)} on:change={(e) => setDelay(selectedNode, e.currentTarget.value, delayUnit(selectedNode.duration_ms))} />
						</div>
						<div class="field" style="flex: 0 1 140px">
							<label for="delay-unit">Unit</label>
							<SelectMenu
								id="delay-unit"
								value={delayUnit(selectedNode.duration_ms)}
								options={[
									{ value: 's', label: 'seconds' },
									{ value: 'm', label: 'minutes' },
									{ value: 'h', label: 'hours' }
								]}
								onchange={(v) => setDelay(selectedNode, delayValue(selectedNode.duration_ms), v)}
							/>
						</div>
					</div>
					<p class="hint">Suspends the execution and resumes automatically (max 7 days).</p>
				{:else if selectedNode.type === 'switch'}
					<div class="field">
						<label for="node-label">Label (optional)</label>
						<input id="node-label" type="text" placeholder="Route by status" value={selectedNode.label ?? ''} on:input={(e) => patchNode({ label: e.currentTarget.value })} />
					</div>
					<div class="cases">
						{#each switchCases(selectedNode) as c, ci}
							<div class="case-card">
								<div class="case-head">
									<span>Case {ci + 1}</span>
									<button class="ghost small" on:click={() => removeCase(selectedNode, ci)} disabled={(selectedNode.cases?.length ?? 0) <= 1} aria-label="Remove case"><Icon name="close" size={11} /></button>
								</div>
								<ConditionBuilder compact conditions={c.when ?? []} onchange={(w) => setCaseWhen(selectedNode, ci, w)} addLabel="Add case condition" />
							</div>
						{/each}
						<button type="button" class="add-dash" on:click={() => addCase(selectedNode)}><Icon name="plus" size={12} /> Add case</button>
					</div>
					<p class="hint" style="margin-top: 10px">First matching case wins; otherwise the Default branch runs. Connect each branch from its labeled port on the canvas. Every case needs at least one condition.</p>
				{/if}
			{:else}
				<div class="insp-empty">
					<Icon name="workflow" size={24} badge />
					<strong>Nothing selected</strong>
					<p class="hint">Click a node or connection to configure it. Drag nodes to arrange the flow; drag from a right-hand port onto another node to connect — one node can feed many nodes, and many nodes can merge into one.</p>
					<dl class="kv-list" style="margin-top: 10px">
						<dt>Nodes</dt><dd>{def.nodes.length}</dd>
						<dt>Edges</dt><dd>{def.edges.length}</dd>
						<dt>Hint</dt><dd><kbd>Esc</kbd> cancel / deselect · <kbd>Delete</kbd> remove selection</dd>
					</dl>
				</div>
			{/if}
		</div>

		<div class="panel">
			<strong>Publish & versions</strong>
			<div class="form-row">
				<div class="field">
					<label for="ver-input">Version</label>
					<SelectMenu
						id="ver-input"
						value={verInput}
						options={versions.length
							? versions.map((v) => ({ value: String(v.version), label: `v${v.version} · ${v.published_at ? 'published' : 'draft'}` }))
							: [{ value: '', label: 'save a draft first' }]}
						onchange={(v) => (verInput = v)}
					/>
				</div>
				<div class="field" style="flex: 0 1 auto; display: flex; align-items: flex-end; gap: 6px">
					<button class="primary" on:click={publish}><Icon name="play" size={12} /> Publish</button>
					<button on:click={rollback}>Rollback</button>
				</div>
			</div>
			{#if versions.length}
				<table style="margin-top: 8px">
					<thead><tr><th>v</th><th>State</th><th>Created</th></tr></thead>
					<tbody>
						{#each versions as v}
							<tr>
								<td class="mono">v{v.version}</td>
								<td><span class="lamp {v.published_at ? 'green' : 'amber'}">{v.published_at ? 'published' : 'draft'}</span></td>
								<td class="when">{new Date(v.created_at).toLocaleString()}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</div>

		{#if executions.length}
			<div class="panel">
				<strong>Executions</strong>
				<table>
					<thead><tr><th>Execution</th><th>Status</th><th>Started</th></tr></thead>
					<tbody>
						{#each executions as x}
							<tr>
								<td class="mono">{x.id.slice(0, 8)}</td>
								<td><span class="lamp {x.status === 'succeeded' ? 'green' : x.status === 'failed' ? 'red' : x.status === 'suspended' ? 'amber' : 'grey'}">{x.status}</span></td>
								<td class="when">{new Date(x.started_at).toLocaleString()}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</aside>
</div>

<style>
	.builder {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 330px;
		gap: 18px;
		align-items: start;
	}
	.canvas-col {
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	.canvas-panel {
		margin: 0;
		padding: 12px;
	}
	.canvas-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 10px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.palette {
		display: flex;
		gap: 6px;
		flex-wrap: wrap;
		align-items: center;
	}
	.palette-label {
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
		margin-right: 4px;
	}
	.palette-btn {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 6px 9px;
		font-family: var(--font-display);
		font-size: 11.5px;
		font-weight: 600;
		letter-spacing: 0.04em;
		border: 1.5px solid var(--line-strong);
		background: var(--field);
		color: var(--ink);
		border-radius: var(--radius);
		cursor: grab;
		transition: transform 0.12s, border-color 0.12s, background 0.12s;
	}
	.palette-btn:hover {
		border-color: var(--ink);
		background: var(--paper-2);
		transform: translateY(-1px);
	}
	.palette-btn:active {
		cursor: grabbing;
	}
	.zoom {
		display: flex;
		align-items: center;
		gap: 4px;
	}
	.zoom-n {
		font-family: var(--font-mono);
		font-size: 10.5px;
		color: var(--muted);
		min-width: 34px;
		text-align: center;
	}
	.canvas-scroll {
		position: relative;
		overflow: auto;
		height: 560px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background-color: var(--field);
		background-image: radial-gradient(circle, var(--line) 1px, transparent 1px);
		background-size: 18px 18px;
		cursor: grab;
	}
	.canvas-scroll.panning {
		cursor: grabbing;
		user-select: none;
	}
	.canvas-scroll.connecting {
		cursor: crosshair;
	}
	.stage-sizer {
		position: relative;
	}
	.stage {
		position: absolute;
		left: 0;
		top: 0;
		transform-origin: 0 0;
	}
	.edges {
		position: absolute;
		left: 0;
		top: 0;
		overflow: visible;
		pointer-events: none;
	}
	.edge-hit {
		stroke: transparent;
		stroke-width: 18;
		fill: none;
		pointer-events: stroke;
		cursor: pointer;
	}
	.edge-line {
		stroke: var(--ink);
		stroke-width: 2;
		fill: none;
		pointer-events: none;
	}
	.edge-group.sel .edge-line {
		stroke: var(--red-bright);
		stroke-width: 2.5;
	}
	.connecting-line {
		stroke: var(--red-bright);
		stroke-dasharray: 5 4;
	}
	.edge-label {
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		fill: var(--muted);
		pointer-events: none;
	}
	.node {
		position: absolute;
		background: var(--paper-1);
		border: 1.5px solid var(--line-strong);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-plate);
		padding: 0 0 8px;
		cursor: pointer;
		user-select: none;
		transition: border-color 0.14s, box-shadow 0.14s;
	}
	.node:hover {
		border-color: var(--ink);
	}
	.node.selected {
		border-color: var(--red-bright);
		box-shadow: 0 0 0 2px var(--red-dim), var(--shadow-plate);
	}
	.node-trigger {
		border-left: 3px solid var(--red-bright);
	}
	.node-filter {
		border-top: 3px solid var(--amber);
	}
	.node-transform {
		border-top: 3px solid var(--blue);
	}
	.node-deliver {
		border-top: 3px solid var(--green);
	}
	.node-delay {
		border-top: 3px solid var(--grey);
	}
	.node-switch {
		border-top: 3px solid var(--blue);
	}
	.node-head {
		display: flex;
		align-items: center;
		gap: 8px;
		height: 44px;
		padding: 0 10px;
		cursor: grab;
	}
	.node-head:active {
		cursor: grabbing;
	}
	.node-title {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 0;
		line-height: 1.15;
	}
	.node-kind {
		font-family: var(--font-type);
		font-size: 9px;
		font-weight: 700;
		letter-spacing: 0.1em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.node-title strong {
		font-family: var(--font-display);
		font-size: 13.5px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.node-pill {
		font-family: var(--font-mono);
		font-size: 9.5px;
		padding: 2px 5px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		color: var(--muted);
		background: var(--paper-2);
		white-space: nowrap;
	}
	.node-sub {
		padding: 0 10px;
		font-family: var(--font-mono);
		font-size: 10px;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		min-height: 14px;
	}
	.port {
		position: absolute;
		width: 13px;
		height: 13px;
		padding: 0;
		border-radius: 50%;
		border: 2px solid var(--ink);
		background: var(--paper-1);
		z-index: 3;
		cursor: crosshair;
		transition: transform 0.12s, background 0.12s, border-color 0.12s;
	}
	.port:hover {
		transform: scale(1.25);
		background: var(--red-bright);
		border-color: var(--red-bright);
	}
	.port.in {
		left: -7px;
		top: 16px;
	}
	.port.out {
		right: -7px;
		top: 16px;
		background: var(--red-bright);
		border-color: var(--ink);
	}
	.port.out:hover {
		background: var(--red);
	}
	.switch-rows {
		padding: 0 0 0;
	}
	.branch-row {
		position: relative;
		display: flex;
		align-items: center;
		justify-content: flex-end;
		height: 26px;
		padding: 0 12px 0 10px;
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
		border-top: 1px dashed var(--line);
	}
	.port.branch {
		right: -7px;
		top: 7px;
		background: var(--blue);
		border-color: var(--ink);
	}
	.canvas-foot {
		display: flex;
		justify-content: space-between;
		gap: 8px;
		align-items: center;
		flex-wrap: wrap;
		margin-top: 8px;
		font-size: 11px;
		color: var(--muted);
	}
	.inspector-col {
		display: flex;
		flex-direction: column;
		gap: 16px;
		min-width: 0;
	}
	.inspector {
		margin: 0;
		padding: 14px;
		position: sticky;
		top: 12px;
		max-height: calc(100vh - 24px);
		overflow-y: auto;
	}
	.insp-head {
		display: flex;
		justify-content: space-between;
		align-items: flex-start;
		gap: 8px;
		flex-wrap: wrap;
		padding-bottom: 10px;
		margin-bottom: 12px;
		border-bottom: 1.5px solid var(--ink);
	}
	.insp-title {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.insp-title strong {
		display: block;
		font-family: var(--font-display);
		font-size: 16px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.03em;
	}
	.insp-title .muted {
		font-size: 10.5px;
		font-family: var(--font-type);
		text-transform: uppercase;
		letter-spacing: 0.05em;
	}
	.insp-empty {
		text-align: center;
		padding: 10px 4px;
	}
	.insp-empty strong {
		display: block;
		font-family: var(--font-display);
		font-size: 16px;
		text-transform: uppercase;
		margin: 8px 0 4px;
	}
	.insp-empty .kv-list {
		text-align: left;
		padding-top: 8px;
		border-top: 1px dashed var(--line-strong);
	}
	.insp-empty kbd {
		font-family: var(--font-mono);
		font-size: 10px;
		padding: 1px 4px;
		border: 1px solid var(--line-strong);
		border-radius: 2px;
		background: var(--paper-2);
	}
	.form-row {
		display: flex;
		gap: 10px;
		flex-wrap: wrap;
	}
	.form-row .field {
		flex: 1 1 160px;
	}
	.hint {
		color: var(--muted);
		font-size: 12px;
		margin: 6px 0 0;
		line-height: 1.45;
	}
	.inline-empty {
		padding: 8px 10px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		font-size: 12px;
		color: var(--muted);
		background: var(--paper-2);
	}
	.cases {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.case-card {
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		padding: 8px;
	}
	.case-head {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-bottom: 6px;
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--ink-dim);
	}
	.add-dash {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 6px 10px;
		font-size: 10.5px;
		background: transparent;
		border: 1px dashed var(--line-strong);
		color: var(--ink-dim);
	}
	.add-dash:hover {
		background: var(--paper-2);
		border-color: var(--ink);
	}

	/* ---------- live test animation ---------- */
	.edge-group.active .edge-line {
		stroke: var(--blue);
	}
	.edge-group.flowing .edge-line {
		stroke: var(--blue);
		stroke-dasharray: 7 5;
		animation: edge-dash 0.4s linear infinite;
	}
	.edge-spark {
		fill: var(--red-bright);
		stroke: var(--paper-1);
		stroke-width: 1.5;
	}
	@keyframes edge-dash {
		to {
			stroke-dashoffset: -12;
		}
	}
	.node.run-running {
		border-color: var(--blue);
		box-shadow: 0 0 0 4px color-mix(in srgb, var(--blue) 25%, transparent), var(--shadow-plate);
		animation: node-live 0.8s ease-in-out infinite;
	}
	.node.run-ok {
		border-color: var(--green);
		box-shadow: 0 0 0 2px color-mix(in srgb, var(--green) 28%, transparent), var(--shadow-plate);
	}
	.node.run-filtered {
		border-color: var(--amber);
	}
	.node.run-failed {
		border-color: var(--red);
	}
	.node.run-skipped {
		opacity: 0.5;
	}
	@keyframes node-live {
		0%,
		100% {
			box-shadow: 0 0 0 2px color-mix(in srgb, var(--blue) 22%, transparent), var(--shadow-plate);
		}
		50% {
			box-shadow: 0 0 0 6px color-mix(in srgb, var(--blue) 30%, transparent), var(--shadow-plate);
		}
	}
	.run-badge {
		font-family: var(--font-type);
		font-size: 8.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		padding: 2px 5px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		color: var(--muted);
		white-space: nowrap;
		flex-shrink: 0;
	}
	.run-badge.running {
		border-color: var(--blue);
		color: var(--blue);
		background: var(--blue-dim);
	}
	.run-badge.ok {
		border-color: var(--green);
		color: var(--green);
		background: var(--green-dim);
	}
	.run-badge.filtered {
		border-color: var(--amber);
		color: var(--amber);
		background: var(--amber-dim);
	}
	.run-badge.failed {
		border-color: var(--red);
		color: var(--red);
		background: var(--red-dim);
	}
	.run-badge.skipped {
		color: var(--muted);
	}
	.node-peek {
		margin: 4px 8px 0;
		padding: 4px 6px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		font-family: var(--font-mono);
		font-size: 9.5px;
		line-height: 1.35;
		color: var(--ink-dim);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.test-head {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
		gap: 6px 14px;
		flex-wrap: wrap;
		margin-bottom: 10px;
	}
	.test-head strong {
		margin-bottom: 0;
	}
	.test-panel.running {
		box-shadow: inset 3px 0 0 var(--blue), var(--shadow-plate);
	}
	.trace-strip {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
		margin-bottom: 10px;
	}
	.trace-step {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 5px 8px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		font-family: var(--font-body);
		font-weight: 400;
		text-transform: none;
		letter-spacing: 0;
		color: var(--ink);
		transition: border-color 0.15s, transform 0.15s, background 0.15s;
	}
	.trace-step:hover {
		border-color: var(--ink);
		transform: translateY(-1px);
	}
	.trace-step.running {
		border-color: var(--blue);
		background: var(--blue-dim);
		animation: node-live 0.8s ease-in-out infinite;
	}
	.trace-step.ok {
		border-color: var(--green);
	}
	.trace-step.filtered {
		border-color: var(--amber);
		background: var(--amber-dim);
	}
	.trace-step.failed {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.trace-step.skipped {
		opacity: 0.5;
	}
	.ts-icon {
		display: inline-flex;
		color: var(--muted);
	}
	.ts-text {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: 0;
		line-height: 1.15;
	}
	.ts-text strong {
		font-family: var(--font-mono);
		font-size: 10.5px;
		font-weight: 700;
	}
	.ts-text em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 8.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.final-preview {
		margin-top: 6px;
	}
	.final-preview summary {
		cursor: pointer;
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
		margin-bottom: 6px;
	}
	.insp-tabs {
		display: flex;
		gap: 4px;
		margin: -4px 0 12px;
		padding: 3px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
	}
	.insp-tabs button {
		flex: 1;
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		padding: 6px 8px;
		border: none;
		background: transparent;
		color: var(--muted);
		font-size: 10.5px;
		box-shadow: none;
	}
	.insp-tabs button.on {
		background: var(--ink);
		color: var(--paper-1);
	}
	.tab-dot {
		width: 7px;
		height: 7px;
		border-radius: 50%;
		background: var(--muted);
		display: inline-block;
	}
	.tab-dot.ok {
		background: var(--green);
	}
	.tab-dot.filtered {
		background: var(--amber);
	}
	.tab-dot.failed {
		background: var(--red);
	}
	.data-panel {
		display: flex;
		flex-direction: column;
		gap: 10px;
		animation: pf-rise 0.15s ease both;
	}
	.data-head {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
	}
	.data-detail {
		font-size: 11.5px;
		color: var(--muted);
	}
	.data-dels {
		display: flex;
		flex-wrap: wrap;
		gap: 5px;
		align-items: center;
		font-size: 11px;
	}
	.data-block {
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		overflow: hidden;
	}
	.db-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 6px;
		padding: 6px 8px;
		border-bottom: 1px solid var(--line);
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.db-head :global(button) {
		padding: 3px 5px;
		font-size: 9px;
	}
	.data-json {
		margin: 0;
		padding: 8px;
		font-family: var(--font-mono);
		font-size: 11px;
		line-height: 1.45;
		color: var(--ink);
		background: var(--field);
		overflow-x: auto;
		max-height: 220px;
		white-space: pre-wrap;
		word-break: break-word;
	}

	.live-bar {
		display: flex;
		align-items: flex-end;
		gap: 8px;
		flex-wrap: wrap;
		padding: 8px 10px;
		margin-bottom: 10px;
		border: 1px solid var(--line-strong);
		border-top: 2px solid var(--blue);
		border-radius: var(--radius-lg);
		background: var(--paper-2);
	}
	.live-title {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		font-family: var(--font-display);
		font-size: 12px;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--blue);
		padding-bottom: 6px;
		white-space: nowrap;
	}
	.live-field {
		display: flex;
		flex-direction: column;
		gap: 2px;
		flex: 1 1 140px;
		min-width: 110px;
	}
	.live-field label,
	.payload-pop-body label {
		margin: 0;
		font-size: 9.5px;
	}
	.live-field input {
		padding: 6px 8px;
		font-size: 11.5px;
	}
	.payload-pop {
		position: relative;
		flex: 0 0 auto;
	}
	.payload-pop summary {
		list-style: none;
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 7px 9px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-type);
		font-size: 10px;
		font-weight: 700;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--ink-dim);
		cursor: pointer;
		user-select: none;
	}
	.payload-pop summary::-webkit-details-marker {
		display: none;
	}
	.payload-pop[open] summary {
		border-color: var(--blue);
		color: var(--blue);
		background: var(--blue-dim);
	}
	.payload-pop-body {
		position: absolute;
		z-index: 90;
		top: calc(100% + 6px);
		right: 0;
		width: min(440px, 80vw);
		padding: 10px;
		border: 1.5px solid var(--ink);
		border-radius: var(--radius-lg);
		background: var(--paper-1);
		box-shadow: 0 8px 26px rgba(0, 0, 0, 0.22);
		display: flex;
		flex-direction: column;
		gap: 5px;
		animation: pf-rise 0.14s ease both;
	}
	.payload-pop-body textarea {
		font-size: 11.5px;
		line-height: 1.45;
	}
	.live-run {
		white-space: nowrap;
		padding: 8px 12px;
		font-size: 12px;
	}
	.live-run:disabled {
		opacity: 0.7;
	}
	.live-running {
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--blue);
		padding-bottom: 8px;
		animation: live-blink 0.9s steps(2, end) infinite;
	}
	@keyframes live-blink {
		50% {
			opacity: 0.35;
		}
	}
	.test-result {
		margin-top: 12px;
		padding: 10px 12px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		animation: pf-rise 0.16s ease both;
	}
	.would {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 6px;
		font-size: 12px;
		margin-bottom: 8px;
	}
	.would-item {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		padding: 3px 7px;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--field);
		font-family: var(--font-mono);
		font-size: 11px;
	}
	.preview {
		background: var(--field);
		border: 1px solid var(--line);
		border-radius: var(--radius);
		padding: 8px;
		font-size: 11.5px;
		overflow-x: auto;
		max-height: 220px;
		color: var(--ink-dim);
	}
	textarea {
		font-family: var(--font-mono);
		font-size: 12.5px;
		width: 100%;
		background: var(--field);
		color: var(--ink);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 8px;
	}
	.when {
		white-space: nowrap;
		font-size: 11.5px;
		font-variant-numeric: tabular-nums;
	}
	.errors-panel {
		border-color: var(--red);
	}
	.errors-panel ul {
		margin: 4px 0 0;
		padding-left: 18px;
	}
	@media (max-width: 1080px) {
		.builder {
			grid-template-columns: 1fr;
		}
		.inspector {
			position: static;
			max-height: none;
		}
		.canvas-scroll {
			height: 480px;
		}
	}
</style>
