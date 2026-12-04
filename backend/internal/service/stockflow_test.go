package service_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/internal/domain"
	"stockflow/backend/internal/service"
)

func openTestService(t *testing.T) (*service.Service, *pgxpool.Pool) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://stockflow:stockflow_password@localhost:5432/stockflow?sslmode=disable"
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("ping database: %v", err)
	}
	t.Cleanup(pool.Close)
	return service.New(pool), pool
}

func registerCleanup(t *testing.T, pool *pgxpool.Pool, productIDs []int, skus []string, orderIDs *[]int) {
	t.Cleanup(func() {
		ctx := context.Background()
		if len(skus) > 0 {
			_, _ = pool.Exec(ctx, "DELETE FROM sales_order_items WHERE sku = ANY($1)", skus)
		}
		if orderIDs != nil && len(*orderIDs) > 0 {
			_, _ = pool.Exec(ctx, "DELETE FROM sales_orders WHERE id = ANY($1)", *orderIDs)
		}
		if len(productIDs) > 0 {
			_, _ = pool.Exec(ctx, "DELETE FROM stock_movements WHERE product_id = ANY($1)", productIDs)
			_, _ = pool.Exec(ctx, "DELETE FROM products WHERE id = ANY($1)", productIDs)
		}
	})
}

func TestAdjustStockAndOrderLifecycle(t *testing.T) {
	svc, pool := openTestService(t)
	ctx := context.Background()
	sku := fmt.Sprintf("TST-LIFE-%d", time.Now().UnixNano())

	prod, err := svc.CreateProduct(ctx, domain.CreateProductParams{
		SKU:      sku,
		Name:     "Lifecycle Product",
		Price:    100000,
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}

	var orderIDs []int
	registerCleanup(t, pool, []int{prod.ID}, []string{sku}, &orderIDs)

	adj, err := svc.AdjustStock(ctx, prod.ID, domain.StockAdjustmentParams{
		Type: "in",
		Qty:  10,
		Note: "restock",
	})
	if err != nil {
		t.Fatalf("adjust stock: %v", err)
	}
	if adj.Product.Stock != 10 {
		t.Fatalf("want stock 10, got %d", adj.Product.Stock)
	}

	order, err := svc.CreateOrder(ctx, domain.CreateOrderParams{
		Customer: "Acme Corp",
		Items:    []domain.OrderItemRequest{{SKU: sku, Qty: 3}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	orderIDs = append(orderIDs, order.ID)

	if order.Total != 300000 {
		t.Fatalf("want total 300000, got %d", order.Total)
	}

	var stockAfterOrder int
	_ = pool.QueryRow(ctx, "SELECT stock FROM products WHERE id = $1", prod.ID).Scan(&stockAfterOrder)
	if stockAfterOrder != 7 {
		t.Fatalf("want stock 7, got %d", stockAfterOrder)
	}

	movements, err := svc.ListMovements(ctx, prod.ID)
	if err != nil {
		t.Fatalf("list movements: %v", err)
	}
	if len(movements) != 2 || movements[0].Type != "out" || movements[0].Qty != 3 {
		t.Fatalf("unexpected movements: %+v", movements)
	}

	cancelled, err := svc.CancelOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("cancel order: %v", err)
	}
	if cancelled.Status != "CANCELLED" || cancelled.CancelledAt == nil {
		t.Fatalf("unexpected cancelled order state: %+v", cancelled)
	}

	var stockAfterCancel int
	_ = pool.QueryRow(ctx, "SELECT stock FROM products WHERE id = $1", prod.ID).Scan(&stockAfterCancel)
	if stockAfterCancel != 10 {
		t.Fatalf("want restored stock 10, got %d", stockAfterCancel)
	}

	if _, err := svc.CancelOrder(ctx, order.ID); !errors.Is(err, domain.ErrOrderAlreadyCancelled) {
		t.Fatalf("want ErrOrderAlreadyCancelled, got %v", err)
	}
}

func TestCreateOrderAtomicityOnShortage(t *testing.T) {
	svc, pool := openTestService(t)
	ctx := context.Background()
	stamp := time.Now().UnixNano()
	skuA := fmt.Sprintf("TST-ATMA-%d", stamp)
	skuB := fmt.Sprintf("TST-ATMB-%d", stamp)

	prodA, err := svc.CreateProduct(ctx, domain.CreateProductParams{SKU: skuA, Name: "Part A", Price: 50000, IsActive: true})
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	prodB, err := svc.CreateProduct(ctx, domain.CreateProductParams{SKU: skuB, Name: "Part B", Price: 75000, IsActive: true})
	if err != nil {
		t.Fatalf("create B: %v", err)
	}
	registerCleanup(t, pool, []int{prodA.ID, prodB.ID}, []string{skuA, skuB}, nil)

	if _, err := svc.AdjustStock(ctx, prodA.ID, domain.StockAdjustmentParams{Type: "in", Qty: 10, Note: "seed"}); err != nil {
		t.Fatalf("seed A: %v", err)
	}
	if _, err := svc.AdjustStock(ctx, prodB.ID, domain.StockAdjustmentParams{Type: "in", Qty: 2, Note: "seed"}); err != nil {
		t.Fatalf("seed B: %v", err)
	}

	var ordersBefore int
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM sales_orders").Scan(&ordersBefore)

	_, err = svc.CreateOrder(ctx, domain.CreateOrderParams{
		Customer: "Atomic Buyer",
		Items: []domain.OrderItemRequest{
			{SKU: skuA, Qty: 5},
			{SKU: skuB, Qty: 5},
		},
	})

	var shortage *domain.InsufficientStockError
	if !errors.As(err, &shortage) {
		t.Fatalf("want InsufficientStockError, got %v", err)
	}
	if shortage.SKU != skuB || shortage.Available != 2 {
		t.Fatalf("want sku=%s available=2, got sku=%s available=%d", skuB, shortage.SKU, shortage.Available)
	}

	var stockA, stockB, ordersAfter, movCountA int
	_ = pool.QueryRow(ctx, "SELECT stock FROM products WHERE id = $1", prodA.ID).Scan(&stockA)
	_ = pool.QueryRow(ctx, "SELECT stock FROM products WHERE id = $1", prodB.ID).Scan(&stockB)
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM sales_orders").Scan(&ordersAfter)
	_ = pool.QueryRow(ctx, "SELECT COUNT(*) FROM stock_movements WHERE product_id = $1", prodA.ID).Scan(&movCountA)

	if stockA != 10 || stockB != 2 {
		t.Fatalf("stock changed after rollback: A=%d B=%d", stockA, stockB)
	}
	if ordersAfter != ordersBefore {
		t.Fatalf("order count changed after rollback: before=%d after=%d", ordersBefore, ordersAfter)
	}
	if movCountA != 1 {
		t.Fatalf("movement count changed for A: %d", movCountA)
	}
}

func TestConcurrentOrderPlacement(t *testing.T) {
	svc, pool := openTestService(t)
	ctx := context.Background()
	sku := fmt.Sprintf("TST-CONC-%d", time.Now().UnixNano())

	prod, err := svc.CreateProduct(ctx, domain.CreateProductParams{
		SKU:      sku,
		Name:     "Limited Unit",
		Price:    200000,
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}

	var orderIDs []int
	registerCleanup(t, pool, []int{prod.ID}, []string{sku}, &orderIDs)

	if _, err := svc.AdjustStock(ctx, prod.ID, domain.StockAdjustmentParams{Type: "in", Qty: 5, Note: "seed"}); err != nil {
		t.Fatalf("seed stock: %v", err)
	}

	const workers = 10
	gate := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex

	succeeded := 0
	rejected := 0

	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-gate

			order, err := svc.CreateOrder(ctx, domain.CreateOrderParams{
				Customer: fmt.Sprintf("Buyer-%d", idx),
				Items:    []domain.OrderItemRequest{{SKU: sku, Qty: 1}},
			})

			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				succeeded++
				orderIDs = append(orderIDs, order.ID)
				return
			}
			var shortage *domain.InsufficientStockError
			if errors.As(err, &shortage) {
				rejected++
				return
			}
			t.Errorf("worker %d failed unexpectedly: %v", idx, err)
		}(i)
	}

	close(gate)
	wg.Wait()

	if succeeded != 5 || rejected != 5 {
		t.Fatalf("want 5 succeeded and 5 rejected, got succeeded=%d rejected=%d", succeeded, rejected)
	}

	var remaining int
	_ = pool.QueryRow(ctx, "SELECT stock FROM products WHERE id = $1", prod.ID).Scan(&remaining)
	if remaining != 0 {
		t.Fatalf("want remaining stock 0, got %d", remaining)
	}
}
