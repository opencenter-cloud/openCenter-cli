---
id: manage-secrets
title: Manage secrets
sidebar_label: Manage secrets
description: Generate keys and manage encrypted secret files with openCenter.
doc_type: how-to
audience: openCenter operators
tags: [secrets, security]
last_updated: 2026-11-20
---
# Manage secrets

**Purpose:** For openCenter operators, shows how to generate keys and manage encrypted secret files with openCenter.

The CLI exposes SOPS/Age key and file operations. Secret values should not be
placed in documentation or committed unencrypted.

## Generate and validate a key

```bash
opencenter secrets keys generate
opencenter secrets keys generate --key-file ./keys/cluster.txt
opencenter secrets keys validate
opencenter secrets keys validate --key-file ./keys/cluster.txt
```

`generate` updates SOPS configuration by default; use
`--update-sops-config=false` to disable that update. `validate` also accepts
`--config-file` for the SOPS configuration path.

## Encrypt, decrypt, and inspect files

```bash
opencenter secrets encrypt --path PATH
opencenter secrets decrypt --path PATH
opencenter secrets status --path PATH
```

The path is passed to the SOPS file operation; the command does not establish a
particular repository layout. `--no-backup` is available for encrypt/decrypt.

For cluster-generated manifests, synchronize configured values first:

```bash
opencenter secrets sync ORG/CLUSTER
opencenter secrets validate ORG/CLUSTER
```

`sync` supports `--services`, `--dry-run`, `--force`, and `--all`; `validate
--fix` can invoke synchronization for detected drift.

## Sync secrets before deploying

Run `secrets sync` **before** `cluster deploy`, not after. The canonical order is:

```bash
opencenter cluster generate ORG/CLUSTER
opencenter secrets sync ORG/CLUSTER
opencenter cluster deploy ORG/CLUSTER
```

`cluster generate` renders the service overlays but does not create the
per-service secret manifests (for example `opencenter-mimir-secret`). Those are
materialized by `secrets sync` and wired into each service's kustomization.
Deploying before syncing leaves secret-consuming services (such as Mimir)
failing with `secret "opencenter-<service>-secret" not found`.

To prevent that, `cluster deploy` runs a preflight that verifies every required
secret manifest is created and wired before provisioning any infrastructure. If
one is missing it stops immediately with:

```
required secret manifests are not ready for deploy:
  services/<service>/secret.yaml (not created)
Run 'opencenter secrets sync ORG/CLUSTER' before deploying ...
```

Re-run `secrets sync` (and let its manifest refresh complete) to resolve it.

One exception: when `secrets.grafana.admin_password` is set, the Grafana
credential is rendered by `cluster generate` as the dedicated
`services/kube-prometheus-stack/grafana-admin-password.yaml` manifest instead
of the generic `secret.yaml` (both share the `observability/grafana-admin-password`
identity, and Kustomize rejects the duplicate). The preflight accepts the
dedicated manifest in place of `secret.yaml` for that service.

More generally, a few credentials are rendered under their own filename instead
of the generic `services/<service>/secret.yaml`, because a Helm chart, an Envoy
`SecurityPolicy`, or an operator CR references that exact Kubernetes Secret
name. The planner names them (`internal/secretartifacts/planner.go`,
`DedicatedSecretFilename`) and `secrets sync` owns those paths exactly as it
owns the generic ones, so the preflight checks each under its own filename:

| Manifest | Holds |
|---|---|
| `services/kube-prometheus-stack/grafana-admin-password.yaml` | Grafana admin user and password |
| `services/kube-prometheus-stack/grafana-oauth-secret.yaml` | Grafana's `grafana-oauth` OIDC client secret |
| `services/oidc-security-policies/gateway-oidc-secret.yaml` | Envoy Gateway OIDC client secret |
| `services/keycloak/20-keycloak/keycloak-admin-credentials.yaml` | Keycloak master-realm admin (see [Keycloak](../reference/services/keycloak.md#credentials-which-secret-feeds-what)) |
| `services/keycloak/20-keycloak/keycloak-realm-admin-credentials.yaml` | `oc.admin` password, consumed by the realm import's `spec.placeholders` |
| `services/keycloak/20-keycloak/keycloak-realm-client-secrets.yaml` | The two OIDC client secrets, re-published in the `keycloak` namespace for the realm import |

The last two sit in the `keycloak` namespace rather than beside their siblings
because realm-import placeholders resolve `secretKeyRef` namespace-locally; see
[Keycloak → Why the realm import duplicates the two client secrets](../reference/services/keycloak.md#why-the-realm-import-duplicates-the-two-client-secrets).
The table is the planner's dedicated set in full: `dedicatedSecretArtifacts`
plans exactly these six paths and `DedicatedSecretFilename` recognizes the same
six. (The cert-manager DNS-credential Secrets are sync-owned too, through their
own planner shape rather than this set.)

### Upgrading a cluster when a dedicated path is new

Sync keeps a ledger of the paths it owns -- `.opencenter-secret-artifacts.json` in
the overlay root -- and refuses to write a file that sits at a planned path with no
record of its own: `existing unowned secret artifact; refusing to adopt`. The guard
exists so sync cannot overwrite a Secret it did not write, and it bites on upgrade
whenever a path joins the dedicated set: `cluster generate` on the newer version
renders that manifest in plaintext at exactly the path sync now plans to own, the
ledger written by the older version has no record of it, and the plain `secrets
sync` that follows reports the refusal instead of encrypting the file. The two
realm Keycloak Secrets arrived this way -- they are newer than the master-realm one
and joined the dedicated set in the change that moved those credentials out of the
realm manifest. Resolve it once with:

```bash
opencenter secrets sync ORG/CLUSTER --force
```

`--force` adopts the path: it records the file in the ledger, so a later plain sync
treats it as its own, snapshots the previous bytes so a failed sync can roll the
file back, and rewrites it SOPS-encrypted with the values from the cluster config.
On its own the flag also means "rewrite even with no detected drift", which is why
adoption needs it. Adoption is a repository operation and sync never contacts a
cluster: what it commits to Git reaches the live Secret when Flux applies it, so
adopting a path whose credential you already rotated on the cluster is a decision
about which value should win. Two things `--force` does not do: it never adopts a
hand-authored file at the generic `services/<service>/secret.yaml` path, which
stays unadoptable either way, and it cannot repair a realm that already exists --
`oc.admin`'s credential and its `admin` role grant are create-once, so
re-deploying does not apply them to a user Keycloak already created; see [Keycloak
→ The realm administrator password is generated at
init](../reference/services/keycloak.md#the-realm-administrator-password-is-generated-at-init).

No refusal fires while the credential is still `CHANGEME`: the renderer emits no
manifest for a placeholder and the planner plans no artifact for it, so there is
nothing at the path and nothing to adopt. The gap opens when the credential first
holds a real value.

The gates are not all identical, which matters when you set placeholders by hand.
The two OIDC Secrets and all three Keycloak Secrets are rendered only when their
credential is a real value rather than the `CHANGEME` placeholder, so a service
left on placeholders produces no manifest and nothing stub-shaped reaches Git.
The Grafana admin Secret gates on merely *non-empty* (`admin_password != ""`),
because an empty one would let Flux overwrite the credential applied during
bootstrap; `cluster init` generates that password randomly, so in practice it is
always a real value. If you hand-set `secrets.grafana.admin_password` to
`CHANGEME`, expect it to be rendered and caught by the placeholder check in
`cluster validate` rather than suppressed here.


## Rotate and back up keys

```bash
opencenter secrets keys rotate --cluster ORG/CLUSTER --type age
opencenter secrets keys rotate --cluster ORG/CLUSTER --type ssh
opencenter secrets keys backup --backup-dir ./key-backups
opencenter secrets keys reconcile --cluster ORG/CLUSTER
```

Rotation accepts `--dry-run`; Age rotation also accepts `--complete`. Reconcile
is a preview unless `--apply` is supplied.

## Evidence

- Key commands: `cmd/secrets_keys.go`
- File operations: `cmd/secrets_sops.go`
- Cluster synchronization: `cmd/secrets_sync.go`, `cmd/secrets_validate.go`
- Configuration and key paths: `internal/sops/`, `internal/config/v2/`
