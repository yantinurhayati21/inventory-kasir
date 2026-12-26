import type { ReactNode } from "react";
import { Navigate, Route, Routes, useLocation } from "react-router";
import { afterLogin, useAuth } from "./lib/auth";
import { Layout } from "./components/Layout";
import { PageLoader } from "./components/ui";
import { LoginPage } from "./pages/LoginPage";
import { PosPage } from "./pages/PosPage";
import { DashboardPage } from "./pages/DashboardPage";
import { ProductsPage } from "./pages/ProductsPage";
import { StockPage } from "./pages/StockPage";
import { SalesPage } from "./pages/SalesPage";
import { UsersPage } from "./pages/UsersPage";
import { NotFoundPage } from "./pages/NotFoundPage";

function RequireAuth({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth();
  const location = useLocation();
  if (loading) return <PageLoader />;
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname }} />;
  return children;
}

/** Owner-only pages. A cashier who opens one is sent to the cashier screen. */
function OwnerOnly({ children }: { children: ReactNode }) {
  const { isOwner } = useAuth();
  return isOwner ? children : <Navigate to="/kasir" replace />;
}

function LoginRoute() {
  const { user, loading } = useAuth();
  const from = (useLocation().state as { from?: string } | null)?.from;
  if (loading) return <PageLoader />;
  // Signed in (or just signed in): go back to the requested page if allowed.
  return user ? <Navigate to={afterLogin(user, from)} replace /> : <LoginPage />;
}

export default function App() {
  return (
    <Routes>
      <Route path="/login" element={<LoginRoute />} />
      <Route
        element={
          <RequireAuth>
            <Layout />
          </RequireAuth>
        }
      >
        <Route index element={<OwnerOnly><DashboardPage /></OwnerOnly>} />
        <Route path="kasir" element={<PosPage />} />
        <Route path="transaksi" element={<SalesPage />} />
        <Route path="produk" element={<OwnerOnly><ProductsPage /></OwnerOnly>} />
        <Route path="stok" element={<OwnerOnly><StockPage /></OwnerOnly>} />
        <Route path="pengguna" element={<OwnerOnly><UsersPage /></OwnerOnly>} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
