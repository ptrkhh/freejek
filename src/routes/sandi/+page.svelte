<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import { sb } from "#lib/api.ts";
  import { message } from "#lib/errors.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { toast } from "#lib/toast.svelte.ts";

  // Where the link in the "forgot my password" email lands. supabase-js signs the person in from the address.
  let view = $state<"loading" | "form" | "expired">("loading");
  let password = $state("");
  let error = $state("");
  let busy = $state(false);

  onMount(async () => {
    const failed = location.hash.includes("error="); // an old link, even if this browser is signed in
    const { data } = await sb.auth.getSession();
    view = data.session && !failed ? "form" : "expired";
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    busy = true;
    try {
      const { error: failed } = await sb.auth.updateUser({ password });
      if (failed) throw failed;
      toast(t("Kata sandi baru tersimpan."));
      goto("/", { replaceState: true });
    } catch (err) {
      error = message(err);
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head><title>{t("Kata sandi baru")} · Freejek</title></svelte:head>

<AppBar title={t("Kata sandi baru")} />

<main class="page stack">
  {#if view === "loading"}
    <p class="muted" aria-busy="true">{t("Memuat…")}</p>
  {:else if view === "form"}
    <form class="stack" onsubmit={submit}>
      <label class="field">
        <span>{t("Kata sandi baru")}</span>
        <input type="password" bind:value={password} autocomplete="new-password" minlength="8" required />
        <small>{t("Minimal 8 karakter.")}</small>
      </label>
      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <button class="btn primary block" disabled={busy}>{busy ? t("Tunggu…") : t("Simpan")}</button>
    </form>
  {:else}
    <p>{t("Tautan ini sudah tidak berlaku. Minta tautan baru lewat “Lupa kata sandi?” di halaman masuk.")}</p>
    <a class="btn primary block" href="/masuk">{t("Masuk")}</a>
  {/if}
</main>
