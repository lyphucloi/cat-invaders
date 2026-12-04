package game

import (
	"context"
	"time"
)

const (
	SnapshotIntervalTicks = 2 // 15 snapshots per second at 30 ticks/sec.
	InputChannelSize      = 256
)

type InputCommand struct {
	PlayerID string
	Input    Input
}

type Runner struct {
	world  *World
	inputs chan InputCommand
}

func NewRunner(world *World) *Runner {
	return &Runner{
		world:  world,
		inputs: make(chan InputCommand, InputChannelSize),
	}
}

// Inputs returns the channel used by networking to submit player inputs.
func (r *Runner) Inputs() chan<- InputCommand {
	return r.inputs
}

// Run owns all world mutations and snapshot generation.
func (r *Runner) Run(
	ctx context.Context,
	onSnapshot func(Snapshot),
) {
	ticker := time.NewTicker(time.Second / TickRate)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case command := <-r.inputs:
			if err := r.world.ApplyInput(command.PlayerID, command.Input); err != nil {
				// Invalid or stale inputs are rejected.
				continue
			}

		case <-ticker.C:
			r.world.Tick()

			if r.world.Snapshot().Tick%SnapshotIntervalTicks == 0 {
				if onSnapshot != nil {
					onSnapshot(r.world.Snapshot())
				}
			}
		}
	}
}
