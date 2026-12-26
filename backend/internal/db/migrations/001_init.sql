-- All money is stored as whole Rupiah in BIGINT. Never floats for money.

CREATE TABLE users (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT        NOT NULL,
    email         TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    role          TEXT        NOT NULL CHECK (role IN ('owner', 'cashier')),
    active        BOOLEAN     NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE categories (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE products (
    id          BIGSERIAL PRIMARY KEY,
    sku         TEXT        NOT NULL UNIQUE,
    barcode     TEXT        UNIQUE,
    name        TEXT        NOT NULL,
    category_id BIGINT      REFERENCES categories (id) ON DELETE SET NULL,
    unit        TEXT        NOT NULL DEFAULT 'pcs',
    cost_price  BIGINT      NOT NULL CHECK (cost_price >= 0),
    sell_price  BIGINT      NOT NULL CHECK (sell_price >= 0),
    stock       INTEGER     NOT NULL DEFAULT 0 CHECK (stock >= 0), -- the database itself refuses negative stock
    min_stock   INTEGER     NOT NULL DEFAULT 0 CHECK (min_stock >= 0),
    active      BOOLEAN     NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX products_category_idx ON products (category_id);
CREATE INDEX products_name_idx ON products (lower(name));

CREATE TABLE sales (
    id             BIGSERIAL PRIMARY KEY,
    number         TEXT        NOT NULL UNIQUE, -- e.g. TRX-20261221-0007
    cashier_id     BIGINT      NOT NULL REFERENCES users (id),
    subtotal       BIGINT      NOT NULL CHECK (subtotal >= 0),
    discount       BIGINT      NOT NULL DEFAULT 0 CHECK (discount >= 0),
    total          BIGINT      NOT NULL CHECK (total >= 0),
    cost_total     BIGINT      NOT NULL CHECK (cost_total >= 0), -- for gross profit
    payment_method TEXT        NOT NULL CHECK (payment_method IN ('cash', 'qris', 'transfer')),
    cash_paid      BIGINT      NOT NULL DEFAULT 0,
    change_amount  BIGINT      NOT NULL DEFAULT 0,
    status         TEXT        NOT NULL DEFAULT 'completed' CHECK (status IN ('completed', 'void')),
    void_reason    TEXT,
    voided_by      BIGINT      REFERENCES users (id),
    voided_at      TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX sales_created_idx ON sales (created_at DESC);
CREATE INDEX sales_cashier_idx ON sales (cashier_id, created_at DESC);

-- Price and cost are copied onto each line, so old receipts and reports
-- stay correct after a product's price changes.
CREATE TABLE sale_items (
    id           BIGSERIAL PRIMARY KEY,
    sale_id      BIGINT  NOT NULL REFERENCES sales (id) ON DELETE CASCADE,
    product_id   BIGINT  NOT NULL REFERENCES products (id),
    product_name TEXT    NOT NULL,
    unit         TEXT    NOT NULL,
    qty          INTEGER NOT NULL CHECK (qty > 0),
    unit_price   BIGINT  NOT NULL,
    unit_cost    BIGINT  NOT NULL,
    line_total   BIGINT  NOT NULL
);

CREATE INDEX sale_items_sale_idx ON sale_items (sale_id);
CREATE INDEX sale_items_product_idx ON sale_items (product_id);

-- Stock ledger: every change to products.stock has one row here.
CREATE TABLE stock_movements (
    id          BIGSERIAL PRIMARY KEY,
    product_id  BIGINT      NOT NULL REFERENCES products (id),
    type        TEXT        NOT NULL CHECK (type IN ('in', 'adjust', 'sale', 'void')),
    qty         INTEGER     NOT NULL CHECK (qty <> 0), -- signed: +in, -sale
    stock_after INTEGER     NOT NULL,
    unit_cost   BIGINT,
    note        TEXT        NOT NULL DEFAULT '',
    sale_id     BIGINT      REFERENCES sales (id),
    user_id     BIGINT      NOT NULL REFERENCES users (id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX stock_movements_product_idx ON stock_movements (product_id, created_at DESC);
CREATE INDEX stock_movements_created_idx ON stock_movements (created_at DESC);

-- One counter per day for receipt numbers.
CREATE TABLE sale_counters (
    day  DATE    PRIMARY KEY,
    last INTEGER NOT NULL
);
