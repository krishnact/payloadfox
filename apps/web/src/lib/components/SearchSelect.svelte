<script>
	import { onMount, tick } from 'svelte';
	import Icon from './Icon.svelte';

	let {
		value = $bindable(''),
		options = [],
		placeholder = 'Select…',
		searchPlaceholder = 'Search…',
		clearable = false,
		clearLabel = 'Clear selection',
		onchange = null,
		id = '',
		disabled = false,
		compact = false
	} = $props();

	let open = $state(false);
	let query = $state('');
	let hi = $state(0);
	let root;
	let searchEl;

	let selected = $derived(options.find((o) => String(o.value) === String(value)) ?? null);
	let filtered = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return options;
		return options.filter((o) =>
			[o.label, o.sublabel, o.keywords, o.value].filter(Boolean).join(' ').toLowerCase().includes(q)
		);
	});

	function openList() {
		if (disabled) return;
		open = true;
		query = '';
		hi = Math.max(0, filtered.findIndex((o) => String(o.value) === String(value)));
		tick(() => searchEl?.focus());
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
			if (e.key === 'ArrowDown' || e.key === 'Enter' || e.key === ' ') {
				e.preventDefault();
				openList();
			}
			return;
		}
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			hi = Math.min(filtered.length - 1, hi + 1);
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			hi = Math.max(0, hi - 1);
		} else if (e.key === 'Enter') {
			e.preventDefault();
			if (filtered[hi]) choose(filtered[hi]);
		} else if (e.key === 'Escape') {
			e.preventDefault();
			close();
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

<div class="ss" class:compact bind:this={root}>
	<button
		type="button"
		{id}
		class="ss-trigger"
		class:open
		{disabled}
		aria-haspopup="listbox"
		aria-expanded={open}
		on:click={() => (open ? close() : openList())}
		on:keydown={onKey}
	>
		{#if selected?.icon}<Icon name={selected.icon} size={15} tone={selected.color || ''} />{/if}
		<span class="ss-value" class:placeholder={!selected}>
			{selected ? selected.label : placeholder}
			{#if selected?.sublabel}<em>{selected.sublabel}</em>{/if}
		</span>
		<span class="ss-caret"><Icon name="chevron" size={14} /></span>
	</button>
	{#if open}
		<div class="ss-menu" role="listbox">
			<div class="ss-search">
				<Icon name="search" size={14} />
				<input
					bind:this={searchEl}
					bind:value={query}
					placeholder={searchPlaceholder}
					aria-label={searchPlaceholder}
					on:keydown={onKey}
				/>
			</div>
			<div class="ss-list">
				{#each filtered as opt, i}
					<button
						type="button"
						role="option"
						aria-selected={String(opt.value) === String(value)}
						class="ss-opt"
						class:active={String(opt.value) === String(value)}
						class:hi={i === hi}
						on:mouseenter={() => (hi = i)}
						on:click={() => choose(opt)}
					>
						{#if opt.icon}<Icon name={opt.icon} size={16} tone={opt.color || ''} />{/if}
						<span class="ss-opt-text">
							<span>{opt.label}</span>
							{#if opt.sublabel}<em>{opt.sublabel}</em>{/if}
						</span>
						{#if String(opt.value) === String(value)}<span class="ss-tick"><Icon name="check" size={14} /></span>{/if}
					</button>
				{:else}
					<p class="ss-empty">No matches for “{query}”.</p>
				{/each}
			</div>
			{#if clearable && selected}
				<button type="button" class="ss-clear" on:click={() => choose({ value: '', label: clearLabel })}>
					<Icon name="close" size={13} /> {clearLabel}
				</button>
			{/if}
		</div>
	{/if}
</div>

<style>
	.ss {
		position: relative;
		min-width: 0;
	}
	.ss-trigger {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 8px;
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
		transition: border-color 0.12s, box-shadow 0.12s;
	}
	.ss.compact .ss-trigger {
		padding: 6px 9px;
		font-size: 11.5px;
	}
	.ss-trigger:hover:not(:disabled) {
		background: var(--field);
		border-color: var(--ink);
	}
	.ss-trigger.open,
	.ss-trigger:focus-visible {
		outline: none;
		border-color: var(--ink);
		box-shadow: 0 0 0 3px var(--red-dim);
	}
	.ss-value {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: baseline;
		gap: 7px;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.ss-value.placeholder {
		color: var(--muted);
	}
	.ss-value em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 10px;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.ss-caret {
		display: inline-flex;
		color: var(--muted);
		transition: transform 0.15s;
	}
	.ss-trigger.open .ss-caret {
		transform: rotate(180deg);
	}
	.ss-menu {
		position: absolute;
		z-index: 60;
		left: 0;
		right: 0;
		top: calc(100% + 5px);
		min-width: 260px;
		background: var(--paper-1);
		border: 1.5px solid var(--ink);
		border-radius: var(--radius-lg);
		box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18);
		overflow: hidden;
		animation: pf-rise 0.14s ease both;
	}
	.ss-search {
		display: flex;
		align-items: center;
		gap: 7px;
		padding: 8px 10px;
		border-bottom: 1px solid var(--line);
		color: var(--muted);
		background: var(--paper-2);
	}
	.ss-search input {
		border: none;
		border-bottom: none;
		background: transparent;
		padding: 3px 0;
		font-family: var(--font-body);
		font-size: 13px;
		color: var(--ink);
		width: 100%;
	}
	.ss-search input:focus {
		outline: none;
		box-shadow: none;
	}
	.ss-list {
		max-height: 260px;
		overflow-y: auto;
		padding: 4px;
	}
	.ss-opt {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 9px;
		padding: 8px 9px;
		background: transparent;
		border: 1px solid transparent;
		border-radius: var(--radius);
		font-family: var(--font-body);
		font-size: 13px;
		font-weight: 500;
		text-transform: none;
		letter-spacing: 0;
		color: var(--ink);
		text-align: left;
		cursor: pointer;
	}
	.ss-opt.hi {
		background: var(--paper-2);
	}
	.ss-opt.active {
		border-color: var(--red);
		background: var(--red-dim);
	}
	.ss-opt-text {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}
	.ss-opt-text em {
		font-style: normal;
		font-family: var(--font-type);
		font-size: 10px;
		letter-spacing: 0.05em;
		text-transform: uppercase;
		color: var(--muted);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.ss-tick {
		color: var(--red);
		display: inline-flex;
	}
	.ss-empty {
		padding: 12px 10px;
		margin: 0;
		font-size: 12.5px;
		color: var(--muted);
	}
	.ss-clear {
		width: 100%;
		display: flex;
		align-items: center;
		gap: 6px;
		border: none;
		border-top: 1px solid var(--line);
		border-radius: 0;
		background: var(--paper-2);
		padding: 8px 12px;
		font-family: var(--font-type);
		font-size: 10.5px;
		letter-spacing: 0.06em;
		text-transform: uppercase;
		color: var(--muted);
	}
	.ss-clear:hover {
		background: var(--paper-3);
		color: var(--ink);
	}
</style>
