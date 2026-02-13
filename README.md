# Urumi Round-1 Repository README (Working Notes)

This repository implements a **store provisioning platform** for the Round-1 system-design task, focused on two core parts:

- `apps/dashboard` → React admin/user dashboard
- `services/provisioner` → Go API + worker that orchestrates Kubernetes stores with Helm

It provisions **Medusa-based stores** (namespace-per-store), tracks provisioning lifecycle, supports upgrade/rollback/delete, and exposes operational visibility (queue stats, logs, audit trail).

---

## 1) What this project does

From the dashboard, authenticated users can:
- create a store
- view status (`pending/provisioning/active/failed/...`)
- stream provisioning logs
- fetch store access details
- upgrade, rollback, and delete a store

Admins can additionally:
- manage users
- inspect all stores
- view queue-level stats
- view audit logs

Under the hood, the provisioner API writes jobs to Redis and a worker processes them using Kubernetes + Helm operations.

---

## 2) Architecture (high-level)

### System architecture
![System architecture diagram](docs/sd.png)

### Control plane
- **Dashboard (React/Vite)**: UI for user/admin operations.
- **Provisioner API (Go/Fiber)**: auth + CRUD + admin endpoints; enqueues jobs.
- **Provisioner worker (Go process)**: dequeues jobs, executes K8s/Helm lifecycle.
- **PostgreSQL**: persistent metadata (`users`, `stores`, `audit_logs`).
- **Redis**: job queue, processing set, dead-letter, idempotency keys, per-store logs, locks.

### Data plane (per store namespace)
- Medusa backend deployment + service
- Storefront deployment + service
- PostgreSQL StatefulSet + service
- Redis deployment + service
- Secret + ConfigMap
- Optional ingress resources

---

## 3) Key repository paths

- `apps/dashboard/src` → routing, pages, API client, auth context
- `services/provisioner/cmd` → API startup + worker startup
- `services/provisioner/internal/handlers` → REST handlers
- `services/provisioner/internal/queue` → Redis queue/idempotency/lock logic
- `services/provisioner/internal/k8s` → K8s helper + Helm SDK wrapper
- `helm/provisioner` → chart for API/worker + control-plane dependencies
- `helm/medusa-store` → chart installed per provisioned store

---

## 4) Provisioning flow (create store)

1. User submits create request in dashboard.
2. API validates payload, quota, uniqueness; inserts store row with `pending`.
3. API enqueues a `create` job in Redis.
4. Worker dequeues with per-store lock.
5. Worker creates namespace + ResourceQuota + LimitRange.
6. Worker performs staged Helm rollout:
   - Stage-1: DB + Redis
   - Stage-2: enable backend
   - Post-install Medusa setup (health/auth/publishable key/region)
   - Stage-3: enable storefront
7. Worker marks store `active` or retries/fails with logs and audit events.

Delete, upgrade, and rollback follow the same async queue-driven pattern.

---

## 5) Runtime modes

`services/provisioner/main.go` supports:
- `provisioner api` → serves HTTP API on `:9000`
- `provisioner worker` → background job processor

Both are deployed as separate Kubernetes Deployments by `helm/provisioner`.

---

## 6) Dashboard behavior summary

- JWT login persisted in localStorage
- role-based route guards (`admin`, `user`, `auditor`)
- user dashboard: stores list, create/upgrade/rollback/delete
- logs modal: REST bootstrap + WebSocket live stream
- admin dashboard: queue stats + all stores + detail inspection
- user management and audit-log pages for admins/auditors

---

## 7) Reliability model implemented

- Redis idempotency key per `storeID + action`
- distributed lock per store to prevent concurrent conflicting actions
- retry with max-attempt cap and dead-letter handling
- stale processing recovery after worker restart
- reconciliation of orphaned in-flight stores on worker boot

---

## 8) Isolation and safety features implemented

- namespace-per-store isolation
- per-plan namespace ResourceQuota + LimitRange
- secrets generated per store (db creds, jwt/cookie, admin creds)
- chart-driven ingress/domain wiring via env-injected values
- RBAC/service-account resources for provisioner deployment

---

## 9) How to deploy (conceptual)

### A. Deploy control plane
Use `helm/provisioner` to deploy API + worker + (optional) in-cluster Postgres/Redis.

### B. Configure required values
At minimum provide:
- `kubernetes.apiServer`
- `kubernetes.token`
- `auth.jwtSecret`

Optional but typical for production:
- ingress/TLS values
- external DB/Redis values
- image registry and pull secrets

### C. Use dashboard/API to provision stores
Store creation triggers worker-driven Helm installation of `helm/medusa-store` into new namespaces.
