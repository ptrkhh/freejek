import en from "./i18n/en.json";

// Indonesian is written in the code itself (gettext style); other languages map those strings.
// Riders are addressed as "kamu", drivers as "Anda".
export type Locale = "id" | "en";
const dicts: Record<Locale, Record<string, string>> = { id: {}, en };

const saved = localStorage.getItem("locale");
// Indonesian by default even on English-language phones, which are common in Indonesia.
export const lang = $state({ locale: (saved === "en" ? "en" : "id") as Locale });

export function setLocale(l: Locale) {
  lang.locale = l;
  localStorage.setItem("locale", l);
  document.documentElement.lang = l;
}

/** Translates an Indonesian UI string; {1}, {2}… are filled from args. */
export function t(s: string, ...args: (string | number)[]): string {
  const out = dicts[lang.locale][s] ?? s;
  return args.length ? out.replace(/\{(\d)\}/g, (_, i) => String(args[i - 1] ?? "")) : out;
}
