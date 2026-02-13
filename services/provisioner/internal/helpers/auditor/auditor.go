package auditor

import (
	"encoding/json"
	"log"
	"provisioner/internal/models"
	"time"

	"github.com/MelloB1989/karma/utils"
	"github.com/MelloB1989/karma/v2/orm"
)

type Auditor struct {
	entityId   string
	entityType models.EntityTypes
}

func New(entityId string, entityType models.EntityTypes) *Auditor {
	return &Auditor{
		entityId:   entityId,
		entityType: entityType,
	}
}

func (a *Auditor) Capture(action models.AuditActions, details any) error {
	auditDB := orm.Load(&models.AuditLog{})
	defer auditDB.Close()
	jsonBytes, err := json.MarshalIndent(details, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal transcription result: %v", err)
	}
	log := models.AuditLog{
		Id:         utils.GenerateID(),
		EntityType: a.entityType,
		EntityId:   a.entityId,
		Action:     action,
		Details:    string(jsonBytes),
		CreatedAt:  time.Now(),
	}

	return auditDB.Insert(&log)
}

func (a *Auditor) RequestAuditExport(logsSince ...time.Time) ([]models.AuditLog, error) {
	auditDB := orm.Load(&models.AuditLog{})
	defer auditDB.Close()

	var logs []models.AuditLog
	if len(logsSince) > 0 {
		if err := auditDB.GetByFieldGreaterThanEquals("CreatedAt", logsSince[0]).Scan(&logs); err != nil {
			return nil, err
		}
	} else {
		if err := auditDB.GetAll().Scan(&logs); err != nil {
			return nil, err
		}
	}

	return logs, a.Capture(models.RequestAuditExport, struct {
		RequestedTimeDuration time.Duration `json:"requested_time_duration"`
	}{
		RequestedTimeDuration: time.Since(logsSince[0]),
	})
}
