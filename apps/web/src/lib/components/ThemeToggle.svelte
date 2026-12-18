<script>
	import { onMount } from 'svelte';
	import { theme, toggleTheme, initTheme } from '$lib/theme.js';
	import Icon from './Icon.svelte';

	let { compact = false } = $props();
	onMount(initTheme);
</script>

<button
	class="theme-toggle"
	class:compact
	type="button"
	on:click={toggleTheme}
	aria-label={$theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
	title={$theme === 'dark' ? 'Light mode' : 'Dark mode'}
>
	<Icon name={$theme === 'dark' ? 'sun' : 'moon'} size={15} />
	{#if !compact}<span>{$theme === 'dark' ? 'Light' : 'Dark'}</span>{/if}
</button>

<style>
	.theme-toggle {
		display: inline-flex;
		align-items: center;
		gap: 6px;
		padding: 6px 9px;
		font-family: var(--font-type);
		font-size: 10.5px;
		font-weight: 700;
		letter-spacing: 0.08em;
		text-transform: uppercase;
		border: 1.5px solid var(--line-strong);
		background: var(--paper-1);
		color: var(--ink-dim);
		border-radius: var(--radius);
		cursor: pointer;
		transition: background 0.16s, border-color 0.16s, color 0.16s, transform 0.12s;
	}
	.theme-toggle:hover {
		background: var(--paper-2);
		border-color: var(--ink);
		color: var(--ink);
	}
	.theme-toggle:active {
		transform: rotate(-8deg) scale(0.96);
	}
	.theme-toggle.compact {
		padding: 5px;
	}
</style>
