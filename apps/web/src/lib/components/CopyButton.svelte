<script>
	import Icon from './Icon.svelte';
	let { text = '', label = 'Copy', small = false, ghost = true } = $props();
	let copied = $state(false);
	let timer;
	async function copy() {
		try {
			await navigator.clipboard.writeText(text);
		} catch {
			const ta = document.createElement('textarea');
			ta.value = text;
			ta.style.position = 'fixed';
			ta.style.opacity = '0';
			document.body.appendChild(ta);
			ta.select();
			document.execCommand('copy');
			ta.remove();
		}
		copied = true;
		clearTimeout(timer);
		timer = setTimeout(() => (copied = false), 1600);
	}
</script>

<button
	type="button"
	class="copy-btn"
	class:small
	class:ghost
	class:done={copied}
	on:click={copy}
	title={copied ? 'Copied!' : label}
	aria-label={copied ? 'Copied' : label}
>
	<Icon name={copied ? 'check' : 'copy'} size={small ? 12 : 14} />
	{#if label !== 'Copy' || !small}<span>{copied ? 'Copied!' : label}</span>{/if}
</button>

<style>
	.copy-btn {
		display: inline-flex;
		align-items: center;
		gap: 5px;
		padding: 6px 9px;
		font-size: 10.5px;
		letter-spacing: 0.05em;
	}
	.copy-btn.small {
		padding: 4px 7px;
		font-size: 10px;
	}
	.copy-btn.done {
		border-color: var(--green);
		color: var(--green);
	}
</style>
