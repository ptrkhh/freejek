<script lang="ts" module>
  // 24px line icons, drawn for this app so no icon font downloads.
  const paths = {
    search: "M11 4a7 7 0 1 0 0 14a7 7 0 1 0 0-14zM20 20l-4-4",
    pin: "M12 21s-7-6.2-7-11.5a7 7 0 0 1 14 0C19 14.8 12 21 12 21zM12 7.5a2 2 0 1 0 0 4a2 2 0 1 0 0-4z",
    flag: "M5 21V4h11l-2 4 2 4H5",
    home: "M4 10.5 12 4l8 6.5V20h-5.5v-6h-5v6H4z",
    work: "M4 8h16v11H4zM9 8V5h6v3M4 13h16",
    clock: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM12 7.5V12l3 2",
    calendar: "M4 6h16v14H4zM4 10.5h16M8.5 3.5V8M15.5 3.5V8",
    heart: "M12 20s-7.5-4.6-7.5-10a4.3 4.3 0 0 1 7.5-2.6 4.3 4.3 0 0 1 7.5 2.6c0 5.4-7.5 10-7.5 10z",
    user: "M12 4a4 4 0 1 0 0 8a4 4 0 1 0 0-8zM4 20.5c1.5-3.5 4.5-5 8-5s6.5 1.5 8 5",
    chat: "M4 5h16v11H9l-5 4z",
    phone: "M6.6 3.5h3l1.5 4-2 1.3a11 11 0 0 0 6.1 6.1l1.3-2 4 1.5v3a2 2 0 0 1-2.2 2A17 17 0 0 1 4.6 5.7a2 2 0 0 1 2-2.2z",
    share: "M12 15V3M7.5 7.5 12 3l4.5 4.5M5 13v7h14v-7",
    shield: "M12 3l7 3v5.5c0 4.5-3 8-7 9.5-4-1.5-7-5-7-9.5V6zM12 8v4M12 15h.01",
    x: "M6 6l12 12M18 6 6 18",
    right: "M9 6l6 6-6 6",
    back: "M19 12H5M11 6l-6 6 6 6",
    check: "M5 12.5l4.5 4.5L19 7",
    bike: "M5.5 13.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6zM18.5 13.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6zM8.5 16.5h5l3-6H12M14.5 5.5h2l2 11",
    car: "M5 17H3v-4l2-1.5L7.5 7h8l3 4.5 2.5 1V17h-2M9 17h6M7 15a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM17 15a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM5 11.5h13.5M11.5 7v4.5",
    cash: "M3 7h18v10H3zM12 9.5a2.5 2.5 0 1 0 0 5a2.5 2.5 0 1 0 0-5z",
    qr: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h3v3h-3zM17 17h3v3h-3z",
    locate: "M12 5a7 7 0 1 0 0 14a7 7 0 1 0 0-14zM12 2v3M12 19v3M2 12h3M19 12h3M12 10.5a1.5 1.5 0 1 0 0 3a1.5 1.5 0 1 0 0-3z",
    up: "M7 10v10H4V10zM7 10l4-7c1.5 0 2.5 1 2.2 2.5L12.5 9H19a2 2 0 0 1 2 2.3l-1.2 6.7a2 2 0 0 1-2 1.7H7",
    menu: "M4 7h16M4 12h16M4 17h16",
    info: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM12 11v5M12 7.5h.01",
    alert: "M12 4 2.5 20h19zM12 10v4M12 17h.01",
    bell: "M6 16v-5a6 6 0 0 1 12 0v5l1.5 2h-15zM10 20.5a2 2 0 0 0 4 0",
    moon: "M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z",
    globe: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM3 12h18M12 3c3 3.5 3 14.5 0 18M12 3c-3 3.5-3 14.5 0 18",
    logout: "M15 4h4v16h-4M10 8l-4 4 4 4M6 12h10",
    trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13",
    send: "M4 12 20 4l-6 16-3-7z",
    wallet: "M4 7h16v12H4zM4 7l11-3v3M16 13h1",
    doc: "M7 3h7l5 5v13H7zM14 3v5h5",
    camera: "M4 8h4l1.5-2h5L16 8h4v11H4zM12 10.5a3 3 0 1 0 0 6a3 3 0 1 0 0-6z",
    nav: "M12 3l7 18-7-4-7 4z",
    plus: "M12 5v14M5 12h14",
    power: "M12 3v8M6.3 7a8 8 0 1 0 11.4 0",
    ban: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM5.6 5.6l12.8 12.8",
    chart: "M4 20V10M10 20V4M16 20v-7M22 20H2",
  };
  export type IconName = keyof typeof paths;
</script>

<script lang="ts">
  let { name, size = 24, label, flip = false }: { name: IconName; size?: number; label?: string; flip?: boolean } = $props();
</script>

<svg
  width={size}
  height={size}
  viewBox="0 0 24 24"
  fill="none"
  stroke="currentColor"
  stroke-width="2"
  stroke-linecap="round"
  stroke-linejoin="round"
  role={label ? "img" : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : "true"}
  style={flip ? "transform: rotate(180deg)" : undefined}><path d={paths[name]} /></svg>

<style>
  svg {
    flex: none;
    display: block;
  }
</style>
