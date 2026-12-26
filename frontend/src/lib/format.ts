import type { PaymentMethod } from "./types";

// The shop's timezone. Dates from the API are UTC; they are shown and
// filtered in shop time, the same timezone the API uses for its reports.
export const SHOP_TZ = "Asia/Jakarta";

const idr = new Intl.NumberFormat("id-ID");

/** 25000 -> "Rp 25.000" */
export const rupiah = (v: number) => `Rp ${idr.format(v)}`;

/** 25000 -> "25.000" */
export const number = (v: number) => idr.format(v);

/** Short money for chart axes: 450000 -> "450rb", 1250000 -> "1,25jt". */
export function rupiahShort(v: number) {
  if (v >= 1_000_000) return `${new Intl.NumberFormat("id-ID", { maximumFractionDigits: 2 }).format(v / 1_000_000)}jt`;
  if (v >= 1_000) return `${idr.format(Math.round(v / 1_000))}rb`;
  return idr.format(v);
}

/** Parses "25.000", "25000" or "Rp 25.000" into 25000. Empty or invalid -> 0. */
export function parseRupiah(s: string): number {
  const digits = s.replace(/[^0-9]/g, "");
  return digits ? Math.min(Number(digits), 1_000_000_000_000) : 0;
}

const dateTimeFmt = new Intl.DateTimeFormat("id-ID", { timeZone: SHOP_TZ, day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
const timeFmt = new Intl.DateTimeFormat("id-ID", { timeZone: SHOP_TZ, hour: "2-digit", minute: "2-digit" });
const dayFmt = new Intl.DateTimeFormat("id-ID", { timeZone: SHOP_TZ, weekday: "long", day: "numeric", month: "long", year: "numeric" });
const isoFmt = new Intl.DateTimeFormat("en-CA", { timeZone: SHOP_TZ, year: "numeric", month: "2-digit", day: "2-digit" });

export const dateTime = (iso: string) => dateTimeFmt.format(new Date(iso));
export const time = (iso: string) => timeFmt.format(new Date(iso));
export const longDate = (iso: string) => dayFmt.format(new Date(iso));

/** Today's date in the shop as YYYY-MM-DD. */
export const todayISO = () => isoFmt.format(new Date());

/** YYYY-MM-DD plus n days (calendar arithmetic, no timezone involved). */
export function addDays(isoDate: string, n: number) {
  const d = new Date(`${isoDate}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}

/** "2026-12-21" -> "21 Des" (or "Sen 21" when withWeekday). */
export function shortDay(isoDate: string, withWeekday = false) {
  const d = new Date(`${isoDate}T12:00:00Z`);
  return new Intl.DateTimeFormat("id-ID", { timeZone: "UTC", day: "numeric", ...(withWeekday ? { weekday: "short" } : { month: "short" }) }).format(d);
}

export function dayLong(isoDate: string) {
  return new Intl.DateTimeFormat("id-ID", { timeZone: "UTC", weekday: "long", day: "numeric", month: "long" }).format(new Date(`${isoDate}T12:00:00Z`));
}

export const paymentLabel: Record<PaymentMethod, string> = { cash: "Tunai", qris: "QRIS", transfer: "Transfer" };

export function initials(name: string) {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join("");
}

export function greeting(d = new Date()) {
  const h = Number(new Intl.DateTimeFormat("en-GB", { timeZone: SHOP_TZ, hour: "numeric", hour12: false }).format(d));
  if (h < 11) return "Selamat pagi";
  if (h < 15) return "Selamat siang";
  if (h < 19) return "Selamat sore";
  return "Selamat malam";
}
