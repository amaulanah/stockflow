package domain

import "time"

type Product struct {
	ID             int        `json:"id"`
	SKU            string     `json:"sku"`
	Name           string     `json:"name"`
	Price          int        `json:"price"`
	Stock          int        `json:"stock"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	LastMovementAt *time.Time `json:"last_movement_at"`
}

type ProductFilter struct {
	Search string
	Filter string
	Page   int
	Limit  int
}

type ProductPage struct {
	Data  []Product `json:"data"`
	Page  int       `json:"page"`
	Limit int       `json:"limit"`
	Total int       `json:"total"`
}

type CreateProductParams struct {
	SKU      string
	Name     string
	Price    int
	IsActive bool
}

type UpdateProductParams struct {
	SKU      string
	Name     string
	Price    int
	IsActive *bool
}

type StockMovement struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type StockAdjustmentParams struct {
	Type string
	Qty  int
	Note string
}

type StockAdjustmentResult struct {
	Product  Product       `json:"product"`
	Movement StockMovement `json:"movement"`
}
