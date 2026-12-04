package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	agones "agones.dev/agones/sdks/go"
	"github.com/lyphucloi/cat-invaders/services/game-server/internal/game"
	"github.com/lyphucloi/cat-invaders/services/game-server/internal/protocol"
)

const (
	defaultGamePort  = 7777
	maxUDPPacketSize = 1200
	healthInterval   = 2 * time.Second
)

type AgonesSDK interface {
	Ready() error
	Health() error
	Shutdown() error
}

type GameServer struct {
	logger *slog.Logger
	sdk    AgonesSDK
	port   int

	world  *game.World
	runner *game.Runner

	peerMu sync.RWMutex
	peer   net.Addr
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("game server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	port, err := getGamePort()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	var agonesSDK AgonesSDK

	if os.Getenv("AGONES_ENABLED") != "false" {
		client, err := agones.NewSDK()
		if err != nil {
			return fmt.Errorf("connect to Agones SDK: %w", err)
		}

		agonesSDK = client
	}

	world, err := game.NewWorld(game.Config{})
	if err != nil {
		return fmt.Errorf("create game world: %w", err)
	}

	if err := world.AddPlayer("player-1"); err != nil {
		return fmt.Errorf("add initial player: %w", err)
	}

	runner := game.NewRunner(world)

	server := &GameServer{
		logger: logger,
		sdk:    agonesSDK,
		port:   port,
		world:  world,
		runner: runner,
	}

	return server.Run(ctx)
}

func (s *GameServer) Run(ctx context.Context) error {
	address := fmt.Sprintf(":%d", s.port)

	// 1. Start UDP listener.
	conn, err := net.ListenPacket("udp", address)
	if err != nil {
		return fmt.Errorf("listen on UDP %s: %w", address, err)
	}

	s.logger.Info("UDP listener started", "address", address)

	// 2. Mark GameServer Ready.
	if s.sdk != nil {
		if err := s.sdk.Ready(); err != nil {
			_ = conn.Close()
			return fmt.Errorf("mark GameServer ready: %w", err)
		}

		s.logger.Info("GameServer marked Ready")
	}

	// 3. Start simulation.
	simulationCtx, cancelSimulation := context.WithCancel(ctx)

	var simulationWG sync.WaitGroup

	simulationWG.Go(func() {
		s.runner.Run(simulationCtx, func(snapshot game.Snapshot) {
			s.sendSnapshot(conn, snapshot)
		})
	})

	s.logger.Info("game simulation started", "tick_rate", game.TickRate)

	// 4. Start UDP reader.
	readErrors := make(chan error, 1)

	var readWG sync.WaitGroup

	readWG.Go(func() {
		readErrors <- s.readPackets(ctx, conn)
	})

	// 5. Start Agones health reporting.
	healthCtx, cancelHealth := context.WithCancel(ctx)
	healthErrors := make(chan error, 1)

	if s.sdk != nil {
		go s.healthLoop(healthCtx, healthErrors)
	}

	// 6. Wait for shutdown or errors.
	var runErr error

	select {
	case <-ctx.Done():
		s.logger.Info("shutdown signal received")

	case err := <-readErrors:
		if err != nil && !errors.Is(err, net.ErrClosed) {
			runErr = fmt.Errorf("UDP listener failed: %w", err)
		}

	case err := <-healthErrors:
		runErr = fmt.Errorf("Agones health check failed: %w", err)
	}

	// 7. Stop background workers.
	cancelHealth()
	cancelSimulation()

	// Close UDP to unblock ReadFrom.
	if err := conn.Close(); err != nil {
		s.logger.Warn("close UDP listener", "error", err)
	}

	// Wait for all workers.
	readWG.Wait()
	simulationWG.Wait()

	// 8. Notify Agones.
	if s.sdk != nil {
		if err := s.sdk.Shutdown(); err != nil {
			return fmt.Errorf("shutdown Agones GameServer: %w", err)
		}
	}

	s.logger.Info("GameServer stopped")

	return runErr
}

func (s *GameServer) readPackets(
	ctx context.Context,
	conn net.PacketConn,
) error {
	buffer := make([]byte, maxUDPPacketSize+1)

	for {
		n, remoteAddr, err := conn.ReadFrom(buffer)
		if err != nil {
			return err
		}

		if n > maxUDPPacketSize {
			s.logger.Warn(
				"UDP packet exceeds maximum size",
				"remote", remoteAddr.String(),
				"size", n,
			)
			continue
		}

		input, err := protocol.DecodeInput(buffer[:n])
		if err != nil {
			s.logger.Warn(
				"invalid input packet",
				"remote", remoteAddr.String(),
				"error", err,
			)
			continue
		}

		// Remember the player's UDP address.
		s.peerMu.Lock()
		s.peer = remoteAddr
		s.peerMu.Unlock()

		// Send the input to the simulation runner.
		select {
		case s.runner.Inputs() <- game.InputCommand{
			PlayerID: "player-1",
			Input:    input,
		}:
			s.logger.Debug(
				"player input received",
				"sequence", input.Sequence,
				"move_x", input.MoveX,
				"move_y", input.MoveY,
			)

		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func (s *GameServer) healthLoop(
	ctx context.Context,
	errors chan<- error,
) {
	ticker := time.NewTicker(healthInterval)
	defer ticker.Stop()

	for {
		if err := s.sdk.Health(); err != nil {
			select {
			case errors <- fmt.Errorf("send Agones health ping: %w", err):
			default:
			}
			return
		}

		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
		}
	}
}

func getGamePort() (int, error) {
	value := os.Getenv("GAME_SERVER_PORT")
	if value == "" {
		return defaultGamePort, nil
	}

	port, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("invalid GAME_SERVER_PORT: %w", err)
	}

	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("GAME_SERVER_PORT must be between 1 and 65535")
	}

	return port, nil
}

func (s *GameServer) sendSnapshot(
	conn net.PacketConn,
	snapshot game.Snapshot,
) {
	s.peerMu.RLock()
	peer := s.peer
	s.peerMu.RUnlock()

	if peer == nil {
		return
	}

	data, err := protocol.EncodeSnapshot(snapshot)
	if err != nil {
		s.logger.Error("encode snapshot", "error", err)
		return
	}

	if len(data) > maxUDPPacketSize {
		s.logger.Error("snapshot exceeds maximum UDP packet size")
		return
	}

	if _, err := conn.WriteTo(data, peer); err != nil {
		s.logger.Error(
			"send snapshot",
			"remote", peer.String(),
			"error", err,
		)
	}
}
