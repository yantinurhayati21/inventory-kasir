import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, ApiError } from "../lib/api";
import { useAuth } from "../lib/auth";
import type { User } from "../lib/types";
import { Page, PageHeader } from "../components/Layout";
import { Avatar, Badge, Button, Card, ErrorState, Field, Input, Modal, PageLoader, Select } from "../components/ui";

export function UsersPage() {
  const { user: me } = useAuth();
  const qc = useQueryClient();
  const users = useQuery({ queryKey: ["users"], queryFn: api.users });
  const [adding, setAdding] = useState(false);
  const [confirm, setConfirm] = useState<User | null>(null);

  const toggle = useMutation({
    mutationFn: (u: User) => api.setUserActive(u.id, !u.active),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["users"] });
      setConfirm(null);
    },
  });

  return (
    <Page>
      <PageHeader title="Pengguna" subtitle="Akun kasir dibuat oleh pemilik. Kasir yang dinonaktifkan langsung tidak bisa masuk." actions={<Button onClick={() => setAdding(true)}>Tambah kasir</Button>} />
      <Card>
        {users.isPending ? (
          <PageLoader />
        ) : users.isError ? (
          <div className="p-4">
            <ErrorState message={users.error.message} onRetry={() => void users.refetch()} />
          </div>
        ) : (
          <ul className="divide-y divide-stone-100">
            {users.data.map((u) => (
              <li key={u.id} className="flex flex-wrap items-center gap-4 px-5 py-3.5">
                <Avatar name={u.name} id={u.id} size="md" />
                <div className="min-w-0 flex-1">
                  <p className="font-medium text-stone-900">
                    {u.name} {u.id === me?.id && <span className="font-normal text-stone-500">(kamu)</span>}
                  </p>
                  <p className="truncate text-sm text-stone-500">{u.email}</p>
                </div>
                <Badge tone={u.role === "owner" ? "blue" : "neutral"}>{u.role === "owner" ? "Pemilik" : "Kasir"}</Badge>
                {u.active ? <Badge tone="green">Aktif</Badge> : <Badge tone="red">Nonaktif</Badge>}
                {u.id !== me?.id && (
                  <Button variant="secondary" className="py-1.5" onClick={() => (u.active ? setConfirm(u) : toggle.mutate(u))}>
                    {u.active ? "Nonaktifkan" : "Aktifkan"}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>

      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title="Nonaktifkan akun?"
        size="sm"
        footer={
          <>
            <Button variant="secondary" onClick={() => setConfirm(null)}>
              Batal
            </Button>
            <Button variant="danger" loading={toggle.isPending} onClick={() => confirm && toggle.mutate(confirm)}>
              Nonaktifkan
            </Button>
          </>
        }
      >
        <p className="text-sm text-stone-700">
          {confirm?.name} akan langsung keluar dan tidak bisa masuk lagi. Riwayat transaksinya tetap tersimpan, dan akun bisa diaktifkan kembali kapan saja.
        </p>
      </Modal>

      <AddUser open={adding} onClose={() => setAdding(false)} />
    </Page>
  );
}

function AddUser({ open, onClose }: { open: boolean; onClose: () => void }) {
  const qc = useQueryClient();
  const [v, setV] = useState({ name: "", email: "", password: "", role: "cashier" });
  const [errors, setErrors] = useState<Record<string, string>>({});

  const save = useMutation({
    mutationFn: () => api.createUser(v),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["users"] });
      setV({ name: "", email: "", password: "", role: "cashier" });
      setErrors({});
      onClose();
    },
    onError: (err) => setErrors(err instanceof ApiError && Object.keys(err.fields).length ? err.fields : { _: err.message }),
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    const errs: Record<string, string> = {};
    if (v.name.trim().length < 2) errs.name = "Isi nama";
    if (!/^\S+@\S+\.\S+$/.test(v.email.trim())) errs.email = "Email tidak valid";
    if (v.password.length < 8) errs.password = "Minimal 8 karakter";
    if (Object.keys(errs).length) return setErrors(errs);
    save.mutate();
  }

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Tambah pengguna"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>
            Batal
          </Button>
          <Button type="submit" form="user-form" loading={save.isPending}>
            Simpan
          </Button>
        </>
      }
    >
      <form id="user-form" onSubmit={submit} noValidate className="space-y-4">
        {errors._ && (
          <p role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-800 ring-1 ring-red-200">
            {errors._}
          </p>
        )}
        <Field label="Nama" error={errors.name}>
          {(p) => <Input {...p} value={v.name} onChange={(e) => setV({ ...v, name: e.target.value })} />}
        </Field>
        <Field label="Email" error={errors.email} hint="Dipakai untuk masuk">
          {(p) => <Input {...p} type="email" autoComplete="off" value={v.email} onChange={(e) => setV({ ...v, email: e.target.value })} />}
        </Field>
        <Field label="Kata sandi awal" error={errors.password} hint="Minimal 8 karakter. Berikan ke kasir secara langsung.">
          {(p) => <Input {...p} type="password" autoComplete="new-password" value={v.password} onChange={(e) => setV({ ...v, password: e.target.value })} />}
        </Field>
        <Field label="Peran" error={errors.role}>
          {(p) => (
            <Select {...p} value={v.role} onChange={(e) => setV({ ...v, role: e.target.value })}>
              <option value="cashier">Kasir</option>
              <option value="owner">Pemilik</option>
            </Select>
          )}
        </Field>
      </form>
    </Modal>
  );
}
