package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"stockflow/backend/internal/domain"
)

func (s *Store) ListProducts(ctx context.Context, f domain.ProductFilter) ([]domain.Product, int, error) {
	var conditions []string
	var args []any

	if f.Search != "" {
		args = append(args, "%"+f.Search+"%")
		pos := len(args)
		conditions = append(conditions, fmt.Sprintf("(p.sku ILIKE $%d OR p.name ILIKE $%d)", pos, pos))
	}

	switch f.Filter {
	case "active":
		conditions = append(conditions, "p.is_active = TRUE")
	case "inactive":
		conditions = append(conditions, "p.is_active = FALSE")
	case "low_stock":
		conditions = append(conditions, "p.stock <= 10")
	}

	whereSQL := ""
	if len(conditions) > 0 {
		whereSQL = " WHERE " + strings.Join(conditions, " AND ")
	}

	var total int
	if err := s.db.QueryRow(ctx, "SELECT COUNT(*) FROM products p"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}

	limitPos := len(args) + 1
	offsetPos := len(args) + 2
	queryArgs := append(args, f.Limit, (f.Page-1)*f.Limit)

	query := fmt.Sprintf(`
		SELECT p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at,
		       (SELECT MAX(m.created_at) FROM stock_movements m WHERE m.product_id = p.id) AS last_movement_at
		FROM products p%s
		ORDER BY p.id DESC
		LIMIT $%d OFFSET $%d`, whereSQL, limitPos, offsetPos)

	rows, err := s.db.Query(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Product, 0)
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.LastMovementAt); err != nil {
			return nil, 0, fmt.Errorf("scan product: %w", err)
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func (s *Store) FindProductByID(ctx context.Context, id int) (domain.Product, error) {
	const query = `
		SELECT p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at,
		       (SELECT MAX(m.created_at) FROM stock_movements m WHERE m.product_id = p.id) AS last_movement_at
		FROM products p
		WHERE p.id = $1`

	var p domain.Product
	err := s.db.QueryRow(ctx, query, id).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.LastMovementAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, domain.ErrNotFound
	}
	return p, err
}

func (s *Store) LockProductByID(ctx context.Context, id int) (domain.Product, error) {
	const query = `
		SELECT id, sku, name, price, stock, is_active, created_at
		FROM products
		WHERE id = $1
		FOR UPDATE`

	var p domain.Product
	err := s.db.QueryRow(ctx, query, id).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Product{}, domain.ErrNotFound
	}
	return p, err
}

func (s *Store) LockProductsBySKUs(ctx context.Context, skus []string) (map[string]domain.Product, error) {
	const query = `
		SELECT id, sku, name, price, stock, is_active, created_at
		FROM products
		WHERE sku = ANY($1)
		ORDER BY sku ASC
		FOR UPDATE`

	rows, err := s.db.Query(ctx, query, skus)
	if err != nil {
		return nil, fmt.Errorf("lock products: %w", err)
	}
	defer rows.Close()

	locked := make(map[string]domain.Product, len(skus))
	for rows.Next() {
		var p domain.Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt); err != nil {
			return nil, err
		}
		locked[p.SKU] = p
	}
	return locked, rows.Err()
}

func (s *Store) InsertProduct(ctx context.Context, params domain.CreateProductParams) (domain.Product, error) {
	const query = `
		INSERT INTO products (sku, name, price, is_active)
		VALUES ($1, $2, $3, $4)
		RETURNING id, sku, name, price, stock, is_active, created_at`

	var p domain.Product
	err := s.db.QueryRow(ctx, query, params.SKU, params.Name, params.Price, params.IsActive).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	if err != nil {
		if isPGCode(err, pgUniqueViolation) {
			return domain.Product{}, domain.ErrDuplicateSKU
		}
		return domain.Product{}, err
	}
	return p, nil
}

func (s *Store) UpdateProduct(ctx context.Context, id int, params domain.UpdateProductParams) (domain.Product, error) {
	const query = `
		UPDATE products
		SET sku = $1, name = $2, price = $3, is_active = COALESCE($4, is_active)
		WHERE id = $5
		RETURNING id, sku, name, price, stock, is_active, created_at`

	var p domain.Product
	err := s.db.QueryRow(ctx, query, params.SKU, params.Name, params.Price, params.IsActive, id).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Product{}, domain.ErrNotFound
		}
		if isPGCode(err, pgUniqueViolation) {
			return domain.Product{}, domain.ErrDuplicateSKU
		}
		return domain.Product{}, err
	}
	return p, nil
}

func (s *Store) DeleteProduct(ctx context.Context, id int) error {
	tag, err := s.db.Exec(ctx, "DELETE FROM products WHERE id = $1", id)
	if err != nil {
		if isPGCode(err, pgForeignKeyViolation) {
			return domain.ErrProductHasHistory
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Store) ShiftProductStock(ctx context.Context, id, delta int) (domain.Product, error) {
	const query = `
		UPDATE products
		SET stock = stock + $1
		WHERE id = $2 AND stock + $1 >= 0
		RETURNING id, sku, name, price, stock, is_active, created_at`

	var p domain.Product
	err := s.db.QueryRow(ctx, query, delta, id).Scan(
		&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt,
	)
	return p, err
}

func (s *Store) RecordMovement(ctx context.Context, productID int, movType string, qty int, note string) (domain.StockMovement, error) {
	const query = `
		INSERT INTO stock_movements (product_id, type, qty, note)
		VALUES ($1, $2, $3, $4)
		RETURNING id, product_id, type, qty, COALESCE(note, ''), created_at`

	var m domain.StockMovement
	err := s.db.QueryRow(ctx, query, productID, movType, qty, note).Scan(
		&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt,
	)
	return m, err
}

func (s *Store) ListMovementsByProduct(ctx context.Context, productID int) ([]domain.StockMovement, error) {
	const query = `
		SELECT id, product_id, type, qty, COALESCE(note, ''), created_at
		FROM stock_movements
		WHERE product_id = $1
		ORDER BY created_at DESC, id DESC`

	rows, err := s.db.Query(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]domain.StockMovement, 0)
	for rows.Next() {
		var m domain.StockMovement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt); err != nil {
			return nil, err
		}
		history = append(history, m)
	}
	return history, rows.Err()
}
