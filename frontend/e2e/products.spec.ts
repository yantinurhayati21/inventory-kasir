import { expect, test } from "@playwright/test";
import { OWNER, signIn, uid } from "./helpers";

test.describe("Products and stock", () => {
  test("owner adds a product, gets field errors first, then receives stock", async ({ page }) => {
    const id = uid();
    const name = `Kerupuk Uji ${id}`;
    await signIn(page, OWNER);
    await page.goto("/produk");
    await page.getByRole("button", { name: "Tambah produk" }).click();

    const dialog = page.getByRole("dialog", { name: "Tambah produk" });
    await dialog.getByRole("button", { name: "Simpan produk" }).click();
    await expect(dialog.getByText("Isi nama produk")).toBeVisible();
    await expect(dialog.getByText("Isi SKU")).toBeVisible();
    await expect(dialog.getByLabel("Nama produk")).toBeFocused();

    await dialog.getByLabel("Nama produk").fill(name);
    await dialog.getByLabel("SKU").fill(`krp-${id}`);
    await dialog.getByLabel("Harga modal").fill("4000");
    await dialog.getByLabel("Harga jual").fill("5500");
    await expect(dialog.getByText("Margin 27%")).toBeVisible();
    await dialog.getByRole("button", { name: "Simpan produk" }).click();
    await expect(dialog).toBeHidden();

    await page.getByLabel("Cari produk").fill(name);
    const row = page.getByRole("row", { name: new RegExp(name) });
    await expect(row).toContainText(`KRP-${id}`);
    await expect(row).toContainText("Habis");

    // Same SKU again is rejected by the server and shown on the field.
    await page.getByRole("button", { name: "Tambah produk" }).click();
    await dialog.getByLabel("Nama produk").fill("Duplikat");
    await dialog.getByLabel("SKU").fill(`KRP-${id}`);
    await dialog.getByLabel("Harga jual").fill("1000");
    await dialog.getByRole("button", { name: "Simpan produk" }).click();
    await expect(dialog.getByText("SKU sudah dipakai produk lain")).toBeVisible();
    await dialog.getByRole("button", { name: "Batal" }).click();

    await row.getByRole("link", { name: `Atur stok ${name}` }).click();
    await expect(page).toHaveURL(/\/stok\?product=\d+/);
    await page.getByLabel("Jumlah masuk").fill("30");
    await expect(page.getByText("Stok akan menjadi 30 pcs")).toBeVisible();
    await page.getByRole("button", { name: "Simpan" }).click();
    await expect(page.getByRole("status")).toContainText("Stok sekarang 30 pcs");

    // A correction needs a reason and cannot go below zero.
    await page.getByRole("radio", { name: "Penyesuaian" }).click();
    await page.getByLabel("Selisih").fill("-40");
    await page.getByLabel("Keterangan").fill("Opname");
    await page.getByRole("button", { name: "Simpan" }).click();
    await expect(page.getByText("Stok sekarang 30, tidak bisa dikurangi 40")).toBeVisible();
    await page.getByLabel("Selisih").fill("-2");
    await page.getByRole("button", { name: "Simpan" }).click();
    await expect(page.getByRole("status")).toContainText("Stok sekarang 28 pcs");
  });
});
