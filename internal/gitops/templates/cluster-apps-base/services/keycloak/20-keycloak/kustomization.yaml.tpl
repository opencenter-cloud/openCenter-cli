apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization

resources:
  {{- if .OpenCenter.Services.keycloak.IsThemeEnabled }}
  - theme/configmap-login.yaml
  - theme/configmap-css.yaml
  - theme/configmap-img.yaml
  {{- end }}
  - keycloak-cr-patch.yaml
  {{- if keycloakAdminBootstrapConfigured }}
  # SOPS-encrypted; decrypted by the keycloak-cr Flux Kustomization (sops-age).
  - {{ dedicatedSecretFilename "keycloak-admin" }}
  {{- end }}
  # The two Secrets below feed opencenter-realm.yaml's spec.placeholders and must
  # be applied by this same Kustomization: the operator declares each placeholder
  # env var with optional:false, so an import Job whose Secret is missing fails
  # rather than importing a realm with a literal "${...}" password. Listing them
  # before the realm reflects that dependency for readers; ordering inside a
  # Kustomization is not what enforces it -- the gates on each entry are, since a
  # placeholder is only ever emitted when its Secret is also emitted.
  {{- if keycloakRealmAdminConfigured }}
  - {{ dedicatedSecretFilename "keycloak-realm-admin" }}
  {{- end }}
  {{- if oidcClientSecretsConfigured }}
  - {{ dedicatedSecretFilename "keycloak-realm-client-secrets" }}
  {{- end }}
  {{- if .OpenCenter.Services.keycloak.InternalTLSEnabled }}
  - keycloak-certificate.yaml
  {{- end }}
  - httproute.yaml
  - opencenter-realm.yaml
  {{- if and (.OpenCenter.Services.keycloak.MinReplicas) (.OpenCenter.Services.keycloak.MaxReplicas) }}
  - keycloak-hpa.yaml
  {{- end }}
  {{- if .OpenCenter.Services.keycloak.BackupEnabled }}
  - keycloak-backup-cronjob.yaml
  {{- end }}
