package matchmaking

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
)

type MatchInvoker interface {
	Invoke(
		ctx context.Context,
		profile *openmatchpb.Profile,
	) ([]*openmatchpb.Match, error)
}

type Director struct {
	invoker   MatchInvoker
	allocator GameServerAllocator
	sessions  SessionManager
	logger    *slog.Logger
}

func NewDirector(
	invoker MatchInvoker,
	allocator GameServerAllocator,
	sessions SessionManager,
	logger *slog.Logger,
) (*Director, error) {
	if invoker == nil {
		return nil, errors.New("match invoker is required")
	}
	if allocator == nil {
		return nil, errors.New("game server allocator is required")
	}
	if sessions == nil {
		return nil, errors.New("session manager is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	return &Director{
		invoker:   invoker,
		allocator: allocator,
		sessions:  sessions,
		logger:    logger,
	}, nil
}

// RunOnce requests matches from Open Match and processes them.
func (d *Director) RunOnce(ctx context.Context) error {
	matches, err := d.invoker.Invoke(ctx, NewSoloProfile())
	if err != nil {
		return fmt.Errorf("invoke matchmaking: %w", err)
	}

	for _, match := range matches {
		if match == nil {
			continue
		}

		if err := d.processMatch(ctx, match); err != nil {
			d.logger.ErrorContext(
				ctx,
				"failed to process match",
				"match_id", match.GetId(),
				"error", err,
			)
		}
	}

	return nil
}

func (d *Director) processMatch(
	ctx context.Context,
	match *openmatchpb.Match,
) error {
	tickets := extractTickets(match)

	if len(tickets) != 1 {
		return fmt.Errorf(
			"solo match %s must contain exactly one ticket, got %d",
			match.GetId(),
			len(tickets),
		)
	}

	ticket := tickets[0]
	sessionID := ticket.GetAttributes().
		GetStringArgs()["session_id"]

	if sessionID == "" {
		return fmt.Errorf(
			"ticket %s has no session_id",
			ticket.GetId(),
		)
	}

	allocation, err := d.allocator.Allocate(ctx, ticket.GetId())
	if err != nil {
		_ = d.sessions.UpdateStatus(
			ctx,
			sessionID,
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		)

		return fmt.Errorf(
			"allocate GameServer for session %s: %w",
			sessionID,
			err,
		)
	}

	if allocation == nil {
		_ = d.sessions.UpdateStatus(
			ctx,
			sessionID,
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		)

		return fmt.Errorf(
			"allocator returned an empty allocation for session %s",
			sessionID,
		)
	}

	if allocation.Host == "" || allocation.Port == 0 {
		_ = d.sessions.UpdateStatus(
			ctx,
			sessionID,
			sessionv1.SessionStatus_SESSION_STATUS_FAILED,
		)

		return fmt.Errorf(
			"invalid GameServer address for session %s",
			sessionID,
		)
	}

	if err := d.sessions.AssignServer(
		ctx,
		sessionID,
		allocation.Host,
		allocation.Port,
	); err != nil {
		return fmt.Errorf(
			"assign GameServer to session %s: %w",
			sessionID,
			err,
		)
	}

	d.logger.InfoContext(
		ctx,
		"session assigned to GameServer",
		"session_id", sessionID,
		"match_id", match.GetId(),
		"game_server", allocation.GameServerName,
		"host", allocation.Host,
		"port", allocation.Port,
	)

	return nil
}

func extractTickets(
	match *openmatchpb.Match,
) []*openmatchpb.Ticket {
	var tickets []*openmatchpb.Ticket

	for _, roster := range match.GetRosters() {
		if roster == nil {
			continue
		}

		tickets = append(
			tickets,
			roster.GetTickets()...,
		)
	}

	return tickets
}
