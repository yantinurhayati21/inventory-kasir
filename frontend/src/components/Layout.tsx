import { useEffect, useState, type ReactNode } from "react";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import { homeFor, useAuth } from "../lib/auth";
import { Avatar, cx } from "./ui";

export function Logo() {
  return (
    <span className="flex items-center gap-2.5">
      <img src="/favicon.svg" alt="" className="size-8" />
      <span className="text-lg font-semibold tracking-tight text-stone-900">StokKasir</span>
    </span>
  );
}

const icons: Record<string, ReactNode> = {
  pos: <path d="M3 4h2l2.4 11.2a2 2 0 0 0 2 1.6h7.7a2 2 0 0 0 2-1.5L21 8H6.2M10 21h.01M17 21h.01" />,
  dashboard: <path d="M4 13h6V4H4zm10 7h6v-9h-6zM4 20h6v-4H4zm10-16v4h6V4z" />,
  products: <path d="M21 8 12 3 3 8v8l9 5 9-5zM3 8l9 5 9-5M12 13v8" />,
  stock: <path d="M4 7h16M4 12h10M4 17h7M17 14v7m-3-3 3 3 3-3" />,
  sales: <path d="M6 3h12v18l-3-2-3 2-3-2-3 2zM9 8h6M9 12h6" />,
  users: <path d="M16 19v-1a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v1M9 10a3 3 0 1 0 0-6 3 3 0 0 0 0 6m13 9v-1a4 4 0 0 0-3-3.9M16 4.1a3 3 0 0 1 0 5.8" />,
};

function NavItem({ to, icon, label }: { to: string; icon: string; label: string }) {
  return (
    <NavLink
      to={to}
      end={to === "/"}
      className={({ isActive }) =>
        cx(
          "flex items-center gap-3 rounded-lg px-3 py-2 text-sm font-medium transition-colors",
          isActive ? "bg-brand-50 text-brand-800" : "text-stone-600 hover:bg-stone-100 hover:text-stone-900",
        )
      }
    >
      <svg viewBox="0 0 24 24" className="size-[18px] shrink-0" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {icons[icon]}
      </svg>
      {label}
    </NavLink>
  );
}

export function Layout() {
  const { user, isOwner, logout } = useAuth();
  const [open, setOpen] = useState(false);
  const location = useLocation();
  useEffect(() => setOpen(false), [location.pathname]);

  const sidebar = (
    <div className="flex h-full flex-col border-r border-stone-200 bg-white px-3 py-4">
      <Link to={homeFor(user)} className="px-2 pb-6">
        <Logo />
      </Link>
      <nav className="space-y-1" aria-label="Menu utama">
        <NavItem to="/kasir" icon="pos" label="Kasir" />
        {isOwner && <NavItem to="/" icon="dashboard" label="Dashboard" />}
        <NavItem to="/transaksi" icon="sales" label="Transaksi" />
        {isOwner && (
          <>
            <p className="px-3 pt-5 pb-1 text-xs font-medium text-stone-500">Kelola toko</p>
            <NavItem to="/produk" icon="products" label="Produk" />
            <NavItem to="/stok" icon="stock" label="Stok" />
            <NavItem to="/pengguna" icon="users" label="Pengguna" />
          </>
        )}
      </nav>
      {user && (
        <div className="mt-auto flex items-center gap-3 border-t border-stone-100 px-2 pt-4">
          <Avatar name={user.name} id={user.id} size="md" />
          <div className="min-w-0 flex-1">
            <p className="truncate text-sm font-medium text-stone-900">{user.name}</p>
            <p className="truncate text-xs text-stone-500">{user.role === "owner" ? "Pemilik" : "Kasir"}</p>
          </div>
          <button onClick={logout} className="rounded-md p-1.5 text-stone-500 hover:bg-stone-100 hover:text-stone-900" aria-label="Keluar" title="Keluar">
            <svg viewBox="0 0 24 24" className="size-[18px]" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
              <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9" />
            </svg>
          </button>
        </div>
      )}
    </div>
  );

  return (
    <div className="min-h-dvh lg:pl-56">
      <aside className="fixed inset-y-0 left-0 hidden w-56 lg:block print:hidden">{sidebar}</aside>

      <header className="sticky top-0 z-30 flex items-center justify-between border-b border-stone-200 bg-white px-4 py-2.5 lg:hidden print:hidden">
        <Link to={homeFor(user)}>
          <Logo />
        </Link>
        <button onClick={() => setOpen(true)} className="rounded-md p-2 text-stone-600 hover:bg-stone-100" aria-label="Buka menu">
          <svg viewBox="0 0 24 24" className="size-5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
            <path d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </button>
      </header>
      {open && (
        <div className="fixed inset-0 z-40 lg:hidden" role="dialog" aria-modal="true" aria-label="Menu">
          <div className="absolute inset-0 bg-stone-950/40" onClick={() => setOpen(false)} />
          <div className="absolute inset-y-0 left-0 w-64">{sidebar}</div>
        </div>
      )}

      <Outlet />
    </div>
  );
}

/** Standard page width and padding (the cashier screen uses its own full-width layout). */
export function Page({ children }: { children: ReactNode }) {
  return <main className="mx-auto max-w-6xl px-4 py-6 sm:px-6 lg:px-8 lg:py-8">{children}</main>;
}

export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-2xl font-semibold tracking-tight text-stone-900">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-stone-500">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
    </div>
  );
}
