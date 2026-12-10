export const toasts = $state<{ id: number; text: string }[]>([]);

export function toast(text: string) {
  const id = Math.random();
  toasts.push({ id, text });
  setTimeout(() => {
    const i = toasts.findIndex((x) => x.id === id);
    if (i >= 0) toasts.splice(i, 1);
  }, 4500);
}
