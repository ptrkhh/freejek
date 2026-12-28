<script lang="ts">
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import AppBar from "#lib/AppBar.svelte";
  import Icon from "#lib/Icon.svelte";
  import { fj, q, sb } from "#lib/api.ts";
  import { boot, closed, enablePush, saveProfile, session } from "#lib/session.svelte.ts";
  import { t } from "#lib/i18n.svelte.ts";
  import { message } from "#lib/errors.ts";
  import { phone } from "#lib/fmt.ts";
  import { toast } from "#lib/toast.svelte.ts";
  import type { Row, Service } from "#lib/types.ts";

  type Doc = "photo" | "ktp" | "sim" | "stnk" | "selfie" | "qris";

  let driver = $state<Row | null>(null);
  let ready = $state(false);
  let vehicle = $state<Service>("bike");
  let brand = $state("");
  let model = $state("");
  let color = $state("");
  let plate = $state("");
  let tel = $state("");
  let agree = $state(false);
  let files = $state<Partial<Record<Doc, File>>>({});
  let previews = $state<Partial<Record<Doc, string>>>({});
  let error = $state("");
  let busy = $state(false);

  // What a new driver has typed: Android may close this page while the camera is open. Never the photos.
  const DRAFT = "fj.driver-draft"; // signing out clears it too (session.svelte.ts)

  const needsPhone = $derived(!session.user?.phone);
  const approved = $derived(driver?.status === "approved");
  // KTP and selfie are deleted once someone is approved, or after a month, so only applications not approved need them.
  const required: Doc[] = $derived(approved ? ["photo", "sim", "stnk"] : ["photo", "ktp", "sim", "stnk", "selfie"]);

  onMount(async () => {
    await boot();
    if (closed()) return goto("/driver", { replaceState: true }); // it says why, or shows the driver's status
    if (!session.user) return goto("/masuk?daftar&next=/driver/daftar", { replaceState: true });
    driver = await q<Row | null>(sb.from("drivers").select().eq("user_id", session.user.id).maybeSingle()).catch(() => null);
    if (driver) {
      vehicle = driver.vehicle_type;
      brand = driver.vehicle_brand;
      model = driver.vehicle_model;
      color = driver.vehicle_color;
      plate = driver.plate;
    } else {
      const draft = sessionStorage.getItem(DRAFT);
      if (draft) ({ vehicle, brand, model, color, plate, tel } = JSON.parse(draft));
    }
    ready = true;
  });

  $effect(() => {
    if (ready && !driver) sessionStorage.setItem(DRAFT, JSON.stringify({ vehicle, brand, model, color, plate, tel }));
  });

  /** "B 1234 XYZ" from "b1234xyz"; "" when it can't be an Indonesian plate. */
  function normalPlate(s: string) {
    const m = s.toUpperCase().replace(/[^A-Z0-9]/g, "").match(/^([A-Z]{1,2})(\d{1,4})([A-Z]{0,3})$/);
    return m ? [m[1], m[2], m[3]].filter(Boolean).join(" ") : "";
  }

  // Phone photos are 3–8 MB; documents stay readable at 1600 px, which keeps uploads quick on 3G.
  // An iPhone's HEIC becomes a JPEG where the browser can read it.
  const web = (file: File) => /^image\/(jpeg|png|webp)$/.test(file.type);
  async function shrink(file: File, max: number): Promise<File> {
    try {
      const img = await createImageBitmap(file);
      const scale = Math.min(1, max / Math.max(img.width, img.height));
      if (scale === 1 && file.size < 1.5e6 && web(file)) return file;
      const canvas = document.createElement("canvas");
      canvas.width = Math.round(img.width * scale);
      canvas.height = Math.round(img.height * scale);
      canvas.getContext("2d")!.drawImage(img, 0, 0, canvas.width, canvas.height);
      const blob = await new Promise<Blob | null>((r) => canvas.toBlob(r, "image/jpeg", 0.85));
      return blob ? new File([blob], file.name.replace(/\.\w+$/, "") + ".jpg", { type: "image/jpeg" }) : file;
    } catch {
      return file; // a PDF
    }
  }

  async function choose(key: Doc, file: File | undefined) {
    if (!file) return;
    if (["photo", "selfie", "qris"].includes(key) && file.type && !file.type.startsWith("image/")) return toast(t("{1} harus berupa foto, misalnya JPG atau PNG.", labels[key]));
    // A QR code must stay sharp, so it is only shrunk when it would not fit the upload limit.
    const sent = key === "qris" && file.size < 4.5e6 && web(file) ? file : await shrink(file, key === "photo" ? 640 : 1600);
    // Riders see these two, on any phone; staff can open the others.
    if ((key === "photo" || key === "qris") && !web(sent)) return toast(t("Foto ini tidak bisa dibaca browser. Kirim sebagai JPG, misalnya tangkapan layar dari fotonya."));
    files[key] = sent;
    if (previews[key]) URL.revokeObjectURL(previews[key]!);
    previews[key] = file.type.startsWith("image/") ? URL.createObjectURL(files[key]!) : "";
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = "";
    const p = normalPlate(plate);
    if (!p) return void (error = t("Nomor polisi belum benar. Contoh: B 1234 XYZ."));
    plate = p;
    const missing = required.filter((k) => !files[k] && !driver?.[k]);
    if (missing.length) return void (error = t("Masih kurang: {1}.", missing.map((k) => labels[k]).join(", ")));
    const e164 = needsPhone ? phone(tel) : "";
    if (needsPhone && !e164) return void (error = t("Nomor WhatsApp belum benar. Contoh: 0812-3456-7890."));

    busy = true;
    // Started inside the tap, so browsers allow the permission prompt: the result of the review comes as a push.
    enablePush().catch(() => {});
    try {
      if (e164) await saveProfile({ phone: e164 });
      const form = new FormData();
      form.set("vehicle_type", vehicle);
      form.set("vehicle_brand", brand.trim());
      form.set("vehicle_model", model.trim());
      form.set("vehicle_color", color.trim());
      form.set("plate", p);
      for (const [k, f] of Object.entries(files)) if (f) form.set(k, f);
      await fj("driver", form); // creates or updates this person's drivers row
      sessionStorage.removeItem(DRAFT);
      goto("/driver", { replaceState: true });
    } catch (err) {
      error = message(err);
    } finally {
      busy = false;
    }
  }

  const labels: Record<Doc, string> = $derived({
    photo: t("Foto wajah"),
    ktp: t("KTP"),
    sim: vehicle === "car" ? t("SIM A Umum") : t("SIM C"),
    stnk: t("STNK"),
    selfie: t("Swafoto dengan KTP"),
    qris: t("QRIS"),
  });
</script>

<svelte:head><title>{t("Daftar jadi driver")} · Freejek</title></svelte:head>

<AppBar title={driver ? t("Data driver") : t("Daftar jadi driver")} back="/driver" />

{#snippet upload(key: Doc, hint: string, accept: string)}
  {@const has = !!files[key] || !!driver?.[key]}
  <label class="file" class:has>
    <input type="file" class="sr-only" {accept} onchange={(e) => choose(key, e.currentTarget.files?.[0])} />
    {#if previews[key]}
      <img src={previews[key]} alt="" />
    {:else}
      <span class="ico" aria-hidden="true"><Icon name={has ? "check" : key === "qris" ? "qr" : "camera"} /></span>
    {/if}
    <span class="grow">
      <strong>{labels[key]}</strong>{#if key === "qris"} <span class="muted small">({t("opsional")})</span>{/if}<br />
      <span class="small muted">{files[key] ? files[key]!.name : driver?.[key] ? t("Sudah diunggah. Ketuk untuk mengganti.") : hint}</span>
    </span>
  </label>
{/snippet}

<main class="page">
  {#if !ready}
    <p class="muted">{t("Memuat…")}</p>
  {:else}
    <form class="stack" onsubmit={submit}>
      {#if approved}
        <p class="card note small">{t("Mengubah kendaraan, foto, SIM, atau STNK membuat akun Anda ditinjau ulang sebelum bisa online lagi. Mengganti QRIS tidak perlu ditinjau.")}</p>
      {:else if driver?.status === "rejected" && driver.note}
        <p class="card note small">{driver.note}</p>
      {:else if !driver}
        <p class="muted">{t("Langkah 2 dari 2: data kendaraan dan foto dokumen.")}</p>
      {/if}

      <section class="stack">
        <h2>{t("Kendaraan")}</h2>
        <div class="row types">
          <button type="button" class="chip" aria-pressed={vehicle === "bike"} onclick={() => (vehicle = "bike")}><Icon name="bike" size={18} />{t("Motor")}</button>
          {#if !session.config?.closed}<button type="button" class="chip" aria-pressed={vehicle === "car"} onclick={() => (vehicle = "car")}><Icon name="car" size={18} />{t("Mobil")}</button>{/if}
        </div>
        {#if vehicle === "car"}<small class="muted">{t("Order mobil baru ada di Jabodetabek.")}</small>{/if}
        <div class="two">
          <label class="field"><span>{t("Merek")}</span><input bind:value={brand} required maxlength="40" placeholder={vehicle === "car" ? "Toyota" : "Honda"} /></label>
          <label class="field"><span>{t("Model")}</span><input bind:value={model} required maxlength="40" placeholder={vehicle === "car" ? "Avanza" : "Beat"} /></label>
        </div>
        <label class="field"><span>{t("Warna")}</span><input bind:value={color} required maxlength="30" placeholder={t("Hitam")} /></label>
        <label class="field">
          <span>{t("Nomor polisi")}</span>
          <input bind:value={plate} required maxlength="12" autocapitalize="characters" placeholder="B 1234 XYZ" onblur={() => (plate = normalPlate(plate) || plate)} />
          <small>{t("Ditampilkan ke penumpang supaya mereka naik kendaraan yang benar.")}</small>
        </label>
      </section>

      {#if needsPhone}
        <section class="stack">
          <h2>{t("Nomor WhatsApp")}</h2>
          <label class="field">
            <span>{t("Nomor WhatsApp")}</span>
            <input type="tel" inputmode="tel" autocomplete="tel" bind:value={tel} placeholder="0812-3456-7890" required />
            <small>{t("Kami hubungi nomor ini kalau ada yang perlu diperbaiki dari pendaftaran Anda.")}</small>
          </label>
        </section>
      {/if}

      <section class="stack">
        <h2>{t("Foto dan dokumen")}</h2>
        {#if !approved}
          <p class="small">{t("Dokumen Anda hanya dipakai untuk memastikan siapa yang menjemput penumpang. Freejek tidak pernah meminta uang, PIN, atau kode OTP.")}</p>
        {/if}
        {@render upload("photo", t("Wajah terlihat jelas, tanpa helm atau masker. Ditampilkan ke penumpang."), "image/*")}
        {@render upload("sim", vehicle === "car" ? t("SIM A Umum yang masih berlaku: taksi online wajib memakainya.") : t("SIM C yang masih berlaku."), "image/*,application/pdf")}
        {@render upload("stnk", t("STNK kendaraan yang dipakai, masih berlaku. Boleh atas nama orang lain."), "image/*,application/pdf")}
        {#if !approved}
          {@render upload("ktp", t("Untuk memastikan identitas Anda."), "image/*,application/pdf")}
          {@render upload("selfie", t("Foto diri sambil memegang KTP."), "image/*")}
          <p class="small muted"><Icon name="shield" size={16} /> {t("KTP dan swafoto hanya dilihat tim peninjau. Dihapus setelah Anda disetujui, atau paling lambat 30 hari kalau belum.")}</p>
        {/if}
      </section>

      <section class="stack">
        <h2>{t("Terima pembayaran QRIS")}</h2>
        <p class="small muted">{t("Unggah gambar QRIS milik Anda sendiri (dari bank atau dompet digital). Penumpang yang memilih QRIS membayar langsung ke rekening Anda, tanpa lewat Freejek.")}</p>
        {@render upload("qris", t("Bisa ditambahkan nanti."), "image/*")}
      </section>

      <label class="check">
        <input type="checkbox" bind:checked={agree} required />
        <span>{t("Data ini benar. KTP dan SIM ini milik saya sendiri. Saya setuju dengan")} <a href="/syarat">{t("Syarat Layanan")}</a>.</span>
      </label>

      {#if error}<p class="error" role="alert">{error}</p>{/if}
      <button class="btn primary block" disabled={busy}>{busy ? t("Mengunggah…") : driver ? t("Simpan perubahan") : t("Kirim pendaftaran")}</button>
    </form>
  {/if}
</main>

<style>
  section h2 {
    font-size: 1.05rem;
  }
  .note {
    background: var(--warn-soft);
  }
  .types {
    gap: 8px;
  }
  .two {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  .file {
    display: flex;
    align-items: center;
    gap: 14px;
    min-height: 72px;
    padding: 10px 14px;
    border: 1.5px dashed var(--line);
    border-radius: var(--radius);
    cursor: pointer;
  }
  .file.has {
    border-style: solid;
    border-color: var(--success);
  }
  .file:focus-within {
    outline: 2px solid var(--nila);
    outline-offset: 2px;
  }
  .file img,
  .ico {
    flex: none;
    width: 52px;
    height: 52px;
    border-radius: 10px;
    object-fit: cover;
  }
  .ico {
    display: grid;
    place-items: center;
    background: var(--surface);
    color: var(--ink-2);
  }
  .has .ico {
    color: var(--success);
  }
</style>
