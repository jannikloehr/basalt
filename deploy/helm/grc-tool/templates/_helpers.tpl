{{- define "grc.fullname" -}}{{ .Release.Name }}-grc{{- end }}
{{- define "grc.tag" -}}{{ .Values.image.tag | default .Chart.AppVersion }}{{- end }}
{{- define "grc.image" -}}
{{- $digest := index .root.Values.image (printf "%sDigest" .name) -}}
{{- if $digest -}}{{ .root.Values.image.registry }}/{{ .name }}@{{ $digest }}{{- else -}}{{ .root.Values.image.registry }}/{{ .name }}:{{ include "grc.tag" .root }}{{- end -}}
{{- end }}
{{- define "grc.labels" -}}
app.kubernetes.io/part-of: grc-tool
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/version: {{ include "grc.tag" . | quote }}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
{{- end }}
{{- define "grc.selector" -}}
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end }}
{{- define "grc.podSecurity" -}}
securityContext:
  runAsNonRoot: true
  runAsUser: {{ .uid }}
  runAsGroup: {{ .uid }}
  fsGroup: {{ .uid }}
  seccompProfile: { type: RuntimeDefault }
hostNetwork: false
hostPID: false
hostIPC: false
automountServiceAccountToken: false
{{- end }}
{{- define "grc.containerSecurity" -}}
securityContext:
  privileged: false
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: { drop: ["ALL"] }
{{- end }}
