package matchfunction

import (
	"errors"
	"io"

	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	openmatchpb.UnimplementedMatchMakingFunctionServiceServer
	matcher *FIFO
}

func NewServer() *Server {
	return &Server{
		matcher: NewFIFO(),
	}
}

var _ openmatchpb.MatchMakingFunctionServiceServer = (*Server)(nil)

func (s *Server) Run(
	stream openmatchpb.MatchMakingFunctionService_RunServer,
) error {
	profile, err := receiveProfile(stream)
	if err != nil {
		return status.Errorf(
			codes.InvalidArgument,
			"receive matchmaking profile: %v",
			err,
		)
	}

	matches, err := s.matcher.Match(profile)
	if err != nil {
		return status.Errorf(
			codes.Internal,
			"generate matches: %v",
			err,
		)
	}

	for _, match := range matches {
		if err := stream.Send(&openmatchpb.StreamedMmfResponse{
			Match: match,
		}); err != nil {
			return status.Errorf(
				codes.Internal,
				"send matchmaking result: %v",
				err,
			)
		}
	}

	return nil
}

func receiveProfile(
	stream openmatchpb.MatchMakingFunctionService_RunServer,
) (*openmatchpb.Profile, error) {
	var profile *openmatchpb.Profile
	var expectedChunks int32
	var receivedChunks int32

	for {
		chunk, err := stream.Recv()

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, err
		}

		if chunk.GetProfile() == nil {
			return nil, errors.New("empty matchmaking profile")
		}

		if profile == nil {
			profile = chunk.GetProfile()
			expectedChunks = chunk.GetNumChunks()

			if expectedChunks <= 0 {
				return nil, errors.New("invalid number of profile chunks")
			}
		} else {
			if chunk.GetProfile().GetName() != profile.GetName() {
				return nil, errors.New("received inconsistent matchmaking profiles")
			}

			for name, pool := range chunk.GetProfile().GetPools() {
				existing := profile.GetPools()[name]
				if existing == nil {
					profile.GetPools()[name] = pool
					continue
				}

				existing.GetParticipants().Tickets = append(
					existing.GetParticipants().GetTickets(),
					pool.GetParticipants().GetTickets()...,
				)
			}
		}

		receivedChunks++
	}

	if profile == nil {
		return nil, errors.New("no matchmaking profile received")
	}

	if receivedChunks != expectedChunks {
		return nil, errors.New("incomplete matchmaking profile")
	}

	return profile, nil
}
