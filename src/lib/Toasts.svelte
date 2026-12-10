<script lang="ts">
  import { toasts } from "./toast.svelte";
</script>

<div class="toasts" role="status" aria-live="polite">
  {#each toasts as toast (toast.id)}<p>{toast.text}</p>{/each}
</div>

<style>
  .toasts {
    position: fixed;
    top: calc(12px + var(--safe-top));
    left: 50%;
    transform: translateX(-50%);
    z-index: 100;
    display: grid;
    gap: 8px;
    width: min(440px, calc(100vw - 32px));
    pointer-events: none;
  }
  p {
    padding: 12px 16px;
    border-radius: 12px;
    background: var(--ink);
    color: var(--bg);
    box-shadow: var(--shadow);
    animation: drop 0.2s ease-out;
  }
  @keyframes drop {
    from {
      transform: translateY(-8px);
      opacity: 0;
    }
  }
</style>
