<script lang="ts">
  import Icon from "./Icon.svelte";
  import { openExternal } from "./api";
  import { whatsapp } from "./fmt";
  import { session } from "./session.svelte";
  import { t } from "./i18n.svelte";

  // Who is behind Freejek, wherever we ask for trust: before a driver sends their KTP, and on /tentang.
  const support = $derived(session.config?.support ?? null);
</script>

<div class="card founder">
  <img src="/patrick.jpg" alt="" width="64" height="64" />
  <div class="grow">
    <strong>Patrick Hermawan</strong>
    <p class="small muted">{t("Pendiri Freejek · Jakarta")}</p>
    <p class="small">
      <a href="https://patrickhermawan.vercel.app" target="_blank" rel="noopener">{t("Profil")}</a>
      {#if support}
        · <button class="link" type="button" onclick={() => openExternal(whatsapp(support.whatsapp, t("Halo Freejek, saya mau bertanya.")))}><Icon name="chat" size={14} /> WhatsApp</button>
      {/if}
    </p>
  </div>
</div>

<style>
  .founder {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .founder p {
    margin: 2px 0 0;
  }
  img {
    border-radius: 50%;
  }
  .link {
    padding: 0;
    border: 0;
    background: none;
    color: var(--nila);
    font: inherit;
    text-decoration: underline;
    cursor: pointer;
  }
</style>
