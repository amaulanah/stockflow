package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"stockflow/backend/internal/domain"
	"stockflow/backend/internal/repository"
)

func (s *Service) CreateOrder(ctx context.Context, params domain.CreateOrderParams) (domain.SalesOrder, error) {
	customer := strings.TrimSpace(params.Customer)
	if customer == "" {
		return domain.SalesOrder{}, &domain.ValidationError{Message: "customer is required"}
	}

	items, err := normalizeOrderItems(params.Items)
	if err != nil {
		return domain.SalesOrder{}, err
	}

	skus := make([]string, len(items))
	for i, item := range items {
		skus[i] = item.SKU
	}

	var created domain.SalesOrder
	err = s.withTx(ctx, func(txStore *repository.Store) error {
		products, err := txStore.LockProductsBySKUs(ctx, skus)
		if err != nil {
			return err
		}

		for _, item := range items {
			if _, ok := products[item.SKU]; !ok {
				return &domain.ValidationError{Message: fmt.Sprintf("unknown sku: %s", item.SKU)}
			}
		}

		total := 0
		for _, item := range items {
			prod := products[item.SKU]
			if prod.Stock < item.Qty {
				return &domain.InsufficientStockError{
					SKU:       item.SKU,
					Available: prod.Stock,
				}
			}
			total += prod.Price * item.Qty
		}

		order, err := txStore.InsertOrder(ctx, customer, total)
		if err != nil {
			return err
		}

		order.Items = make([]domain.SalesOrderItem, 0, len(items))
		note := fmt.Sprintf("Order #%d", order.ID)

		for _, item := range items {
			prod := products[item.SKU]
			if _, err := txStore.ShiftProductStock(ctx, prod.ID, -item.Qty); err != nil {
				return err
			}
			line, err := txStore.InsertOrderItem(ctx, order.ID, prod.SKU, item.Qty, prod.Price)
			if err != nil {
				return err
			}
			if _, err := txStore.RecordMovement(ctx, prod.ID, "out", item.Qty, note); err != nil {
				return err
			}
			order.Items = append(order.Items, line)
		}

		created = order
		return nil
	})
	if err != nil {
		return domain.SalesOrder{}, err
	}

	return created, nil
}

func (s *Service) CancelOrder(ctx context.Context, orderID int) (domain.SalesOrder, error) {
	var cancelled domain.SalesOrder
	err := s.withTx(ctx, func(txStore *repository.Store) error {
		order, err := txStore.LockOrderByID(ctx, orderID)
		if err != nil {
			return err
		}
		if order.Status == "CANCELLED" {
			return domain.ErrOrderAlreadyCancelled
		}

		items, err := txStore.ListItemsByOrder(ctx, orderID)
		if err != nil {
			return err
		}

		skus := make([]string, len(items))
		for i, item := range items {
			skus[i] = item.SKU
		}

		products, err := txStore.LockProductsBySKUs(ctx, skus)
		if err != nil {
			return err
		}

		note := fmt.Sprintf("Cancel Order #%d", orderID)
		for _, item := range items {
			prod := products[item.SKU]
			if _, err := txStore.ShiftProductStock(ctx, prod.ID, item.Qty); err != nil {
				return err
			}
			if _, err := txStore.RecordMovement(ctx, prod.ID, "in", item.Qty, note); err != nil {
				return err
			}
		}

		updated, err := txStore.SetOrderCancelled(ctx, orderID)
		if err != nil {
			return err
		}

		updated.Items = items
		cancelled = updated
		return nil
	})
	if err != nil {
		return domain.SalesOrder{}, err
	}

	return cancelled, nil
}

func (s *Service) GetOrder(ctx context.Context, orderID int) (domain.SalesOrder, error) {
	order, err := s.store.FindOrderByID(ctx, orderID)
	if err != nil {
		return domain.SalesOrder{}, err
	}
	items, err := s.store.ListItemsByOrder(ctx, orderID)
	if err != nil {
		return domain.SalesOrder{}, err
	}
	order.Items = items
	return order, nil
}

func (s *Service) ListOrders(ctx context.Context) ([]domain.SalesOrder, error) {
	return s.store.ListOrders(ctx)
}

func normalizeOrderItems(raw []domain.OrderItemRequest) ([]domain.OrderItemRequest, error) {
	if len(raw) == 0 {
		return nil, &domain.ValidationError{Message: "items must not be empty"}
	}

	seen := make(map[string]struct{}, len(raw))
	items := make([]domain.OrderItemRequest, 0, len(raw))

	for i, item := range raw {
		sku := strings.TrimSpace(item.SKU)
		if sku == "" {
			return nil, &domain.ValidationError{Message: fmt.Sprintf("items[%d].sku is required", i)}
		}
		if item.Qty <= 0 {
			return nil, &domain.ValidationError{Message: fmt.Sprintf("items[%d].qty must be > 0", i)}
		}
		if _, dup := seen[sku]; dup {
			return nil, &domain.ValidationError{Message: fmt.Sprintf("duplicate sku in order: %s", sku)}
		}
		seen[sku] = struct{}{}
		items = append(items, domain.OrderItemRequest{SKU: sku, Qty: item.Qty})
	}

	slices.SortFunc(items, func(a, b domain.OrderItemRequest) int {
		return cmp.Compare(a.SKU, b.SKU)
	})
	return items, nil
}
