<script lang="ts">
  // The driver's QRIS on the rider's own phone, which can't scan its own screen: the bank apps read it from a picture.
  import Dialog from "../Dialog.svelte";
  import { ios } from "../api";
  import { t } from "../i18n.svelte";
  import { firstName, rupiah } from "../fmt";
  import type { Trip } from "../types";
  let { trip, open = $bindable(false) }: { trip: Trip; open?: boolean } = $props();
  const name = $derived(firstName(trip.driver_name));
</script>

<Dialog bind:open title={t("QRIS {1}", name)}>
  <img src={trip.driver_qris} alt={t("Kode QRIS milik {1}", trip.driver_name)} />
  <p>{t("Scan kode ini di HP {1}. Atau simpan gambarnya, lalu pilih dari galeri di menu scan QRIS aplikasi bank atau dompet digitalmu. Masukkan {2}.", name, rupiah(trip.fare))}</p>
  {#if ios}<!-- its downloads go to Files, where bank apps don't look -->
    <p>{t("Untuk menyimpan: tekan lama gambarnya, lalu pilih “Simpan ke Foto”.")}</p>
  {:else}
    <a class="btn block" href="{trip.driver_qris}?download=qris-freejek">{t("Simpan gambar QRIS")}</a>
  {/if}
</Dialog>

<style>
  img {
    display: block;
    width: 100%;
    max-width: 360px;
    margin: 0 auto;
    border-radius: 12px;
    background: #fff;
  }
</style>
