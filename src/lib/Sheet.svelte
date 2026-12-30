<script lang="ts">
  import type { Snippet } from "svelte";
  // The panel over the map: a bottom sheet on phones, a floating side panel on wide screens.
  let { children, height = $bindable(0), full = false, label, max }: { children: Snippet; height?: number; full?: boolean; label?: string; max?: string } = $props();
</script>

<section class="sheet" class:full style:--max={max} bind:offsetHeight={height} aria-label={label}>
  {#if !full}<div class="grip" aria-hidden="true"></div>{/if}
  {@render children()}
</section>

<style>
  .sheet {
    position: fixed;
    left: 0;
    right: 0;
    bottom: 0;
    z-index: 10;
    max-height: var(--max, 80dvh);
    overflow-y: auto;
    overscroll-behavior: contain;
    background: var(--bg);
    border-radius: var(--radius-lg) var(--radius-lg) 0 0;
    box-shadow: var(--shadow-sheet);
    padding: 8px 16px calc(16px + var(--safe-bottom));
    animation: rise 0.22s ease-out;
  }
  .sheet.full {
    top: 0;
    max-height: none;
    border-radius: 0;
    padding-top: calc(8px + var(--safe-top));
    animation: none;
  }
  .grip {
    width: 40px;
    height: 4px;
    border-radius: 2px;
    background: var(--line);
    margin: 0 auto 14px;
  }
  @keyframes rise {
    from {
      transform: translateY(24px);
      opacity: 0;
    }
  }
  @media (min-width: 760px) {
    .sheet,
    .sheet.full {
      left: 16px;
      right: auto;
      top: calc(16px + var(--safe-top));
      bottom: auto;
      width: 400px;
      max-height: calc(100dvh - 32px - var(--safe-top));
      border-radius: var(--radius-lg);
      padding-top: 20px;
    }
    .sheet.full {
      bottom: 16px;
    }
    .grip {
      display: none;
    }
  }
</style>
