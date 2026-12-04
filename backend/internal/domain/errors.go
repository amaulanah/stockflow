package domain

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound              = errors.New("resource not found")
	ErrDuplicateSKU          = errors.New("sku already exists")
	ErrProductHasHistory     = errors.New("product has movement history")
	ErrOrderAlreadyCancelled = errors.New("order is already cancelled")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type InsufficientStockError struct {
	SKU       string
	Available int
}

func (e *InsufficientStockError) Error() string {
	if e.SKU != "" {
		return fmt.Sprintf("insufficient stock for %s (available: %d)", e.SKU, e.Available)
	}
	return fmt.Sprintf("insufficient stock (available: %d)", e.Available)
}
