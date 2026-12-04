INSERT INTO products (sku, name, price, stock, is_active) VALUES
    ('SKU-001', 'Thermal Label Printer 80mm',       1450000,  48, TRUE),
    ('SKU-002', 'Barcode Scanner 2D USB',            425000,  29, TRUE),
    ('SKU-003', 'Thermal Paper Roll 80x80mm (Pack)',  85000,   7, TRUE),
    ('SKU-004', 'Heavy Duty Packing Tape 48mm',       22000,  85, TRUE),
    ('SKU-005', 'Corrugated Shipping Box Medium',     15000, 120, TRUE),
    ('SKU-006', 'Bubble Wrap Roll 125cm x 50m',      165000,   6, TRUE),
    ('SKU-007', 'Industrial Pallet Stretch Film',    135000,  18, TRUE),
    ('SKU-008', 'Digital Bench Scale 30kg',          890000,   4, TRUE),
    ('SKU-009', 'Hand Pallet Truck 2.5 Ton',        4200000,   3, TRUE),
    ('SKU-010', 'Safety Gloves Anti-Cut Pair',        45000,  40, TRUE),
    ('SKU-011', 'Warehouse Rack Boltless 5-Tier',   1250000,   9, TRUE),
    ('SKU-012', 'Dot-Matrix Invoice Printer',       2100000,   2, FALSE),
    ('SKU-013', 'Label Dispenser Stand',              50000,   0, TRUE),
    ('SKU-014', 'Carton Sealer Spare Blade',          99000,   0, FALSE);

INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT id, 'in',
    CASE sku
        WHEN 'SKU-001' THEN 50
        WHEN 'SKU-002' THEN 30
        WHEN 'SKU-003' THEN 10
        ELSE stock
    END,
    'Initial warehouse stock',
    now() - interval '2 days'
FROM products
WHERE sku NOT IN ('SKU-013', 'SKU-014');

WITH o1 AS (
    INSERT INTO sales_orders (customer, status, total, created_at)
    VALUES ('PT Maju Bersama', 'CREATED', 3325000, now() - interval '5 hours')
    RETURNING id
)
INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
SELECT o1.id, v.sku, v.qty, v.unit_price
FROM o1, (VALUES ('SKU-001', 2, 1450000), ('SKU-002', 1, 425000)) AS v(sku, qty, unit_price);

INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT id, 'out', 2, 'Order #1', now() - interval '5 hours' FROM products WHERE sku = 'SKU-001'
UNION ALL
SELECT id, 'out', 1, 'Order #1', now() - interval '5 hours' FROM products WHERE sku = 'SKU-002';

WITH o2 AS (
    INSERT INTO sales_orders (customer, status, total, created_at)
    VALUES ('CV Sinar Abadi', 'CREATED', 255000, now() - interval '2 hours')
    RETURNING id
)
INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
SELECT o2.id, 'SKU-003', 3, 85000 FROM o2;

INSERT INTO stock_movements (product_id, type, qty, note, created_at)
SELECT id, 'out', 3, 'Order #2', now() - interval '2 hours' FROM products WHERE sku = 'SKU-003';
