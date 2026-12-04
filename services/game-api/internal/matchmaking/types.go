package matchmaking

// Ticket represents a player's matchmaking request.
type Ticket struct {
	ID        string
	SessionID string
	PlayerID  string
}

// Allocation represents an allocated game server.
type Allocation struct {
	GameServerName string
	Host           string
	Port           uint32
}
