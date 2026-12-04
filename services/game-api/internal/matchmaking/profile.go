package matchmaking

import (
	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
)

const (
	SoloProfileName = "cat-invaders-solo"
	SoloPoolName    = "solo"
	SoloModeTag     = "mode.solo"
)

// NewSoloProfile creates the Open Match profile for solo matchmaking.
func NewSoloProfile() *openmatchpb.Profile {
	return &openmatchpb.Profile{
		Name: SoloProfileName,
		Pools: map[string]*openmatchpb.Pool{
			SoloPoolName: {
				Name: SoloPoolName,
				TagPresentFilters: []*openmatchpb.Pool_TagPresentFilter{
					{
						Tag: SoloModeTag,
					},
				},
				Participants: &openmatchpb.Roster{
					Name: SoloPoolName,
				},
			},
		},
	}
}
