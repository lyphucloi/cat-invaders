package postgres

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/session"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type SessionRepository struct {
	db *gorm.DB
}

var _ session.Repository = (*SessionRepository)(nil)

func NewSessionRepository(db *gorm.DB) *SessionRepository {
	return &SessionRepository{
		db: db,
	}
}

func (r *SessionRepository) Create(
	ctx context.Context,
	s *sessionv1.Session,
) error {
	record := Session{
		ID:         s.GetId(),
		PlayerID:   s.GetPlayerId(),
		Status:     s.GetStatus().String(),
		ServerHost: s.GetServerHost(),
		ServerPort: s.GetServerPort(),
		CreatedAt:  s.GetCreatedAt().AsTime(),
		UpdatedAt:  s.GetUpdatedAt().AsTime(),
	}

	if err := r.db.WithContext(ctx).Create(&record).Error; err != nil {
		return fmt.Errorf("create session: %w", err)
	}

	return nil
}

func (r *SessionRepository) Get(
	ctx context.Context,
	id string,
) (*sessionv1.Session, error) {
	var record Session

	err := r.db.WithContext(ctx).
		First(&record, "id = ?", id).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, session.ErrNotFound
		}

		return nil, fmt.Errorf("get session: %w", err)
	}

	status, ok := sessionv1.SessionStatus_value[record.Status]
	if !ok {
		return nil, fmt.Errorf(
			"get session: unknown status %q",
			record.Status,
		)
	}

	return &sessionv1.Session{
		Id:         record.ID,
		PlayerId:   record.PlayerID,
		Status:     sessionv1.SessionStatus(status),
		ServerHost: record.ServerHost,
		ServerPort: record.ServerPort,
		CreatedAt:  timestamppb.New(record.CreatedAt),
		UpdatedAt:  timestamppb.New(record.UpdatedAt),
	}, nil
}

func (r *SessionRepository) Update(
	ctx context.Context,
	s *sessionv1.Session,
) error {
	result := r.db.WithContext(ctx).
		Model(&Session{}).
		Where("id = ?", s.GetId()).
		Updates(Session{
			Status:     s.GetStatus().String(),
			ServerHost: s.GetServerHost(),
			ServerPort: s.GetServerPort(),
			UpdatedAt:  s.GetUpdatedAt().AsTime(),
		})

	if result.Error != nil {
		return fmt.Errorf("update session: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return session.ErrNotFound
	}

	return nil
}
