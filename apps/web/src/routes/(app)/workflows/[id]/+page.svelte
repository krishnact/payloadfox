<script>
	import { wf } from '$lib/api.js';
	import {
		ROW_H,
		STEP_TYPES,
		appendStep,
		buildGraph,
		emptyStep,
		getStep,
		moveStep,
		removeStep,
		setStep
	} from '$lib/workflow-graph.js';

	export let data;
	const id = data.id;
	import { onMount } from 'svelte';

	let meta = null;
	let def = { trigger: { source: '', conditions: [] }, steps: [] };
	let sel = null; // 'trigger' or step path array
	let offsets = {};
	let errors = [];
	let versions = [];
	let executions = [];
	let msg = '';
	let err = '';
	let verInput = '';
	let testPayload = '{}';
	let testType = '';
	let testSubject = '';
	let testOut = null;
	let cfg = '';

	$: graph = buildGraph(def);
	$: posOf = Object.fromEntries(graph.nodes.map((n) => [n.id, n]));
	$: canvasH = graph.nodes.length * ROW_H + 48;

	function nodeXY(n) {
		const o = offsets[n.id] ?? { dx: 0, dy: 0 };
		return { x: 8 + n.x + o.dx, y: 8 + n.y + o.dy };
	}

	let drag = null;
	function down(e, nid) {
		drag = { nid, x0: e.clientX, y0: e.clientY, moved: false, base: offsets[nid] ?? { dx: 0, dy: 0 } };
		e.currentTarget.setPointerCapture(e.pointerId);
	}
	function move(e) {
		if (!drag) return;
		const dx = e.clientX - drag.x0;
		const dy = e.clientY - drag.y0;
		if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
		offsets = { ...offsets, [drag.nid]: { dx: drag.base.dx + dx, dy: dy + drag.base.dy } };
	}
	function up(n) {
		if (drag && !drag.moved) select(n);
		drag = null;
	}

	function select(n) {
		sel = n.id === 'trigger' ? 'trigger' : n.path;
		cfg = JSON.stringify(n.id === 'trigger' ? def.trigger : getStep(def, n.path), null, 2);
	}

	function add(type) {
		try {
			def = appendStep(def, sel && sel !== 'trigger' ? sel : [], emptyStep(type));
			err = '';
		} catch (e) {
			err = e.message;
		}
	}

	function delSel() {
		if (!sel || sel === 'trigger') return;
		def = removeStep(def, sel);
		sel = null;
	}

	function shift(dir) {
		if (!sel || sel === 'trigger') return;
		def = moveStep(def, sel, dir);
	}

	function applyCfg() {
		err = '';
		try {
			const v = JSON.parse(cfg);
			if (sel === 'trigger') def = { ...def, trigger: v };
			else def = setStep(def, sel, v);
			msg = 'applied';
		} catch (e) {
			err = 'invalid JSON: ' + e.message;
		}
	}

	async function call(fn, okMsg) {
		err = '';
		msg = '';
		try {
			const out = await fn();
			msg = okMsg;
			return out;
		} catch (e) {
			err = e.message;
			return null;
		}
	}

	async function load() {
		meta = await call(() => wf.get(id), 'loaded');
		if (meta?.active_definition) {
			def = meta.active_definition;
			sel = null;
		}
		versions = (await call(() => wf.versions(id), 'versions loaded'))?.data ?? versions;
		executions =
			(await call(() => wf.executions(id), 'executions loaded'))?.data ?? executions;
	}

	async function validate() {
		const out = await call(() => wf.validate(id, def), 'validated');
		errors = out?.errors ?? [];
	}

	async function save() {
		const out = await call(() => wf.draft(id, def), 'draft saved');
		if (out) {
			verInput = String(out.version);
			versions = (await wf.versions(id))?.data ?? versions;
		}
	}

	async function publish() {
		await call(() => wf.publish(id, Number(verInput)), 'published');
		meta = await wf.get(id);
		versions = (await wf.versions(id))?.data ?? versions;
	}

	async function rollback() {
		await call(() => wf.rollback(id, Number(verInput)), 'rolled back');
		meta = await wf.get(id);
		versions = (await wf.versions(id))?.data ?? versions;
	}

	onMount(load);

	async function testRun() {
		err = '';
		try {
			testOut = await wf.test(id, JSON.parse(testPayload), testType, testSubject, def);
			msg = 'test complete';
		} catch (e) {
			err = e.message;
		}
	}
</script>

<h1>Workflow builder</h1>
<p class="lead">
	{#if meta}{meta.name} · {meta.status} · active v{meta.active_version ?? '—'}{:else}Load a workflow to edit its canvas.{/if}
</p>

{#if err}<p class="status-bad">{err}</p>{/if}
{#if msg}<p class="status-ok">{msg}</p>{/if}

<div style="margin-bottom: 16px"><button class="ghost small" on:click={load}>Reload</button></div>

<div class="panel">
	<strong>Palette</strong>
	<span class="row">
		{#each STEP_TYPES as t}
			<button on:click={() => add(t.type)} title={t.hint}>+ {t.label}</button>
		{/each}
	</span>
	{#if sel && sel !== 'trigger'}<p class="hint">Adds into the selected switch, else top level.</p>{/if}
	<svg viewBox={`0 0 760 ${canvasH}`} class="canvas" role="img" aria-label="workflow canvas">
		{#each graph.edges as e}
			{@const a = nodeXY(posOf[e.from])}
			{@const b = nodeXY(posOf[e.to])}
			<line x1={a.x + 150} y1={a.y + 40} x2={b.x + 150} y2={b.y} stroke="#4a6058" stroke-width="1.5" />
			{#if e.label}<text x={b.x + 158} y={b.y - 4} font-size="11" fill="#8fa198">{e.label}</text>{/if}
		{/each}
		{#each graph.nodes as n}
			{@const p = nodeXY(n)}
			<g
				transform={`translate(${p.x},${p.y})`}
				class:selected={JSON.stringify(sel) === JSON.stringify(n.id === 'trigger' ? 'trigger' : n.path)}
				on:pointerdown={(e) => down(e, n.id)}
				on:pointermove={move}
				on:pointerup={() => up(n)}
			>
				<rect
					width="300"
					height="40"
					rx="6"
					class={n.id === 'trigger' ? 'trig' : `st-${n.kind}`}
				/>
				<text x="10" y="25" font-size="13" fill="#ece6d6">{n.label}</text>
			</g>
		{/each}
	</svg>
	<span class="row">
		<button on:click={() => shift(-1)} disabled={!sel || sel === 'trigger'}>Move up</button>
		<button on:click={() => shift(1)} disabled={!sel || sel === 'trigger'}>Move down</button>
		<button on:click={delSel} disabled={!sel || sel === 'trigger'}>Delete step</button>
	</span>
</div>

<div class="panel">
	<strong>Configuration</strong>
	{#if !sel}
		<p class="hint">Select the trigger or a step on the canvas.</p>
	{:else}
		<textarea rows="10" cols="70" bind:value={cfg}></textarea>
		<span class="row"><button on:click={applyCfg}>Apply</button></span>
	{/if}
</div>

<div class="panel">
	<strong>Actions</strong>
	<span class="row">
		<button on:click={validate}>Validate</button>
		<button on:click={save}>Save draft</button>
		<input type="text" placeholder="version" bind:value={verInput} class="ver" />
		<button on:click={publish}>Publish</button>
		<button on:click={rollback}>Rollback</button>
	</span>
	{#if errors.length}
		<ul>{#each errors as e}<li class="status-bad">{e}</li>{/each}</ul>
	{:else if msg === 'validated'}
		<p class="status-ok">valid</p>
	{/if}
</div>

<div class="panel">
	<strong>Test with sample payload</strong>
	<textarea rows="4" cols="70" bind:value={testPayload}></textarea>
	<span class="row">
		<input type="text" placeholder="event type" bind:value={testType} />
		<input type="text" placeholder="subject" bind:value={testSubject} />
		<button on:click={testRun}>Run test</button>
	</span>
	{#if testOut}
		<p>matched: <code>{JSON.stringify(testOut.matched)}</code> · version: <code>{testOut.version}</code></p>
		<p>would deliver: <code>{JSON.stringify(testOut.would_deliver)}</code></p>
		<pre>{JSON.stringify(testOut.preview)?.slice(0, 500)}</pre>
	{/if}
</div>

{#if versions.length}
	<div class="panel">
		<strong>Versions</strong>
		<table>
			<thead><tr><th>v</th><th>Published</th><th>Created</th></tr></thead>
			<tbody>
				{#each versions as v}
					<tr><td>{v.version}</td><td>{v.published_at ?? 'draft'}</td><td>{v.created_at}</td></tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}

{#if executions.length}
	<div class="panel">
		<strong>Executions</strong>
		<table>
			<thead><tr><th>ID</th><th>Event</th><th>Status</th><th>Started</th></tr></thead>
			<tbody>
				{#each executions as x}
					<tr>
						<td><code>{x.id.slice(0, 8)}</code></td>
						<td><code>{x.event_id.slice(0, 8)}</code></td>
						<td>{x.status}</td>
						<td>{x.started_at}</td>
					</tr>
				{/each}
			</tbody>
		</table>
	</div>
{/if}

<style>
	.row {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: center;
		margin-top: 8px;
	}
	.hint {
		color: var(--muted);
		font-size: 13px;
	}
	.canvas {
		width: 100%;
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--iron-0);
		margin-top: 12px;
		touch-action: none;
	}
	.canvas g {
		cursor: grab;
	}
	.canvas rect {
		fill: var(--iron-2);
		stroke: var(--line-strong);
		stroke-width: 1;
	}
	.canvas rect.trig {
		fill: var(--brass-dim);
		stroke: var(--brass);
	}
	.canvas rect.st-deliver {
		fill: var(--signal-green-dim);
		stroke: var(--signal-green);
	}
	.canvas rect.st-filter {
		fill: var(--signal-amber-dim);
		stroke: var(--signal-amber);
	}
	.canvas rect.st-switch {
		fill: #1c2a3f;
		stroke: #4c7fd6;
	}
	.canvas rect.st-delay {
		fill: #2a1f3f;
		stroke: #8a6fd6;
	}
	.canvas g.selected rect {
		stroke: var(--brass-bright);
		stroke-width: 2.5;
	}
	textarea {
		font-family: var(--font-mono);
		font-size: 13px;
		width: 100%;
		background: var(--iron-0);
		color: var(--ivory);
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		padding: 8px;
	}
	input.ver {
		width: 90px;
	}
	pre {
		background: var(--iron-0);
		border: 1px solid var(--line);
		color: var(--ivory-dim);
		padding: 8px;
		border-radius: var(--radius);
		overflow-x: auto;
		font-size: 12px;
	}
</style>
