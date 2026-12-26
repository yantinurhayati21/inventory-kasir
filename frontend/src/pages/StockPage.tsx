import { useEffect, useRef, useState, type FormEvent } from "react";
import { useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../lib/api";
import type { MovementType } from "../lib/types";
import { dateTime, number, rupiah } from "../lib/format";
import { Page, PageHeader } from "../components/Layout";
import { Badge, Button, Card, CardHeader, cx, EmptyState, ErrorState, Field, Input, MoneyInput, PageLoader, Pagination, Select, StockBadge } from "../components/ui";

const typeInfo: Record<MovementType, { label: string; tone: "green" | "amber" | "blue" | "neutral" }> = {
  in: { label: "Barang masuk", tone: "green" },
  adjust: { label: "Penyesuaian", tone: "amber" },
  sale: { label: "Penjualan", tone: "neutral" },
  void: { label: "Batal transaksi", tone: "blue" },
};

export function StockPage() {
  const [params, setParams] = useSearchParams();
  const productId = params.get("product") ? Number(params.get("product")) : undefined;
  const type = params.get("type") ?? "";
  const page = Number(params.get("page") ?? 1) || 1;
  const set = (k: string, v: string | null) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "page") next.delete("page");
    setParams(next, { replace: true });
  };

  const products = useQuery({ queryKey: ["products", "all-for-stock"], queryFn: () => api.allProducts({ active: "all" }) });
  const movements = useQuery({
    queryKey: ["movements", productId, type, page],
    queryFn: () => api.movements({ product_id: productId, type, page }),
    placeholderData: keepPreviousData,
  });
  const selected = products.data?.items.find((p) => p.id === productId);

  return (
    <Page>
      <PageHeader title="Stok" subtitle="Catat barang masuk dan penyesuaian. Semua perubahan stok tercatat di buku stok." />
      <div className="grid gap-6 lg:grid-cols-[360px_1fr] lg:items-start">
        <StockForm productId={productId} onProduct={(id) => set("product", id ? String(id) : null)} />

        <Card>
          <CardHeader
            title={selected ? `Buku stok · ${selected.name}` : "Buku stok"}
            subtitle={selected ? `Stok sekarang ${number(selected.stock)} ${selected.unit}` : "Semua produk, terbaru di atas"}
            action={
              <div className="w-40 shrink-0">
                <Select aria-label="Jenis perubahan" value={type} onChange={(e) => set("type", e.target.value || null)} className="py-1.5">
                  <option value="">Semua jenis</option>
                  {(Object.keys(typeInfo) as MovementType[]).map((t) => (
                    <option key={t} value={t}>
                      {typeInfo[t].label}
                    </option>
                  ))}
                </Select>
              </div>
            }
          />
          {movements.isPending ? (
            <PageLoader />
          ) : movements.isError ? (
            <div className="p-4">
              <ErrorState message={movements.error.message} onRetry={() => void movements.refetch()} />
            </div>
          ) : movements.data.items.length === 0 ? (
            <EmptyState title="Belum ada catatan" text="Perubahan stok akan muncul di sini." />
          ) : (
            <>
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead className="bg-stone-50 text-left text-xs text-stone-500">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">Waktu</th>
                      {!productId && <th className="px-4 py-2.5 font-medium">Produk</th>}
                      <th className="px-4 py-2.5 font-medium">Jenis</th>
                      <th className="px-4 py-2.5 text-right font-medium">Jumlah</th>
                      <th className="px-4 py-2.5 text-right font-medium">Sisa</th>
                      <th className="hidden px-4 py-2.5 font-medium md:table-cell">Keterangan</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-stone-100">
                    {movements.data.items.map((m) => (
                      <tr key={m.id}>
                        <td className="px-4 py-2.5 whitespace-nowrap text-stone-600 tabular-nums">{dateTime(m.created_at)}</td>
                        {!productId && (
                          <td className="px-4 py-2.5">
                            <button onClick={() => set("product", String(m.product.id))} className="text-left font-medium text-stone-900 hover:underline">
                              {m.product.name}
                            </button>
                          </td>
                        )}
                        <td className="px-4 py-2.5">
                          <Badge tone={typeInfo[m.type].tone}>{typeInfo[m.type].label}</Badge>
                        </td>
                        <td className={cx("px-4 py-2.5 text-right font-medium tabular-nums", m.qty > 0 ? "text-emerald-700" : "text-stone-900")}>
                          {m.qty > 0 ? "+" : "−"}
                          {number(Math.abs(m.qty))}
                        </td>
                        <td className="px-4 py-2.5 text-right text-stone-700 tabular-nums">{number(m.stock_after)}</td>
                        <td className="hidden max-w-64 px-4 py-2.5 text-stone-600 md:table-cell">
                          <p className="truncate">{m.note || "–"}</p>
                          <p className="text-xs text-stone-500">
                            {m.user.name}
                            {m.unit_cost !== null && ` · modal ${rupiah(m.unit_cost)}`}
                          </p>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              <Pagination page={page} pageSize={20} total={movements.data.total} onPage={(n) => set("page", String(n))} />
            </>
          )}
        </Card>
      </div>
    </Page>
  );
}

function StockForm({ productId, onProduct }: { productId?: number; onProduct: (id: number | null) => void }) {
  const qc = useQueryClient();
  const products = useQuery({ queryKey: ["products", "all-for-stock"], queryFn: () => api.allProducts({ active: "all" }) });
  const [type, setType] = useState<"in" | "adjust">("in");
  const [qty, setQty] = useState("");
  const [cost, setCost] = useState(0);
  const [note, setNote] = useState("");
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [done, setDone] = useState("");
  const formRef = useRef<HTMLFormElement>(null);
  const product = products.data?.items.find((p) => p.id === productId);

  // Default the purchase cost to the product's current cost.
  useEffect(() => {
    if (product) setCost(product.cost_price);
  }, [product?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  // After a submit, move focus to the first field with an error.
  const focusError = useRef(false);
  useEffect(() => {
    if (!focusError.current || !Object.keys(errors).length) return;
    focusError.current = false;
    formRef.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [errors]);
  /** Editing a field clears its error message. */
  const clear = (k: string) => setErrors((e) => (k in e || e._ ? Object.fromEntries(Object.entries(e).filter(([x]) => x !== k && x !== "_")) : e));

  const n = Number(qty.replace(/[^\d-]/g, "")) || 0;
  const after = product ? product.stock + (type === "in" ? Math.abs(n) : n) : null;

  const save = useMutation({
    mutationFn: () =>
      api.adjustStock({ product_id: productId!, type, qty: type === "in" ? Math.abs(n) : n, unit_cost: type === "in" ? cost : undefined, note: note.trim() }),
    onSuccess: (m) => {
      setDone(`${typeInfo[m.type].label} ${m.product.name} tersimpan. Stok sekarang ${number(m.stock_after)} ${m.product.unit}.`);
      setQty("");
      setNote("");
      setErrors({});
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["movements"] });
      void qc.invalidateQueries({ queryKey: ["summary"] });
    },
    onError: (err) => {
      focusError.current = true;
      setErrors(err instanceof ApiError && Object.keys(err.fields).length ? err.fields : { _: err.message });
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    setDone("");
    const errs: Record<string, string> = {};
    if (!productId) errs.product_id = "Pilih produk";
    if (type === "in" && n <= 0) errs.qty = "Isi jumlah barang masuk";
    if (type === "adjust" && n === 0) errs.qty = "Isi selisih stok, contoh -2";
    if (type === "adjust" && !note.trim()) errs.note = "Tulis alasan penyesuaian";
    if (after !== null && after < 0) errs.qty = `Stok sekarang ${product!.stock}, tidak bisa dikurangi ${Math.abs(n)}`;
    focusError.current = true;
    if (Object.keys(errs).length) return setErrors(errs);
    save.mutate();
  }

  return (
    <Card className="lg:sticky lg:top-8">
      <CardHeader title="Catat perubahan stok" />
      <form ref={formRef} onSubmit={submit} noValidate className="space-y-4 p-5">
        <div className="grid grid-cols-2 gap-1 rounded-lg bg-stone-100 p-1" role="radiogroup" aria-label="Jenis">
          {(["in", "adjust"] as const).map((t) => (
            <button
              key={t}
              type="button"
              role="radio"
              aria-checked={type === t}
              onClick={() => {
                setType(t);
                setErrors({});
              }}
              className={cx("rounded-md py-1.5 text-sm font-medium", type === t ? "bg-white text-stone-900 shadow-sm" : "text-stone-600 hover:text-stone-900")}
            >
              {typeInfo[t].label}
            </button>
          ))}
        </div>
        {errors._ && (
          <p role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 ring-1 ring-red-200">
            {errors._}
          </p>
        )}
        <Field label="Produk" error={errors.product_id}>
          {(p) => (
            <Select {...p} value={productId ?? ""} onChange={(e) => { clear("product_id"); onProduct(e.target.value ? Number(e.target.value) : null); }}>
              <option value="">Pilih produk…</option>
              {products.data?.items.map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name} (stok {x.stock})
                </option>
              ))}
            </Select>
          )}
        </Field>
        {product && (
          <div className="flex items-center justify-between rounded-lg bg-stone-50 px-3 py-2 text-sm">
            <span className="text-stone-600">Stok sekarang</span>
            <StockBadge stock={product.stock} min={product.min_stock} unit={product.unit} />
          </div>
        )}
        <Field
          label={type === "in" ? "Jumlah masuk" : "Selisih"}
          error={errors.qty}
          hint={type === "adjust" ? "Pakai minus untuk mengurangi, contoh -2 untuk barang rusak" : undefined}
        >
          {(p) => <Input {...p} inputMode={type === "in" ? "numeric" : "text"} value={qty} onChange={(e) => { clear("qty"); setQty(e.target.value); }} placeholder={type === "in" ? "24" : "-2"} />}
        </Field>
        {type === "in" && (
          <Field label="Harga modal per satuan" error={errors.unit_cost} hint="Harga modal produk ikut diperbarui">
            {(p) => <MoneyInput {...p} value={cost} onChange={setCost} />}
          </Field>
        )}
        <Field label="Keterangan" error={errors.note} optional={type === "in"}>
          {(p) => <Input {...p} value={note} onChange={(e) => { clear("note"); setNote(e.target.value); }} placeholder={type === "in" ? "contoh: Belanja dari agen" : "contoh: Kemasan rusak"} maxLength={200} />}
        </Field>
        {product && n !== 0 && after !== null && after >= 0 && (
          <p className="text-sm text-stone-600">
            Stok akan menjadi{" "}
            <strong className="text-stone-900 tabular-nums">
              {number(after)} {product.unit}
            </strong>
          </p>
        )}
        <Button type="submit" className="w-full" loading={save.isPending}>
          Simpan
        </Button>
        {done && (
          <p role="status" className="rounded-lg bg-emerald-50 px-3 py-2 text-sm text-emerald-800 ring-1 ring-emerald-200">
            {done}
          </p>
        )}
      </form>
    </Card>
  );
}
