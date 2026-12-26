import { useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../lib/api";
import type { PaymentMethod, Product, Sale, ShortItem } from "../lib/types";
import { number, paymentLabel, rupiah } from "../lib/format";
import { Receipt } from "../components/Receipt";
import { Button, cx, EmptyState, ErrorState, MoneyInput, Modal, Spinner } from "../components/ui";

interface Line {
  product: Product;
  qty: number;
}

const NOTES = [2_000, 5_000, 10_000, 20_000, 50_000, 100_000];

/** The two or three banknote amounts a customer is likely to hand over for this total. */
function quickCash(total: number) {
  const out = new Set<number>();
  for (const n of NOTES) if (n > total && out.size < 3) out.add(n);
  if (out.size < 3) out.add(Math.ceil((total + 1) / 50_000) * 50_000);
  if (out.size < 3) out.add(Math.ceil((total + 1) / 100_000) * 100_000);
  return [...out].filter((n) => n > total).slice(0, 3);
}

export function PosPage() {
  const qc = useQueryClient();
  const products = useQuery({ queryKey: ["products", "pos"], queryFn: () => api.allProducts() });

  const [search, setSearch] = useState("");
  const [categoryId, setCategoryId] = useState<number | null>(null);
  const [lines, setLines] = useState<Line[]>([]);
  const [discount, setDiscount] = useState(0);
  const [method, setMethod] = useState<PaymentMethod>("cash");
  const [cash, setCash] = useState(0);
  const [notice, setNotice] = useState<{ tone: "info" | "error"; text: string; items?: ShortItem[] } | null>(null);
  const [receipt, setReceipt] = useState<Sale | null>(null);
  const [cartOpen, setCartOpen] = useState(false); // mobile cart sheet
  const searchRef = useRef<HTMLInputElement>(null);

  const all = products.data?.items ?? [];
  const categories = useMemo(() => {
    const m = new Map<number, string>();
    for (const p of all) if (p.category) m.set(p.category.id, p.category.name);
    return [...m].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
  }, [all]);

  const visible = useMemo(() => {
    const q = search.trim().toLowerCase();
    return all.filter(
      (p) =>
        (categoryId === null || p.category?.id === categoryId) &&
        (!q || p.name.toLowerCase().includes(q) || p.sku.toLowerCase().includes(q) || p.barcode.includes(q)),
    );
  }, [all, search, categoryId]);

  const subtotal = lines.reduce((s, l) => s + l.qty * l.product.sell_price, 0);
  const total = Math.max(0, subtotal - discount);
  const itemCount = lines.reduce((s, l) => s + l.qty, 0);
  const short = method === "cash" ? Math.max(0, total - cash) : 0;
  const discountError = discount > subtotal && subtotal > 0 ? "Diskon lebih besar dari subtotal" : "";

  // Keep cart lines in step with fresh product data (price or stock may change).
  useEffect(() => {
    if (!products.data) return;
    const byId = new Map(products.data.items.map((p) => [p.id, p]));
    setLines((ls) => ls.flatMap((l) => (byId.has(l.product.id) ? [{ ...l, product: byId.get(l.product.id)! }] : [])));
  }, [products.data]);

  useEffect(() => {
    searchRef.current?.focus();
    const onKey = (e: globalThis.KeyboardEvent) => {
      // "/" or F2 jumps to the search box, like most cashier software.
      const t = e.target as HTMLElement;
      if (e.key === "F2" || (e.key === "/" && !["INPUT", "TEXTAREA", "SELECT"].includes(t.tagName))) {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  function add(p: Product, n = 1) {
    setNotice(null);
    const inCart = lines.find((l) => l.product.id === p.id)?.qty ?? 0;
    if (p.stock <= 0) {
      setNotice({ tone: "error", text: `${p.name} sedang habis.` });
      return;
    }
    if (inCart + n > p.stock) {
      setNotice({ tone: "error", text: `Stok ${p.name} tinggal ${number(p.stock)} ${p.unit}.` });
      return;
    }
    setLines((ls) => (inCart ? ls.map((l) => (l.product.id === p.id ? { ...l, qty: l.qty + n } : l)) : [...ls, { product: p, qty: n }]));
  }

  function setQty(id: number, qty: number) {
    setLines((ls) => ls.flatMap((l) => (l.product.id !== id ? [l] : qty <= 0 ? [] : [{ ...l, qty: Math.min(qty, l.product.stock) }])));
  }

  function onSearchKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Escape") setSearch("");
    if (e.key !== "Enter") return;
    e.preventDefault();
    const q = search.trim().toLowerCase();
    if (!q) return;
    if (!products.data) {
      // Scanned before the product list arrived: keep the code so Enter can be pressed again.
      setNotice({ tone: "info", text: "Daftar produk masih dimuat. Tekan Enter lagi sebentar." });
      return;
    }
    // A barcode scanner types the code and presses Enter.
    const exact = all.find((p) => p.barcode === q || p.sku.toLowerCase() === q);
    const pick = exact ?? (visible.length === 1 ? visible[0] : undefined);
    if (pick) {
      add(pick);
      setSearch("");
    } else {
      setNotice({ tone: "info", text: visible.length ? "Pilih salah satu produk di bawah." : `Tidak ada produk untuk "${search.trim()}".` });
    }
  }

  function reset() {
    setLines([]);
    setDiscount(0);
    setCash(0);
    setMethod("cash");
    setNotice(null);
  }

  const checkout = useMutation({
    mutationFn: () =>
      api.checkout({
        items: lines.map((l) => ({ product_id: l.product.id, qty: l.qty })),
        discount,
        payment_method: method,
        cash_paid: method === "cash" ? cash : 0,
      }),
    onSuccess: (sale) => {
      setReceipt(sale);
      setCartOpen(false);
      reset();
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["sales"] });
      void qc.invalidateQueries({ queryKey: ["summary"] });
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === "insufficient_stock") {
        // Someone else sold these first: cap each line at what is left.
        setLines((ls) =>
          ls.flatMap((l) => {
            const s = err.items.find((i) => i.product_id === l.product.id);
            if (!s) return [l];
            return s.available > 0 ? [{ product: { ...l.product, stock: s.available }, qty: s.available }] : [];
          }),
        );
        setNotice({ tone: "error", text: "Stok berubah sebelum transaksi tersimpan. Keranjang sudah disesuaikan, periksa lalu bayar lagi.", items: err.items });
        void qc.invalidateQueries({ queryKey: ["products"] });
      } else {
        const fields = err instanceof ApiError ? Object.values(err.fields) : [];
        setNotice({ tone: "error", text: fields[0] ?? (err instanceof Error ? err.message : "Transaksi gagal disimpan.") });
      }
    },
  });

  function onPay(e?: FormEvent) {
    e?.preventDefault();
    if (!lines.length || short > 0 || discountError || checkout.isPending) return;
    checkout.mutate();
  }

  const cartPanel = (
    <form onSubmit={onPay} className="flex h-full flex-col" aria-label="Keranjang">
      <div className="flex items-center justify-between border-b border-stone-200 px-4 py-3">
        <h2 className="font-semibold">
          Keranjang {itemCount > 0 && <span className="font-normal text-stone-500">· {number(itemCount)} barang</span>}
        </h2>
        {lines.length > 0 && (
          <button type="button" onClick={reset} className="text-sm font-medium text-stone-500 hover:text-red-700">
            Kosongkan
          </button>
        )}
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {lines.length === 0 ? (
          <EmptyState icon="cart" title="Keranjang kosong" text="Scan barcode atau klik produk untuk menambahkan." />
        ) : (
          <ul className="divide-y divide-stone-100">
            {lines.map((l) => (
              <li key={l.product.id} className="px-4 py-3">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="text-sm font-medium text-stone-900">{l.product.name}</p>
                    <p className="text-xs text-stone-500 tabular-nums">
                      {rupiah(l.product.sell_price)} / {l.product.unit}
                    </p>
                  </div>
                  <p className="text-sm font-semibold tabular-nums">{rupiah(l.qty * l.product.sell_price)}</p>
                </div>
                <div className="mt-2 flex items-center gap-1.5">
                  <QtyButton label={`Kurangi ${l.product.name}`} onClick={() => setQty(l.product.id, l.qty - 1)} icon="minus" />
                  <input
                    aria-label={`Jumlah ${l.product.name}`}
                    inputMode="numeric"
                    value={l.qty}
                    onChange={(e) => setQty(l.product.id, Number(e.target.value.replace(/\D/g, "")) || 0)}
                    onFocus={(e) => e.target.select()}
                    className="h-8 w-12 rounded-md border-0 text-center text-sm tabular-nums ring-1 ring-stone-300 focus:ring-2 focus:ring-brand-600 focus:outline-none"
                  />
                  <QtyButton label={`Tambah ${l.product.name}`} onClick={() => add(l.product)} icon="plus" disabled={l.qty >= l.product.stock} />
                  {l.qty >= l.product.stock && <span className="ml-1 text-xs text-amber-700">Stok maksimal</span>}
                  <button
                    type="button"
                    onClick={() => setQty(l.product.id, 0)}
                    className="ml-auto rounded-md p-1.5 text-stone-400 hover:bg-red-50 hover:text-red-700"
                    aria-label={`Hapus ${l.product.name}`}
                  >
                    <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                      <path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4h6v3" />
                    </svg>
                  </button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>

      <div className="space-y-3 border-t border-stone-200 bg-stone-50/60 px-4 py-4">
        <div className="flex items-center justify-between text-sm">
          <span className="text-stone-600">Subtotal</span>
          <span className="tabular-nums">{rupiah(subtotal)}</span>
        </div>
        <div className="flex items-center justify-between gap-3">
          <label htmlFor="pos-discount" className="text-sm text-stone-600">
            Diskon
          </label>
          <div className="w-36">
            <MoneyInput id="pos-discount" value={discount} onChange={setDiscount} aria-invalid={!!discountError} aria-describedby={discountError ? "pos-discount-err" : undefined} className="py-1.5 text-right" />
          </div>
        </div>
        {discountError && (
          <p id="pos-discount-err" className="text-right text-xs text-red-700">
            {discountError}
          </p>
        )}
        <div className="flex items-baseline justify-between border-t border-stone-200 pt-3">
          <span className="font-semibold">Total</span>
          <span className="text-2xl font-semibold tracking-tight" data-testid="pos-total">
            {rupiah(total)}
          </span>
        </div>

        <fieldset>
          <legend className="sr-only">Metode pembayaran</legend>
          <div className="grid grid-cols-3 gap-1 rounded-lg bg-stone-200/70 p-1">
            {(["cash", "qris", "transfer"] as const).map((m) => (
              <label
                key={m}
                className={cx(
                  "cursor-pointer rounded-md py-1.5 text-center text-sm font-medium transition-colors has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-brand-600",
                  method === m ? "bg-white text-stone-900 shadow-sm" : "text-stone-600 hover:text-stone-900",
                )}
              >
                <input type="radio" name="method" value={m} checked={method === m} onChange={() => setMethod(m)} className="sr-only" />
                {paymentLabel[m]}
              </label>
            ))}
          </div>
        </fieldset>

        {method === "cash" ? (
          <div className="space-y-2">
            <div className="flex items-center justify-between gap-3">
              <label htmlFor="pos-cash" className="text-sm text-stone-600">
                Uang diterima
              </label>
              <div className="w-40">
                <MoneyInput id="pos-cash" value={cash} onChange={setCash} className="py-1.5 text-right font-medium" />
              </div>
            </div>
            <div className="flex flex-wrap justify-end gap-1.5">
              <CashChip onClick={() => setCash(total)} disabled={!total}>
                Uang pas
              </CashChip>
              {total > 0 &&
                quickCash(total).map((n) => (
                  <CashChip key={n} onClick={() => setCash(n)}>
                    {number(n)}
                  </CashChip>
                ))}
            </div>
            <div className="flex items-center justify-between text-sm" aria-live="polite">
              {short > 0 && cash > 0 ? (
                <>
                  <span className="text-red-700">Uang kurang</span>
                  <span className="font-semibold text-red-700 tabular-nums">{rupiah(short)}</span>
                </>
              ) : (
                <>
                  <span className="text-stone-600">Kembalian</span>
                  <span className="text-lg font-semibold tabular-nums" data-testid="pos-change">
                    {rupiah(cash >= total ? cash - total : 0)}
                  </span>
                </>
              )}
            </div>
          </div>
        ) : (
          <p className="rounded-lg bg-sky-50 px-3 py-2 text-sm text-sky-900 ring-1 ring-sky-200">
            Pastikan pembayaran {paymentLabel[method]} sebesar <strong className="tabular-nums">{rupiah(total)}</strong> sudah masuk sebelum menekan Bayar.
          </p>
        )}

        <Button type="submit" className="w-full py-3 text-base" disabled={!lines.length || short > 0 || !!discountError} loading={checkout.isPending}>
          {lines.length ? `Bayar ${rupiah(total)}` : "Bayar"}
        </Button>
      </div>
    </form>
  );

  return (
    <div className="lg:flex lg:h-dvh">
      <main className="min-w-0 flex-1 px-4 pt-4 pb-28 sm:px-6 lg:overflow-y-auto lg:pb-6">
        <h1 className="sr-only">Kasir</h1>
        <div className="sticky top-[57px] z-20 -mx-4 bg-stone-50/95 px-4 pt-1 pb-3 backdrop-blur sm:-mx-6 sm:px-6 lg:top-0">
          <div className="relative">
            <svg viewBox="0 0 24 24" className="pointer-events-none absolute top-1/2 left-3 size-5 -translate-y-1/2 text-stone-400" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
              <path d="m21 21-4.3-4.3M11 18a7 7 0 1 1 0-14 7 7 0 0 1 0 14Z" />
            </svg>
            <input
              ref={searchRef}
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              onKeyDown={onSearchKey}
              placeholder="Scan barcode atau cari nama / SKU…"
              aria-label="Cari produk atau scan barcode"
              aria-describedby="pos-search-hint"
              autoComplete="off"
              className="block w-full rounded-xl border-0 bg-white py-3 pr-20 pl-10 text-base ring-1 ring-stone-300 placeholder:text-stone-400 focus:ring-2 focus:ring-brand-600 focus:outline-none"
            />
            <kbd id="pos-search-hint" className="absolute top-1/2 right-3 hidden -translate-y-1/2 rounded border border-stone-300 bg-stone-50 px-1.5 text-xs text-stone-500 sm:block">
              <span className="sr-only">Tekan </span>Enter<span className="sr-only"> untuk menambahkan</span>
            </kbd>
          </div>
          <div className="mt-3 flex gap-2 overflow-x-auto pb-1" role="group" aria-label="Kategori">
            <Chip active={categoryId === null} onClick={() => setCategoryId(null)}>
              Semua
            </Chip>
            {categories.map((c) => (
              <Chip key={c.id} active={categoryId === c.id} onClick={() => setCategoryId(c.id)}>
                {c.name}
              </Chip>
            ))}
          </div>
          {notice && (
            <div
              role={notice.tone === "error" ? "alert" : "status"}
              className={cx(
                "mt-2 flex items-start justify-between gap-3 rounded-lg px-3 py-2 text-sm ring-1",
                notice.tone === "error" ? "bg-red-50 text-red-800 ring-red-200" : "bg-sky-50 text-sky-900 ring-sky-200",
              )}
            >
              <div>
                <p>{notice.text}</p>
                {notice.items && (
                  <ul className="mt-1 list-disc pl-5">
                    {notice.items.map((i) => (
                      <li key={i.product_id}>
                        {i.name}: diminta {number(i.requested)}, sisa {number(i.available)}
                      </li>
                    ))}
                  </ul>
                )}
              </div>
              <button onClick={() => setNotice(null)} className="shrink-0 font-medium underline underline-offset-2">
                Tutup
              </button>
            </div>
          )}
        </div>

        {products.isPending ? (
          <div className="flex justify-center py-20 text-stone-400">
            <Spinner className="size-6" />
          </div>
        ) : products.isError ? (
          <ErrorState message={products.error.message} onRetry={() => void products.refetch()} />
        ) : visible.length === 0 ? (
          <EmptyState title="Produk tidak ditemukan" text="Coba kata kunci lain atau pilih kategori Semua." />
        ) : (
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4" aria-label="Daftar produk">
            {visible.map((p) => {
              const inCart = lines.find((l) => l.product.id === p.id)?.qty ?? 0;
              const out = p.stock <= 0;
              return (
                <li key={p.id}>
                  <button
                    type="button"
                    onClick={() => add(p)}
                    disabled={out}
                    aria-label={`${p.name}, ${rupiah(p.sell_price)}, ${out ? "habis" : `stok ${p.stock}`}${inCart ? `, ${inCart} di keranjang` : ""}`}
                    className={cx(
                      "relative flex h-full w-full flex-col rounded-xl bg-white p-3 text-left ring-1 transition hover:ring-2 hover:ring-brand-600 active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-55 disabled:hover:ring-1 disabled:hover:ring-stone-200",
                      inCart ? "ring-2 ring-brand-600" : "ring-stone-200",
                    )}
                  >
                    {inCart > 0 && (
                      <span className="absolute -top-2 -right-2 grid min-w-6 place-items-center rounded-full bg-brand-700 px-1.5 text-xs leading-6 font-semibold text-white tabular-nums" aria-hidden="true">
                        {inCart}
                      </span>
                    )}
                    <span className="line-clamp-2 min-h-10 text-sm font-medium text-stone-900">{p.name}</span>
                    <span className="mt-2 text-base font-semibold tabular-nums">{rupiah(p.sell_price)}</span>
                    <span className={cx("mt-0.5 text-xs", out ? "font-medium text-red-700" : p.low_stock ? "font-medium text-amber-700" : "text-stone-500")}>
                      {out ? "Habis" : `Stok ${number(p.stock)} ${p.unit}`}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}
      </main>

      {/* One cart panel: a fixed column on desktop, a bottom sheet on phones. */}
      {cartOpen && <div className="fixed inset-0 z-40 bg-stone-950/40 lg:hidden" onClick={() => setCartOpen(false)} aria-hidden="true" />}
      <aside
        className={cx(
          "bg-white lg:static lg:z-auto lg:block lg:h-auto lg:max-h-none lg:w-[380px] lg:shrink-0 lg:rounded-none lg:border-l lg:border-stone-200",
          cartOpen ? "fixed inset-x-0 bottom-0 z-50 flex h-[92dvh] flex-col rounded-t-2xl" : "hidden",
        )}
      >
        {cartOpen && (
          <button type="button" onClick={() => setCartOpen(false)} className="mx-auto mt-2 block rounded-full px-6 py-1 text-xs font-medium text-stone-500 lg:hidden">
            Tutup keranjang
          </button>
        )}
        <div className="min-h-0 flex-1 lg:h-full">{cartPanel}</div>
      </aside>

      <div className="fixed inset-x-0 bottom-0 z-30 border-t border-stone-200 bg-white px-4 py-3 lg:hidden">
        <button type="button" onClick={() => setCartOpen(true)} className="flex w-full items-center justify-between rounded-xl bg-brand-700 px-4 py-3 text-white">
          <span className="text-sm">{itemCount ? `${number(itemCount)} barang` : "Keranjang kosong"}</span>
          <span className="font-semibold tabular-nums">{rupiah(total)} · Lihat</span>
        </button>
      </div>

      <Modal
        open={!!receipt}
        onClose={() => {
          setReceipt(null);
          searchRef.current?.focus();
        }}
        title="Transaksi berhasil"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => window.print()}>
              Cetak struk
            </Button>
            <Button
              autoFocus
              onClick={() => {
                setReceipt(null);
                searchRef.current?.focus();
              }}
            >
              Transaksi baru
            </Button>
          </>
        }
      >
        {receipt && (
          <>
            {receipt.payment_method === "cash" && (
              <div className="mb-4 rounded-xl bg-brand-50 px-4 py-3 text-center ring-1 ring-brand-100">
                <p className="text-sm text-brand-800">Kembalian</p>
                <p className="text-3xl font-semibold tracking-tight text-brand-800 tabular-nums">{rupiah(receipt.change)}</p>
              </div>
            )}
            <Receipt sale={receipt} />
          </>
        )}
      </Modal>
    </div>
  );
}

function Chip({ active, onClick, children }: { active: boolean; onClick: () => void; children: string }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cx(
        "shrink-0 rounded-full px-3.5 py-1.5 text-sm font-medium whitespace-nowrap ring-1 transition-colors",
        active ? "bg-stone-900 text-white ring-stone-900" : "bg-white text-stone-700 ring-stone-300 hover:bg-stone-100",
      )}
    >
      {children}
    </button>
  );
}

function CashChip({ onClick, children, disabled }: { onClick: () => void; children: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className="rounded-md bg-white px-2.5 py-1 text-xs font-medium text-stone-700 tabular-nums ring-1 ring-stone-300 hover:bg-stone-100 disabled:opacity-50"
    >
      {children}
    </button>
  );
}

function QtyButton({ label, onClick, icon, disabled }: { label: string; onClick: () => void; icon: "plus" | "minus"; disabled?: boolean }) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      className="grid size-8 place-items-center rounded-md bg-white text-stone-700 ring-1 ring-stone-300 hover:bg-stone-100 disabled:opacity-40"
    >
      <svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" aria-hidden="true">
        <path d={icon === "plus" ? "M12 5v14M5 12h14" : "M5 12h14"} />
      </svg>
    </button>
  );
}
