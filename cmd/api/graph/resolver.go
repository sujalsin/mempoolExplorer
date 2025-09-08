package graph

import (
	"mempool-explorer/internal/database"
	"mempool-explorer/internal/redis"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	db    *database.DB
	redis *redis.Client
}

// NewResolver creates a new resolver with dependencies
func NewResolver(db *database.DB, redis *redis.Client) *Resolver {
	return &Resolver{
		db:    db,
		redis: redis,
	}
}
