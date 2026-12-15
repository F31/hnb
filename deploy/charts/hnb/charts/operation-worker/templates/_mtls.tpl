{{/*
hnb.mtlsEnv renders the opt-in HNB_MTLS_* environment for HARD-004 / task 4.4.

This definition is duplicated in each opt-in subchart: component tests render
subcharts on their own, where a parent-only helper is unavailable. Keep all
copies byte-identical.

Disabled (mtls.enabled=false) renders nothing, so the existing plaintext
listener/client behaviour is unchanged. Enabling validates the exact values
and fails closed: no plaintext fallback, no wildcard or duplicate peer, no
missing Secret. An audit spool volume is opt-in: enforce mode requires
mtls.audit.enabled and requires a pre-existing PVC in mtls.audit.existingClaim.

Usage (inside a Deployment env list):
  {{- include "hnb.mtlsEnv" (dict "root" $ "role" "server") | nindent 12 }}
  {{- include "hnb.mtlsEnv" (dict "root" $ "role" "client") | nindent 12 }}
*/}}
{{- define "hnb.mtlsEnv" -}}
{{- $mtls := (.root.Values.mtls | default dict) -}}
{{- $audit := $mtls.audit | default dict -}}
{{- if and (not $mtls.enabled) ($audit.enabled | default false) -}}
{{- fail "mtls.audit.enabled requires mtls.enabled" -}}
{{- end -}}
{{- if $mtls.enabled -}}
{{- $mode := $mtls.mode | default "audit-only" -}}
{{- if not (has $mode (list "audit-only" "enforce")) -}}
{{- fail (printf "mtls.mode must be audit-only or enforce (got %q)" $mode) -}}
{{- end -}}
{{- $trust := $mtls.trustDomain | default "" -}}
{{- if or (not $trust) (contains "*" $trust) (contains "/" $trust) -}}
{{- fail "mtls.trustDomain is required and must be an exact trust domain without wildcards" -}}
{{- end -}}
{{- if not ($mtls.existingSecret | default "") -}}
{{- fail "mtls.existingSecret is required when mtls.enabled" -}}
{{- end -}}
{{- $certKey := $mtls.certKey | default "tls.crt" -}}
{{- $keyKey := $mtls.keyKey | default "tls.key" -}}
{{- $caKey := $mtls.caKey | default "ca.crt" -}}
{{- $role := .role | default "" -}}
{{- $peers := list -}}
{{- $peerEnv := "" -}}
{{- if eq $role "server" -}}
{{- $peers = $mtls.allowedPeers | default list -}}
{{- $peerEnv = "HNB_MTLS_ALLOWED_PEERS" -}}
{{- else if eq $role "client" -}}
{{- $peers = $mtls.clientPeers | default list -}}
{{- $peerEnv = "HNB_MTLS_CLIENT_PEERS" -}}
{{- else -}}
{{- fail (printf "hnb.mtlsEnv: role must be server or client (got %q)" $role) -}}
{{- end -}}
{{- if not $peers -}}
{{- fail (printf "mtls.%s must list exact peer SPIFFE IDs" (ternary "allowedPeers" "clientPeers" (eq $role "server"))) -}}
{{- end -}}
{{- $prefix := printf "spiffe://%s/" $trust -}}
{{- $seen := dict -}}
{{- range $peer := $peers -}}
{{- if or (not (regexMatch "^spiffe://[^/]+/ns/[^/]+/sa/[^/]+$" (toString $peer))) (contains "*" (toString $peer)) (not (hasPrefix $prefix (toString $peer))) -}}
{{- fail (printf "mtls peer %q must be an exact spiffe://%s/ns/<ns>/sa/<sa> identity" (toString $peer) $trust) -}}
{{- end -}}
{{- if hasKey $seen (toString $peer) -}}
{{- fail (printf "mtls peer %q is duplicated" (toString $peer)) -}}
{{- end -}}
{{- $_ := set $seen (toString $peer) true -}}
{{- end -}}
{{- $auditEnabled := $audit.enabled | default false -}}
{{- $auditDir := $audit.mountPath | default "/var/run/hnb-mtls-audit" -}}
{{- $auditFile := $audit.fileName | default "audit.jsonl" -}}
{{- $claim := $audit.existingClaim | default "" -}}
{{- $auditMaxBytes := $audit.maxBytes | default "" -}}
{{- $auditRetention := $audit.retention | default "" -}}
{{- if and (not $auditEnabled) (or (ne (toString $auditMaxBytes) "") (ne (toString $auditRetention) "")) -}}
{{- fail "mtls.audit.maxBytes/retention require mtls.audit.enabled" -}}
{{- end -}}
{{- if $auditEnabled -}}
{{- if not (hasPrefix "/" (toString $auditDir)) -}}
{{- fail "mtls.audit.mountPath must be an absolute path" -}}
{{- end -}}
{{- if or (eq (toString $auditDir) "/") (eq (toString $auditDir) "/var/run/hnb-mtls") (hasPrefix "/var/run/hnb-mtls/" (printf "%s/" (toString $auditDir))) -}}
{{- fail "mtls.audit.mountPath must not overlap /var/run/hnb-mtls" -}}
{{- end -}}
{{- if not (regexMatch "^[A-Za-z0-9][A-Za-z0-9._-]*$" (toString $auditFile)) -}}
{{- fail "mtls.audit.fileName must be a plain file name" -}}
{{- end -}}
{{- if and $claim (not (regexMatch "^[a-z0-9]([a-z0-9-]*[a-z0-9])?$" (toString $claim))) -}}
{{- fail "mtls.audit.existingClaim must be a DNS-1123 name" -}}
{{- end -}}
{{- if and (eq $mode "enforce") (not $claim) -}}
{{- fail "mtls.audit.existingClaim is required when mtls.mode is enforce" -}}
{{- end -}}
{{- if and (ne (toString $auditMaxBytes) "") (not (regexMatch "^[1-9][0-9]*$" (toString $auditMaxBytes))) -}}
{{- fail "mtls.audit.maxBytes must be a positive integer" -}}
{{- end -}}
{{- if and (ne (toString $auditRetention) "") (not (regexMatch "^[1-9][0-9]*$" (toString $auditRetention))) -}}
{{- fail "mtls.audit.retention must be a positive integer" -}}
{{- end -}}
{{- else if eq $mode "enforce" -}}
{{- fail "mtls.audit.enabled is required when mtls.mode is enforce" -}}
{{- end -}}
- name: HNB_MTLS_MODE
  value: {{ $mode | quote }}
- name: HNB_MTLS_TRUST_DOMAIN
  value: {{ $trust | quote }}
- name: HNB_MTLS_CERT_FILE
  value: /var/run/hnb-mtls/{{ $certKey }}
- name: HNB_MTLS_KEY_FILE
  value: /var/run/hnb-mtls/{{ $keyKey }}
- name: HNB_MTLS_CA_FILE
  value: /var/run/hnb-mtls/{{ $caKey }}
- name: {{ $peerEnv }}
  value: {{ join "," $peers | quote }}
{{- if $auditEnabled }}
- name: HNB_MTLS_AUDIT_FILE
  value: {{ printf "%s/%s" (toString $auditDir) (toString $auditFile) | quote }}
{{- if ne (toString $auditMaxBytes) "" }}
- name: HNB_MTLS_AUDIT_MAX_BYTES
  value: {{ toString $auditMaxBytes | quote }}
{{- end }}
{{- if ne (toString $auditRetention) "" }}
- name: HNB_MTLS_AUDIT_RETENTION
  value: {{ toString $auditRetention | quote }}
{{- end }}
{{- end }}
{{- end }}
{{- end -}}

{{/*
hnb.mtlsVolumeMount / hnb.mtlsVolume render the read-only Secret mount holding
the workload SVID and trust-domain CA. Disabled renders nothing; enabled pins
defaultMode 0440 and projects only the three named keys. When mtls.audit is
enabled a writable spool volume is mounted at mtls.audit.mountPath: an existing
PVC when existingClaim is set, otherwise an ephemeral emptyDir.

Usage:
  {{- include "hnb.mtlsVolumeMount" . | nindent 12 }}
  {{- include "hnb.mtlsVolume" . | nindent 8 }}
*/}}
{{- define "hnb.mtlsVolumeMount" -}}
{{- $mtls := (.Values.mtls | default dict) -}}
{{- if $mtls.enabled -}}
{{- $audit := $mtls.audit | default dict -}}
- name: mtls-identities
  mountPath: /var/run/hnb-mtls
  readOnly: true
{{- if ($audit.enabled | default false) }}
- name: mtls-audit
  mountPath: {{ $audit.mountPath | default "/var/run/hnb-mtls-audit" | quote }}
  readOnly: false
{{- end }}
{{- end -}}
{{- end -}}
{{- define "hnb.mtlsVolume" -}}
{{- $mtls := (.Values.mtls | default dict) -}}
{{- if $mtls.enabled -}}
{{- $audit := $mtls.audit | default dict -}}
{{- $certKey := $mtls.certKey | default "tls.crt" -}}
{{- $keyKey := $mtls.keyKey | default "tls.key" -}}
{{- $caKey := $mtls.caKey | default "ca.crt" -}}
{{- $claim := $audit.existingClaim | default "" -}}
- name: mtls-identities
  secret:
    secretName: {{ $mtls.existingSecret | quote }}
    defaultMode: 0440
    items:
      - key: {{ $certKey | quote }}
        path: {{ $certKey | quote }}
      - key: {{ $keyKey | quote }}
        path: {{ $keyKey | quote }}
      - key: {{ $caKey | quote }}
        path: {{ $caKey | quote }}
{{- if ($audit.enabled | default false) }}
- name: mtls-audit
{{- if $claim }}
  persistentVolumeClaim:
    claimName: {{ $claim | quote }}
{{- else }}
  emptyDir: {}
{{- end }}
{{- end }}
{{- end -}}
{{- end -}}
