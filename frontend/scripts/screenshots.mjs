// Takes clean, same-size screenshots for the README and the portfolio.
// Needs the API (with fresh demo data) and the dev server running.
// Usage: node scripts/screenshots.mjs   (set PW_CHANNEL=msedge to use the installed Edge)
import { chromium } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const base = process.env.E2E_BASE_URL ?? "http://localhost:5174";
const out = fileURLToPath(new URL("../../docs/screenshots/", import.meta.url));
await mkdir(out, { recursive: true });

const browser = await chromium.launch({ channel: process.env.PW_CHANNEL || undefined });
const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, timezoneId: "Asia/Jakarta", locale: "id-ID" });
const page = await context.newPage();
const shot = (name) => page.screenshot({ path: `${out}${name}.png` });
const settle = async () => {
  await page.waitForLoadState("networkidle");
  await page.mouse.move(0, 0);
  await page.waitForTimeout(300);
};

await page.goto(`${base}/login`);
await settle();
await shot("01-login");

// Owner: dashboard, products, stock
await page.getByRole("button", { name: /Masuk sebagai Pemilik/ }).click();
await page.getByText("Omzet harian").waitFor();
await settle();
await shot("02-dashboard");

await page.goto(`${base}/produk`);
await page.locator("tbody tr").first().waitFor();
await settle();
await shot("05-products");

await page.goto(`${base}/stok`);
await page.locator("tbody tr").first().waitFor();
await settle();
await shot("06-stock-ledger");

// Cashier: a cart in progress, then the receipt
await page.getByRole("button", { name: "Keluar" }).click();
await page.getByRole("button", { name: /Masuk sebagai Kasir/ }).click();
const search = page.getByLabel("Cari produk atau scan barcode");
await page.getByRole("list", { name: "Daftar produk" }).waitFor();
for (const [name, times] of [["Mi Instan Goreng", 3], ["Telur Ayam", 6], ["Kopi Sachet Susu", 2], ["Minyak Goreng 1L", 1]]) {
  for (let i = 0; i < times; i++) await page.getByRole("button", { name: new RegExp(`^${name},`) }).click();
}
await page.getByRole("button", { name: "50.000" }).click();
await settle();
await search.focus();
await shot("03-pos");

await page.getByRole("button", { name: /^Bayar Rp/ }).click();
await page.getByRole("dialog", { name: "Transaksi berhasil" }).waitFor();
await settle();
await shot("04-receipt");
await page.getByRole("button", { name: "Transaksi baru" }).click();

// Phone: the cashier screen with the cart bar
await page.setViewportSize({ width: 390, height: 844 });
await page.reload();
await page.getByRole("list", { name: "Daftar produk" }).waitFor();
await page.getByRole("button", { name: /^Air Mineral 600ml,/ }).click();
await page.getByRole("button", { name: /^Teh Botol 350ml,/ }).click();
await page.evaluate(() => window.scrollTo(0, 0));
await settle();
await shot("07-mobile-pos");

await browser.close();
console.log(`Saved screenshots to ${out}`);
