package openmatch

import (
	"context"
	"errors"
	"fmt"

	"github.com/lyphucloi/cat-invaders/services/game-api/internal/matchmaking"

	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type Client struct {
	api openmatchpb.OpenMatchServiceClient
}

var _ matchmaking.TicketProvider = (*Client)(nil)

func NewClient(conn grpc.ClientConnInterface) (*Client, error) {
	if conn == nil {
		return nil, errors.New("open match connection is required")
	}

	return &Client{
		api: openmatchpb.NewOpenMatchServiceClient(conn),
	}, nil
}

// CreateTicket creates and activates a matchmaking ticket.
func (c *Client) CreateTicket(
	ctx context.Context,
	ticket matchmaking.Ticket,
) (string, error) {
	if ticket.SessionID == "" || ticket.PlayerID == "" {
		return "", matchmaking.ErrInvalidTicket
	}

	sessionExtension, err := anypb.New(
		wrapperspb.String(ticket.SessionID),
	)
	if err != nil {
		return "", fmt.Errorf("encode session extension: %w", err)
	}

	playerExtension, err := anypb.New(
		wrapperspb.String(ticket.PlayerID),
	)
	if err != nil {
		return "", fmt.Errorf("encode player extension: %w", err)
	}

	request := &openmatchpb.CreateTicketRequest{
		Ticket: &openmatchpb.Ticket{
			Attributes: &openmatchpb.Ticket_FilterableData{
				Tags: []string{
					matchmaking.SoloModeTag,
				},
				StringArgs: map[string]string{
					"session_id": ticket.SessionID,
					"player_id":  ticket.PlayerID,
				},
			},
			Extensions: map[string]*anypb.Any{
				"session_id": sessionExtension,
				"player_id":  playerExtension,
			},
		},
	}

	response, err := c.api.CreateTicket(ctx, request)
	if err != nil {
		return "", fmt.Errorf("open match create ticket: %w", err)
	}

	ticketID := response.GetTicketId()
	if ticketID == "" {
		return "", errors.New("open match returned an empty ticket ID")
	}

	// Open Match 2 creates tickets as inactive.
	_, err = c.api.ActivateTickets(
		ctx,
		&openmatchpb.ActivateTicketsRequest{
			TicketIds: []string{ticketID},
		},
	)
	if err != nil {
		return "", fmt.Errorf(
			"open match activate ticket %s: %w",
			ticketID,
			err,
		)
	}

	return ticketID, nil
}

// DeactivateTicket removes a ticket from active matchmaking pools.
func (c *Client) DeactivateTicket(
	ctx context.Context,
	ticketID string,
) error {
	if ticketID == "" {
		return matchmaking.ErrInvalidTicket
	}

	_, err := c.api.DeactivateTickets(
		ctx,
		&openmatchpb.DeactivateTicketsRequest{
			TicketIds: []string{ticketID},
		},
	)
	if err != nil {
		return fmt.Errorf("deactivate matchmaking ticket: %w", err)
	}

	return nil
}
