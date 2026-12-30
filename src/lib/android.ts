/** The Android app's native side (MainActivity.kt), absent everywhere else: a service that reports the driver's position
 * and rings for orders while another app is in front, when this page is paused. */
type Android = {
  online(origin: string, key: string): void;
  offline(): void;
  /** Whether the driver screen is open. It rings by itself, so the service then only reports the position. */
  watching(on: boolean): void;
  /** Whether notifications are allowed, so orders ring behind other apps. The first test version lacks it. */
  rings?(): boolean;
  /** Opens a link in the app it belongs to: the dialer, WhatsApp, Maps, the browser. */
  open(url: string): void;
};

export const android = (window as { FreejekAndroid?: Android }).FreejekAndroid;
