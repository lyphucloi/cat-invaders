CREATE TABLE IF NOT EXISTS sessions (
                                        id UUID PRIMARY KEY,
                                        player_id UUID NOT NULL,
                                        status VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    );

CREATE INDEX IF NOT EXISTS idx_sessions_player_id
    ON sessions (player_id);

CREATE INDEX IF NOT EXISTS idx_sessions_status
    ON sessions (status);