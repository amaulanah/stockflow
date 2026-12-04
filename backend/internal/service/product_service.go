package service

import (
	"context"
	"strings"

	"stockflow/backend/internal/domain"
	"stockflow/backend/internal/repository"
)

func (s *Service) ListProducts(ctx context.Context, filter domain.ProductFilter) (domain.ProductPage, error) {
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.Limit < 1 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	filter.Search = strings.TrimSpace(filter.Search)

	items, total, err := s.store.ListProducts(ctx, filter)
	if err != nil {
		return domain.ProductPage{}, err
	}

	return domain.ProductPage{
		Data:  items,
		Page:  filter.Page,
		Limit: filter.Limit,
		Total: total,
	}, nil
}

func (s *Service) CreateProduct(ctx context.Context, params domain.CreateProductParams) (domain.Product, error) {
	sku, name, err := validateProductFields(params.SKU, params.Name, params.Price)
	if err != nil {
		return domain.Product{}, err
	}
	params.SKU = sku
	params.Name = name

	return s.store.InsertProduct(ctx, params)
}

func (s *Service) UpdateProduct(ctx context.Context, id int, params domain.UpdateProductParams) (domain.Product, error) {
	sku, name, err := validateProductFields(params.SKU, params.Name, params.Price)
	if err != nil {
		return domain.Product{}, err
	}
	params.SKU = sku
	params.Name = name

	updated, err := s.store.UpdateProduct(ctx, id, params)
	if err != nil {
		return domain.Product{}, err
	}
	return s.store.FindProductByID(ctx, updated.ID)
}

func (s *Service) DeleteProduct(ctx context.Context, id int) error {
	return s.store.DeleteProduct(ctx, id)
}

func (s *Service) AdjustStock(ctx context.Context, productID int, params domain.StockAdjustmentParams) (domain.StockAdjustmentResult, error) {
	if params.Type != "in" && params.Type != "out" {
		return domain.StockAdjustmentResult{}, &domain.ValidationError{Message: "type must be 'in' or 'out'"}
	}
	if params.Qty <= 0 {
		return domain.StockAdjustmentResult{}, &domain.ValidationError{Message: "qty must be > 0"}
	}
	note := strings.TrimSpace(params.Note)

	var result domain.StockAdjustmentResult
	err := s.withTx(ctx, func(txStore *repository.Store) error {
		prod, err := txStore.LockProductByID(ctx, productID)
		if err != nil {
			return err
		}

		delta := params.Qty
		if params.Type == "out" {
			if prod.Stock < params.Qty {
				return &domain.InsufficientStockError{Available: prod.Stock}
			}
			delta = -params.Qty
		}

		updatedProd, err := txStore.ShiftProductStock(ctx, productID, delta)
		if err != nil {
			return err
		}

		movement, err := txStore.RecordMovement(ctx, productID, params.Type, params.Qty, note)
		if err != nil {
			return err
		}

		updatedProd.LastMovementAt = &movement.CreatedAt
		result = domain.StockAdjustmentResult{
			Product:  updatedProd,
			Movement: movement,
		}
		return nil
	})
	if err != nil {
		return domain.StockAdjustmentResult{}, err
	}

	return result, nil
}

func (s *Service) ListMovements(ctx context.Context, productID int) ([]domain.StockMovement, error) {
	if _, err := s.store.FindProductByID(ctx, productID); err != nil {
		return nil, err
	}
	return s.store.ListMovementsByProduct(ctx, productID)
}

func validateProductFields(sku, name string, price int) (string, string, error) {
	sku = strings.TrimSpace(sku)
	name = strings.TrimSpace(name)

	if sku == "" {
		return "", "", &domain.ValidationError{Message: "sku is required"}
	}
	if name == "" {
		return "", "", &domain.ValidationError{Message: "name is required"}
	}
	if price < 0 {
		return "", "", &domain.ValidationError{Message: "price must be >= 0"}
	}
	return sku, name, nil
}
