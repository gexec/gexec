{{/*
What differs per project; the other templates of the chart are the same in
all projects.
*/}}

{{/*
Keys that the process applies while it runs, without a restart. They are left
out of the restart checksum, so a change of only these keys does not roll the
pods. Exactly the keys of HotKeys in pkg/config/classify.go: a test keeps both
lists equal, change them together.
*/}}
{{- define "gexec.project.hot" -}}
{{- list
  "log.level"
  "log.pretty"
  "log.color"
  "tracing.sample_ratio"
  "ratelimit.fail"
  "ratelimit.auth.rate"
  "ratelimit.auth.burst"
  "ratelimit.read.rate"
  "ratelimit.read.burst"
  "ratelimit.write.rate"
  "ratelimit.write.burst"
  "ratelimit.upload.rate"
  "ratelimit.upload.burst"
  "ratelimit.scim.rate"
  "ratelimit.scim.burst"
  "ratelimit.state.rate"
  "ratelimit.state.burst"
  "ratelimit.execute.rate"
  "ratelimit.execute.burst"
  "i18n.default"
  | toJson -}}
{{- end -}}

{{/* Secret groups of the project, see gexec.secrets.catalog. */}}
{{- define "gexec.project.secrets" -}}
{{- list (dict "name" "runner" "enabled" true "generate" true "component" "runner" "fields" (list (dict "field" "token" "setting" "runner.token"))) | toJson -}}
{{- end -}}

{{/*
Settings the chart computes for a component, as a JSON object of dotted path
and value, applied after the defaults of every chart. Takes root and component.
*/}}
{{- define "gexec.project.set" -}}
{{- $root := .root -}}
{{- $set := dict -}}
{{- if eq .component "runner" -}}
{{- $_ := set $set "metrics.addr" (printf "0.0.0.0:%v" $root.Values.runner.metrics.internalPort) -}}
{{- end -}}
{{- if not $root.Values.config.runner.server -}}
{{- $_ := set $set "runner.server" (printf "http://%s-server:%v" (include "gexec.fullname" $root) $root.Values.server.service.port) -}}
{{- end -}}
{{- $set | toJson -}}
{{- end -}}

{{/*
Dotted paths that a component does not get in its configuration file. Takes
root, component and the config.
*/}}
{{- define "gexec.project.drop" -}}
{{- if eq .component "runner" -}}
{{- list "server" "database" "auth" "authz" "queue" "upload" "ratelimit" "scim" "token" "encrypt" "admin" "cleanup" "scheduler" "state" "i18n" | toJson -}}
{{- else -}}
{{- list "runner" "sandbox" | toJson -}}
{{- end -}}
{{- end -}}

{{/* Problems of the values that only this project has, a list of messages. */}}
{{- define "gexec.project.validate" -}}
{{- list | toJson -}}
{{- end -}}

{{/* Labels and selector of the runner, the second component of this chart. */}}
{{- define "gexec.runner.labels" -}}
{{- include "gexec.labels" . }}
app.kubernetes.io/component: runner
{{- end -}}

{{- define "gexec.runner.selectorLabels" -}}
app.kubernetes.io/name: gexec
app.kubernetes.io/component: runner
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}
