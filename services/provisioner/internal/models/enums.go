package models

import (
	"strconv"
	"strings"
)

type UserRoles string

const (
	AdminRole   UserRoles = "admin"
	UserRole    UserRoles = "user"
	AuditorRole UserRoles = "auditor"
)

type EntityTypes string

const (
	UserEntity           EntityTypes = "user"
	AdminEntity          EntityTypes = "admin"
	SysProvisionerEntity EntityTypes = "sys:provisioner"
)

type AuditActions string

const (
	CreateUser AuditActions = "create_user"
	UpdateUser AuditActions = "update_user"
	DeleteUser AuditActions = "delete_user"

	CreateStore   AuditActions = "create_store"
	UpdateStore   AuditActions = "update_store"
	DeleteStore   AuditActions = "delete_store"
	UpgradeStore  AuditActions = "upgrade_store"
	RollbackStore AuditActions = "rollback_store"

	RequestAuditExport AuditActions = "request_audit_export"
)

type StoreStatus string

const (
	StoreStatusPending      StoreStatus = "pending"
	StoreStatusProvisioning StoreStatus = "provisioning"
	StoreStatusActive       StoreStatus = "active"
	StoreStatusUpgrading    StoreStatus = "upgrading"
	StoreStatusRollingBack  StoreStatus = "rolling_back"
	StoreStatusDeleting     StoreStatus = "deleting"
	StoreStatusDeleted      StoreStatus = "deleted"
	StoreStatusFailed       StoreStatus = "failed"
)

func (s StoreStatus) IsTerminal() bool {
	return s == StoreStatusActive || s == StoreStatusDeleted || s == StoreStatusFailed
}

func (s StoreStatus) IsMutable() bool {
	return s == StoreStatusActive || s == StoreStatusFailed
}

type StorePlan string

const (
	StorePlanBasic StorePlan = "basic"
	StorePlanPro   StorePlan = "pro"
)

func (p StorePlan) MaxCPU() string {
	switch p {
	case StorePlanPro:
		return "16"
	default:
		return "8"
	}
}

func (p StorePlan) MaxMemory() string {
	switch p {
	case StorePlanPro:
		return "24Gi"
	default:
		return "12Gi"
	}
}

func (p StorePlan) TotalMaxCPU(maxStores int) string {
	if maxStores <= 0 {
		return "0"
	}
	cpu, err := strconv.Atoi(p.MaxCPU())
	if err != nil {
		return p.MaxCPU()
	}
	return strconv.Itoa(cpu * maxStores)
}

func (p StorePlan) TotalMaxMemory(maxStores int) string {
	if maxStores <= 0 {
		return "0Gi"
	}
	mem := p.MaxMemory()
	if strings.HasSuffix(mem, "Gi") {
		value, err := strconv.Atoi(strings.TrimSuffix(mem, "Gi"))
		if err != nil {
			return mem
		}
		return strconv.Itoa(value*maxStores) + "Gi"
	}
	if strings.HasSuffix(mem, "Mi") {
		value, err := strconv.Atoi(strings.TrimSuffix(mem, "Mi"))
		if err != nil {
			return mem
		}
		return strconv.Itoa(value*maxStores) + "Mi"
	}
	return mem
}

func (p StorePlan) MaxPVCSize() string {
	switch p {
	case StorePlanPro:
		return "10Gi"
	default:
		return "5Gi"
	}
}

func (p StorePlan) DefaultCPURequest() string {
	switch p {
	case StorePlanPro:
		return "4"
	default:
		return "2"
	}
}

func (p StorePlan) DefaultMemoryRequest() string {
	switch p {
	case StorePlanPro:
		return "4Gi"
	default:
		return "3Gi"
	}
}

func (p StorePlan) DefaultCPULimit() string {
	switch p {
	case StorePlanPro:
		return "8"
	default:
		return "4"
	}
}

func (p StorePlan) DefaultMemoryLimit() string {
	switch p {
	case StorePlanPro:
		return "8Gi"
	default:
		return "4Gi"
	}
}

type ProvisionAction string

const (
	ProvisionActionCreate   ProvisionAction = "create"
	ProvisionActionUpgrade  ProvisionAction = "upgrade"
	ProvisionActionRollback ProvisionAction = "rollback"
	ProvisionActionDelete   ProvisionAction = "delete"
)
