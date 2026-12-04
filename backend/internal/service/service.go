package service

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/backend/internal/repository"
)

type Service struct {
	pool  *pgxpool.Pool
	store *repository.Store
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{
		pool:  pool,
		store: repository.New(pool),
	}
}

func (s *Service) withTx(ctx context.Context, fn func(txStore *repository.Store) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := fn(repository.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
