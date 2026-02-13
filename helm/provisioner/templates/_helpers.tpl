{{/*
Expand the name of the chart.
*/}}
{{- define "provisioner.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "provisioner.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{/*
Create chart name and version as used by the chart label.
*/}}
{{- define "provisioner.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Namespace to deploy into.
*/}}
{{- define "provisioner.namespace" -}}
{{- default .Release.Namespace .Values.namespace }}
{{- end }}

{{/*
Common labels applied to every resource.
*/}}
{{- define "provisioner.labels" -}}
helm.sh/chart: {{ include "provisioner.chart" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: {{ include "provisioner.name" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
{{- end }}

{{/*
API deployment labels.
*/}}
{{- define "provisioner.api.labels" -}}
{{ include "provisioner.labels" . }}
{{ include "provisioner.api.selectorLabels" . }}
{{- end }}

{{/*
API selector labels.
*/}}
{{- define "provisioner.api.selectorLabels" -}}
app.kubernetes.io/name: {{ include "provisioner.fullname" . }}-api
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: api
{{- end }}

{{/*
Worker deployment labels.
*/}}
{{- define "provisioner.worker.labels" -}}
{{ include "provisioner.labels" . }}
{{ include "provisioner.worker.selectorLabels" . }}
{{- end }}

{{/*
Worker selector labels.
*/}}
{{- define "provisioner.worker.selectorLabels" -}}
app.kubernetes.io/name: {{ include "provisioner.fullname" . }}-worker
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: worker
{{- end }}

{{/*
Migration job labels.
*/}}
{{- define "provisioner.migration.labels" -}}
{{ include "provisioner.labels" . }}
app.kubernetes.io/component: migration
{{- end }}

{{/*
Fully qualified container image reference.
Produces: registry/repository:tag
*/}}
{{- define "provisioner.image" -}}
{{- if .Values.image.registry }}
{{- printf "%s/%s:%s" .Values.image.registry .Values.image.repository .Values.image.tag }}
{{- else }}
{{- printf "%s:%s" .Values.image.repository .Values.image.tag }}
{{- end }}
{{- end }}

{{/*
ServiceAccount name. Uses the override from values, falls back to fullname.
*/}}
{{- define "provisioner.serviceAccountName" -}}
{{- if .Values.rbac.existingServiceAccount }}
{{- .Values.rbac.existingServiceAccount }}
{{- else if .Values.serviceAccount.name }}
{{- .Values.serviceAccount.name }}
{{- else }}
{{- include "provisioner.fullname" . }}
{{- end }}
{{- end }}

{{/*
Secret name for provisioner credentials.
*/}}
{{- define "provisioner.secretName" -}}
{{- printf "%s-secrets" (include "provisioner.fullname" .) }}
{{- end }}

{{/*
Image pull secrets rendered as a YAML list.
*/}}
{{- define "provisioner.imagePullSecrets" -}}
{{- if .Values.image.pullSecrets }}
imagePullSecrets:
{{- range .Values.image.pullSecrets }}
  - name: {{ . }}
{{- end }}
{{- end }}
{{- end }}

{{/*
────────────────────────────────────────────────────────────────────────────────
  Internal PostgreSQL / Redis helpers
────────────────────────────────────────────────────────────────────────────────
*/}}

{{/*
Internal PostgreSQL service hostname.
When postgresql.enabled is true the StatefulSet service lives in the same
namespace, so we can use a short DNS name.
*/}}
{{- define "provisioner.postgresql.host" -}}
{{- if .Values.postgresql.enabled -}}
{{ include "provisioner.fullname" . }}-postgresql
{{- else -}}
{{ .Values.database.host }}
{{- end -}}
{{- end }}

{{/*
Internal PostgreSQL port.
*/}}
{{- define "provisioner.postgresql.port" -}}
{{- if .Values.postgresql.enabled -}}
{{ .Values.postgresql.port | default 5432 }}
{{- else -}}
{{ .Values.database.port | default "5432" }}
{{- end -}}
{{- end }}

{{/*
PostgreSQL username (internal or external).
*/}}
{{- define "provisioner.postgresql.user" -}}
{{- if .Values.postgresql.enabled -}}
{{ .Values.postgresql.username }}
{{- else -}}
{{ .Values.database.user }}
{{- end -}}
{{- end }}

{{/*
PostgreSQL password (internal or external).
*/}}
{{- define "provisioner.postgresql.password" -}}
{{- if .Values.postgresql.enabled -}}
{{ .Values.postgresql.password }}
{{- else -}}
{{ .Values.database.password }}
{{- end -}}
{{- end }}

{{/*
PostgreSQL database name (internal or external).
*/}}
{{- define "provisioner.postgresql.database" -}}
{{- if .Values.postgresql.enabled -}}
{{ .Values.postgresql.database }}
{{- else -}}
{{ .Values.database.name }}
{{- end -}}
{{- end }}

{{/*
PostgreSQL SSL mode string.
When using the in-cluster PG instance SSL is disabled.
*/}}
{{- define "provisioner.postgresql.ssl" -}}
{{- if .Values.postgresql.enabled -}}
false
{{- else -}}
{{ .Values.database.ssl | default "false" }}
{{- end -}}
{{- end }}

{{/*
Full DATABASE_URL derived from internal or external PostgreSQL settings.
Format: postgres://user:password@host:port/dbname?sslmode=...
*/}}
{{- define "provisioner.postgresql.url" -}}
{{- if and .Values.postgresql.enabled (not .Values.database.url) -}}
postgres://{{ include "provisioner.postgresql.user" . }}:{{ include "provisioner.postgresql.password" . }}@{{ include "provisioner.postgresql.host" . }}:{{ include "provisioner.postgresql.port" . }}/{{ include "provisioner.postgresql.database" . }}?sslmode=disable
{{- else -}}
{{ .Values.database.url }}
{{- end -}}
{{- end }}

{{/*
Internal Redis service hostname.
*/}}
{{- define "provisioner.redis.host" -}}
{{- if .Values.redis.enabled -}}
{{ include "provisioner.fullname" . }}-redis
{{- else -}}
{{- /* Caller must supply redis.url directly */ -}}
{{- end -}}
{{- end }}

{{/*
Full REDIS_URL derived from internal or external Redis settings.
Format: redis://:password@host:port  (password segment omitted when empty)
*/}}
{{- define "provisioner.redis.url" -}}
{{- if and .Values.redis.enabled (not .Values.redis.url) -}}
{{- if .Values.redis.password -}}
redis://:{{ .Values.redis.password }}@{{ include "provisioner.redis.host" . }}:{{ .Values.redis.port | default 6379 }}
{{- else -}}
redis://{{ include "provisioner.redis.host" . }}:{{ .Values.redis.port | default 6379 }}
{{- end -}}
{{- else -}}
{{ .Values.redis.url }}
{{- end -}}
{{- end }}
