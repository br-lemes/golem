package models

import "time"

type CombatSimulation struct {
	CreatedAt time.Time
	UpdatedAt time.Time
	Key       string `gorm:"primaryKey"`
	Version   int
	Score     []byte
}
