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
