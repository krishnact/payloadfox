<script>
	import { TRANSFORM_OPS } from '$lib/connector-schemas.js';
	import Icon from './Icon.svelte';

	let { ops = $bindable([]), addLabel = 'Add transformation', onchange = null } = $props();

	function meta(op) {
		return TRANSFORM_OPS.find((o) => o.value === op) ?? TRANSFORM_OPS[0];
	}
	function changeOp(i, value) {
		const next = ops.map((o) => ({ ...o }));
		const base = { op: value };
		if (value === 'convert') base.to = 'string';
		if (value === 'map') {
			base.mapping = {};
			base.default = '';
		}
		if (value === 'merge') base.fields = [];
		next[i] = base;
		ops = next;
		onchange?.(ops);
	}
	function update(i, key, value) {
		const next = ops.map((o) => ({ ...o }));
		next[i] = { ...next[i], [key]: value };
		ops = next;
		onchange?.(ops);
	}
	function add() {
		ops = [...ops, { op: 'set', field: '', value: '' }];
		onchange?.(ops);
	}
	function remove(i) {
		ops = ops.filter((_, idx) => idx !== i);
		onchange?.(ops);
	}
	function mappingText(o) {
		if (!o.mapping) return '';
		if (typeof o.mapping === 'string') return o.mapping;
		return Object.entries(o.mapping)
			.map(([k, v]) => `${k}=${v ?? ''}`)
			.join('\n');
	}
	function setMapping(i, raw) {
		const mapping = {};
		for (const line of raw.split('\n')) {
			const idx = line.indexOf('=');
			if (idx > 0) {
				const k = line.slice(0, idx).trim();
				const v = line.slice(idx + 1).trim();
				if (k) mapping[k] = v;
			}
		}
		update(i, 'mapping', mapping);
	}
</script>

<div class="te">
	{#if !ops.length}
		<p class="te-empty">No transformations — the payload is sent as received.</p>
	{/if}
	{#each ops as o, i (i)}
		{@const m = meta(o.op)}
		<div class="te-card">
			<div class="te-top">
				<select value={o.op} on:change={(e) => changeOp(i, e.currentTarget.value)} aria-label="Transformation type">
					{#each TRANSFORM_OPS as opt}
						<option value={opt.value}>{opt.label}</option>
					{/each}
				</select>
				<button type="button" class="ghost te-del" on:click={() => remove(i)} aria-label="Remove transformation">
					<Icon name="close" size={13} />
				</button>
			</div>
			<div class="te-fields">
				{#if m.fields.includes('from')}
					<label>
						<span>From path</span>
						<input type="text" placeholder="data.old_name" value={o.from ?? ''} on:input={(e) => update(i, 'from', e.currentTarget.value)} />
					</label>
				{/if}
				{#if m.fields.includes('field')}
					<label>
						<span>Field path</span>
						<input type="text" placeholder="data.status" value={o.field ?? ''} on:input={(e) => update(i, 'field', e.currentTarget.value)} />
					</label>
				{/if}
				{#if m.fields.includes('to')}
					<label>
						<span>Target path</span>
						{#if o.op === 'convert'}
							<select value={o.to ?? 'string'} on:change={(e) => update(i, 'to', e.currentTarget.value)}>
								<option value="string">string</option>
								<option value="number">number</option>
								<option value="boolean">boolean</option>
							</select>
						{:else}
							<input type="text" placeholder="data.new_name" value={o.to ?? ''} on:input={(e) => update(i, 'to', e.currentTarget.value)} />
						{/if}
					</label>
				{/if}
				{#if m.fields.includes('value')}
					<label class="wide">
						<span>Value (supports {'{{path}}'})</span>
						<input type="text" placeholder="paid" value={o.value ?? ''} on:input={(e) => update(i, 'value', e.currentTarget.value)} />
					</label>
				{/if}
				{#if m.fields.includes('name')}
					<label>
						<span>Header name</span>
						<input type="text" placeholder="X-Source" value={o.name ?? ''} on:input={(e) => update(i, 'name', e.currentTarget.value)} />
					</label>
				{/if}
				{#if m.fields.includes('fields')}
					<label class="wide">
						<span>Fields to merge (comma separated)</span>
						<input
							type="text"
							placeholder="data.user, data.order"
							value={Array.isArray(o.fields) ? o.fields.join(', ') : (o.fields ?? '')}
							on:input={(e) =>
								update(i, 'fields', e.currentTarget.value.split(',').map((v) => v.trim()).filter(Boolean))}
						/>
					</label>
				{/if}
				{#if m.fields.includes('mapping')}
					<label class="wide">
						<span>Value map (one <code>from=to</code> per line)</span>
						<textarea
							rows="3"
							placeholder="paid=captured&#10;pending=awaiting"
							value={mappingText(o)}
							on:input={(e) => setMapping(i, e.currentTarget.value)}
						></textarea>
					</label>
					<label class="wide">
						<span>Default value when no mapping matches</span>
						<input type="text" placeholder="unknown" value={o.default ?? ''} on:input={(e) => update(i, 'default', e.currentTarget.value)} />
					</label>
				{/if}
			</div>
		</div>
	{/each}
	<button type="button" class="te-add" on:click={add}><Icon name="plus" size={13} /> {addLabel}</button>
</div>

<style>
	.te {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.te-empty {
		margin: 0;
		font-size: 12.5px;
		color: var(--muted);
	}
	.te-card {
		border: 1px solid var(--line-strong);
		border-radius: var(--radius);
		background: var(--paper-2);
		padding: 8px;
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.te-top {
		display: flex;
		gap: 6px;
		align-items: center;
	}
	.te-top select {
		flex: 1;
		font-size: 12px;
		padding: 6px 26px 6px 8px;
	}
	.te-del {
		padding: 5px 7px;
		border: 1px solid var(--line-strong);
		display: inline-flex;
	}
	.te-fields {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.te-fields label {
		flex: 1 1 150px;
		display: flex;
		flex-direction: column;
		gap: 3px;
		font-family: var(--font-type);
		font-size: 10px;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--muted);
		margin: 0;
	}
	.te-fields label.wide {
		flex-basis: 100%;
	}
	.te-fields input,
	.te-fields select,
	.te-fields textarea {
		font-family: var(--font-mono);
		font-size: 12px;
		padding: 6px 8px;
	}
	.te-add {
		align-self: flex-start;
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 6px 10px;
		font-size: 10.5px;
		background: transparent;
		border: 1px dashed var(--line-strong);
		color: var(--ink-dim);
	}
	.te-add:hover {
		background: var(--paper-2);
		border-color: var(--ink);
	}
</style>
