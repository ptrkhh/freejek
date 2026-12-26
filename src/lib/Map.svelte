<script lang="ts" module>
  export type Point = { lat: number; lon: number };
  export type Zone = { id: string; kind: "no_pickup" | "pickup_point"; name: string; center: Point; radius_m: number };

  /** Decodes a precision-6 polyline (Valhalla's format) into [lon, lat] pairs. */
  export function decode(s: string): [number, number][] {
    const out: [number, number][] = [];
    let i = 0, lat = 0, lon = 0;
    const next = () => {
      let shift = 0, result = 0, b: number;
      do {
        b = s.charCodeAt(i++) - 63;
        result |= (b & 0x1f) << shift;
        shift += 5;
      } while (b >= 0x20);
      return result & 1 ? ~(result >> 1) : result >> 1;
    };
    while (i < s.length) {
      lat += next();
      lon += next();
      out.push([lon / 1e6, lat / 1e6]);
    }
    return out;
  }

  const JAKARTA: [number, number] = [106.8272, -6.1754];
</script>

<script lang="ts">
  import type { Map as MapLibre, Marker, GeoJSONSource, StyleSpecification } from "maplibre-gl";
  import type { Service } from "./types";
  import { onDestroy, onMount } from "svelte";
  import { t } from "./i18n.svelte";
  import { theme } from "./theme.svelte";

  let {
    pickup = null,
    dropoff = null,
    driver = null,
    vehicle = "bike",
    me = null,
    route = "",
    zones = [],
    pin = false,
    bottom = 0,
    left = 0,
    edge = 40,
    onmoveend,
  }: {
    pickup?: Point | null;
    dropoff?: Point | null;
    driver?: Point | null;
    /** The driver's vehicle, for the marker; a new trip starts without a driver, so the marker is rebuilt with it. */
    vehicle?: Service;
    me?: Point | null;
    route?: string;
    zones?: Zone[];
    /** Room left around what the map frames; full-screen maps also keep 72 px at the top for the menu button. */
    edge?: number;
    /** Show a fixed pin in the middle; the map reports its centre after each move. */
    pin?: boolean;
    /** Pixels hidden behind the bottom sheet (or the side panel on wide screens), so fitting avoids them. */
    bottom?: number;
    left?: number;
    onmoveend?: (center: Point, byUser: boolean) => void;
  } = $props();

  let el: HTMLDivElement;
  let map: MapLibre | undefined = $state();
  let failed = $state(false);
  let lib: typeof import("maplibre-gl") | undefined;
  const markers: Record<string, Marker | undefined> = {};
  let userMoved = false;
  let shown = false; // whether the base map showing is the dark one

  const routeData = $derived.by(() => {
    const line = route ? decode(route) : pickup && dropoff ? [[pickup.lon, pickup.lat], [dropoff.lon, dropoff.lat]] : [];
    const features = line.length > 1 ? [{ type: "Feature" as const, properties: {}, geometry: { type: "LineString" as const, coordinates: line } }] : [];
    return { type: "FeatureCollection" as const, features };
  });

  const zonesData = $derived.by(() => {
    // Circles as 32-sided polygons; good enough at street zoom.
    const features = zones.map((z) => {
      const ring: [number, number][] = [];
      for (let i = 0; i <= 32; i++) {
        const a = (i / 32) * 2 * Math.PI;
        const dLat = (z.radius_m / 111320) * Math.cos(a);
        const dLon = (z.radius_m / (111320 * Math.cos((z.center.lat * Math.PI) / 180))) * Math.sin(a);
        ring.push([z.center.lon + dLon, z.center.lat + dLat]);
      }
      return { type: "Feature" as const, properties: { kind: z.kind }, geometry: { type: "Polygon" as const, coordinates: [ring] } };
    });
    return { type: "FeatureCollection" as const, features };
  });

  const tiles = (dark: boolean) => `https://tiles.openfreemap.org/styles/${dark ? "dark" : "liberty"}`;

  // A base map with ours on top: the route, cased in the map's background colour, and the pickup zones.
  function withOurs(style: StyleSpecification, dark: boolean): StyleSpecification {
    return {
      ...style,
      sources: { ...style.sources, route: { type: "geojson", data: routeData }, zones: { type: "geojson", data: zonesData } },
      layers: [
        ...style.layers,
        { id: "route-casing", type: "line", source: "route", layout: { "line-cap": "round", "line-join": "round" }, paint: { "line-color": dark ? "#0f1115" : "#ffffff", "line-width": 9 } },
        { id: "route", type: "line", source: "route", layout: { "line-cap": "round", "line-join": "round" }, paint: { "line-color": dark ? "#9aa5ff" : "#2f3bd9", "line-width": 5 } },
        { id: "zones", type: "fill", source: "zones", paint: { "fill-color": ["match", ["get", "kind"], "no_pickup", "#b42318", "#0e7a4b"], "fill-opacity": 0.14 } },
        { id: "zones-line", type: "line", source: "zones", paint: { "line-color": ["match", ["get", "kind"], "no_pickup", "#b42318", "#0e7a4b"], "line-width": 1.5, "line-dasharray": [2, 2] } },
      ],
    };
  }

  onMount(async () => {
    try {
      // MapLibre is the biggest download in the app, so it loads after the screen is already usable.
      const [ml, worker] = await Promise.all([
        import("maplibre-gl"),
        import("maplibre-gl/dist/maplibre-gl-worker.mjs?url"),
        import("maplibre-gl/dist/maplibre-gl.css"),
      ]);
      lib = ml;
      // MapLibre guesses its worker URL from import.meta.url, which breaks once bundled and under tauri://.
      ml.setWorkerUrl(worker.default);
      const dark = (shown = theme.dark);
      const m = new ml.Map({
        container: el,
        style: tiles(dark),
        transformStyle: (_, next) => withOurs(next, dark),
        center: me ? [me.lon, me.lat] : JAKARTA,
        zoom: me ? 15 : 11,
        attributionControl: { compact: true },
        pitchWithRotate: false,
        dragRotate: false,
      });
      m.touchZoomRotate.disableRotation();
      m.on("dragstart", () => (userMoved = true));
      m.on("moveend", () => {
        const c = m.getCenter();
        onmoveend?.({ lat: c.lat, lon: c.lng }, userMoved);
        userMoved = false;
      });
      m.on("load", () => (map = m));
    } catch {
      // No WebGL (old phones, blocklisted GPUs): everything still works from the lists, just without a map.
      failed = true;
    }
  });
  onDestroy(() => map?.remove());

  function marker(key: string, at: Point | null, cls: string, label: string) {
    if (!map || !lib) return;
    if (!at) {
      markers[key]?.remove();
      markers[key] = undefined;
      return;
    }
    if (!markers[key]) {
      const node = document.createElement("div");
      node.className = "fj-marker " + cls;
      node.setAttribute("aria-label", label);
      node.setAttribute("role", "img");
      markers[key] = new lib.Marker({ element: node, anchor: cls === "dropoff" ? "bottom" : "center" }).setLngLat([at.lon, at.lat]).addTo(map);
    } else markers[key]!.setLngLat([at.lon, at.lat]);
  }

  $effect(() => marker("pickup", pin ? null : pickup, "pickup", t("Titik jemput")));
  $effect(() => marker("dropoff", dropoff, "dropoff", t("Tujuan")));
  $effect(() => marker("driver", driver, "driver " + vehicle, t("Driver")));
  $effect(() => marker("me", me, "me", t("Lokasimu")));

  $effect(() => {
    (map?.getSource("route") as GeoJSONSource | undefined)?.setData(routeData);
  });
  $effect(() => {
    (map?.getSource("zones") as GeoJSONSource | undefined)?.setData(zonesData);
  });

  // The theme turned light or dark: swap the base map; ours comes along with the data it has by then.
  $effect(() => {
    const dark = theme.dark;
    if (!map || dark === shown) return;
    shown = dark;
    map.setStyle(tiles(dark), { transformStyle: (_, next) => withOurs(next, dark) });
  });

  const pad = () => ({ top: edge < 40 ? edge : 72, bottom: bottom + edge, left: left + edge, right: edge });

  // The map's padding is the part the panels leave visible; fitBounds adds its own padding on top of it, so it gets none.
  // Then frame whatever matters right now: the route, or the driver and the pickup, or one point.
  $effect(() => {
    if (!map || !lib) return;
    map.setPadding(pad());
    if (pin) return;
    const pts = [pickup, dropoff, driver].filter((p): p is Point => !!p);
    if (route) for (const c of decode(route)) pts.push({ lon: c[0], lat: c[1] });
    if (pts.length === 1) map.easeTo({ center: [pts[0].lon, pts[0].lat], zoom: 16 });
    else if (pts.length > 1) {
      // With exactly 0 px left between the panels, maplibre's fitBounds computes a NaN camera and throws; nothing to frame.
      const c = map.getCanvas(), pd = pad();
      if (!(Math.min(c.clientWidth - pd.left - pd.right, c.clientHeight - pd.top - pd.bottom) > 0)) return;
      const b = new lib.LngLatBounds();
      for (const p of pts) b.extend([p.lon, p.lat]);
      map.fitBounds(b, { maxZoom: 17, duration: 600 });
    }
  });

  export function center(p: Point, zoom = 16) {
    map?.easeTo({ center: [p.lon, p.lat], zoom });
  }
</script>

<div class="map" bind:this={el} style:--bottom="{bottom}px" aria-label={t("Peta")} role="region"></div>
{#if pin}
  <div class="center-pin" style:padding="72px 40px {bottom + 40}px {left + 40}px" aria-hidden="true"><div class="fj-marker pickup"></div></div>
{/if}
{#if failed}
  <p class="nomap muted small">{t("Peta tidak bisa tampil di HP ini, tapi kamu tetap bisa mencari alamat.")}</p>
{/if}

<style>
  .map {
    position: absolute;
    inset: 0;
    background: var(--surface);
  }
  /* MapLibre's attribution, which OpenStreetMap's licence wants visible, sits above the bottom sheet, not behind it. */
  .map :global(.maplibregl-ctrl-bottom-right) {
    bottom: var(--bottom);
  }
  .map :global(.maplibregl-ctrl-attrib) {
    background: var(--bg);
    color: var(--ink-2);
  }
  .map :global(.maplibregl-ctrl-attrib a) {
    color: inherit;
  }
  :global(:root[data-theme="dark"]) .map :global(.maplibregl-ctrl-attrib-button) {
    filter: invert(1);
  }
  /* On one line on small phones too, or it covers the route. */
  @media (max-width: 380px) {
    .map :global(.maplibregl-ctrl-attrib) {
      font-size: 10px;
      white-space: nowrap;
    }
  }
  .nomap {
    position: absolute;
    top: calc(72px + var(--safe-top));
    left: 16px;
    right: 16px;
    padding: 12px;
    background: var(--bg);
    border-radius: 12px;
  }
  .center-pin {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    pointer-events: none;
  }
  :global(.fj-marker) {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    border: 4px solid #fff;
    box-shadow: 0 2px 6px rgb(0 0 0 / 0.35);
  }
  :global(.fj-marker.pickup) {
    background: #2f3bd9;
  }
  :global(.fj-marker.dropoff) {
    width: 18px;
    height: 18px;
    border-radius: 3px;
    background: #16181d;
  }
  :global(.fj-marker.me) {
    width: 18px;
    height: 18px;
    background: #4285f4;
    border-width: 3px;
  }
  :global(.fj-marker.driver) {
    width: 30px;
    height: 30px;
    background: #16181d url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='white' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M5.5 13.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6zM18.5 13.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6zM8.5 16.5h5l3-6H12M14.5 5.5h2l2 11'/%3E%3C/svg%3E") center / 18px no-repeat;
    border-width: 3px;
  }
  :global(.fj-marker.driver.car) {
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='white' stroke-width='2.2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M5 17H3v-4l2-1.5L7.5 7h8l3 4.5 2.5 1V17h-2M9 17h6M7 15a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM17 15a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM5 11.5h13.5M11.5 7v4.5'/%3E%3C/svg%3E");
  }
</style>
