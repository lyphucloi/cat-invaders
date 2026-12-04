package session

import (
	"context"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
)

type Repository interface {
	Create(ctx context.Context, gameSession *sessionv1.Session) error
	Get(ctx context.Context, id string) (*sessionv1.Session, error)
	Update(ctx context.Context, gameSession *sessionv1.Session) error
}
