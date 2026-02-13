package models

import "time"

type User struct {
	TableName string    `karma_table:"users" json:"-"`
	Id        string    `json:"id" karma:"primary"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	Email     string    `json:"email"`
	Password  string    `json:"password"`
	Role      UserRoles `json:"role"`
	Plan      StorePlan `json:"plan"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Store struct {
	TableName    string      `karma_table:"stores" json:"-"`
	Id           string      `json:"id" karma:"primary"`
	UserId       string      `json:"user_id"`
	Name         string      `json:"name"`
	Namespace    string      `json:"namespace"`
	HelmRelease  string      `json:"helm_release"`
	Version      string      `json:"version"`
	Plan         StorePlan   `json:"plan"`
	Status       StoreStatus `json:"status"`
	ErrorMessage string      `json:"error_message" db:"error_message"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type AuditLog struct {
	TableName  string       `karma_table:"audit_logs" json:"-"`
	Id         string       `json:"id" karma:"primary"`
	EntityType EntityTypes  `json:"entity_type"`
	EntityId   string       `json:"entity_id"`
	Action     AuditActions `json:"action"`
	Details    string       `json:"details" db:"details"`
	CreatedAt  time.Time    `json:"created_at"`
}

type ProvisionJob struct {
	ID        string          `json:"id"`
	StoreID   string          `json:"store_id"`
	UserID    string          `json:"user_id"`
	Action    ProvisionAction `json:"action"`
	Version   string          `json:"version"`
	Plan      StorePlan       `json:"plan"`
	Config    ProvisionConfig `json:"config"`
	CreatedAt time.Time       `json:"created_at"`
	Attempts  int             `json:"attempts"`
}

type ProvisionConfig struct {
	StoreName       string         `json:"store_name"`
	Namespace       string         `json:"namespace"`
	HelmRelease     string         `json:"helm_release"`
	ChartPath       string         `json:"chart_path"`
	ValuesOverrides map[string]any `json:"values_overrides,omitempty"`
}
