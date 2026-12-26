import { expect, test } from "@playwright/test";
import { CASHIER, OWNER, makeProduct, signIn, uid } from "./helpers";

test.describe("Cashier screen", () => {
  test("sells by SKU scan, gives change, prints a receipt and lowers stock", async ({ page, request }) => {
    const p = await makeProduct(request, { name: `Teh Uji ${uid()}`, price: 4_500, stock: 10 });
    await signIn(page, CASHIER);
    await expect(page.getByRole("list", { name: "Daftar produk" })).toBeVisible();

    const search = page.getByLabel("Cari produk atau scan barcode");
    await expect(search).toBeFocused();
    // A scanner types the code and presses Enter; twice means qty 2.
    await search.fill(p.sku);
    await search.press("Enter");
    await search.fill(p.sku);
    await search.press("Enter");

    const cart = page.getByRole("form", { name: "Keranjang" });
    await expect(cart.getByLabel(`Jumlah ${p.name}`)).toHaveValue("2");
    await expect(page.getByTestId("pos-total")).toHaveText("Rp 9.000");

    // Not enough cash: the pay button stays disabled and the shortfall is shown.
    await cart.getByLabel("Uang diterima").fill("5000");
    await expect(cart.getByText("Uang kurang")).toBeVisible();
    await expect(cart.getByRole("button", { name: /^Bayar/ })).toBeDisabled();

    await cart.getByRole("button", { name: "10.000" }).click();
    await expect(page.getByTestId("pos-change")).toHaveText("Rp 1.000");
    await cart.getByRole("button", { name: "Bayar Rp 9.000" }).click();

    const dialog = page.getByRole("dialog", { name: "Transaksi berhasil" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText(/TRX-\d{8}-\d{4}/)).toBeVisible();
    await expect(dialog.getByText("Rp 1.000").first()).toBeVisible();
    await dialog.getByRole("button", { name: "Transaksi baru" }).click();
    await expect(page.getByTestId("pos-total")).toHaveText("Rp 0");

    // Stock went from 10 to 8.
    await search.fill(p.name);
    await expect(page.getByRole("button", { name: new RegExp(`${p.name}.*stok 8`) })).toBeVisible();
  });

  test("cannot add more than the stock and shows sold-out products as disabled", async ({ page, request }) => {
    const few = await makeProduct(request, { name: `Roti Uji ${uid()}`, price: 12_000, stock: 2 });
    const none = await makeProduct(request, { name: `Susu Uji ${uid()}`, price: 6_000, stock: 0 });
    await signIn(page, CASHIER);
    await expect(page.getByRole("list", { name: "Daftar produk" })).toBeVisible();

    await page.getByLabel("Cari produk atau scan barcode").fill("Uji");
    await expect(page.getByRole("button", { name: new RegExp(`${none.name}.*habis`) })).toBeDisabled();

    const card = page.getByRole("button", { name: new RegExp(`^${few.name}`) });
    await card.click();
    await card.click();
    await card.click();
    await expect(page.getByRole("alert")).toContainText(`Stok ${few.name} tinggal 2`);
    await expect(page.getByLabel(`Jumlah ${few.name}`)).toHaveValue("2");
    await expect(page.getByRole("button", { name: `Tambah ${few.name}` })).toBeDisabled();
  });

  test("QRIS payment needs no cash and the owner can void it, returning the stock", async ({ page, request }) => {
    const p = await makeProduct(request, { name: `Gula Uji ${uid()}`, price: 17_500, stock: 5 });
    await signIn(page, OWNER);
    await page.goto("/kasir");
    await expect(page.getByRole("list", { name: "Daftar produk" })).toBeVisible();

    await page.getByLabel("Cari produk atau scan barcode").fill(p.sku);
    await page.getByLabel("Cari produk atau scan barcode").press("Enter");
    await page.getByText("QRIS", { exact: true }).click();
    await page.getByRole("button", { name: "Bayar Rp 17.500" }).click();
    const dialog = page.getByRole("dialog", { name: "Transaksi berhasil" });
    const number = (await dialog.getByText(/TRX-\d{8}-\d{4}/).textContent())!.trim();
    await dialog.getByRole("button", { name: "Transaksi baru" }).click();

    await page.goto("/transaksi");
    await page.getByLabel("Cari nomor transaksi").fill(number);
    await page.getByRole("button", { name: new RegExp(number) }).click();
    const detail = page.getByRole("dialog", { name: number });
    await detail.getByRole("button", { name: "Batalkan transaksi" }).click();
    await detail.getByRole("button", { name: "Ya, batalkan" }).click();
    await expect(detail.getByText("Tulis alasan pembatalan (minimal 3 karakter)")).toBeVisible();
    await detail.getByLabel("Alasan pembatalan").fill("Pembeli batal");
    await detail.getByRole("button", { name: "Ya, batalkan" }).click();
    await expect(detail.getByText("DIBATALKAN")).toBeVisible();
    await expect(detail.getByText("Alasan: Pembeli batal")).toBeVisible();

    await page.goto(`/stok?product=${p.id}`);
    await expect(page.getByText("Stok sekarang 5 pcs")).toBeVisible();
    await expect(page.getByRole("cell", { name: "Batal transaksi" })).toBeVisible();
  });
});
