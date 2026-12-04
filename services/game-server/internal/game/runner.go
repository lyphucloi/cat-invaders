package game

import (
	"context"
	"time"
)

const (
	SnapshotIntervalTicks = 2
	InputChannelSize      = 256
)

type InputCommand struct {
	PlayerID string
	Input    Input
}

type playerCommand struct {
	playerID string
	add      bool
	result   chan error
}

type Runner struct {
	world          *World
	inputs         chan InputCommand
	playerCommands chan playerCommand
}

func NewRunner(world *World) *Runner {
	return &Runner{
		world:          world,
		inputs:         make(chan InputCommand, InputChannelSize),
		playerCommands: make(chan playerCommand, InputChannelSize),
	}
}

func (r *Runner) Inputs() chan<- InputCommand {
	return r.inputs
}

func (r *Runner) AddPlayer(ctx context.Context, playerID string) error {
	return r.executePlayerCommand(ctx, playerID, true)
}

func (r *Runner) RemovePlayer(ctx context.Context, playerID string) error {
	return r.executePlayerCommand(ctx, playerID, false)
}

func (r *Runner) executePlayerCommand(
	ctx context.Context,
	playerID string,
	add bool,
) error {
	command := playerCommand{
		playerID: playerID,
		add:      add,
		result:   make(chan error, 1),
	}

	select {
	case r.playerCommands <- command:
	case <-ctx.Done():
		return ctx.Err()
	}

	select {
	case err := <-command.result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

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

		case command := <-r.playerCommands:
			var err error

			if command.add {
				err = r.world.AddPlayer(command.playerID)
			} else {
				r.world.RemovePlayer(command.playerID)
			}

			command.result <- err

		case command := <-r.inputs:
			_ = r.world.ApplyInput(command.PlayerID, command.Input)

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
