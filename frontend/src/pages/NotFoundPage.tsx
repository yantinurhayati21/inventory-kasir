import { Link } from "react-router";
import { Page } from "../components/Layout";
import { EmptyState } from "../components/ui";
import { homeFor, useAuth } from "../lib/auth";

export function NotFoundPage() {
  const { user } = useAuth();
  return (
    <Page>
      <EmptyState
        title="Halaman tidak ditemukan"
        text="Alamat yang kamu buka tidak ada atau sudah dipindah."
        action={
          <Link to={homeFor(user)} className="text-sm font-medium text-brand-700 underline underline-offset-2">
            Kembali ke beranda
          </Link>
        }
      />
    </Page>
  );
}
