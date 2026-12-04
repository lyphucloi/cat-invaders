package matchmaking

import "errors"

var (
	ErrTicketNotFound       = errors.New("matchmaking ticket not found")
	ErrTicketAlreadyMatched = errors.New("matchmaking ticket already matched")
	ErrAllocationFailed     = errors.New("game server allocation failed")
	ErrInvalidTicket        = errors.New("invalid matchmaking ticket")
)
