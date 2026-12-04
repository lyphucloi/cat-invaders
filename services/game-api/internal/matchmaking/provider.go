package matchmaking

import "context"

// TicketProvider manages matchmaking tickets.
//
// The Open Match implementation will implement this interface.
type TicketProvider interface {
	CreateTicket(ctx context.Context, ticket Ticket) (string, error)
	DeleteTicket(ctx context.Context, ticketID string) error
}

// GameServerAllocator allocates a game server.
//
// The Agones implementation will implement this interface.
type GameServerAllocator interface {
	Allocate(ctx context.Context, ticketID string) (*Allocation, error)
}
