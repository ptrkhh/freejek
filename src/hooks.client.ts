import type { HandleClientError } from "@sveltejs/kit/hooks";
import { version } from "$app/env";
import { fj } from "#lib/api.ts";

// A crash on someone's phone reaches the server log with its stack; the error page offers a reload.
export const handleError: HandleClientError = ({ kind, error, event }) => {
  if (kind !== "unknown") return; // 404s and the app's own errors are expected
  const e = error instanceof Error ? error : new Error(String(error));
  fj("error", { message: e.message || e.name, stack: e.stack ?? "", path: event.url.pathname, version }).catch(() => {});
};
