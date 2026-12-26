import type { Sale } from "../lib/types";
import { dateTime, number, paymentLabel, rupiah } from "../lib/format";
import { cx } from "./ui";

export const SHOP = { name: "Toko Berkah Jaya", address: "Jl. Melati No. 12, Bandung" };

/** A printable receipt. The `.receipt` class is the only thing visible when printing. */
export function Receipt({ sale, className }: { sale: Sale; className?: string }) {
  const isVoid = sale.status === "void";
  return (
    <div className={cx("receipt mx-auto max-w-xs rounded-lg bg-white px-4 py-5 font-mono text-[13px] leading-relaxed text-stone-900 ring-1 ring-stone-200 print:ring-0", className)}>
      <div className="text-center">
        <p className="text-sm font-bold">{SHOP.name}</p>
        <p className="text-xs text-stone-600">{SHOP.address}</p>
      </div>
      <div className="my-3 border-t border-dashed border-stone-300" />
      <dl className="space-y-0.5 text-xs">
        <Row label="No" value={sale.number} />
        <Row label="Tanggal" value={dateTime(sale.created_at)} />
        <Row label="Kasir" value={sale.cashier.name} />
      </dl>
      {isVoid && <p className="mt-3 rounded border-2 border-red-600 py-1 text-center text-sm font-bold tracking-widest text-red-700">DIBATALKAN</p>}
      <div className="my-3 border-t border-dashed border-stone-300" />
      <ul className="space-y-1.5">
        {sale.items?.map((it) => (
          <li key={it.product_id}>
            <p>{it.product_name}</p>
            <p className="flex justify-between text-stone-600">
              <span>
                {number(it.qty)} x {number(it.unit_price)}
              </span>
              <span className="text-stone-900 tabular-nums">{number(it.line_total)}</span>
            </p>
          </li>
        ))}
      </ul>
      <div className="my-3 border-t border-dashed border-stone-300" />
      <dl className="space-y-0.5 tabular-nums">
        <Row label="Subtotal" value={number(sale.subtotal)} />
        {sale.discount > 0 && <Row label="Diskon" value={`-${number(sale.discount)}`} />}
        <Row label="TOTAL" value={rupiah(sale.total)} bold />
        <Row label={paymentLabel[sale.payment_method]} value={number(sale.cash_paid)} />
        {sale.payment_method === "cash" && <Row label="Kembali" value={number(sale.change)} />}
      </dl>
      <div className="my-3 border-t border-dashed border-stone-300" />
      <p className="text-center text-xs text-stone-600">Terima kasih, selamat berbelanja kembali</p>
    </div>
  );
}

function Row({ label, value, bold }: { label: string; value: string; bold?: boolean }) {
  return (
    <div className={cx("flex justify-between gap-3", bold && "text-sm font-bold")}>
      <dt>{label}</dt>
      <dd className="text-right">{value}</dd>
    </div>
  );
}
