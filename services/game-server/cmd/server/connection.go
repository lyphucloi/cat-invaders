package main

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"uuid"

	"github.com/lyphucloi/cat-invaders/services/game-server/internal/game"
	"github.com/lyphucloi/cat-invaders/services/game-server/internal/protocol"
)

const (
	ConnectionCleanupInterval = 2 * time.Second
	ConnectionTimeout         = 10 * time.Second
)

type ConnectionManager struct {
	mu sync.RWMutex

	// UDP address -> player ID
	playersByAddress map[string]string

	// Player ID -> UDP address
	addressesByPlayer map[string]*net.UDPAddr

	lastSeen map[string]time.Time
}

func NewConnectionManager() *ConnectionManager {
	return &ConnectionManager{
		playersByAddress:  make(map[string]string),
		addressesByPlayer: make(map[string]*net.UDPAddr),
		lastSeen:          make(map[string]time.Time),
	}
}

func (m *ConnectionManager) Add(address *net.UDPAddr, playerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := address.String()

	if _, exists := m.playersByAddress[key]; exists {
		return fmt.Errorf("address already connected")
	}

	m.playersByAddress[key] = playerID
	m.addressesByPlayer[playerID] = address
	m.lastSeen[playerID] = time.Now()

	return nil
}

func (m *ConnectionManager) GetPlayerID(address *net.UDPAddr) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	playerID, exists := m.playersByAddress[address.String()]
	return playerID, exists
}

func (m *ConnectionManager) GetAddress(playerID string) (*net.UDPAddr, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	address, exists := m.addressesByPlayer[playerID]
	return address, exists
}

func (m *ConnectionManager) Remove(address *net.UDPAddr) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := address.String()

	playerID, exists := m.playersByAddress[key]
	if !exists {
		return "", false
	}

	delete(m.playersByAddress, key)
	delete(m.addressesByPlayer, playerID)
	delete(m.lastSeen, playerID)

	return playerID, true
}

func (m *ConnectionManager) Addresses() []*net.UDPAddr {
	m.mu.RLock()
	defer m.mu.RUnlock()

	addresses := make([]*net.UDPAddr, 0, len(m.addressesByPlayer))

	for _, address := range m.addressesByPlayer {
		copyAddress := *address
		addresses = append(addresses, &copyAddress)
	}

	return addresses
}

func (m *ConnectionManager) Touch(playerID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.addressesByPlayer[playerID]; !exists {
		return false
	}

	m.lastSeen[playerID] = time.Now()
	return true
}

func (m *ConnectionManager) RemoveExpired(timeout time.Duration) []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	var expired []string

	for playerID, lastSeen := range m.lastSeen {
		if now.Sub(lastSeen) < timeout {
			continue
		}

		address := m.addressesByPlayer[playerID]

		delete(m.lastSeen, playerID)
		delete(m.addressesByPlayer, playerID)

		if address != nil {
			delete(m.playersByAddress, address.String())
		}

		expired = append(expired, playerID)
	}

	return expired
}

func (s *GameServer) handlePacket(
	ctx context.Context,
	conn *net.UDPConn,
	data []byte,
	address *net.UDPAddr,
) {
	header, err := protocol.DecodeHeader(data)
	if err != nil {
		s.logger.Warn("invalid packet", "address", address, "error", err)
		return
	}

	switch header.Type {
	case protocol.TypeJoin:
		s.handleJoin(ctx, conn, data, address)

	case protocol.TypeInput:
		s.handleInput(ctx, data, address)

	case protocol.TypeHeartbeat:
		s.handleHeartbeat(data, address)

	case protocol.TypeLeave:
		s.handleLeave(ctx, conn, data, address)

	default:
		s.logger.Warn(
			"unsupported packet type",
			"type", header.Type,
			"address", address,
		)
	}
}

func (s *GameServer) handleJoin(
	ctx context.Context,
	conn *net.UDPConn,
	data []byte,
	address *net.UDPAddr,
) {
	_, err := protocol.DecodeJoin(data)
	if err != nil {
		return
	}

	// Prevent duplicate connections from the same UDP address.
	if _, exists := s.connections.GetPlayerID(address); exists {
		return
	}

	playerID := uuid.NewV7().String()

	// Register the player in the simulation first.
	if err := s.runner.AddPlayer(ctx, playerID); err != nil {
		s.logger.Error("failed to add player", "error", err)
		return
	}

	if err := s.connections.Add(address, playerID); err != nil {
		_ = s.runner.RemovePlayer(ctx, playerID)
		s.logger.Error("failed to register connection", "error", err)
		return
	}

	response, err := protocol.EncodeWelcome(playerID)
	if err != nil {
		return
	}

	if _, err := conn.WriteToUDP(response, address); err != nil {
		s.logger.Warn("failed to send welcome", "error", err)
	}

	s.logger.Info(
		"player connected",
		"player_id", playerID,
		"address", address,
	)
}

func (s *GameServer) handleInput(
	ctx context.Context,
	data []byte,
	address *net.UDPAddr,
) {
	input, playerID, err := protocol.DecodeInput(data)
	if err != nil {
		return
	}

	connectedPlayerID, exists := s.connections.GetPlayerID(address)
	if !exists || connectedPlayerID != playerID {
		s.logger.Warn(
			"rejected input from unregistered connection",
			"address", address,
			"player_id", playerID,
		)
		return
	}

	// Refresh connection activity.
	s.connections.Touch(playerID)

	select {
	case s.runner.Inputs() <- game.InputCommand{
		PlayerID: playerID,
		Input:    input,
	}:
	case <-ctx.Done():
	}
}

func (s *GameServer) handleLeave(
	ctx context.Context,
	conn *net.UDPConn,
	data []byte,
	address *net.UDPAddr,
) {
	packet, err := protocol.DecodeLeave(data)
	if err != nil {
		return
	}

	playerID, exists := s.connections.GetPlayerID(address)
	if !exists || playerID != packet.PlayerID {
		return
	}

	removedPlayerID, removed := s.connections.Remove(address)
	if !removed {
		return
	}

	if err := s.runner.RemovePlayer(ctx, removedPlayerID); err != nil {
		s.logger.Error("failed to remove player", "error", err)
	}

	response, err := protocol.EncodeGoodbye(removedPlayerID)
	if err == nil {
		_, _ = conn.WriteToUDP(response, address)
	}

	s.logger.Info(
		"player disconnected",
		"player_id", removedPlayerID,
		"address", address,
	)
}

func (s *GameServer) broadcastSnapshot(
	conn *net.UDPConn,
	snapshot game.Snapshot,
) {
	data, err := protocol.EncodeSnapshot(snapshot)
	if err != nil {
		s.logger.Error("failed to encode snapshot", "error", err)
		return
	}

	for _, address := range s.connections.Addresses() {
		if _, err := conn.WriteToUDP(data, address); err != nil {
			s.logger.Warn(
				"failed to send snapshot",
				"address", address,
				"error", err,
			)
		}
	}
}

func (s *GameServer) handleHeartbeat(
	data []byte,
	address *net.UDPAddr,
) {
	packet, err := protocol.DecodeHeartbeat(data)
	if err != nil {
		return
	}

	playerID, exists := s.connections.GetPlayerID(address)
	if !exists || playerID != packet.PlayerID {
		return
	}

	s.connections.Touch(playerID)
}

func (s *GameServer) cleanupConnections(ctx context.Context) {
	ticker := time.NewTicker(ConnectionCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			expired := s.connections.RemoveExpired(ConnectionTimeout)

			for _, playerID := range expired {
				if err := s.runner.RemovePlayer(ctx, playerID); err != nil {
					s.logger.Error(
						"failed to remove expired player",
						"player_id", playerID,
						"error", err,
					)
					continue
				}

				s.logger.Info(
					"player disconnected due to timeout",
					"player_id", playerID,
				)
			}
		}
	}
}
