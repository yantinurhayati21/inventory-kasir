import { useState } from "react";
import { Link } from "react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "../lib/api";
import { useAuth } from "../lib/auth";
import type { PaymentMethod } from "../lib/types";
import { addDays, greeting, longDate, number, paymentLabel, rupiah, shortDay, todayISO } from "../lib/format";
import { Page, PageHeader } from "../components/Layout";
import { RevenueChart } from "../components/RevenueChart";
import { Card, CardHeader, cx, EmptyState, ErrorState, PageLoader, StockBadge } from "../components/ui";

const RANGES = [
  { days: 7, label: "7 hari" },
  { days: 14, label: "14 hari" },
  { days: 30, label: "30 hari" },
];

export function DashboardPage() {
  const { user } = useAuth();
  const [days, setDays] = useState(7);
  const to = todayISO();
  const from = addDays(to, -(days - 1));
  // The same length of time just before, for the change figures.
  const prevTo = addDays(from, -1);
  const prevFrom = addDays(prevTo, -(days - 1));

  const cur = useQuery({ queryKey: ["summary", from, to], queryFn: () => api.summary(from, to), placeholderData: keepPreviousData });
  const prev = useQuery({ queryKey: ["summary", prevFrom, prevTo], queryFn: () => api.summary(prevFrom, prevTo), placeholderData: keepPreviousData });
  const today = useQuery({ queryKey: ["summary", to, to], queryFn: () => api.summary(to, to) });

  const s = cur.data;
  const p = prev.data;

  return (
    <Page>
      <PageHeader
        title={`${greeting()}, ${user?.name.split(" ")[0] ?? ""}`}
        subtitle={longDate(new Date().toISOString())}
        actions={
          <div className="inline-flex rounded-lg bg-white p-1 ring-1 ring-stone-200" role="group" aria-label="Rentang waktu">
            {RANGES.map((r) => (
              <button
                key={r.days}
                type="button"
                aria-pressed={days === r.days}
                onClick={() => setDays(r.days)}
                className={cx("rounded-md px-3 py-1.5 text-sm font-medium", days === r.days ? "bg-stone-900 text-white" : "text-stone-600 hover:bg-stone-100")}
              >
                {r.label}
              </button>
            ))}
          </div>
        }
      />

      {cur.isPending ? (
        <PageLoader />
      ) : cur.isError ? (
        <ErrorState message={cur.error.message} onRetry={() => void cur.refetch()} />
      ) : (
        s && (
          <div className={cx("space-y-6 transition-opacity", cur.isPlaceholderData && "opacity-60")}>
            {today.data && (
              <div className="flex flex-wrap items-center gap-x-6 gap-y-1 rounded-xl bg-brand-800 px-5 py-3.5 text-sm text-brand-50">
                <span className="font-medium text-white">Hari ini</span>
                <span>
                  Omzet <strong className="text-white tabular-nums">{rupiah(today.data.revenue)}</strong>
                </span>
                <span>
                  <strong className="text-white tabular-nums">{number(today.data.transactions)}</strong> transaksi
                </span>
                <span>
                  <strong className="text-white tabular-nums">{number(today.data.items_sold)}</strong> barang terjual
                </span>
                <Link to="/transaksi" className="ml-auto font-medium text-white underline underline-offset-2">
                  Lihat transaksi
                </Link>
              </div>
            )}

            <section aria-label="Ringkasan" className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <Stat label="Omzet" value={rupiah(s.revenue)} cur={s.revenue} prev={p?.revenue} days={days} />
              <Stat label="Transaksi" value={number(s.transactions)} cur={s.transactions} prev={p?.transactions} days={days} />
              <Stat
                label="Laba kotor"
                value={rupiah(s.gross_profit)}
                cur={s.gross_profit}
                prev={p?.gross_profit}
                days={days}
                note={s.revenue ? `Margin ${Math.round((s.gross_profit / s.revenue) * 100)}%` : undefined}
              />
              <Stat label="Rata-rata per transaksi" value={rupiah(s.avg_ticket)} cur={s.avg_ticket} prev={p?.avg_ticket} days={days} />
            </section>

            <Card>
              <CardHeader title="Omzet harian" subtitle={`${shortDay(s.from)} – ${shortDay(s.to)} · transaksi batal tidak dihitung`} />
              <div className="px-5 pt-3 pb-4">
                <RevenueChart days={s.daily} />
              </div>
            </Card>

            <div className="grid gap-6 lg:grid-cols-5">
              <Card className="lg:col-span-3">
                <CardHeader title="Produk terlaris" subtitle="Berdasarkan omzet" />
                {s.top_products.length === 0 ? (
                  <EmptyState icon="box" title="Belum ada penjualan" text="Produk terlaris akan muncul setelah ada transaksi." />
                ) : (
                  <ol className="divide-y divide-stone-100">
                    {s.top_products.map((t, i) => (
                      <li key={t.product_id} className="flex items-center gap-4 px-5 py-3">
                        <span className="w-4 text-sm font-medium text-stone-500 tabular-nums">{i + 1}</span>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-baseline justify-between gap-3">
                            <p className="truncate text-sm font-medium text-stone-900">{t.name}</p>
                            <p className="text-sm font-semibold tabular-nums">{rupiah(t.revenue)}</p>
                          </div>
                          <div className="mt-1.5 flex items-center gap-3">
                            <Meter value={t.revenue} max={s.top_products[0]!.revenue} />
                            <span className="shrink-0 text-xs text-stone-500 tabular-nums">
                              {number(t.qty)} {t.unit}
                            </span>
                          </div>
                        </div>
                      </li>
                    ))}
                  </ol>
                )}
              </Card>

              <Card className="lg:col-span-2">
                <CardHeader title="Metode pembayaran" />
                <ul className="space-y-4 px-5 py-4">
                  {(Object.keys(paymentLabel) as PaymentMethod[]).map((m) => {
                    const v = s.by_payment[m] ?? 0;
                    const share = s.revenue ? Math.round((v / s.revenue) * 100) : 0;
                    return (
                      <li key={m}>
                        <div className="flex items-baseline justify-between text-sm">
                          <span className="text-stone-700">{paymentLabel[m]}</span>
                          <span className="tabular-nums">
                            <span className="font-semibold text-stone-900">{rupiah(v)}</span>
                            <span className="ml-2 text-stone-500">{share}%</span>
                          </span>
                        </div>
                        <Meter value={v} max={s.revenue} className="mt-1.5" />
                      </li>
                    );
                  })}
                </ul>
                <div className="border-t border-stone-100 px-5 py-3 text-xs text-stone-500">
                  Diskon diberikan {rupiah(s.discounts)} · {number(s.void_count)} transaksi dibatalkan
                </div>
              </Card>
            </div>

            <Card>
              <CardHeader
                title="Stok perlu dibeli"
                subtitle={`${number(s.low_stock_count)} dari ${number(s.active_products)} produk di bawah stok minimum · nilai persediaan ${rupiah(s.inventory_value)}`}
                action={
                  <Link to="/produk?low_stock=1" className="text-sm font-medium whitespace-nowrap text-brand-700 hover:underline">
                    Lihat semua
                  </Link>
                }
              />
              {s.low_stock.length === 0 ? (
                <EmptyState icon="box" title="Semua stok aman" text="Tidak ada produk di bawah stok minimum." />
              ) : (
                <ul className="grid divide-y divide-stone-100 sm:grid-cols-2 sm:divide-y-0">
                  {s.low_stock.map((l) => (
                    <li key={l.id} className="flex items-center justify-between gap-3 px-5 py-3 sm:border-b sm:border-stone-100">
                      <div className="min-w-0">
                        <p className="truncate text-sm font-medium text-stone-900">{l.name}</p>
                        <p className="text-xs text-stone-500">
                          Minimum {number(l.min_stock)} {l.unit}
                        </p>
                      </div>
                      <div className="flex shrink-0 items-center gap-3">
                        <StockBadge stock={l.stock} min={l.min_stock} unit={l.unit} />
                        <Link to={`/stok?product=${l.id}`} className="text-sm font-medium text-brand-700 hover:underline" aria-label={`Catat barang masuk untuk ${l.name}`}>
                          Restok
                        </Link>
                      </div>
                    </li>
                  ))}
                </ul>
              )}
            </Card>
          </div>
        )
      )}
    </Page>
  );
}

function Stat({ label, value, cur, prev, days, note }: { label: string; value: string; cur: number; prev?: number; days: number; note?: string }) {
  let delta: { text: string; up: boolean } | null = null;
  if (prev !== undefined && prev > 0) {
    const pct = Math.round(((cur - prev) / prev) * 100);
    delta = { text: `${pct > 0 ? "+" : ""}${pct}%`, up: pct >= 0 };
  }
  return (
    <Card className="px-5 py-4">
      <p className="text-sm text-stone-600">{label}</p>
      <p className="mt-1 text-2xl font-semibold tracking-tight text-stone-900">{value}</p>
      <p className="mt-1 flex flex-wrap items-center gap-x-2 text-xs text-stone-500">
        {delta && (
          <span className={cx("inline-flex items-center gap-0.5 font-medium", delta.up ? "text-emerald-700" : "text-red-700")}>
            <svg viewBox="0 0 24 24" className="size-3.5" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d={delta.up ? "M7 17 17 7M9 7h8v8" : "M7 7l10 10M17 9v8H9"} />
            </svg>
            <span className="sr-only">{delta.up ? "naik" : "turun"}</span>
            {delta.text}
          </span>
        )}
        <span>{delta ? `vs ${days} hari sebelumnya` : note ? "" : "Belum ada pembanding"}</span>
        {note && <span>· {note}</span>}
      </p>
    </Card>
  );
}

/** Thin single-hue meter; the track is a lighter step of the same ramp. */
function Meter({ value, max, className }: { value: number; max: number; className?: string }) {
  const pct = max > 0 ? Math.max(value > 0 ? 2 : 0, (value / max) * 100) : 0;
  return (
    <div className={cx("h-2 w-full overflow-hidden rounded-full bg-brand-100", className)} aria-hidden="true">
      <div className="h-full rounded-full bg-brand-600" style={{ width: `${pct}%` }} />
    </div>
  );
}
