{{/*
hnb.otelEnv renders the shared OTel SDK configuration for one component.
This definition is duplicated in each subchart: several component tests render
a subchart on its own, where a helper defined only in the parent chart is not
available. Keep all copies byte-identical.

Usage (inside a Deployment env list):
  {{- include "hnb.otelEnv" (dict "root" $ "service" .Chart.Name) | nindent 12 }}

No endpoint (or enabled=false) renders nothing, preserving the SDK no-op default.
*/}}
{{- define "hnb.otelEnv" -}}
{{- $obs := (.root.Values.global | default dict).observability | default dict -}}
{{- if and $obs.enabled $obs.endpoint -}}
- name: HNB_OTEL_ENABLED
  value: "true"
- name: OTEL_SERVICE_NAME
  value: {{ .service | quote }}
- name: OTEL_EXPORTER_OTLP_ENDPOINT
  value: {{ $obs.endpoint | quote }}
- name: OTEL_EXPORTER_OTLP_INSECURE
  value: {{ $obs.insecure | default true | quote }}
- name: OTEL_TRACES_SAMPLER_ARG
  value: {{ $obs.sampleRatio | default 1 | quote }}
{{- if $obs.environment }}
- name: OTEL_DEPLOYMENT_ENVIRONMENT
  value: {{ $obs.environment | quote }}
{{- end }}
{{- if $obs.serviceVersion }}
- name: OTEL_SERVICE_VERSION
  value: {{ $obs.serviceVersion | quote }}
{{- end }}
{{- end }}
{{- end -}}
