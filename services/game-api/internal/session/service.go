package session

import (
	"context"
	"fmt"
	"time"

	"uuid"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{
		repository: repository,
	}
}

// CreateSession creates a new session for a player.
func (s *Service) CreateSession(
	ctx context.Context,
	req *sessionv1.CreateSessionRequest,
) (*sessionv1.Session, error) {
	if req == nil {
		return nil, ErrInvalidPlayerID
	}

	playerID := req.GetPlayerId()

	if _, err := uuid.Parse(playerID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPlayerID, err)
	}

	now := time.Now().UTC()

	gameSession := &sessionv1.Session{
		Id:        uuid.NewV7().String(),
		PlayerId:  playerID,
		Status:    sessionv1.SessionStatus_SESSION_STATUS_QUEUED,
		CreatedAt: timestamppb.New(now),
		UpdatedAt: timestamppb.New(now),
	}

	if err := s.repository.Create(ctx, gameSession); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return gameSession, nil
}

// GetSession retrieves an existing session.
func (s *Service) GetSession(
	ctx context.Context,
	req *sessionv1.GetSessionRequest,
) (*sessionv1.Session, error) {
	if req == nil {
		return nil, ErrInvalidSessionID
	}

	sessionID := req.GetSessionId()

	if _, err := uuid.Parse(sessionID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSessionID, err)
	}

	gameSession, err := s.repository.Get(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	return gameSession, nil
}

// CancelSession cancels a session that has not started.
func (s *Service) CancelSession(
	ctx context.Context,
	req *sessionv1.CancelSessionRequest,
) (*sessionv1.Session, error) {
	if req == nil {
		return nil, ErrInvalidSessionID
	}

	sessionID := req.GetSessionId()

	if _, err := uuid.Parse(sessionID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSessionID, err)
	}

	gameSession, err := s.repository.Get(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("get session for cancellation: %w", err)
	}

	if gameSession.Status == sessionv1.SessionStatus_SESSION_STATUS_CANCELLED {
		return nil, ErrAlreadyCancelled
	}

	switch gameSession.Status {
	case sessionv1.SessionStatus_SESSION_STATUS_QUEUED,
		sessionv1.SessionStatus_SESSION_STATUS_MATCHING:
		// These states can be cancelled.

	default:
		return nil, fmt.Errorf(
			"%w: cannot cancel session with status %s",
			ErrInvalidTransition,
			gameSession.Status,
		)
	}

	gameSession.Status = sessionv1.SessionStatus_SESSION_STATUS_CANCELLED
	gameSession.UpdatedAt = timestamppb.Now()

	if err := s.repository.Update(ctx, gameSession); err != nil {
		return nil, fmt.Errorf("cancel session: %w", err)
	}

	return gameSession, nil
}

// UpdateStatus updates the session status.
// This is intended for internal service operations, such as matchmaking
// and game-server lifecycle updates.
func (s *Service) UpdateStatus(
	ctx context.Context,
	sessionID string,
	newStatus sessionv1.SessionStatus,
) error {
	if _, err := uuid.Parse(sessionID); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidSessionID, err)
	}

	gameSession, err := s.repository.Get(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("get session for status update: %w", err)
	}

	if !canTransition(gameSession.Status, newStatus) {
		return fmt.Errorf(
			"%w: %s -> %s",
			ErrInvalidTransition,
			gameSession.Status,
			newStatus,
		)
	}

	gameSession.Status = newStatus
	gameSession.UpdatedAt = timestamppb.Now()

	if err := s.repository.Update(ctx, gameSession); err != nil {
		return fmt.Errorf("update session status: %w", err)
	}

	return nil
}

// AssignServer assigns an allocated game server to a matching session.
func (s *Service) AssignServer(
	ctx context.Context,
	sessionID string,
	host string,
	port uint32,
) error {
	if host == "" || port == 0 {
		return fmt.Errorf("invalid game server address")
	}

	gameSession, err := s.repository.Get(ctx, sessionID)
	if err != nil {
		return fmt.Errorf("get session for server assignment: %w", err)
	}

	if gameSession.GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_MATCHING {
		return fmt.Errorf(
			"%w: cannot assign server to session with status %s",
			ErrInvalidTransition,
			gameSession.GetStatus(),
		)
	}

	gameSession.ServerHost = host
	gameSession.ServerPort = port
	gameSession.Status = sessionv1.SessionStatus_SESSION_STATUS_READY
	gameSession.UpdatedAt = timestamppb.Now()

	if err := s.repository.Update(ctx, gameSession); err != nil {
		return fmt.Errorf("assign game server: %w", err)
	}

	return nil
}

// canTransition defines the allowed session lifecycle transitions.
func canTransition(
	current sessionv1.SessionStatus,
	next sessionv1.SessionStatus,
) bool {
	switch current {
	case sessionv1.SessionStatus_SESSION_STATUS_QUEUED:
		return next == sessionv1.SessionStatus_SESSION_STATUS_MATCHING ||
			next == sessionv1.SessionStatus_SESSION_STATUS_CANCELLED ||
			next == sessionv1.SessionStatus_SESSION_STATUS_FAILED

	case sessionv1.SessionStatus_SESSION_STATUS_MATCHING:
		return next == sessionv1.SessionStatus_SESSION_STATUS_READY ||
			next == sessionv1.SessionStatus_SESSION_STATUS_CANCELLED ||
			next == sessionv1.SessionStatus_SESSION_STATUS_FAILED

	case sessionv1.SessionStatus_SESSION_STATUS_READY:
		return next == sessionv1.SessionStatus_SESSION_STATUS_IN_GAME ||
			next == sessionv1.SessionStatus_SESSION_STATUS_FAILED

	case sessionv1.SessionStatus_SESSION_STATUS_IN_GAME:
		return next == sessionv1.SessionStatus_SESSION_STATUS_COMPLETED ||
			next == sessionv1.SessionStatus_SESSION_STATUS_FAILED

	default:
		return false
	}
}
