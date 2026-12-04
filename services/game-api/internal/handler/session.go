package handler

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/session"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SessionServer struct {
	sessionv1.UnimplementedSessionServiceServer

	service *session.Service
}

func NewSessionServer(service *session.Service) *SessionServer {
	return &SessionServer{
		service: service,
	}
}

func (s *SessionServer) CreateSession(
	ctx context.Context,
	req *sessionv1.CreateSessionRequest,
) (*sessionv1.CreateSessionResponse, error) {
	if req == nil || strings.TrimSpace(req.GetPlayerId()) == "" {
		return nil, status.Error(codes.InvalidArgument, "player_id is required")
	}

	result, err := s.service.CreateSession(ctx, req)
	if err != nil {
		slog.Error(
			"failed to create session",
			"error", err,
			"player_id", req.GetPlayerId(),
		)

		return nil, mapSessionError(err)
	}

	return &sessionv1.CreateSessionResponse{
		Session: result,
	}, nil
}

func (s *SessionServer) GetSession(
	ctx context.Context,
	req *sessionv1.GetSessionRequest,
) (*sessionv1.GetSessionResponse, error) {
	if req == nil || strings.TrimSpace(req.GetSessionId()) == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	result, err := s.service.GetSession(ctx, req)
	if err != nil {
		slog.Error(
			"failed to get session",
			"error", err,
			"session_id", req.GetSessionId(),
		)

		return nil, mapSessionError(err)
	}

	return &sessionv1.GetSessionResponse{
		Session: result,
	}, nil
}

func (s *SessionServer) CancelSession(
	ctx context.Context,
	req *sessionv1.CancelSessionRequest,
) (*sessionv1.CancelSessionResponse, error) {
	if req == nil || strings.TrimSpace(req.GetSessionId()) == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	result, err := s.service.CancelSession(ctx, req)
	if err != nil {
		return nil, mapSessionError(err)
	}

	return &sessionv1.CancelSessionResponse{
		Session: result,
	}, nil
}

func mapSessionError(err error) error {
	switch {
	case errors.Is(err, session.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())

	case errors.Is(err, session.ErrInvalidPlayerID),
		errors.Is(err, session.ErrInvalidSessionID):
		return status.Error(codes.InvalidArgument, err.Error())

	case errors.Is(err, session.ErrInvalidTransition),
		errors.Is(err, session.ErrAlreadyCancelled):
		return status.Error(codes.FailedPrecondition, err.Error())

	default:
		return status.Error(codes.Internal, "internal server error")
	}
}
