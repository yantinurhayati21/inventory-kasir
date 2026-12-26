import type {
  AuthResponse,
  Category,
  Movement,
  Page,
  Product,
  ProductInput,
  Sale,
  SaleInput,
  SaleList,
  ShortItem,
  StockInput,
  Summary,
  User,
} from "./types";

const BASE = (import.meta.env.VITE_API_URL ?? "").replace(/\/$/, "");
const TOKEN_KEY = "stokkasir.token";

/** Error thrown for any failed request. `fields` has per-field messages; `items` lists stock shortages. */
export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public fields: Record<string, string> = {},
    public items: ShortItem[] = [],
  ) {
    super(message);
  }
}

let token: string | null = localStorage.getItem(TOKEN_KEY);
let onUnauthorized: (() => void) | null = null;

export function setToken(t: string | null) {
  token = t;
  if (t) localStorage.setItem(TOKEN_KEY, t);
  else localStorage.removeItem(TOKEN_KEY);
}

export const hasToken = () => token !== null;

/** Called when the API rejects our token, so the app can send the user to sign in. */
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers.Authorization = `Bearer ${token}`;

  let res: Response;
  try {
    res = await fetch(BASE + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  } catch {
    throw new ApiError(0, "network", "Tidak bisa terhubung ke server. Periksa koneksi lalu coba lagi.");
  }

  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const e = data?.error;
    if (res.status === 401 && token) onUnauthorized?.();
    throw new ApiError(res.status, e?.code ?? "error", e?.message ?? res.statusText, e?.fields ?? {}, e?.items ?? []);
  }
  return data as T;
}

function query(params: object): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== "" && v !== false) qs.set(k, v === true ? "1" : String(v));
  }
  const s = qs.toString();
  return s ? `?${s}` : "";
}

export interface ProductFilters {
  q?: string;
  category_id?: number;
  low_stock?: boolean;
  active?: "true" | "false" | "all";
  sort?: "name" | "stock" | "updated";
  page?: number;
  page_size?: number;
}

export interface SaleFilters {
  from?: string;
  to?: string;
  status?: "completed" | "void" | "";
  cashier_id?: number;
  q?: string;
  page?: number;
}

export const api = {
  login: (email: string, password: string) => request<AuthResponse>("POST", "/api/auth/login", { email, password }),
  me: () => request<User>("GET", "/api/auth/me"),

  users: () => request<User[]>("GET", "/api/users"),
  createUser: (u: { name: string; email: string; password: string; role: string }) => request<User>("POST", "/api/users", u),
  setUserActive: (id: number, active: boolean) => request<User>("PATCH", `/api/users/${id}`, { active }),

  categories: () => request<Category[]>("GET", "/api/categories"),
  createCategory: (name: string) => request<Category>("POST", "/api/categories", { name }),

  products: (f: ProductFilters = {}) => request<Page<Product>>("GET", `/api/products${query(f)}`),
  /** Every product matching the filter, page by page (the API serves at most 100 per page). */
  allProducts: async (f: ProductFilters = {}) => {
    const first = await request<Page<Product>>("GET", `/api/products${query({ ...f, page: 1, page_size: 100 })}`);
    const pages = Math.ceil(first.total / 100);
    const rest = await Promise.all(
      Array.from({ length: Math.max(0, pages - 1) }, (_, i) => request<Page<Product>>("GET", `/api/products${query({ ...f, page: i + 2, page_size: 100 })}`)),
    );
    return { ...first, items: first.items.concat(...rest.map((r) => r.items)), page_size: first.total };
  },
  product: (id: number) => request<Product>("GET", `/api/products/${id}`),
  createProduct: (p: ProductInput) => request<Product>("POST", "/api/products", p),
  updateProduct: (id: number, p: ProductInput) => request<Product>("PUT", `/api/products/${id}`, p),

  movements: (f: { product_id?: number; type?: string; page?: number }) =>
    request<Page<Movement>>("GET", `/api/stock/movements${query(f)}`),
  adjustStock: (m: StockInput) => request<Movement>("POST", "/api/stock/movements", m),

  checkout: (s: SaleInput) => request<Sale>("POST", "/api/sales", s),
  sales: (f: SaleFilters) => request<SaleList>("GET", `/api/sales${query(f)}`),
  sale: (id: number) => request<Sale>("GET", `/api/sales/${id}`),
  voidSale: (id: number, reason: string) => request<Sale>("POST", `/api/sales/${id}/void`, { reason }),

  summary: (from: string, to: string) => request<Summary>("GET", `/api/reports/summary${query({ from, to })}`),
};
