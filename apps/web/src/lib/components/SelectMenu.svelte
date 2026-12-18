<script>
	import { onMount, tick } from 'svelte';
	import Icon from './Icon.svelte';

	let {
		value = $bindable(''),
		options = [],
		placeholder = 'Select…',
		id = '',
		disabled = false,
		compact = false,
		onchange = null,
		ariaLabel = ''
	} = $props();

	let open = $state(false);
	let hi = $state(0);
	let root;
	let listEl;

	let norm = $derived(
		(options ?? []).map((o) =>
			typeof o === 'string' || typeof o === 'number'
				? { value: String(o), label: String(o) }
				: { ...o, value: String(o.value ?? ''), label: String(o.label ?? o.value ?? '') }
		)
	);
	let selected = $derived(norm.find((o) => o.value === String(value ?? '')) ?? null);

	function openList() {
		if (disabled) return;
		open = true;
		hi = Math.max(0, norm.findIndex((o) => o.value === String(value ?? '')));
		tick(() => listEl?.querySelector('.sm-opt.hi')?.scrollIntoView({ block: 'nearest' }));
	}
	function close() {
		open = false;
	}
	function choose(opt) {
		value = opt.value;
		open = false;
		onchange?.(opt.value, opt);
	}
	function onKey(e) {
		if (disabled) return;
		if (!open) {
			if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
				e.preventDefault();
				openList();
			}
			return;
		}
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			hi = Math.min(norm.length - 1, hi + 1);
			tick(() => listEl?.querySelector('.sm-opt.hi')?.scrollIntoView({ block: 'nearest' }));
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			hi = Math.max(0, hi - 1);
			tick(() => listEl?.querySelector('.sm-opt.hi')?.scrollIntoView({ block: 'nearest' }));
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (norm[hi]) choose(norm[hi]);
		} else if (e.key === 'Escape') {
			e.preventDefault();
			close();
		} else if (e.key === 'Home') {
			e.preventDefault();
			hi = 0;
		} else if (e.key === 'End') {
			e.preventDefault();
			hi = Math.max(0, norm.length - 1);
		}
	}
	function outside(e) {
		if (open && root && !root.contains(e.target)) close();
	}
	onMount(() => {
		window.addEventListener('pointerdown', outside);
		return () => window.removeEventListener('pointerdown', outside);
	});
</script>

<div class="sm" class:compact bind:this={root}>
	<button
		type="button"
		{id}
		class="sm-trigger"
		class:open
		{disabled}
		aria-haspopup="listbox"
		aria-expanded={open}
		aria-label={ariaLabel || undefined}
		on:click={() => (open ? close() : openList())}
		on:keydown={onKey}
	>
		{#if selected?.icon}<Icon name={selected.icon} size={14} tone={selected.color || ''} />{/if}
		<span class="sm-value" class:placeholder={!selected}>
			{selected ? selected.label : placeholder}
			{#if selected?.sublabel}<em>{selected.sublabel}</em>{/if}
		</span>
		<span class="sm-caret" class:open><Icon name="chevron" size={13} /></span>
	</button>
	{#if open}
		<div class="sm-menu" role="listbox" bind:this={listEl}>
			{#each norm as opt, i (opt.value)}
				<button
					type="button"
					role="option"
					aria-selected={opt.value === String(value ?? '')}
					class="sm-opt"
					class:hi={i === hi}
					class:active={opt.value === String(value ?? '')}
					on:mouseenter={() => (hi = i)}
					on:click={() => choose(opt)}
				>
					{#if opt.icon}<Icon name={opt.icon} size={15} tone={opt.color || ''} />{/if}
					<span class="sm-opt-text">
						<span>{opt.label}</span>
						{#if opt.sublabel}<em>{opt.sublabel}</em>{:else if opt.hint}<em>{opt.hint}</em>{/if}
					</span>
					{#if opt.value === String(value ?? '')}<span class="sm-tick"><Icon name="check" size={13} /></span>{/if}
				</button>
			{:else}
				<p class="sm-empty">No options available.</p>
			{/each}
		</div>
	{/if}
</div>

<style>
	.sm {
		position: relative;
		min-width: 0;
		width: 100%;
	}
	.sm-trigger {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 7px;
		text-align: left;
		font-family: var(--font-mono);
		font-size: 12.5px;
		font-weight: 500;
		text-transform: none;
		letter-spacing: 0;
		padding: 9px 11px;
		background: var(--field);
		border: 1px solid var(--line-strong);
		border-bottom-width: 2px;
		border-radius: var(--radius);
		color: var(--ink);
		cursor: pointer;
		transition: border-color 0.12s, box-shadow 0.12s, background 0.12s;
	}
	.sm.compact .sm-trigger {
		padding: 6px 8px;
		font-size: 11.5px;
	}
	.sm-trigger:hover:not(:disabled) {
		background: var(--field);
		border-color: var(--ink);
	}
	.sm-trigger.open,
	.sm-trigger:focus-visible {
		outline: none;
		border-color: var(--ink);
		box-shadow: 0 0 0 3px var(--red-dim);
	}
	.sm-trigger:disabled {
		opacity: 0.45;
		cursor: not-allowed;
	}
	.sm-value {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: baseline;
		gap: 6px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sm-value.placeholder {
		color: var(--muted);
	}
	.sm-value em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.sm-caret {
		display: inline-flex;
		color: var(--muted);
		transition: transform 0.15s;
		flex-shrink: 0;
	}
	.sm-caret.open {
		transform: rotate(180deg);
	}
	.sm-menu {
		position: absolute;
		z-index: 80;
		left: 0;
		right: 0;
		top: calc(100% + 4px);
		min-width: 170px;
		max-height: 250px;
		overflow-y: auto;
		padding: 4px;
		background: var(--paper-1);
		border: 1.5px solid var(--ink);
		border-radius: var(--radius-lg);
		box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
		animation: pf-rise 0.13s ease both;
	}
	.sm-opt {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 7px 8px;
		background: transparent;
		border: 1px solid transparent;
		border-radius: var(--radius);
		font-family: var(--font-body);
		font-size: 12.5px;
		font-weight: 500;
		text-transform: none;
		letter-spacing: 0;
		color: var(--ink);
		text-align: left;
		cursor: pointer;
	}
	.sm-opt.hi {
		background: var(--paper-2);
	}
	.sm-opt.active {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.sm-opt-text {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.sm-opt-text em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 9.5px;
		font-weight: 700;
		letter-spacing: 0.04em;
		text-transform: uppercase;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.sm-tick {
		color: var(--red);
		display: inline-flex;
		flex-shrink: 0;
	}
	.sm-empty {
		margin: 0;
		padding: 10px;
		font-size: 12px;
		color: var(--muted);
	}
</style>
