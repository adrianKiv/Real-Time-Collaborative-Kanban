package models

import "time"

// Activity is one entry of a board's audit trail. It records who changed what,
// which is what the evaluation chapter of the thesis needs to show that two
// clients really converged on the same state.
type Activity struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	BoardID    uint      `gorm:"not null;index" json:"board_id"`
	ActorID    uint      `gorm:"not null;index" json:"actor_id"`
	Actor      *User     `gorm:"foreignKey:ActorID;constraint:OnUpdate:CASCADE,OnDelete:CASCADE" json:"actor,omitempty"`
	Action     string    `gorm:"size:40;not null" json:"action"`
	EntityType string    `gorm:"size:20;not null" json:"entity_type"`
	EntityID   uint      `gorm:"not null" json:"entity_id"`
	Summary    string    `gorm:"size:200" json:"summary"`
	CreatedAt  time.Time `json:"created_at"`
}
