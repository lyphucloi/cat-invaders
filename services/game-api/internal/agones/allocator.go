package agones

import (
	"context"
	"errors"
	"fmt"

	agonesv1 "agones.dev/agones/pkg/apis/agones/v1"
	allocationv1 "agones.dev/agones/pkg/apis/allocation/v1"
	agonesclient "agones.dev/agones/pkg/client/clientset/versioned"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/lyphucloi/cat-invaders/services/game-api/internal/matchmaking"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type Allocator struct {
	client       agonesclient.Interface
	namespace    string
	fleetName    string
	gamePortName string
}

var _ matchmaking.GameServerAllocator = (*Allocator)(nil)

func NewAllocator(
	namespace string,
	fleetName string,
	gamePortName string,
	kubeconfigPath string,
) (*Allocator, error) {
	if namespace == "" {
		return nil, errors.New("Agones namespace is required")
	}

	if fleetName == "" {
		return nil, errors.New("Agones fleet name is required")
	}

	if gamePortName == "" {
		return nil, errors.New("Agones game port name is required")
	}

	var (
		config *rest.Config
		err    error
	)

	if kubeconfigPath != "" {
		config, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	} else {
		config, err = rest.InClusterConfig()
	}

	if err != nil {
		return nil, fmt.Errorf("load Kubernetes configuration: %w", err)
	}

	client, err := agonesclient.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create Agones client: %w", err)
	}

	return NewAllocatorWithClient(
		client,
		namespace,
		fleetName,
		gamePortName,
	)
}

func NewAllocatorWithClient(
	client agonesclient.Interface,
	namespace string,
	fleetName string,
	gamePortName string,
) (*Allocator, error) {
	if client == nil {
		return nil, errors.New("Agones client is required")
	}
	if namespace == "" {
		return nil, errors.New("Agones namespace is required")
	}
	if fleetName == "" {
		return nil, errors.New("Agones fleet name is required")
	}
	if gamePortName == "" {
		return nil, errors.New("Agones game port name is required")
	}

	return &Allocator{
		client:       client,
		namespace:    namespace,
		fleetName:    fleetName,
		gamePortName: gamePortName,
	}, nil
}

func (a *Allocator) Allocate(
	ctx context.Context,
	ticketID string,
) (*matchmaking.Allocation, error) {
	if ticketID == "" {
		return nil, matchmaking.ErrInvalidTicket
	}

	request := &allocationv1.GameServerAllocation{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: "cat-invaders-",
		},
		Spec: allocationv1.GameServerAllocationSpec{
			Selectors: []allocationv1.GameServerSelector{
				{
					LabelSelector: metav1.LabelSelector{
						MatchLabels: map[string]string{
							"agones.dev/fleet": a.fleetName,
						},
					},
				},
			},
			MetaPatch: allocationv1.MetaPatch{
				Annotations: map[string]string{
					"cat-invaders.io/ticket-id": ticketID,
				},
			},
		},
	}

	result, err := a.client.
		AllocationV1().
		GameServerAllocations(a.namespace).
		Create(ctx, request, metav1.CreateOptions{})

	if err != nil {
		return nil, fmt.Errorf("create GameServerAllocation: %w", err)
	}

	if result.Status.State != allocationv1.GameServerAllocationAllocated {
		return nil, fmt.Errorf(
			"GameServer allocation unsuccessful: state=%s",
			result.Status.State,
		)
	}

	if result.Status.GameServerName == "" {
		return nil, errors.New("allocation returned an empty GameServer name")
	}

	if result.Status.Address == "" {
		return nil, errors.New("allocation returned an empty GameServer address")
	}

	port, err := findPort(result.Status.Ports, a.gamePortName)
	if err != nil {
		return nil, fmt.Errorf(
			"allocation %s: %w",
			result.Status.GameServerName,
			err,
		)
	}

	return &matchmaking.Allocation{
		GameServerName: result.Status.GameServerName,
		Host:           result.Status.Address,
		Port:           port,
	}, nil
}

func findPort(
	ports []agonesv1.GameServerStatusPort,
	portName string,
) (uint32, error) {
	for _, port := range ports {
		if port.Name != portName {
			continue
		}

		if port.Port <= 0 || port.Port > 65535 {
			return 0, fmt.Errorf(
				"invalid allocated port %d for port %q",
				port.Port,
				portName,
			)
		}

		return uint32(port.Port), nil
	}

	return 0, fmt.Errorf(
		"allocated GameServer does not contain port %q",
		portName,
	)
}
