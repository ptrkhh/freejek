// Light, dark, or "auto" (whatever the phone is set to); light unless chosen, saved on this device.
// app.html applies the saved choice before the first paint with the same rule, so a page never flashes the other theme.
export type Theme = "auto" | "light" | "dark";

const saved = localStorage.getItem("theme");
const system = matchMedia("(prefers-color-scheme: dark)");

export const theme = $state({ choice: (saved === "auto" || saved === "dark" ? saved : "light") as Theme, dark: false });

function apply() {
  theme.dark = theme.choice === "dark" || (theme.choice === "auto" && system.matches);
  document.documentElement.dataset.theme = theme.dark ? "dark" : "light";
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme.dark ? "#0f1115" : "#ffffff");
}
apply();
system.addEventListener("change", apply);

export function setTheme(c: Theme) {
  theme.choice = c;
  localStorage.setItem("theme", c);
  apply();
}
