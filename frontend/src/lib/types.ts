export type Role = "owner" | "cashier";
export type PaymentMethod = "cash" | "qris" | "transfer";
export type MovementType = "in" | "adjust" | "sale" | "void";

export interface User {
  id: number;
  name: string;
  email: string;
  role: Role;
  active: boolean;
  created_at: string;
}

export interface AuthResponse {
  token: string;
  expires_at: string;
  user: User;
}

export interface Category {
  id: number;
  name: string;
  product_count: number;
}

export interface Product {
  id: number;
  sku: string;
  barcode: string;
  name: string;
  category: { id: number; name: string } | null;
  unit: string;
  cost_price: number; // 0 for cashiers: the API hides purchase prices from them
  sell_price: number;
  stock: number;
  min_stock: number;
  low_stock: boolean;
  active: boolean;
  created_at: string;
  updated_at: string;
}

export interface ProductInput {
  sku: string;
  barcode: string;
  name: string;
  category_id: number | null;
  unit: string;
  cost_price: number;
  sell_price: number;
  min_stock: number;
  active: boolean;
}

export interface Page<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
}

export interface Movement {
  id: number;
  product: { id: number; sku: string; name: string; unit: string };
  type: MovementType;
  qty: number;
  stock_after: number;
  unit_cost: number | null;
  note: string;
  sale_id: number | null;
  sale_number: string | null;
  user: { id: number; name: string };
  created_at: string;
}

export interface StockInput {
  product_id: number;
  type: "in" | "adjust";
  qty: number;
  unit_cost?: number;
  note: string;
}

export interface SaleItem {
  product_id: number;
  product_name: string;
  unit: string;
  qty: number;
  unit_price: number;
  line_total: number;
}

export interface Sale {
  id: number;
  number: string;
  cashier: { id: number; name: string };
  subtotal: number;
  discount: number;
  total: number;
  payment_method: PaymentMethod;
  cash_paid: number;
  change: number;
  status: "completed" | "void";
  void_reason: string | null;
  voided_by: { id: number; name: string } | null;
  voided_at: string | null;
  item_count: number;
  items?: SaleItem[];
  created_at: string;
}

export interface SaleList extends Page<Sale> {
  revenue: number;
}

export interface SaleInput {
  items: { product_id: number; qty: number }[];
  discount: number;
  payment_method: PaymentMethod;
  cash_paid: number;
}

export interface ShortItem {
  product_id: number;
  name: string;
  requested: number;
  available: number;
}

export interface Summary {
  from: string;
  to: string;
  revenue: number;
  transactions: number;
  items_sold: number;
  gross_profit: number;
  discounts: number;
  avg_ticket: number;
  void_count: number;
  daily: { date: string; revenue: number; transactions: number; gross_profit: number }[];
  top_products: { product_id: number; name: string; unit: string; qty: number; revenue: number }[];
  by_payment: Record<PaymentMethod, number>;
  low_stock: { id: number; name: string; unit: string; stock: number; min_stock: number }[];
  low_stock_count: number;
  inventory_value: number;
  active_products: number;
}
