<script>
	import { CONNECTORS } from '$lib/connector-schemas.js';
	import SearchSelect from './SearchSelect.svelte';
	import SelectMenu from './SelectMenu.svelte';

	let { type = 'http', target = $bindable({}), services = [] } = $props();
	let schema = $derived(CONNECTORS[type] ?? { fields: [] });
	let tunnelOptions = $derived(
		services.map((s) => ({
			value: s.service_alias,
			label: s.service_alias,
			sublabel: `${s.agent_name} · ${s.target_protocol}://${s.target_address} · ${s.agent_status ?? s.status}`,
			icon: 'tunnel',
			color: '#2b5fa3'
		}))
	);

	function setVal(f, raw) {
		const next = { ...(target ?? {}) };
		if (f.type === 'checkbox') {
			next[f.key] = !!raw;
		} else if (raw === '' || raw === null || raw === undefined) {
			delete next[f.key];
		} else if (f.type === 'number') {
			const n = Number(raw);
			if (Number.isFinite(n)) next[f.key] = n;
		} else {
			next[f.key] = raw;
		}
		target = next;
	}
	function getVal(f) {
		const v = target?.[f.key];
		if (f.type === 'checkbox') return !!v;
		if (v === undefined || v === null) return '';
		if (Array.isArray(v)) return v.join(', ');
		return v;
	}
	function toggle(f, checked) {
		setVal(f, checked);
	}
</script>

<div class="cf">
	{#each schema.fields as f}
		<div class="cf-field" class:wide={f.type === 'textarea' || f.type === 'template'}>
			{#if f.type === 'checkbox'}
				<label class="cf-check">
					<input type="checkbox" checked={getVal(f)} on:change={(e) => toggle(f, e.currentTarget.checked)} />
					<span>{f.label}</span>
				</label>
			{:else}
				<label for={`cf-${type}-${f.key}`}>
					{f.label}
					{#if f.required}<em class="req">required</em>{/if}
				</label>
				{#if f.type === 'select'}
					<SelectMenu
						id={`cf-${type}-${f.key}`}
						value={getVal(f)}
						options={(f.options ?? []).map((opt) => ({ value: opt.value, label: opt.label }))}
						onchange={(v) => setVal(f, v)}
					/>
				{:else if f.type === 'tunnel-service'}
					{#if tunnelOptions.length}
						<SearchSelect
							id={`cf-${type}-${f.key}`}
							value={target?.service ?? ''}
							options={tunnelOptions}
							placeholder="Choose a service alias…"
							searchPlaceholder="Search aliases…"
							onchange={(v) => setVal(f, v)}
						/>
					{:else}
						<div class="cf-empty">
							No tunnel services registered yet. Register an agent and a service alias in
							<a href="/tunnels">Tunnel agents</a>, then pick it here.
						</div>
					{/if}
				{:else if f.type === 'textarea'}
					<textarea
						id={`cf-${type}-${f.key}`}
						rows={f.key === 'credentials_json' ? 6 : 3}
						placeholder={f.placeholder ?? ''}
						value={getVal(f)}
						on:input={(e) => setVal(f, e.currentTarget.value)}
					></textarea>
				{:else}
					<input
						id={`cf-${type}-${f.key}`}
						type={f.type === 'password' ? 'password' : f.type === 'number' ? 'number' : 'text'}
						placeholder={f.placeholder ?? ''}
						value={getVal(f)}
						autocomplete="off"
						on:input={(e) => setVal(f, e.currentTarget.value)}
					/>
				{/if}
				{#if f.help}<p class="cf-help">{f.help}</p>{/if}
			{/if}
		</div>
	{/each}
	{#if !schema.fields.length}
		<p class="cf-help">No product-specific fields for this connector.</p>
	{/if}
</div>

<style>
	.cf {
		display: flex;
		flex-wrap: wrap;
		gap: 12px;
	}
	.cf-field {
		flex: 1 1 220px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.cf-field.wide {
		flex-basis: 100%;
	}
	.cf-field label {
		margin: 0;
	}
	.cf-field .req {
		font-style: normal;
		color: var(--red);
		margin-left: 5px;
		letter-spacing: 0.04em;
	}
	.cf-check {
		display: inline-flex !important;
		flex-direction: row !important;
		align-items: center;
		gap: 7px;
		font-family: var(--font-body) !important;
		font-size: 13px !important;
		font-weight: 500 !important;
		letter-spacing: 0 !important;
		text-transform: none !important;
		color: var(--ink) !important;
		padding: 9px 0;
		cursor: pointer;
	}
	.cf-check input {
		width: auto;
		accent-color: var(--red-bright);
	}
	.cf-field input:not([type='checkbox']),
	.cf-field select,
	.cf-field textarea {
		font-family: var(--font-mono);
		font-size: 12.5px;
		padding: 8px 9px;
	}
	.cf-help {
		margin: 2px 0 0;
		font-size: 11.5px;
		color: var(--muted);
		line-height: 1.4;
	}
	.cf-empty {
		padding: 9px 10px;
		border: 1px dashed var(--line-strong);
		border-radius: var(--radius);
		font-size: 12px;
		color: var(--muted);
		background: var(--paper-2);
	}
</style>
