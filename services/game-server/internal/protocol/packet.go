package protocol

import (
	"encoding/json"
	"fmt"

	"github.com/lyphucloi/cat-invaders/services/game-server/internal/game"
)

type InputPacket struct {
	Type     string `json:"type"`
	Sequence uint32 `json:"sequence"`
	MoveX    int8   `json:"move_x"`
	MoveY    int8   `json:"move_y"`
}

type PlayerSnapshot struct {
	ID       string  `json:"id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Sequence uint32  `json:"sequence"`
}

type SnapshotPacket struct {
	Type    string           `json:"type"`
	Tick    uint64           `json:"tick"`
	Players []PlayerSnapshot `json:"players"`
}

func DecodeInput(data []byte) (game.Input, error) {
	var packet InputPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return game.Input{}, fmt.Errorf("decode input packet: %w", err)
	}

	if packet.Type != "input" {
		return game.Input{}, fmt.Errorf("unexpected packet type %q", packet.Type)
	}

	input := game.Input{
		Sequence: packet.Sequence,
		MoveX:    packet.MoveX,
		MoveY:    packet.MoveY,
	}

	if err := input.Validate(); err != nil {
		return game.Input{}, err
	}

	return input, nil
}

func EncodeSnapshot(snapshot game.Snapshot) ([]byte, error) {
	packet := SnapshotPacket{
		Type:    "snapshot",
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

	data, err := json.Marshal(packet)
	if err != nil {
		return nil, fmt.Errorf("encode snapshot: %w", err)
	}

	return data, nil
}

func DecodeSnapshot(data []byte) (SnapshotPacket, error) {
	var packet SnapshotPacket

	if err := json.Unmarshal(data, &packet); err != nil {
		return SnapshotPacket{}, fmt.Errorf("decode snapshot: %w", err)
	}

	if packet.Type != "snapshot" {
		return SnapshotPacket{}, fmt.Errorf("unexpected packet type %q", packet.Type)
	}

	return packet, nil
}
