import { useEffect, useState, type FormEvent } from "react";
import { useSearchParams } from "react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError, type SaleFilters } from "../lib/api";
import { useAuth } from "../lib/auth";
import { addDays, dateTime, number, paymentLabel, rupiah, time, todayISO } from "../lib/format";
import { Page, PageHeader } from "../components/Layout";
import { Receipt } from "../components/Receipt";
import { Badge, Button, Card, cx, EmptyState, ErrorState, Field, Input, Modal, PageLoader, Pagination, Select, Textarea } from "../components/ui";

export function SalesPage() {
  const { isOwner } = useAuth();
  const [params, setParams] = useSearchParams();
  const today = todayISO();
  const f: SaleFilters = {
    from: params.get("from") ?? today,
    to: params.get("to") ?? today,
    status: (params.get("status") as SaleFilters["status"]) ?? "",
    cashier_id: params.get("cashier_id") ? Number(params.get("cashier_id")) : undefined,
    q: params.get("q") ?? "",
    page: Number(params.get("page") ?? 1) || 1,
  };
  const set = (patch: Record<string, string | null>) => {
    const next = new URLSearchParams(params);
    for (const [k, v] of Object.entries(patch)) {
      if (v) next.set(k, v);
      else next.delete(k);
    }
    if (!("page" in patch)) next.delete("page");
    setParams(next, { replace: true });
  };

  const [q, setQ] = useState(f.q ?? "");
  useEffect(() => {
    const t = setTimeout(() => q !== (params.get("q") ?? "") && set({ q: q || null }), 300);
    return () => clearTimeout(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [q]);

  const list = useQuery({ queryKey: ["sales", f], queryFn: () => api.sales(f), placeholderData: keepPreviousData });
  const users = useQuery({ queryKey: ["users"], queryFn: api.users, enabled: isOwner });
  const [openId, setOpenId] = useState<number | null>(null);

  const presets = [
    { label: "Hari ini", from: today, to: today },
    { label: "Kemarin", from: addDays(today, -1), to: addDays(today, -1) },
    { label: "7 hari", from: addDays(today, -6), to: today },
  ];

  return (
    <Page>
      <PageHeader
        title="Transaksi"
        subtitle={
          list.data
            ? `${number(list.data.total)} transaksi · omzet ${rupiah(list.data.revenue)}${isOwner ? "" : " · hanya transaksi kamu"}`
            : isOwner
              ? undefined
              : "Hanya transaksi kamu"
        }
      />

      <Card>
        <div className="flex flex-wrap items-end gap-3 border-b border-stone-100 p-4">
          <div className="flex gap-1 rounded-lg bg-stone-100 p-1" role="group" aria-label="Periode cepat">
            {presets.map((p) => (
              <button
                key={p.label}
                type="button"
                aria-pressed={f.from === p.from && f.to === p.to}
                onClick={() => set({ from: p.from === today ? null : p.from, to: p.to === today ? null : p.to })}
                className={cx("rounded-md px-3 py-1.5 text-sm font-medium whitespace-nowrap", f.from === p.from && f.to === p.to ? "bg-white text-stone-900 shadow-sm" : "text-stone-600 hover:text-stone-900")}
              >
                {p.label}
              </button>
            ))}
          </div>
          <label className="text-xs text-stone-600">
            Dari
            <Input type="date" value={f.from} max={f.to} onChange={(e) => e.target.value && set({ from: e.target.value })} className="mt-1 py-1.5" />
          </label>
          <label className="text-xs text-stone-600">
            Sampai
            <Input type="date" value={f.to} min={f.from} max={today} onChange={(e) => e.target.value && set({ to: e.target.value })} className="mt-1 py-1.5" />
          </label>
          <Select aria-label="Status" value={f.status} onChange={(e) => set({ status: e.target.value || null })} className="py-1.5 sm:w-44">
            <option value="">Semua status</option>
            <option value="completed">Selesai</option>
            <option value="void">Dibatalkan</option>
          </Select>
          {isOwner && (
            <Select aria-label="Kasir" value={f.cashier_id ?? ""} onChange={(e) => set({ cashier_id: e.target.value || null })} className="py-1.5 sm:w-44">
              <option value="">Semua kasir</option>
              {users.data?.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.name}
                </option>
              ))}
            </Select>
          )}
          <Input type="search" placeholder="No. transaksi" aria-label="Cari nomor transaksi" value={q} onChange={(e) => setQ(e.target.value)} className="w-full py-1.5 sm:w-44" />
        </div>

        {list.isPending ? (
          <PageLoader />
        ) : list.isError ? (
          <div className="p-4">
            <ErrorState message={list.error.message} onRetry={() => void list.refetch()} />
          </div>
        ) : list.data.items.length === 0 ? (
          <EmptyState icon="cart" title="Tidak ada transaksi" text="Belum ada transaksi pada periode dan filter ini." />
        ) : (
          <>
            <ul className="divide-y divide-stone-100" aria-label="Daftar transaksi">
              {list.data.items.map((s) => (
                <li key={s.id}>
                  <button onClick={() => setOpenId(s.id)} className="grid w-full grid-cols-[1fr_auto] items-center gap-x-4 gap-y-0.5 px-4 py-3 text-left hover:bg-stone-50 sm:grid-cols-[180px_1fr_auto_auto]">
                    <span className="font-medium text-stone-900 tabular-nums">{s.number}</span>
                    <span className="order-3 col-span-1 text-sm text-stone-500 sm:order-none">
                      {f.from === f.to ? time(s.created_at) : dateTime(s.created_at)} · {s.cashier.name} · {number(s.item_count)} barang
                    </span>
                    <span className="order-4 justify-self-end sm:order-none">
                      {s.status === "void" ? <Badge tone="red">Dibatalkan</Badge> : <Badge>{paymentLabel[s.payment_method]}</Badge>}
                    </span>
                    <span className={cx("order-2 text-right font-semibold tabular-nums sm:order-none sm:w-28", s.status === "void" && "text-stone-400 line-through")}>{rupiah(s.total)}</span>
                  </button>
                </li>
              ))}
            </ul>
            <Pagination page={f.page!} pageSize={20} total={list.data.total} onPage={(n) => set({ page: String(n) })} />
          </>
        )}
      </Card>

      <SaleDetail id={openId} onClose={() => setOpenId(null)} />
    </Page>
  );
}

function SaleDetail({ id, onClose }: { id: number | null; onClose: () => void }) {
  const { isOwner } = useAuth();
  const qc = useQueryClient();
  const sale = useQuery({ queryKey: ["sale", id], queryFn: () => api.sale(id!), enabled: id !== null });
  const [voiding, setVoiding] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    setVoiding(false);
    setReason("");
    setError("");
  }, [id]);

  const voidSale = useMutation({
    mutationFn: () => api.voidSale(id!, reason.trim()),
    onSuccess: (s) => {
      qc.setQueryData(["sale", id], s);
      void qc.invalidateQueries({ queryKey: ["sales"] });
      void qc.invalidateQueries({ queryKey: ["products"] });
      void qc.invalidateQueries({ queryKey: ["movements"] });
      void qc.invalidateQueries({ queryKey: ["summary"] });
      setVoiding(false);
    },
    onError: (err) => setError(err instanceof ApiError ? (err.fields.reason ?? err.fields.status ?? err.message) : "Gagal membatalkan"),
  });

  function submitVoid(e: FormEvent) {
    e.preventDefault();
    if (reason.trim().length < 3) return setError("Tulis alasan pembatalan (minimal 3 karakter)");
    voidSale.mutate();
  }

  const s = sale.data;
  return (
    <Modal
      open={id !== null}
      onClose={onClose}
      title={s ? s.number : "Detail transaksi"}
      size="sm"
      footer={
        s && !voiding ? (
          <>
            {isOwner && s.status === "completed" && (
              <Button variant="secondary" className="mr-auto text-red-700" onClick={() => setVoiding(true)}>
                Batalkan transaksi
              </Button>
            )}
            <Button variant="secondary" onClick={() => window.print()}>
              Cetak
            </Button>
            <Button onClick={onClose}>Tutup</Button>
          </>
        ) : undefined
      }
    >
      {sale.isPending ? (
        <PageLoader />
      ) : sale.isError ? (
        <ErrorState message={sale.error.message} />
      ) : (
        s && (
          <div className="space-y-4">
            {s.status === "void" && (
              <div className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 ring-1 ring-red-200">
                Dibatalkan oleh {s.voided_by?.name} · {s.voided_at && dateTime(s.voided_at)}
                <br />
                Alasan: {s.void_reason}
              </div>
            )}
            {voiding ? (
              <form onSubmit={submitVoid} className="space-y-3" noValidate>
                <p className="text-sm text-stone-700">
                  Transaksi <strong>{s.number}</strong> sebesar <strong>{rupiah(s.total)}</strong> akan dibatalkan dan semua barangnya dikembalikan ke stok. Tindakan ini tidak bisa diurungkan.
                </p>
                <Field label="Alasan pembatalan" error={error}>
                  {(p) => <Textarea {...p} autoFocus value={reason} onChange={(e) => setReason(e.target.value)} placeholder="contoh: Salah input jumlah barang" maxLength={200} />}
                </Field>
                <div className="flex justify-end gap-2">
                  <Button variant="secondary" onClick={() => setVoiding(false)}>
                    Kembali
                  </Button>
                  <Button type="submit" variant="danger" loading={voidSale.isPending}>
                    Ya, batalkan
                  </Button>
                </div>
              </form>
            ) : (
              <Receipt sale={s} />
            )}
          </div>
        )
      )}
    </Modal>
  );
}
