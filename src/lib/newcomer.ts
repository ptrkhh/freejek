// For someone's first order: the browser they arrive in, and the order they place before they have an account.

/** Whether this is another app's built-in browser, which can't install Freejek or notify, and which shares no sign-in
 * with Chrome or Safari. "wv" is any Android app's; the names are Instagram, Threads and Facebook, also on iPhones. */
export const builtIn = (userAgent: string) => /; wv\)|\bInstagram |\bBarcelona |\bFBA[NV]\//.test(userAgent);

type Asked = { service: string; driver: string; at?: string };
type Priced = { service: string; fare: number; surge: number };

/** What the button of an order says it costs; a ride for later leaves out how busy it is now. */
export function price(order: Asked, options: Priced[]): number | undefined {
  const o = options.find((o) => o.service === order.service);
  return o && (order.at ? o.fare - o.surge : o.fare);
}

/** Whether an order sent by the sign-up button is still what the rider agreed to there: the same vehicle, their driver
 * still asked first, and no dearer. */
export const asShown = (then: Asked & { fare: number }, now: Asked, options: Priced[]) =>
  now.service === then.service && !now.driver === !then.driver && (price(now, options) ?? Infinity) <= then.fare;
