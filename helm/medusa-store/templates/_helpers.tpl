{{/*
Expand the name of the chart.
*/}}
{{- define "medusa-store.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Create a default fully qualified app name.
*/}}
{{- define "medusa-store.fullname" -}}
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
{{- define "medusa-store.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{- end }}

{{/*
Common labels
*/}}
{{- define "medusa-store.labels" -}}
helm.sh/chart: {{ include "medusa-store.chart" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
app.kubernetes.io/part-of: {{ include "medusa-store.name" . }}
{{- end }}

{{/*
Backend labels
*/}}
{{- define "medusa-store.backend.labels" -}}
{{ include "medusa-store.labels" . }}
{{ include "medusa-store.backend.selectorLabels" . }}
{{- end }}

{{/*
Backend selector labels
*/}}
{{- define "medusa-store.backend.selectorLabels" -}}
app.kubernetes.io/name: {{ include "medusa-store.fullname" . }}-backend
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: backend
{{- end }}

{{/*
Storefront labels
*/}}
{{- define "medusa-store.storefront.labels" -}}
{{ include "medusa-store.labels" . }}
{{ include "medusa-store.storefront.selectorLabels" . }}
{{- end }}

{{/*
Storefront selector labels
*/}}
{{- define "medusa-store.storefront.selectorLabels" -}}
app.kubernetes.io/name: {{ include "medusa-store.fullname" . }}-storefront
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: storefront
{{- end }}

{{/*
Redis labels
*/}}
{{- define "medusa-store.redis.labels" -}}
{{ include "medusa-store.labels" . }}
{{ include "medusa-store.redis.selectorLabels" . }}
{{- end }}

{{/*
Redis selector labels
*/}}
{{- define "medusa-store.redis.selectorLabels" -}}
app.kubernetes.io/name: {{ include "medusa-store.fullname" . }}-redis
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: redis
{{- end }}

{{/*
Postgres labels
*/}}
{{- define "medusa-store.postgres.labels" -}}
{{ include "medusa-store.labels" . }}
{{ include "medusa-store.postgres.selectorLabels" . }}
{{- end }}

{{/*
Postgres selector labels
*/}}
{{- define "medusa-store.postgres.selectorLabels" -}}
app.kubernetes.io/name: {{ include "medusa-store.fullname" . }}-postgres
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: postgres
{{- end }}

{{/*
Construct the DATABASE_URL from postgres values using FQDN.
*/}}
{{- define "medusa-store.databaseUrl" -}}
{{- $ns := include "medusa-store.namespace" . -}}
{{- printf "postgres://%s:%s@%s-postgres.%s.svc.cluster.local:%d/%s?sslmode=disable" .Values.postgres.username .Values.postgres.password (include "medusa-store.fullname" .) $ns (.Values.postgres.port | int) .Values.postgres.database }}
{{- end }}

{{/*
Construct the REDIS_URL from redis values using FQDN.
*/}}
{{- define "medusa-store.redisUrl" -}}
{{- $ns := include "medusa-store.namespace" . -}}
{{- if .Values.redis.password }}
{{- printf "redis://:%s@%s-redis.%s.svc.cluster.local:%d" .Values.redis.password (include "medusa-store.fullname" .) $ns (.Values.redis.port | int) }}
{{- else }}
{{- printf "redis://%s-redis.%s.svc.cluster.local:%d" (include "medusa-store.fullname" .) $ns (.Values.redis.port | int) }}
{{- end }}
{{- end }}

{{/*
Backend internal URL for storefront to connect to using FQDN.
*/}}
{{- define "medusa-store.backendUrl" -}}
{{- $ns := include "medusa-store.namespace" . -}}
{{- printf "http://%s-backend.%s.svc.cluster.local:%d" (include "medusa-store.fullname" .) $ns (.Values.backend.port | int) }}
{{- end }}

{{/*
Namespace to deploy into.
*/}}
{{- define "medusa-store.namespace" -}}
{{- default .Release.Namespace .Values.namespace }}
{{- end }}
