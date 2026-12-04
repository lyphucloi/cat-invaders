package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/lyphucloi/cat-invaders/services/game-server/internal/protocol"
	"golang.org/x/term"
)

const (
	serverAddress = "127.0.0.1:7777"

	worldWidth  = 1280.0
	worldHeight = 720.0

	matrixWidth  = 40
	matrixHeight = 20
)

type receivedPacket struct {
	data []byte
	err  error
}

type keyEvent struct {
	moveX int8
	moveY int8
	quit  bool
	err   error
}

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
	fmt.Println("CAT INVADERS")
	fmt.Println("Connecting to Game Server...")

	// Step 1: Send JOIN.
	if err := sendPacket(conn, protocol.JoinPacket{
		Type: protocol.TypeJoin,
	}); err != nil {
		fmt.Println("send JOIN:", err)
		return
	}

	// Step 2: Wait for WELCOME.
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		fmt.Println("set read deadline:", err)
		return
	}

	buffer := make([]byte, 1200)

	n, err := conn.Read(buffer)
	if err != nil {
		fmt.Println("waiting for WELCOME:", err)
		return
	}

	var welcome protocol.WelcomePacket
	if err := json.Unmarshal(buffer[:n], &welcome); err != nil {
		fmt.Println("decode WELCOME:", err)
		return
	}

	if welcome.Type != protocol.TypeWelcome || welcome.PlayerID == "" {
		fmt.Println("invalid WELCOME packet")
		return
	}

	playerID := welcome.PlayerID

	fmt.Println("Connected!")
	fmt.Println("Player ID:", playerID)

	_ = conn.SetReadDeadline(time.Time{})

	// Start heartbeat.
	heartbeatCtx, cancelHeartbeat := context.WithCancel(context.Background())
	defer cancelHeartbeat()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-heartbeatCtx.Done():
				return

			case <-ticker.C:
				packet := protocol.HeartbeatPacket{
					Type:     protocol.TypeHeartbeat,
					PlayerID: playerID,
				}

				if err := sendPacket(conn, packet); err != nil {
					return
				}
			}
		}
	}()

	// Step 3: Start receiving snapshots.
	packets := make(chan receivedPacket, 32)

	go func() {
		for {
			n, err := conn.Read(buffer)
			if err != nil {
				packets <- receivedPacket{err: err}
				return
			}

			data := make([]byte, n)
			copy(data, buffer[:n])

			packets <- receivedPacket{data: data}
		}
	}()

	// Step 4: Start keyboard input.
	keys := make(chan keyEvent)

	go func() {
		for {
			moveX, moveY, quit, err := readKey()

			keys <- keyEvent{
				moveX: moveX,
				moveY: moveY,
				quit:  quit,
				err:   err,
			}

			if quit || err != nil {
				return
			}
		}
	}()

	var sequence uint32

	renderHeader(playerID)

	for {
		select {
		case event := <-keys:
			if event.err != nil {
				cancelHeartbeat()
				fmt.Println("keyboard error:", event.err)
				leave(conn, playerID, packets)
				return
			}

			if event.quit {
				cancelHeartbeat()
				leave(conn, playerID, packets)
				return
			}

			sequence++

			packet := protocol.InputPacket{
				Type:     protocol.TypeInput,
				PlayerID: playerID,
				Sequence: sequence,
				MoveX:    event.moveX,
				MoveY:    event.moveY,
			}

			if err := sendPacket(conn, packet); err != nil {
				fmt.Println("send INPUT:", err)
				return
			}

		case received := <-packets:
			if received.err != nil {
				fmt.Println("connection closed:", received.err)
				return
			}

			snapshot, err := protocol.DecodeSnapshot(received.data)
			if err != nil {
				continue
			}

			render(snapshot, playerID)
		}
	}
}

func sendPacket(conn net.Conn, packet any) error {
	data, err := json.Marshal(packet)
	if err != nil {
		return err
	}

	_, err = conn.Write(data)
	return err
}

func leave(
	conn net.Conn,
	playerID string,
	packets <-chan receivedPacket,
) {
	packet := protocol.LeavePacket{
		Type:     protocol.TypeLeave,
		PlayerID: playerID,
	}

	if err := sendPacket(conn, packet); err != nil {
		fmt.Println("send LEAVE:", err)
		return
	}

	fmt.Println("Disconnecting...")

	timeout := time.NewTimer(2 * time.Second)
	defer timeout.Stop()

	for {
		select {
		case received := <-packets:
			if received.err != nil {
				fmt.Println("connection closed:", received.err)
				return
			}

			header, err := protocol.DecodeHeader(received.data)
			if err != nil {
				continue
			}

			if header.Type != protocol.TypeGoodbye {
				continue
			}

			var goodbye protocol.GoodbyePacket
			if err := json.Unmarshal(received.data, &goodbye); err != nil {
				continue
			}

			if goodbye.PlayerID == playerID {
				fmt.Println("Disconnected successfully.")
				return
			}

		case <-timeout.C:
			fmt.Println("Did not receive GOODBYE before timeout.")
			return
		}
	}
}

func readKey() (int8, int8, bool, error) {
	var b [1]byte

	if _, err := os.Stdin.Read(b[:]); err != nil {
		return 0, 0, false, err
	}

	switch b[0] {
	case 3, 'q', 'Q':
		return 0, 0, true, nil

	case 'w', 'W':
		return 0, -1, false, nil

	case 's', 'S':
		return 0, 1, false, nil

	case 'a', 'A':
		return -1, 0, false, nil

	case 'd', 'D':
		return 1, 0, false, nil

	case 0x1b:
		var sequence [2]byte

		if _, err := os.Stdin.Read(sequence[:]); err != nil {
			return 0, 0, false, err
		}

		if sequence[0] != '[' {
			return 0, 0, false, nil
		}

		switch sequence[1] {
		case 'A':
			return 0, -1, false, nil
		case 'B':
			return 0, 1, false, nil
		case 'C':
			return 1, 0, false, nil
		case 'D':
			return -1, 0, false, nil
		}
	}

	return 0, 0, false, nil
}

func renderHeader(playerID string) {
	fmt.Print("\033[2J\033[H")
	fmt.Println("==========================================")
	fmt.Println("             CAT INVADERS")
	fmt.Println("==========================================")
	fmt.Println("Player:", playerID)
	fmt.Println("WASD / Arrow keys = Move | Q = Quit")
}

func render(snapshot protocol.SnapshotPacket, playerID string) {
	fmt.Print("\033[H")

	fmt.Println("==========================================")
	fmt.Println("             CAT INVADERS")
	fmt.Println("==========================================")
	fmt.Printf("Player: %s | Tick: %d\n", playerID, snapshot.Tick)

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

		marker := 'P'
		if player.ID != playerID {
			marker = 'O'
		}

		matrix[y][x] = marker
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
	fmt.Println("P = You | O = Other players")
	fmt.Println("WASD / Arrow keys = Move | Q = Quit")
}
