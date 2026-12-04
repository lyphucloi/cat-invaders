package protocol

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lyphucloi/cat-invaders/services/game-server/internal/game"
)

var (
	ErrInvalidPacket = errors.New("invalid packet")
	ErrInvalidType   = errors.New("invalid packet type")
)

const (
	TypeJoin     = "join"
	TypeWelcome  = "welcome"
	TypeInput    = "input"
	TypeSnapshot = "snapshot"
	TypeLeave    = "leave"
	TypeGoodbye  = "goodbye"

	TypeHeartbeat = "heartbeat"
)

// PacketHeader identifies the type of an incoming packet.
type PacketHeader struct {
	Type string `json:"type"`
}

// JoinPacket requests a new player connection.
type JoinPacket struct {
	Type string `json:"type"`
}

// WelcomePacket confirms a successful connection.
type WelcomePacket struct {
	Type     string `json:"type"`
	PlayerID string `json:"player_id"`
}

// InputPacket carries player movement input.
type InputPacket struct {
	Type     string `json:"type"`
	PlayerID string `json:"player_id"`
	Sequence uint32 `json:"sequence"`
	MoveX    int8   `json:"move_x"`
	MoveY    int8   `json:"move_y"`
}

// LeavePacket requests player disconnection.
type LeavePacket struct {
	Type     string `json:"type"`
	PlayerID string `json:"player_id"`
}

// GoodbyePacket confirms player disconnection.
type GoodbyePacket struct {
	Type     string `json:"type"`
	PlayerID string `json:"player_id"`
}

// PlayerSnapshot represents one player's authoritative state.
type PlayerSnapshot struct {
	ID       string  `json:"id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Sequence uint32  `json:"sequence"`
}

// SnapshotPacket contains the current game state.
type SnapshotPacket struct {
	Type    string           `json:"type"`
	Tick    uint64           `json:"tick"`
	Players []PlayerSnapshot `json:"players"`
}

type HeartbeatPacket struct {
	Type     string `json:"type"`
	PlayerID string `json:"player_id"`
}

// DecodeHeader identifies a packet before decoding its body.
func DecodeHeader(data []byte) (PacketHeader, error) {
	var header PacketHeader

	if err := json.Unmarshal(data, &header); err != nil {
		return header, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if header.Type == "" {
		return header, ErrInvalidType
	}

	return header, nil
}

func DecodeJoin(data []byte) (JoinPacket, error) {
	var packet JoinPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return packet, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if packet.Type != TypeJoin {
		return packet, ErrInvalidType
	}

	return packet, nil
}

func DecodeInput(data []byte) (game.Input, string, error) {
	var packet InputPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return game.Input{}, "", fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if packet.Type != TypeInput {
		return game.Input{}, "", ErrInvalidType
	}

	if packet.PlayerID == "" {
		return game.Input{}, "", ErrInvalidPacket
	}

	input := game.Input{
		Sequence: packet.Sequence,
		MoveX:    packet.MoveX,
		MoveY:    packet.MoveY,
	}

	if err := input.Validate(); err != nil {
		return game.Input{}, "", err
	}

	return input, packet.PlayerID, nil
}

func DecodeLeave(data []byte) (LeavePacket, error) {
	var packet LeavePacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return packet, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if packet.Type != TypeLeave {
		return packet, ErrInvalidType
	}

	if packet.PlayerID == "" {
		return packet, ErrInvalidPacket
	}

	return packet, nil
}

func EncodeWelcome(playerID string) ([]byte, error) {
	return json.Marshal(WelcomePacket{
		Type:     TypeWelcome,
		PlayerID: playerID,
	})
}

func EncodeGoodbye(playerID string) ([]byte, error) {
	return json.Marshal(GoodbyePacket{
		Type:     TypeGoodbye,
		PlayerID: playerID,
	})
}

func EncodeSnapshot(snapshot game.Snapshot) ([]byte, error) {
	packet := SnapshotPacket{
		Type:    TypeSnapshot,
		Tick:    snapshot.Tick,
		Players: make([]PlayerSnapshot, 0, len(snapshot.Players)),
	}

	for _, player := range snapshot.Players {
		packet.Players = append(packet.Players, PlayerSnapshot{
			ID:       player.ID,
			X:        player.X,
			Y:        player.Y,
			Sequence: player.Sequence,
		})
	}

	return json.Marshal(packet)
}

func DecodeSnapshot(data []byte) (SnapshotPacket, error) {
	var packet SnapshotPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return packet, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if packet.Type != TypeSnapshot {
		return packet, ErrInvalidType
	}

	return packet, nil
}

func DecodeHeartbeat(data []byte) (HeartbeatPacket, error) {
	var packet HeartbeatPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return packet, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}

	if packet.Type != TypeHeartbeat {
		return packet, ErrInvalidType
	}

	if packet.PlayerID == "" {
		return packet, ErrInvalidPacket
	}

	return packet, nil
}
