package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/session"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type SessionRepository struct {
	db *sql.DB
}

var _ session.Repository = (*SessionRepository)(nil)

func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{
		db: db,
	}
}

func (r *SessionRepository) Create(
	ctx context.Context,
	s *sessionv1.Session,
) error {
	query := `
        INSERT INTO sessions (
            id,
            player_id,
            status,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5)
    `
	status := s.Status.String()
	createdAt := s.GetCreatedAt().AsTime()
	updatedAt := s.GetUpdatedAt().AsTime()

	_, err := r.db.ExecContext(
		ctx,
		query,
		s.Id,
		s.PlayerId,
		status,
		createdAt,
		updatedAt,
	)

	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}

	return nil
}

func (r *SessionRepository) Get(
	ctx context.Context,
	id string,
) (*sessionv1.Session, error) {
	query := `
		SELECT
			id,
			player_id,
			status,
			server_host,
			server_port,
			created_at,
			updated_at
		FROM sessions
		WHERE id = $1
	`

	var s sessionv1.Session
	var status string
	var createdAt, updatedAt time.Time
	var serverPort int64

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&s.Id,
		&s.PlayerId,
		&status,
		&s.S,
		&createdAt,
		&updatedAt,
	)

	// Handle database errors before processing scanned values.
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, session.ErrNotFound
		}

		return nil, fmt.Errorf("get session: %w", err)
	}

	// Convert PostgreSQL enum string to Protobuf enum.
	parsedStatus, ok := sessionv1.SessionStatus_value[status]
	if !ok {
		return nil, fmt.Errorf("get session: unknown status %q", status)
	}

	s.Status = sessionv1.SessionStatus(parsedStatus)
	s.CreatedAt = timestamppb.New(createdAt)
	s.UpdatedAt = timestamppb.New(updatedAt)

	return &s, nil
}

func (r *SessionRepository) Update(
	ctx context.Context,
	s *sessionv1.Session,
) error {
	query := `
        UPDATE sessions
        SET
            status = $2,
            updated_at = $3
        WHERE id = $1
    `

	updatedAt := s.GetUpdatedAt().AsTime()
	status := s.Status.String()
	result, err := r.db.ExecContext(
		ctx,
		query,
		s.Id,
		status,
		updatedAt,
	)

	if err != nil {
		return fmt.Errorf("update session: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("get affected rows: %w", err)
	}

	if rows == 0 {
		return session.ErrNotFound
	}

	return nil
}
