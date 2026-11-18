{{- if keycloakAdminBootstrapConfigured }}
apiVersion: v1
kind: Secret
metadata:
  name: {{ dedicatedSecretFilename "keycloak-admin" | trimSuffix ".yaml" }}
  namespace: keycloak
type: Opaque
stringData:
  username: {{ .Secrets.Keycloak.AdminUser | default "oc-admin" | quote }}
  password: {{ .Secrets.Keycloak.AdminPassword | quote }}
{{- end }}
