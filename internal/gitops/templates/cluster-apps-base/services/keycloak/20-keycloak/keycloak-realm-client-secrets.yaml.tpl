{{- if oidcClientSecretsConfigured }}
# The two OIDC client secrets as the realm import needs them. These are the same
# two values the gateway-oidc and grafana-oauth Secrets carry in the observability
# namespace; they are duplicated here purely because the realm import resolves
# spec.placeholders with valueFrom.secretKeyRef, which is namespace-local, and the
# realm lives in `keycloak`. The realm CR must not hold either value inline, so the
# copy is unavoidable unless the client secrets move namespaces wholesale.
#
# The key names below are referenced by name from opencenter-realm.yaml's
# spec.placeholders; renaming one without the other breaks the import.
apiVersion: v1
kind: Secret
metadata:
  name: {{ dedicatedSecretFilename "keycloak-realm-client-secrets" | trimSuffix ".yaml" }}
  namespace: keycloak
type: Opaque
stringData:
  client-secret: {{ .Secrets.Keycloak.ClientSecret | quote }}
  grafana-client-secret: {{ .Secrets.Keycloak.GrafanaClientSecret | quote }}
{{- end }}
