package matchmaking

import (
	"context"
	"fmt"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/session"
)

type SessionManager interface {
	UpdateStatus(
		ctx context.Context,
		sessionID string,
		newStatus sessionv1.SessionStatus,
	) error

	AssignServer(
		ctx context.Context,
		sessionID string,
		host string,
		port uint32,
	) error
}

type Service struct {
	sessions  SessionManager
	tickets   TicketProvider
	allocator GameServerAllocator
}

func NewService(
	sessions SessionManager,
	tickets TicketProvider,
	allocator GameServerAllocator,
) *Service {
	return &Service{
		sessions:  sessions,
		tickets:   tickets,
		allocator: allocator,
	}
}

// Queue submits a session to matchmaking.
func (s *Service) Queue(
	ctx context.Context,
	gameSession *sessionv1.Session,
) (string, error) {
	if gameSession == nil || gameSession.GetId() == "" {
		return "", ErrInvalidTicket
	}

	if gameSession.GetPlayerId() == "" {
		return "", ErrInvalidTicket
	}

	if gameSession.GetStatus() != sessionv1.SessionStatus_SESSION_STATUS_QUEUED {
		return "", fmt.Errorf(
			"%w: expected QUEUED, got %s",
			ErrInvalidTicket,
			gameSession.GetStatus(),
		)
	}

	// Transition the session before submitting its ticket.
	if err := s.sessions.UpdateStatus(
		ctx,
		gameSession.GetId(),
		sessionv1.SessionStatus_SESSION_STATUS_MATCHING,
	); err != nil {
		return "", fmt.Errorf("update session status: %w", err)
	}

	ticket := Ticket{
		SessionID: gameSession.GetId(),
		PlayerID:  gameSession.GetPlayerId(),
	}

	ticketID, err := s.tickets.CreateTicket(ctx, ticket)
	if err != nil {
		// Ticket submission failed. Mark the session as failed.
		if updateErr := s.sessions.UpdateStatus(
			ctx,
			gameSession.GetId(),
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		); updateErr != nil {
			return "", fmt.Errorf(
				"create matchmaking ticket: %w; mark session failed: %v",
				err,
				updateErr,
			)
		}

		return "", fmt.Errorf("create matchmaking ticket: %w", err)
	}

	return ticketID, nil
}

// HandleMatch processes a ticket after Open Match finds a match.
func (s *Service) HandleMatch(
	ctx context.Context,
	ticket Ticket,
) (*Allocation, error) {
	if ticket.ID == "" || ticket.SessionID == "" {
		return nil, ErrInvalidTicket
	}

	allocation, err := s.allocator.Allocate(ctx, ticket.ID)
	if err != nil {
		if updateErr := s.sessions.UpdateStatus(
			ctx,
			ticket.SessionID,
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		); updateErr != nil {
			return nil, fmt.Errorf(
				"allocate game server: %w; mark session failed: %v",
				err,
				updateErr,
			)
		}

		return nil, fmt.Errorf("%w: %v", ErrAllocationFailed, err)
	}

	if allocation == nil || allocation.Host == "" || allocation.Port == 0 {
		_ = s.sessions.UpdateStatus(
			ctx,
			ticket.SessionID,
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		)

		return nil, ErrAllocationFailed
	}

	if err := s.sessions.AssignServer(
		ctx,
		ticket.SessionID,
		allocation.Host,
		allocation.Port,
	); err != nil {
		return nil, fmt.Errorf("assign allocated server: %w", err)
	}

	// The ticket is no longer needed after successful assignment.
	if err := s.tickets.DeactivateTicket(ctx, ticket.ID); err != nil {
		return allocation, fmt.Errorf("deactivate matchmaking ticket: %w", err)
	}

	return allocation, nil
}

// Cancel removes a session from matchmaking.
func (s *Service) Cancel(
	ctx context.Context,
	ticketID string,
) error {
	if ticketID == "" {
		return ErrInvalidTicket
	}

	if err := s.tickets.DeactivateTicket(ctx, ticketID); err != nil {
		return fmt.Errorf("deactivate matchmaking ticket: %w", err)
	}

	return nil
}

// Keep the session package dependency explicit for compile-time checks.
var _ interface {
	UpdateStatus(
		context.Context,
		string,
		sessionv1.SessionStatus,
	) error
} = (*session.Service)(nil)
