package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"

	"golang.org/x/term"

	"github.com/lyphucloi/cat-invaders/services/game-server/internal/protocol"
)

const (
	serverAddress = "127.0.0.1:7777"

	worldWidth  = 1280.0
	worldHeight = 720.0

	matrixWidth  = 40
	matrixHeight = 20
)

func main() {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Println("Please run this client from an interactive terminal.")
		os.Exit(1)
	}

	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Println("enable raw terminal mode:", err)
		os.Exit(1)
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	conn, err := net.Dial("udp", serverAddress)
	if err != nil {
		fmt.Println("connect to server:", err)
		os.Exit(1)
	}
	defer conn.Close()

	fmt.Print("\033[2J\033[H")

	fmt.Println("CAT INVADERS - CONSOLE CLIENT")
	fmt.Println()
	fmt.Println("Controls:")
	fmt.Println("  W / Up Arrow    Move up")
	fmt.Println("  S / Down Arrow  Move down")
	fmt.Println("  A / Left Arrow  Move left")
	fmt.Println("  D / Right Arrow Move right")
	fmt.Println("  Q               Quit")
	fmt.Println()
	fmt.Println("Each key press moves one step.")
	fmt.Println()
	fmt.Println("Waiting for snapshots...")

	var sequence uint32
	var outputMu sync.Mutex

	// Receive authoritative snapshots.
	go func() {
		buffer := make([]byte, 2048)

		for {
			n, err := conn.Read(buffer)
			if err != nil {
				return
			}

			snapshot, err := protocol.DecodeSnapshot(buffer[:n])
			if err != nil {
				continue
			}

			outputMu.Lock()
			render(snapshot)
			outputMu.Unlock()
		}
	}()

	for {
		moveX, moveY, quit, err := readKey()
		if err != nil {
			fmt.Println("keyboard error:", err)
			return
		}

		if quit {
			return
		}

		sequence++

		packet := protocol.InputPacket{
			Type:     "input",
			Sequence: sequence,
			MoveX:    moveX,
			MoveY:    moveY,
		}

		data, err := json.Marshal(packet)
		if err != nil {
			continue
		}

		if _, err := conn.Write(data); err != nil {
			return
		}
	}
}

func readKey() (int8, int8, bool, error) {
	var moveX, moveY int8

	var b [1]byte

	if _, err := os.Stdin.Read(b[:]); err != nil {
		return 0, 0, false, err
	}

	switch b[0] {
	case 3, 'q', 'Q':
		return 0, 0, true, nil

	case 'w', 'W':
		moveY = -1

	case 's', 'S':
		moveY = 1

	case 'a', 'A':
		moveX = -1

	case 'd', 'D':
		moveX = 1

	case 0x1b:
		// Arrow keys use ANSI escape sequences.
		var sequence [2]byte

		if _, err := os.Stdin.Read(sequence[:]); err != nil {
			return 0, 0, false, err
		}

		if sequence[0] != '[' {
			return 0, 0, false, nil
		}

		switch sequence[1] {
		case 'A':
			moveY = -1
		case 'B':
			moveY = 1
		case 'C':
			moveX = 1
		case 'D':
			moveX = -1
		}
	}

	return moveX, moveY, false, nil
}

func render(snapshot protocol.SnapshotPacket) {
	fmt.Print("\033[H\033[2J")

	fmt.Println("==========================================")
	fmt.Println("             CAT INVADERS")
	fmt.Println("==========================================")

	fmt.Printf("Tick: %d\n", snapshot.Tick)

	var matrix [matrixHeight][matrixWidth]rune

	for y := range matrix {
		for x := range matrix[y] {
			matrix[y][x] = '.'
		}
	}

	for _, player := range snapshot.Players {
		x := int(player.X / worldWidth * matrixWidth)
		y := int(player.Y / worldHeight * matrixHeight)

		x = max(0, min(x, matrixWidth-1))
		y = max(0, min(y, matrixHeight-1))

		matrix[y][x] = 'P'
	}

	fmt.Println("+" + strings.Repeat("-", matrixWidth) + "+")

	for _, row := range matrix {
		fmt.Print("|")

		for _, cell := range row {
			fmt.Printf("%c", cell)
		}

		fmt.Println("|")
	}

	fmt.Println("+" + strings.Repeat("-", matrixWidth) + "+")
	fmt.Println()
	fmt.Println("P = Player")
	fmt.Println("WASD / Arrow keys = Move | Q = Quit")
}
