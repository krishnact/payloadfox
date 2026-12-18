<script>
	import { iconMeta } from '$lib/icons.js';
	let { name = 'webhook', size = 18, badge = false, tone = '', title = '' } = $props();
	let meta = $derived(iconMeta(name));
	let color = $derived(tone || meta.color);
</script>

<span
	class="icon"
	class:badge
	class:tone={!!tone}
	style={`--size:${size}px;--tone:${color}`}
	title={title || meta.label}
	role={title ? 'img' : undefined}
	aria-label={title || undefined}
>
	<span class="glyph">{@html meta.svg}</span>
</span>

<style>
	.icon {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		width: var(--size);
		height: var(--size);
		flex-shrink: 0;
		color: var(--tone);
		vertical-align: -0.18em;
	}
	.icon.badge {
		width: calc(var(--size) + 16px);
		height: calc(var(--size) + 16px);
		border: 1px solid color-mix(in srgb, var(--tone) 45%, var(--line-strong));
		border-radius: var(--radius-lg);
		background: color-mix(in srgb, var(--tone) 13%, var(--paper-1));
		box-shadow: var(--shadow-plate);
	}
	.icon.tone {
		color: var(--tone);
	}
	.glyph {
		display: inline-flex;
		width: var(--size);
		height: var(--size);
	}
	.glyph :global(svg) {
		width: 100%;
		height: 100%;
		display: block;
	}
	:global([data-theme='dark']) .icon.badge .glyph {
		filter: brightness(1.55) saturate(1.1);
	}
</style>
