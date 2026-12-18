<script>
	import { OPERATORS, FIELD_SUGGESTIONS } from '$lib/connector-schemas.js';
	import Icon from './Icon.svelte';

	let {
		conditions = $bindable([]),
		compact = false,
		addLabel = 'Add condition',
		onchange = null
	} = $props();

	const listId = 'pf-fields-' + Math.random().toString(36).slice(2, 8);

	function opMeta(op) {
		return OPERATORS.find((o) => o.value === op) ?? OPERATORS[0];
	}
	function update(i, patch) {
		const next = conditions.map((c) => ({ ...c }));
		next[i] = { ...next[i], ...patch };
		const op = next[i].operator;
		if (op === 'exists' || op === 'not_exists') delete next[i].value;
		else if (op === 'in') {
			const cur = next[i].value;
			if (!Array.isArray(cur)) {
				next[i].value = String(cur ?? '')
					.split(',')
					.map((v) => v.trim())
					.filter(Boolean);
			}
		}
		conditions = next;
		onchange?.(conditions);
	}
	function setIn(i, raw) {
		const next = conditions.map((c) => ({ ...c }));
		const vals = raw
			.split(',')
			.map((v) => v.trim())
			.filter(Boolean);
		next[i] = { ...next[i], value: vals };
		conditions = next;
		onchange?.(conditions);
	}
	function add() {
		conditions = [...conditions, { field: '', operator: 'equals', value: '' }];
		onchange?.(conditions);
	}
	function remove(i) {
		conditions = conditions.filter((_, idx) => idx !== i);
		onchange?.(conditions);
	}
	function val(c) {
		if (c.value == null) return '';
		if (Array.isArray(c.value)) return c.value.join(', ');
		if (typeof c.value === 'object') return JSON.stringify(c.value);
		return String(c.value);
	}
</script>

<div class="cb" class:compact>
	{#if !conditions.length}
		<p class="cb-empty">No conditions — matches every event. Add one to narrow the match.</p>
	{/if}
	{#each conditions as c, i (i)}
		{@const meta = opMeta(c.operator)}
		<div class="cb-row">
			<div class="cb-field">
				<label class="sr-only" for={`${listId}-f-${i}`}>Field</label>
				<input
					id={`${listId}-f-${i}`}
					type="text"
					list={listId}
					placeholder="data.status"
					value={c.field ?? ''}
					on:input={(e) => update(i, { field: e.currentTarget.value })}
				/>
			</div>
			<div class="cb-op">
				<label class="sr-only" for={`${listId}-o-${i}`}>Operator</label>
				<select
					id={`${listId}-o-${i}`}
					value={c.operator ?? 'equals'}
					on:change={(e) => update(i, { operator: e.currentTarget.value })}
				>
					{#each OPERATORS as op}
						<option value={op.value}>{op.label}</option>
					{/each}
				</select>
			</div>
			{#if c.operator !== 'exists' && c.operator !== 'not_exists'}
				<div class="cb-val">
					<label class="sr-only" for={`${listId}-v-${i}`}>Value</label>
					<input
						id={`${listId}-v-${i}`}
						type="text"
						placeholder={c.operator === 'in' ? 'paid, captured' : c.operator === 'regex' ? '^payment\\.' : 'value'}
						value={val(c)}
						on:input={(e) =>
							c.operator === 'in' ? setIn(i, e.currentTarget.value) : update(i, { value: e.currentTarget.value })}
					/>
				</div>
			{/if}
			<button type="button" class="cb-del ghost" on:click={() => remove(i)} aria-label="Remove condition" title="Remove condition">
				<Icon name="close" size={14} />
			</button>
		</div>
		<p class="cb-hint">{meta.hint}</p>
	{/each}
	<datalist id={listId}>
		{#each FIELD_SUGGESTIONS as f}
			<option value={f}></option>
		{/each}
	</datalist>
	<button type="button" class="cb-add" on:click={add}>
		<Icon name="plus" size={13} /> {addLabel}
	</button>
</div>

<style>
	.cb {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.cb-empty {
		margin: 0;
		font-size: 12.5px;
		color: var(--muted);
	}
	.cb-row {
		display: grid;
		grid-template-columns: minmax(130px, 1.2fr) minmax(120px, 0.9fr) minmax(130px, 1.1fr) 34px;
		gap: 7px;
		align-items: center;
	}
	.cb.compact .cb-row {
		grid-template-columns: minmax(0, 1.1fr) minmax(0, 0.9fr) 30px;
	}
	.cb.compact .cb-field {
		grid-column: 1;
		grid-row: 1;
	}
	.cb.compact .cb-op {
		grid-column: 2;
		grid-row: 1;
	}
	.cb.compact .cb-del {
		grid-column: 3;
		grid-row: 1;
	}
	.cb.compact .cb-val {
		grid-column: 1 / 3;
		grid-row: 2;
	}
	.cb-row input,
	.cb-row select {
		font-size: 12.5px;
		padding: 8px 9px;
	}
	.cb-del {
		padding: 7px;
		display: inline-flex;
		align-items: center;
		justify-content: center;
	}
	.cb-hint {
		margin: -3px 0 2px;
		font-size: 11px;
		color: var(--muted);
		font-family: var(--font-body);
	}
	.cb-add {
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
	.cb-add:hover {
		background: var(--paper-2);
		border-color: var(--ink);
	}
	@media (max-width: 720px) {
		.cb-row,
		.cb.compact .cb-row {
			grid-template-columns: 1fr 1fr 34px;
		}
		.cb-val {
			grid-column: 1 / 3;
		}
	}
</style>
