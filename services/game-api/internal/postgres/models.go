package postgres

import "time"

type Session struct {
	ID         string    `gorm:"primaryKey;type:uuid"`
	PlayerID   string    `gorm:"type:uuid;not null"`
	Status     string    `gorm:"type:varchar(32);not null"`
	ServerHost string    `gorm:"column:server_host"`
	ServerPort uint32    `gorm:"column:server_port"`
	CreatedAt  time.Time `gorm:"column:created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at"`
}

func (Session) TableName() string {
	return "sessions"
}
