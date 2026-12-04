package matchmaking

import "context"

type TicketProvider interface {
	CreateTicket(ctx context.Context, ticket Ticket) (string, error)
	DeactivateTicket(ctx context.Context, ticketID string) error
}

type GameServerAllocator interface {
	Allocate(ctx context.Context, ticketID string) (*Allocation, error)
}
