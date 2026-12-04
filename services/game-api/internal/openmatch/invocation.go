package openmatch

import (
	"context"
	"errors"
	"fmt"
	"io"

	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
	"google.golang.org/grpc"
)

type MatchInvoker interface {
	Invoke(
		ctx context.Context,
		profile *openmatchpb.Profile,
	) ([]*openmatchpb.Match, error)
}

type InvocationClient struct {
	api     openmatchpb.OpenMatchServiceClient
	mmfHost string
	mmfPort int32
	mmfName string
}

var _ MatchInvoker = (*InvocationClient)(nil)

func NewInvocationClient(
	conn grpc.ClientConnInterface,
	mmfHost string,
	mmfPort int32,
) (*InvocationClient, error) {
	if conn == nil {
		return nil, errors.New("open Match connection is required")
	}

	if mmfHost == "" {
		return nil, errors.New("MMF host is required")
	}

	if mmfPort <= 0 || mmfPort > 65535 {
		return nil, errors.New("MMF port must be between 1 and 65535")
	}

	return &InvocationClient{
		api:     openmatchpb.NewOpenMatchServiceClient(conn),
		mmfHost: mmfHost,
		mmfPort: mmfPort,
		mmfName: "cat-invaders-solo",
	}, nil
}

func (c *InvocationClient) Invoke(
	ctx context.Context,
	profile *openmatchpb.Profile,
) ([]*openmatchpb.Match, error) {
	if profile == nil {
		return nil, errors.New("matchmaking profile is required")
	}

	request := &openmatchpb.MmfRequest{
		Profile: profile,
		Mmfs: []*openmatchpb.MatchmakingFunctionSpec{
			{
				Name: c.mmfName,
				Host: c.mmfHost,
				Port: c.mmfPort,
				Type: openmatchpb.MatchmakingFunctionSpec_GRPC,
			},
		},
	}

	stream, err := c.api.InvokeMatchmakingFunctions(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("invoke Open Match matchmaking functions: %w", err)
	}

	var matches []*openmatchpb.Match

	for {
		response, err := stream.Recv()

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("receive Open Match match proposal: %w", err)
		}

		match := response.GetMatch()
		if match == nil {
			continue
		}

		matches = append(matches, match)
	}

	return matches, nil
}
