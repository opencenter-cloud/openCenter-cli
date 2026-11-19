{{- if keycloakRealmAdminConfigured }}
# Credential for the realm-level `oc.admin` user that opencenter-realm.yaml
# imports. The realm CR never holds this value: it names it under
# spec.placeholders, the operator exports it as an environment variable in the
# realm-import Job, and Keycloak substitutes it into the realm JSON at import
# time. Two consequences that shape this file:
#   - The placeholder env var is resolved with valueFrom.secretKeyRef, which is
#     namespace-local, so this Secret MUST sit in the keycloak namespace next to
#     the KeycloakRealmImport. The keycloak-cr Flux Kustomization that applies
#     this path decrypts it with sops-age.
#   - Only the password needs a key here. The username is a fixed, non-secret
#     literal in the realm import, so adding a username key would imply a
#     configurability that does not exist.
apiVersion: v1
kind: Secret
metadata:
  name: {{ dedicatedSecretFilename "keycloak-realm-admin" | trimSuffix ".yaml" }}
  namespace: keycloak
type: Opaque
stringData:
  password: {{ .Secrets.Keycloak.RealmAdminPassword | quote }}
{{- end }}
