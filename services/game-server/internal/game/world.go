package game

import (
	"errors"
	"math"
	"sort"
)

const (
	TickRate = 30

	DefaultWorldWidth  = 1280.0
	DefaultWorldHeight = 720.0
	DefaultPlayerSpeed = 300.0
	DefaultPlayerSize  = 32.0

	PlayerStep = 32.0
)

var (
	ErrInvalidPlayerID = errors.New("invalid player ID")
	ErrPlayerNotFound  = errors.New("player not found")
	ErrPlayerExists    = errors.New("player already exists")
)

type Config struct {
	Width       float64
	Height      float64
	PlayerSpeed float64
	PlayerSize  float64
}

type World struct {
	config  Config
	players map[string]*Player
	tick    uint64
}

type PlayerSnapshot struct {
	ID       string
	X        float64
	Y        float64
	Sequence uint32
}

type Snapshot struct {
	Tick    uint64
	Players []PlayerSnapshot
}

func NewWorld(config Config) (*World, error) {
	if config.Width <= 0 {
		config.Width = DefaultWorldWidth
	}

	if config.Height <= 0 {
		config.Height = DefaultWorldHeight
	}

	if config.PlayerSpeed <= 0 {
		config.PlayerSpeed = DefaultPlayerSpeed
	}

	if config.PlayerSize <= 0 {
		config.PlayerSize = DefaultPlayerSize
	}

	if config.PlayerSize > config.Width ||
		config.PlayerSize > config.Height {
		return nil, errors.New("player size exceeds world dimensions")
	}

	return &World{
		config:  config,
		players: make(map[string]*Player),
	}, nil
}

func (w *World) AddPlayer(id string) error {
	if id == "" {
		return ErrInvalidPlayerID
	}

	if _, exists := w.players[id]; exists {
		return ErrPlayerExists
	}

	w.players[id] = &Player{
		ID: id,
		X:  w.config.Width / 2,
		Y:  w.config.Height / 2,
	}

	return nil
}

func (w *World) RemovePlayer(id string) {
	delete(w.players, id)
}

func (w *World) ApplyInput(playerID string, input Input) error {
	if err := input.Validate(); err != nil {
		return err
	}

	player, exists := w.players[playerID]
	if !exists {
		return ErrPlayerNotFound
	}

	if input.Sequence <= player.Sequence {
		return ErrStaleInput
	}

	player.Sequence = input.Sequence

	dx := float64(input.MoveX)
	dy := float64(input.MoveY)

	// Normalize diagonal movement.
	length := math.Sqrt(dx*dx + dy*dy)
	if length > 0 {
		dx /= length
		dy /= length
	}

	player.X += dx * PlayerStep
	player.Y += dy * PlayerStep

	halfSize := w.config.PlayerSize / 2

	player.X = clamp(player.X, halfSize, w.config.Width-halfSize)
	player.Y = clamp(player.Y, halfSize, w.config.Height-halfSize)

	return nil
}

// Tick advances the simulation by exactly one fixed timestep.
func (w *World) Tick() {
	w.tick++
}

func (w *World) updatePlayer(player *Player, dt float64) {
	dx := float64(player.MoveX)
	dy := float64(player.MoveY)

	// Normalize diagonal movement.
	length := math.Sqrt(dx*dx + dy*dy)
	if length > 0 {
		dx /= length
		dy /= length
	}

	player.X += dx * w.config.PlayerSpeed * dt
	player.Y += dy * w.config.PlayerSpeed * dt

	halfSize := w.config.PlayerSize / 2

	player.X = clamp(
		player.X,
		halfSize,
		w.config.Width-halfSize,
	)

	player.Y = clamp(
		player.Y,
		halfSize,
		w.config.Height-halfSize,
	)
}

func (w *World) Snapshot() Snapshot {
	snapshot := Snapshot{
		Tick:    w.tick,
		Players: make([]PlayerSnapshot, 0, len(w.players)),
	}

	// Sort IDs to make snapshot ordering deterministic.
	playerIDs := make([]string, 0, len(w.players))
	for id := range w.players {
		playerIDs = append(playerIDs, id)
	}

	sort.Strings(playerIDs)

	for _, id := range playerIDs {
		player := w.players[id]

		snapshot.Players = append(snapshot.Players, PlayerSnapshot{
			ID:       player.ID,
			X:        player.X,
			Y:        player.Y,
			Sequence: player.Sequence,
		})
	}

	return snapshot
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}

	if value > max {
		return max
	}

	return value
}
