package matchfunction

import (
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
)

type FIFO struct{}

func NewFIFO() *FIFO {
	return &FIFO{}
}

func (f *FIFO) Match(
	profile *openmatchpb.Profile,
) ([]*openmatchpb.Match, error) {
	if profile == nil {
		return nil, errors.New("matchmaking profile is required")
	}

	var matches []*openmatchpb.Match

	poolNames := make([]string, 0, len(profile.GetPools()))
	for name := range profile.GetPools() {
		poolNames = append(poolNames, name)
	}
	sort.Strings(poolNames)

	for _, poolName := range poolNames {
		pool := profile.GetPools()[poolName]
		if pool == nil || pool.GetParticipants() == nil {
			continue
		}

		tickets := append(
			[]*openmatchpb.Ticket(nil),
			pool.GetParticipants().GetTickets()...,
		)

		sort.SliceStable(tickets, func(i, j int) bool {
			left := tickets[i].GetAttributes().GetCreationTime()
			right := tickets[j].GetAttributes().GetCreationTime()

			if left == nil {
				return false
			}
			if right == nil {
				return true
			}

			if left.AsTime().Equal(right.AsTime()) {
				return tickets[i].GetId() < tickets[j].GetId()
			}

			return left.AsTime().Before(right.AsTime())
		})

		for _, ticket := range tickets {
			if ticket == nil || ticket.GetId() == "" {
				continue
			}

			match := &openmatchpb.Match{
				Id: uuid.New().String(),
				Rosters: map[string]*openmatchpb.Roster{
					poolName: {
						Name: poolName,
						Tickets: []*openmatchpb.Ticket{
							ticket,
						},
					},
				},
			}

			matches = append(matches, match)
		}
	}

	return matches, nil
}

// Keep this helper available for later matchmaking policies.
func ticketCreationTime(ticket *openmatchpb.Ticket) time.Time {
	if ticket == nil || ticket.GetAttributes() == nil {
		return time.Time{}
	}

	createdAt := ticket.GetAttributes().GetCreationTime()
	if createdAt == nil {
		return time.Time{}
	}

	return createdAt.AsTime()
}
