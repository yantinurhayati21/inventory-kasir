import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type ProductFilters } from "../lib/api";
import type { Product, ProductInput } from "../lib/types";
import { number, rupiah } from "../lib/format";
import { Page, PageHeader } from "../components/Layout";
import { Badge, Button, Card, EmptyState, ErrorState, Field, Input, Modal, MoneyInput, PageLoader, Pagination, Select, StockBadge } from "../components/ui";

export function ProductsPage() {
  const [params, setParams] = useSearchParams();
  const f: ProductFilters = {
    q: params.get("q") ?? "",
    category_id: params.get("category_id") ? Number(params.get("category_id")) : undefined,
    low_stock: params.get("low_stock") === "1",
    active: (params.get("active") as ProductFilters["active"]) || "true",
    page: Number(params.get("page") ?? 1) || 1,
    page_size: 20,
  };
  const set = (k: string, v: string | null) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "page") next.delete("page");
    setParams(next, { replace: true });
  };

  // Debounce the search box so we don't fire a request per keystroke.
  const [q, setQ] = useState(f.q ?? "");
  useEffect(() => {
    const t = setTimeout(() => q !== (params.get("q") ?? "") && set("q", q || null), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q]);

  const categories = useQuery({ queryKey: ["categories"], queryFn: api.categories });
  const list = useQuery({ queryKey: ["products", f], queryFn: () => api.products(f), placeholderData: keepPreviousData });
  const [editing, setEditing] = useState<Product | "new" | null>(null);
  const filtered = !!(f.q || f.category_id || f.low_stock || f.active !== "true");

  return (
    <Page>
      <PageHeader
        title="Produk"
        subtitle={list.data ? `${number(list.data.total)} produk${filtered ? " cocok dengan filter" : ""}` : undefined}
        actions={<Button onClick={() => setEditing("new")}>Tambah produk</Button>}
      />

      <Card>
        <div className="grid gap-3 border-b border-stone-100 p-4 sm:grid-cols-2 lg:grid-cols-[1fr_200px_160px_auto]">
          <Input type="search" placeholder="Cari nama, SKU atau barcode" aria-label="Cari produk" value={q} onChange={(e) => setQ(e.target.value)} />
          <Select aria-label="Kategori" value={f.category_id ?? ""} onChange={(e) => set("category_id", e.target.value || null)}>
            <option value="">Semua kategori</option>
            {categories.data?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
          <Select aria-label="Status" value={f.active} onChange={(e) => set("active", e.target.value === "true" ? null : e.target.value)}>
            <option value="true">Dijual</option>
            <option value="false">Tidak dijual</option>
            <option value="all">Semua status</option>
          </Select>
          <label className="flex items-center gap-2 text-sm whitespace-nowrap text-stone-700">
            <input type="checkbox" className="size-4 accent-brand-700" checked={!!f.low_stock} onChange={(e) => set("low_stock", e.target.checked ? "1" : null)} />
            Stok menipis saja
          </label>
        </div>

        {list.isPending ? (
          <PageLoader />
        ) : list.isError ? (
          <div className="p-4">
            <ErrorState message={list.error.message} onRetry={() => void list.refetch()} />
          </div>
        ) : list.data.items.length === 0 ? (
          <EmptyState
            icon="box"
            title={filtered ? "Tidak ada produk yang cocok" : "Belum ada produk"}
            text={filtered ? "Ubah kata kunci atau hapus filter." : "Tambahkan produk pertama untuk mulai berjualan."}
            action={
              filtered ? (
                <Button variant="secondary" onClick={() => { setQ(""); setParams({}, { replace: true }); }}>
                  Hapus filter
                </Button>
              ) : (
                <Button onClick={() => setEditing("new")}>Tambah produk</Button>
              )
            }
          />
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead className="bg-stone-50 text-left text-xs text-stone-500">
                  <tr>
                    <th className="px-4 py-2.5 font-medium">Produk</th>
                    <th className="hidden px-4 py-2.5 font-medium md:table-cell">Kategori</th>
                    <th className="px-4 py-2.5 text-right font-medium">Harga jual</th>
                    <th className="hidden px-4 py-2.5 text-right font-medium lg:table-cell">Modal · margin</th>
                    <th className="px-4 py-2.5 font-medium">Stok</th>
                    <th className="px-4 py-2.5">
                      <span className="sr-only">Aksi</span>
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-stone-100">
                  {list.data.items.map((p) => {
                    const margin = p.sell_price ? Math.round(((p.sell_price - p.cost_price) / p.sell_price) * 100) : 0;
                    return (
                      <tr key={p.id} className="hover:bg-stone-50/70">
                        <td className="px-4 py-3">
                          <p className="font-medium text-stone-900">
                            {p.name} {!p.active && <Badge className="ml-1">Tidak dijual</Badge>}
                          </p>
                          <p className="text-xs text-stone-500">
                            {p.sku}
                            {p.barcode && ` · ${p.barcode}`}
                          </p>
                        </td>
                        <td className="hidden px-4 py-3 text-stone-700 md:table-cell">{p.category?.name ?? "–"}</td>
                        <td className="px-4 py-3 text-right font-medium tabular-nums">{rupiah(p.sell_price)}</td>
                        <td className="hidden px-4 py-3 text-right text-stone-700 tabular-nums lg:table-cell">
                          {rupiah(p.cost_price)} · <span className={margin < 10 ? "text-amber-700" : ""}>{margin}%</span>
                        </td>
                        <td className="px-4 py-3">
                          <StockBadge stock={p.stock} min={p.min_stock} unit={p.unit} />
                        </td>
                        <td className="px-4 py-3 text-right whitespace-nowrap">
                          <Link to={`/stok?product=${p.id}`} className="mr-3 font-medium text-brand-700 hover:underline" aria-label={`Atur stok ${p.name}`}>
                            Stok
                          </Link>
                          <button onClick={() => setEditing(p)} className="font-medium text-stone-700 hover:underline" aria-label={`Ubah ${p.name}`}>
                            Ubah
                          </button>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <Pagination page={f.page!} pageSize={20} total={list.data.total} onPage={(n) => set("page", String(n))} />
          </>
        )}
      </Card>

      <ProductForm product={editing} onClose={() => setEditing(null)} />
    </Page>
  );
}

const empty: ProductInput = { sku: "", barcode: "", name: "", category_id: null, unit: "pcs", cost_price: 0, sell_price: 0, min_stock: 5, active: true };

function ProductForm({ product, onClose }: { product: Product | "new" | null; onClose: () => void }) {
  const qc = useQueryClient();
  const isNew = product === "new";
  const [v, setV] = useState<ProductInput>(empty);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [newCat, setNewCat] = useState<string | null>(null);
  const categories = useQuery({ queryKey: ["categories"], queryFn: api.categories, enabled: !!product });
  const formRef = useRef<HTMLFormElement>(null);

  useEffect(() => {
    setErrors({});
    setNewCat(null);
    if (product === "new") setV(empty);
    else if (product)
      setV({
        sku: product.sku,
        barcode: product.barcode,
        name: product.name,
        category_id: product.category?.id ?? null,
        unit: product.unit,
        cost_price: product.cost_price,
        sell_price: product.sell_price,
        min_stock: product.min_stock,
        active: product.active,
      });
  }, [product]);

  // After a submit, move focus to the first field with an error.
  const focusError = useRef(false);
  useEffect(() => {
    if (!focusError.current || !Object.keys(errors).length) return;
    focusError.current = false;
    formRef.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }, [errors]);

  // Editing a field clears its error message.
  const prevV = useRef(v);
  useEffect(() => {
    const changed = (Object.keys(v) as (keyof ProductInput)[]).filter((k) => v[k] !== prevV.current[k]);
    prevV.current = v;
    if (changed.length)
      setErrors((e) => {
        if (!changed.some((k) => k in e) && !e._) return e;
        const next = { ...e };
        for (const k of changed) delete next[k];
        delete next._;
        return next;
      });
  }, [v]);

  const save = useMutation({
    mutationFn: () => (isNew ? api.createProduct(v) : api.updateProduct((product as Product).id, v)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["categories"] });
      void qc.invalidateQueries({ queryKey: ["summary"] });
      onClose();
    },
    onError: (err) => {
      focusError.current = true;
      setErrors(err instanceof ApiError && Object.keys(err.fields).length ? err.fields : { _: err.message });
    },
  });

  const addCat = useMutation({
    mutationFn: (name: string) => api.createCategory(name),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ["categories"] });
      setV((x) => ({ ...x, category_id: c.id }));
      setNewCat(null);
    },
    onError: (err) => setErrors((e) => ({ ...e, category_id: err instanceof ApiError ? (err.fields.name ?? err.message) : "Gagal menambah kategori" })),
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (!v.sku.trim()) errs.sku = "Isi SKU";
    if (v.name.trim().length < 2) errs.name = "Isi nama produk";
    if (v.sell_price <= 0) errs.sell_price = "Isi harga jual";
    focusError.current = true;
    if (Object.keys(errs).length) return setErrors(errs);
    save.mutate();
  }

  const margin = v.sell_price > 0 ? Math.round(((v.sell_price - v.cost_price) / v.sell_price) * 100) : null;

  return (
    <Modal
      open={!!product}
      onClose={onClose}
      title={isNew ? "Tambah produk" : "Ubah produk"}
      size="lg"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button type="submit" form="product-form" loading={save.isPending}>
            {isNew ? "Simpan produk" : "Simpan perubahan"}
          </Button>
        </>
      }
    >
      <form id="product-form" ref={formRef} onSubmit={submit} noValidate className="grid gap-4 sm:grid-cols-2">
        {errors._ && (
          <p role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 ring-1 ring-red-200 sm:col-span-2">
            {errors._}
          </p>
        )}
        <div className="sm:col-span-2">
          <Field label="Nama produk" error={errors.name}>
            {(p) => <Input {...p} value={v.name} onChange={(e) => setV({ ...v, name: e.target.value })} placeholder="contoh: Air Mineral 600ml" />}
          </Field>
        </div>
        <Field label="SKU" error={errors.sku} hint="Kode internal, contoh MNM-001">
          {(p) => <Input {...p} value={v.sku} onChange={(e) => setV({ ...v, sku: e.target.value.toUpperCase() })} className="uppercase" />}
        </Field>
        <Field label="Barcode" error={errors.barcode} optional>
          {(p) => <Input {...p} inputMode="numeric" value={v.barcode} onChange={(e) => setV({ ...v, barcode: e.target.value.replace(/\D/g, "") })} />}
        </Field>
        <Field label="Kategori" error={errors.category_id} optional>
          {(p) =>
            newCat === null ? (
              <Select
                {...p}
                value={v.category_id ?? ""}
                onChange={(e) => (e.target.value === "__new" ? setNewCat("") : setV({ ...v, category_id: e.target.value ? Number(e.target.value) : null }))}
              >
                <option value="">Tanpa kategori</option>
                {categories.data?.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
                <option value="__new">+ Kategori baru…</option>
              </Select>
            ) : (
              <div className="flex gap-2">
                <Input {...p} autoFocus placeholder="Nama kategori" value={newCat} onChange={(e) => setNewCat(e.target.value)} />
                <Button variant="secondary" loading={addCat.isPending} onClick={() => newCat.trim() && addCat.mutate(newCat.trim())}>
                  Tambah
                </Button>
                <Button variant="ghost" onClick={() => setNewCat(null)}>
                  Batal
                </Button>
              </div>
            )
          }
        </Field>
        <Field label="Satuan" error={errors.unit} hint="pcs, botol, bungkus, kg…">
          {(p) => <Input {...p} value={v.unit} onChange={(e) => setV({ ...v, unit: e.target.value })} list="units" />}
        </Field>
        <datalist id="units">
          {["pcs", "botol", "bungkus", "sachet", "kotak", "kg", "liter", "pak", "karung", "butir"].map((u) => (
            <option key={u} value={u} />
          ))}
        </datalist>
        <Field label="Harga modal" error={errors.cost_price} hint="Harga beli dari agen per satuan">
          {(p) => <MoneyInput {...p} value={v.cost_price} onChange={(n) => setV({ ...v, cost_price: n })} />}
        </Field>
        <Field label="Harga jual" error={errors.sell_price} hint={margin !== null ? `Margin ${margin}%` : undefined}>
          {(p) => <MoneyInput {...p} value={v.sell_price} onChange={(n) => setV({ ...v, sell_price: n })} />}
        </Field>
        <Field label="Stok minimum" error={errors.min_stock} hint="Muncul peringatan saat stok sampai angka ini">
          {(p) => <Input {...p} inputMode="numeric" value={String(v.min_stock)} onChange={(e) => setV({ ...v, min_stock: Number(e.target.value.replace(/\D/g, "")) || 0 })} />}
        </Field>
        <div className="flex items-end pb-2">
          <label className="flex items-center gap-2 text-sm text-stone-700">
            <input type="checkbox" className="size-4 accent-brand-700" checked={v.active} onChange={(e) => setV({ ...v, active: e.target.checked })} />
            Dijual di kasir
          </label>
        </div>
        {isNew && <p className="text-sm text-stone-500 sm:col-span-2">Stok awal diisi lewat menu Stok → Barang masuk, supaya tercatat di buku stok.</p>}
      </form>
    </Modal>
  );
}
