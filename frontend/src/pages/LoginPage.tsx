import { useState, type FormEvent } from "react";
import { ApiError } from "../lib/api";
import { useAuth } from "../lib/auth";
import { Logo } from "../components/Layout";
import { Button, Field, Input } from "../components/ui";

// Public demo accounts created by the API seed (see backend/internal/seed).
const DEMO = [
  { role: "Pemilik", email: "pemilik@stokkasir.test", note: "Dashboard, produk, stok, laporan" },
  { role: "Kasir", email: "kasir@stokkasir.test", note: "Layar kasir dan transaksinya sendiri" },
];
const DEMO_PASSWORD = "demo12345";

export function LoginPage() {
  const { login } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function signIn(e: string, p: string) {
    setBusy(true);
    setError("");
    try {
      // The /login route redirects as soon as the user is set (see LoginRoute in App).
      await login(e, p);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Gagal masuk. Coba lagi.");
      setBusy(false);
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!email.trim() || !password) {
      setError("Isi email dan kata sandi.");
      return;
    }
    void signIn(email.trim(), password);
  }

  return (
    <main className="grid min-h-dvh lg:grid-cols-2">
      <section className="hidden flex-col justify-between bg-brand-800 p-12 text-white lg:flex">
        <span className="flex items-center gap-2.5">
          <img src="/favicon.svg" alt="" className="size-9 rounded-lg ring-2 ring-white/20" />
          <span className="text-lg font-semibold">StokKasir</span>
        </span>
        <div className="max-w-md">
          <h2 className="text-3xl leading-tight font-semibold tracking-tight">Kasir cepat, stok selalu tercatat.</h2>
          <p className="mt-4 text-brand-100">
            Setiap penjualan langsung mengurangi stok, setiap barang masuk tercatat, dan pemilik toko bisa melihat omzet serta laba kotor setiap hari.
          </p>
          <ul className="mt-8 space-y-3 text-sm text-brand-50">
            {["Scan barcode atau cari nama barang", "Hitung kembalian otomatis, cetak struk", "Peringatan stok menipis", "Laporan omzet dan produk terlaris"].map((t) => (
              <li key={t} className="flex items-center gap-3">
                <svg viewBox="0 0 24 24" className="size-5 shrink-0 text-brand-100" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                  <path d="m5 12 5 5L20 7" />
                </svg>
                {t}
              </li>
            ))}
          </ul>
        </div>
        <p className="text-xs text-brand-100">Proyek portofolio · Go, PostgreSQL, React, TypeScript</p>
      </section>

      <section className="flex items-center justify-center px-4 py-10 sm:px-8">
        <div className="w-full max-w-sm">
          <div className="mb-8 lg:hidden">
            <Logo />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">Masuk</h1>
          <p className="mt-1 text-sm text-stone-500">Gunakan akun yang dibuat oleh pemilik toko.</p>

          <form onSubmit={onSubmit} className="mt-6 space-y-4" noValidate>
            {error && (
              <p role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 ring-1 ring-red-200">
                {error}
              </p>
            )}
            <Field label="Email">{(p) => <Input {...p} type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} />}</Field>
            <Field label="Kata sandi">
              {(p) => <Input {...p} type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />}
            </Field>
            <Button type="submit" loading={busy} className="w-full py-2.5">
              Masuk
            </Button>
          </form>

          <div className="mt-8 rounded-xl bg-white p-4 ring-1 ring-stone-200">
            <p className="text-sm font-medium text-stone-900">Coba akun demo</p>
            <p className="mt-0.5 text-xs text-stone-500">Kata sandi semua akun demo: {DEMO_PASSWORD}</p>
            <div className="mt-3 grid gap-2">
              {DEMO.map((d) => (
                <button
                  key={d.email}
                  type="button"
                  disabled={busy}
                  onClick={() => void signIn(d.email, DEMO_PASSWORD)}
                  className="rounded-lg px-3 py-2 text-left ring-1 ring-stone-200 transition-colors hover:bg-brand-50 hover:ring-brand-600 disabled:opacity-60"
                >
                  <span className="block text-sm font-medium text-stone-900">Masuk sebagai {d.role}</span>
                  <span className="block text-xs text-stone-500">{d.note}</span>
                </button>
              ))}
            </div>
          </div>
        </div>
      </section>
    </main>
  );
}
