package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"stockflow/backend/internal/domain"
)

func (s *Store) InsertOrder(ctx context.Context, customer string, total int) (domain.SalesOrder, error) {
	const query = `
		INSERT INTO sales_orders (customer, status, total)
		VALUES ($1, 'CREATED', $2)
		RETURNING id, customer, status, total, created_at, cancelled_at`

	var o domain.SalesOrder
	err := s.db.QueryRow(ctx, query, customer, total).Scan(
		&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt,
	)
	return o, err
}

func (s *Store) InsertOrderItem(ctx context.Context, orderID int, sku string, qty, unitPrice int) (domain.SalesOrderItem, error) {
	const query = `
		INSERT INTO sales_order_items (order_id, sku, qty, unit_price)
		VALUES ($1, $2, $3, $4)
		RETURNING id, order_id, sku, qty, unit_price`

	var item domain.SalesOrderItem
	err := s.db.QueryRow(ctx, query, orderID, sku, qty, unitPrice).Scan(
		&item.ID, &item.OrderID, &item.SKU, &item.Qty, &item.UnitPrice,
	)
	return item, err
}

func (s *Store) FindOrderByID(ctx context.Context, id int) (domain.SalesOrder, error) {
	const query = `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1`

	var o domain.SalesOrder
	err := s.db.QueryRow(ctx, query, id).Scan(
		&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SalesOrder{}, domain.ErrNotFound
	}
	return o, err
}

func (s *Store) LockOrderByID(ctx context.Context, id int) (domain.SalesOrder, error) {
	const query = `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		WHERE id = $1
		FOR UPDATE`

	var o domain.SalesOrder
	err := s.db.QueryRow(ctx, query, id).Scan(
		&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SalesOrder{}, domain.ErrNotFound
	}
	return o, err
}

func (s *Store) ListItemsByOrder(ctx context.Context, orderID int) ([]domain.SalesOrderItem, error) {
	const query = `
		SELECT id, order_id, sku, qty, unit_price
		FROM sales_order_items
		WHERE order_id = $1
		ORDER BY sku ASC`

	rows, err := s.db.Query(ctx, query, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.SalesOrderItem, 0)
	for rows.Next() {
		var item domain.SalesOrderItem
		if err := rows.Scan(&item.ID, &item.OrderID, &item.SKU, &item.Qty, &item.UnitPrice); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) SetOrderCancelled(ctx context.Context, id int) (domain.SalesOrder, error) {
	const query = `
		UPDATE sales_orders
		SET status = 'CANCELLED', cancelled_at = now()
		WHERE id = $1
		RETURNING id, customer, status, total, created_at, cancelled_at`

	var o domain.SalesOrder
	err := s.db.QueryRow(ctx, query, id).Scan(
		&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt,
	)
	return o, err
}

func (s *Store) ListOrders(ctx context.Context) ([]domain.SalesOrder, error) {
	const query = `
		SELECT id, customer, status, total, created_at, cancelled_at
		FROM sales_orders
		ORDER BY created_at DESC, id DESC`

	rows, err := s.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]domain.SalesOrder, 0)
	for rows.Next() {
		var o domain.SalesOrder
		if err := rows.Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt); err != nil {
			return nil, err
		}
		o.Items = make([]domain.SalesOrderItem, 0)
		orders = append(orders, o)
	}
	return orders, rows.Err()
}
