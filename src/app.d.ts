declare global {
  namespace App {
    interface PageState {
      /** The step of an order this history entry is, and how many entries it is from the start (routes/+page.svelte). */
      at?: "search" | "pin" | "quote";
      depth?: number;
    }
  }
}
export {};
