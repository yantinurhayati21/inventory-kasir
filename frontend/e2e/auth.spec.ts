import { expect, test } from "@playwright/test";
import { CASHIER, OWNER, signIn } from "./helpers";

test.describe("Sign in and roles", () => {
  test("owner lands on the dashboard @smoke", async ({ page }) => {
    await signIn(page, OWNER);
    await expect(page).toHaveURL("/");
    await expect(page.getByRole("heading", { level: 1 })).toContainText(/Selamat (pagi|siang|sore|malam)/);
    await expect(page.getByText("Omzet harian")).toBeVisible();
    await expect(page.getByRole("img", { name: /Grafik omzet harian/ })).toBeVisible();
  });

  test("cashier lands on the cashier screen and cannot open owner pages @smoke", async ({ page }) => {
    await signIn(page, CASHIER);
    await expect(page).toHaveURL("/kasir");
    await expect(page.getByLabel("Cari produk atau scan barcode")).toBeVisible();

    for (const path of ["/", "/produk", "/stok", "/pengguna"]) {
      await page.goto(path);
      await expect(page).toHaveURL("/kasir");
    }
  });

  test("wrong password shows an error and stays on sign in", async ({ page }) => {
    await page.goto("/login");
    await page.getByLabel("Email").fill(OWNER.email);
    await page.getByLabel("Kata sandi").fill("salah-sekali");
    await page.getByRole("button", { name: "Masuk", exact: true }).click();
    await expect(page.getByRole("alert")).toHaveText("Email atau kata sandi salah");
    await expect(page).toHaveURL(/\/login/);
  });

  test("signed-out visitors are sent to sign in, then back", async ({ page }) => {
    await page.goto("/stok");
    await expect(page).toHaveURL(/\/login/);
    await page.getByRole("button", { name: /Masuk sebagai Pemilik/ }).click();
    await expect(page).toHaveURL("/stok");
  });
});
