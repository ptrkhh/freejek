<script lang="ts">
  import { initials } from "./fmt";
  let { name, src = "", size = 52 }: { name: string; src?: string; size?: number } = $props();
  let broken = $state(false);
</script>

{#if src && !broken}
  <img {src} alt="" width={size} height={size} style:width="{size}px" style:height="{size}px" onerror={() => (broken = true)} />
{:else}
  <span aria-hidden="true" style:width="{size}px" style:height="{size}px" style:font-size="{size * 0.38}px">{initials(name)}</span>
{/if}

<style>
  img,
  span {
    flex: none;
    border-radius: 50%;
    object-fit: cover;
    background: var(--nila-soft);
  }
  span {
    display: grid;
    place-items: center;
    color: var(--nila);
    font-weight: 700;
  }
</style>
