import { expect, type APIRequestContext, type Page } from "@playwright/test";

// Public demo accounts created by the API seed (see backend/internal/seed).
export const OWNER = { email: "pemilik@stokkasir.test", password: "demo12345" };
export const CASHIER = { email: "kasir@stokkasir.test", password: "demo12345" };

const API = process.env.E2E_API_URL ?? "http://localhost:8081";

export async function signIn(page: Page, who: typeof OWNER) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(who.email);
  await page.getByLabel("Kata sandi").fill(who.password);
  await page.getByRole("button", { name: "Masuk", exact: true }).click();
  await expect(page).not.toHaveURL(/\/login/);
}

/** A code that is unique per run, so each test works on its own product. */
export const uid = () => Date.now().toString(36).toUpperCase().slice(-6);

/** Creates a product with stock through the API (faster than the UI) and returns it. */
export async function makeProduct(request: APIRequestContext, opts: { name: string; price: number; stock: number }) {
  const login = await request.post(`${API}/api/auth/login`, { data: OWNER });
  const { token } = await login.json();
  const headers = { Authorization: `Bearer ${token}` };
  const sku = `E2E-${uid()}${Math.floor(Math.random() * 90 + 10)}`;
  const res = await request.post(`${API}/api/products`, {
    headers,
    data: { sku, name: opts.name, sell_price: opts.price, cost_price: Math.round(opts.price * 0.7), min_stock: 2, unit: "pcs" },
  });
  expect(res.status()).toBe(201);
  const product = await res.json();
  if (opts.stock > 0) {
    const s = await request.post(`${API}/api/stock/movements`, { headers, data: { product_id: product.id, type: "in", qty: opts.stock } });
    expect(s.status()).toBe(201);
  }
  return { ...product, sku } as { id: number; sku: string; name: string };
}
