-- Bootstrap a NEW demo database. This is not an upgrade script for the 2022 schema.
BEGIN;
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    name TEXT NOT NULL UNIQUE,
    password TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('admin', 'employee', 'customer'))
);
CREATE TABLE products (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    name TEXT NOT NULL,
    symbol TEXT NOT NULL DEFAULT '',
    price NUMERIC(12,2) NOT NULL CHECK (price > 0),
    num_in_stock INTEGER NOT NULL CHECK (num_in_stock >= 0)
);
CREATE TABLE orders (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    owner_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    cash BOOLEAN NOT NULL DEFAULT TRUE,
    tax_rate NUMERIC(6,5) NOT NULL CHECK (tax_rate BETWEEN 0 AND 1),
    subtotal NUMERIC(16,2) NOT NULL CHECK (subtotal >= 0),
    tax NUMERIC(16,2) NOT NULL CHECK (tax >= 0),
    total NUMERIC(16,2) NOT NULL CHECK (total >= 0)
);
CREATE TABLE items (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ,
    order_id BIGINT NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
    product_id BIGINT NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 1000000),
    unit_price NUMERIC(12,2) NOT NULL CHECK (unit_price > 0),
    UNIQUE (order_id, product_id)
);
CREATE INDEX orders_owner_id_idx ON orders(owner_id, id);
CREATE INDEX items_product_id_idx ON items(product_id);
-- Demo-only accounts; passwords are documented in README.md and stored as bcrypt hashes.
INSERT INTO users(name, password, role) VALUES
('admin', '$2a$10$PmTN9Lm7mGu1K7LYEP0d2.oSwYLs/Pkg7UyDTX5rQl0gH3sxJNDJa', 'admin'),
('employee', '$2a$10$mGcBwnkyXdvlId.R6fuFFOmC3ZVltYMwBXgcvxULM8FJh1jF5RPqm', 'employee'),
('customer', '$2a$10$uV27qlN6LzBVY3WGioDA.eIxnNH9aQPOdcsnbLFa7qf3gB1F5hM0O', 'customer');
INSERT INTO products(name, symbol, price, num_in_stock) VALUES
('Apple', '🍎', 1.25, 100), ('Banana', '🍌', 0.75, 100),
('Orange', '🍊', 1.50, 100), ('Cherries', '🍒', 3.00, 50);
INSERT INTO orders(owner_id, cash, tax_rate, subtotal, tax, total)
SELECT id, TRUE, 0.05, 4.00, 0.20, 4.20 FROM users WHERE name = 'customer';
INSERT INTO items(order_id, product_id, quantity, unit_price)
SELECT o.id, p.id, 2, p.price FROM orders o CROSS JOIN products p WHERE p.name IN ('Apple', 'Banana');
COMMIT;
