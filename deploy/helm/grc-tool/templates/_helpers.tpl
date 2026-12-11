{{- define "grc.fullname" -}}{{ .Release.Name }}-grc{{- end }}
{{- define "grc.tag" -}}{{ .Values.image.tag | default .Chart.AppVersion }}{{- end }}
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
  seccompProfile: { type: RuntimeDefault }
{{- end }}
{{- define "grc.containerSecurity" -}}
securityContext:
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities: { drop: ["ALL"] }
{{- end }}
