---
last_updated: 2026-12-07
id: service-keycloak
title: "Keycloak"
sidebar_label: Keycloak
description: Keycloak service configuration, runtime validation, dependencies, and descriptor conditions.
doc_type: reference
audience: "platform engineers, operators"
tags: [keycloak, identity, services]
---
# Keycloak

**Purpose:** For platform engineers, operators, documents keycloak service configuration, runtime validation, dependencies, and descriptor conditions.

> **Evidence:** `internal/config/services/keycloak.go`, `internal/config/v2/defaults.go`, `internal/config/v2/readiness.go`, `internal/cluster/init_service.go`, `internal/util/passwordpolicy/policy.go`, `internal/services/plugins/keycloak.go`, `internal/config/services/dependency_validator.go`, `internal/config/services/deprecations.go`, `internal/services/plugins/registry.go`, and `internal/services/descriptors/data/service-keycloak.yaml`.

## Configuration

The generated default is enabled in `keycloak`; its generated hostname is `auth.<cluster FQDN>`. `KeycloakConfig` embeds `BaseConfig` and contains access, issuer, realm, theming, runtime, resource, scaling, database, observability, TLS, backup, and SMTP fields.

```yaml
opencenter:
  services:
    keycloak:
      enabled: true
      namespace: keycloak
      hostname:
      issuer_ref:
      dns_credential:
      theme_enabled: true
      tls_secret_name:
      internal_tls_enabled: false
```

| Group | Fields |
|-------|--------|
| Access | `hostname`, `frontend_url` |
| Realm | `realm`, `client_id`, `realm_import_enabled`, `realm_groups`, `realm_admin_email` (default `admin@<cluster FQDN>`) |
| Runtime | `start_optimized`, `cache_enabled`, `cache_stack` |
| Resources | `resource_requests_cpu`, `resource_requests_memory`, `resource_limits_cpu`, `resource_limits_memory` |
| Scaling | `instances`, `min_replicas`, `max_replicas` |
| Database | `database_host`, `database_port`, `database_name`, `database_user`, `db_pool_min_size`, `db_pool_initial_size`, `db_pool_max_size` |
| Observability | `metrics_enabled`, `event_metrics_enabled`, `health_enabled`, `log_level`, `log_format` |
| TLS | `tls_secret_name`, `internal_tls_enabled`, `issuer_ref`, `dns_credential` |
| Theming | `theme_enabled` |
| Backup | `backup_enabled`, `backup_schedule` |
| SMTP | `smtp_host`, `smtp_port`, `smtp_from`, `smtp_starttls` |

The config type's documented defaults include `client_id: opencenter`, `realm_import_enabled: true`, `theme_enabled: true`, `start_optimized: false`, `cache_enabled: true`, `cache_stack: kubernetes`, resource values, scaling values, `database_port: 5432`, pool values, observability booleans, log values, `tls_secret_name: keycloak-tls-secret`, backup values, and `smtp_port: 587`/`smtp_starttls: true`. `internal_tls_enabled` has no documented default and is false unless configured. `defaults.go` additionally materializes `resource_requests_cpu: 500m`, `resource_limits_cpu: 2`, and `instances: 3` in the generated default. Other fields are empty unless configured.

`internal_tls_enabled` puts TLS on the Keycloak pods themselves; `tls_secret_name` is only consumed when it is set, because both the `Certificate` and the Keycloak CR `tlsSecret` are gated on it. TLS at the edge is the Gateway's default-cluster certificate, so the field stays false in a Gateway-terminated cluster. The former `tls_enabled` knob was never read by any renderer and is registered as deprecated in `deprecations.go`; the public serializer strips it from a saved configuration, so use `internal_tls_enabled` instead.

`issuer_ref` names the ClusterIssuer that mints this service's certificate; empty means the issuer the Gateway listener in front of Keycloak uses, which keeps the listener and the leaf certificate in agreement. `dns_credential` pins the DNS credential used when that certificate needs a DNS-01 challenge, overriding `services.cert-manager.default_credential`. `theme_enabled` controls the OpenCenter login theme and defaults to true when omitted; the config type is a `*bool` so an explicit `false` is distinguishable from unset.

## Runtime validation and dependencies

The service plugin validates HTTP(S) `frontend_url`, optimized startup with at least two instances, `min_replicas <= max_replicas`, and `db_pool_min_size <= db_pool_max_size`. The registered validation engine also validates log level and format and allows cache stacks `kubernetes` and `ispn`.

The config dependency graph records `olm` and `postgres-operator` for Keycloak. The plugin registry separately registers `cert-manager` as a plugin dependency. These are distinct repository registries; this page does not merge their enforcement paths.

## Credentials: which Secret feeds what

`KeycloakSecrets` declares five fields, and each reaches the cluster through a
Secret the renderers emit under its own filename rather than the generic
per-service `secret.yaml`. `secrets_validator.go` carries no Keycloak mapping
because none of these arrive on that route; the planner
(`internal/secretartifacts/planner.go`, `dedicatedSecretArtifacts`) claims each
path so `secrets sync` encrypts it.

| Field | Secret | Consumer |
|-------|--------|----------|
| `admin_user`, `admin_password` | `services/keycloak/20-keycloak/keycloak-admin-credentials.yaml` | Keycloak CR `spec.bootstrapAdmin.user.secret` (master realm) |
| `realm_admin_password` | `services/keycloak/20-keycloak/keycloak-realm-admin-credentials.yaml` | realm import `spec.placeholders` → `${OC_ADMIN_PASSWORD}` |
| `client_secret` | `services/oidc-security-policies/gateway-oidc-secret.yaml` | Envoy Gateway OIDC `SecurityPolicy` |
| `grafana_client_secret` | `services/kube-prometheus-stack/grafana-oauth-secret.yaml` | Grafana's OIDC client, via `$__file` |
| `client_secret`, `grafana_client_secret` | `services/keycloak/20-keycloak/keycloak-realm-client-secrets.yaml` | realm import `spec.placeholders` → `${OPENCENTER_CLIENT_SECRET}`, `${GRAFANA_CLIENT_SECRET}` |

The Keycloak Secrets land in `services/keycloak/20-keycloak` because that stage's
Flux Kustomization (`services/fluxcd/keycloak.yaml`, `keycloak-cr`) is the one
Keycloak path configured with `decryption: provider: sops`, so credentials can be
committed encrypted. `admin_user` defaults to `admin`.

### Why the realm import duplicates the two client secrets

The realm manifests themselves never hold a credential. `opencenter-realm.yaml`
references values through `spec.placeholders`, which the operator exports as
environment variables in the realm-import Job and Keycloak substitutes into the
realm JSON while reading it. Because that env var resolves through
`valueFrom.secretKeyRef` it is namespace-local, and the realm lives in
`keycloak` -- so the two client secrets get a second copy in that namespace even
though `gateway-oidc-secret` and `grafana-oauth-secret` already publish them in
the observability one. Three copies of two values is a real cost of this
mechanism, not an oversight.

Two behaviours force every placeholder reference and its Secret to be gated on
exactly the same condition:

* the operator declares each placeholder env var `optional: false`, so a
  `placeholders` entry whose Secret is missing fails the import Job outright; and
* Keycloak's substitution leaves `${NAME}` verbatim when the variable is unset, so
  an ungated reference would seed the literal string `${OC_ADMIN_PASSWORD}` as
  `oc.admin`'s password.

Neither failure is visible from a single rendered file, which is what
`TestKeycloakRealmAdminCredentialOnlyWhenConfigured` pins.

### The realm administrator password is generated at init

`cluster init` fills `secrets.keycloak.realm_admin_password`, on a cluster with
Keycloak or the Keycloak OIDC provider enabled, with a generated 32-character
password that satisfies the realm policy, so a fresh cluster has a realm
administrator you can sign in as -- the import marks the credential
`temporary: true`, so Keycloak forces a password change at that first login.
Leaving it as a placeholder is the worse default: a new cluster nobody can log
into is less useful than a generated credential you can rotate. (The master-realm
`admin_password` is still left at `CHANGEME` on purpose -- that one gates the
cluster-wide superuser.)

Init fills the field only when it is empty or still the `CHANGEME` placeholder,
matched case-insensitively, and never overwrites a value you set. The generated
value lives in the cluster config and, encrypted, in
`services/keycloak/20-keycloak/keycloak-realm-admin-credentials.yaml`, where
`secrets sync` encrypts it; on a deployed cluster, in the `password` key of the
`keycloak-realm-admin-credentials` Secret in the `keycloak` namespace.

`oc.admin` is a *user* password, so unlike the client secrets it is governed by
the realm `password_policy` (`length(12) and upperCase(1) and lowerCase(1) and
digits(1) and specialChars(1)`), and a value containing a double quote or a
backslash is refused as well, because the realm import substitutes it into the
realm JSON as raw text with no escaping. That is why init generates it through
`passwordpolicy.KeycloakRealmPasswordPolicy` instead of the plain
`GenerateRandomPassword` the client secrets use: plain random draws from the same
70-character charset violate the policy about **6%** of the time -- roughly one
in sixteen (measured 1215 failures in 20,000 draws) -- because that generator
indexes the charset with `byte % 70` and 70 does not divide 256, so the tail of
the charset, where the digits and the specials sit, is under-sampled. Generating a
user password that way would leave roughly one fresh cluster in sixteen holding a
credential the realm refuses.

`cluster validate` shape-checks a value you supply yourself and reports the
failure at `secrets.keycloak.realm_admin_password`, naming the policy string
`length(12) and upperCase(1) and lowerCase(1) and digits(1) and specialChars(1)`;
presence is deliberately not required. So hand-supply from your secret manager
rather than from a generic random-token helper: a URL-safe token, for example,
carries `-` and `_`, which Keycloak counts as special characters, but nothing in
`secrets.token_urlsafe` guarantees an uppercase letter, a lowercase letter or a
digit, so such a value can fail the policy -- `cluster validate` is what stops it
reaching the import.

```bash
opencenter cluster set ORG/CLUSTER \
  secrets.keycloak.realm_admin_password='<value from your secret manager>'
```

To get a cluster with no realm login at all, clear the value after init:

```bash
opencenter cluster set ORG/CLUSTER secrets.keycloak.realm_admin_password=CHANGEME
```

While the field is empty or holds that placeholder, `oc.admin` is created
**without a credential**: the user exists, so the `/cluster-admins` group mapping
and whatever RBAC Manager derives from it keep working, but nobody can sign in as
it.

This credential is also create-once in the same way the master-realm one is, with
an extra wrinkle: the import runs with `--override=false` and Keycloak applies a
credential only when it creates the user. So changing `realm_admin_password` and
re-deploying will **not** reset an existing `oc.admin` password, and a password
changed at the forced first login is never reverted by a later deploy either.

`spec.bootstrapAdmin.user.secret` takes a bare Secret **name** -- not a
`secret/key` pair, and not the `usernameSecret`/`passwordSecret` object form the
`db` block on the same CR uses. The Secret must carry the keys `username` and
`password`, which the operator resolves itself; renaming them breaks the
bootstrap silently. The field is available on `k8s.keycloak.org/v2alpha1` from
Keycloak 26.0.

Three limits worth knowing before you reach for these:

* **It is create-once.** Upstream describes the field as "will be used only for
  initial cluster creation": the operator creates the master-realm user when it
  is absent and never reads the Secret again, so changing `admin_password` and
  re-syncing leaves the live credential unchanged. Delete the user (or its
  credential) in the master realm to force re-creation.
* **Naming your own Secret suppresses the operator's.** With no
  `bootstrapAdmin.user.secret`, the operator creates a `temp-admin` user with a
  random password and writes it to Secret `keycloak-initial-admin` in the
  `keycloak` namespace. Pointing the field at our Secret disables that dependent
  resource, which is the point: the credential is declared and SOPS-encrypted in
  Git instead of existing only inside the cluster.
* The Secret is withheld while `admin_password` is empty or still the init
  placeholder `CHANGEME`, and the CR field is withheld with it, so a stub
  credential never reaches Git. In that state Keycloak falls back to the
  `temp-admin` / `keycloak-initial-admin` behaviour above -- the console still
  gets an administrator, just one whose password lives only in the cluster.

### Retrieving the master-realm password

```bash
# Declared credential (new clusters with secrets.keycloak.admin_password set)
kubectl -n keycloak get secret keycloak-admin-credentials \
  -o go-template='username: {{ .data.username | base64decode }}
password: {{ .data.password | base64decode }}
'

# Operator-generated fallback (older clusters, or admin_password left CHANGEME)
kubectl -n keycloak get secret keycloak-initial-admin \
  -o go-template='username: {{ .data.username | base64decode }}
password: {{ .data.password | base64decode }}
'
```

Sign in at `https://auth.<cluster-fqdn>/admin/master/console` against the
`master` realm.

`go-template` with `base64decode` per field is deliberate. The common
`-o jsonpath='{.data.\{username,password\}}' | base64 -d` form concatenates the
two base64 values before decoding, so it either fails outright or returns the
username and password run together with no separator.

Because the field is create-once, `keycloak-admin-credentials` reflects what was
seeded only on a cluster that was first deployed with it. On a cluster that
already existed, the live password is whatever was seeded at first boot and this
Secret may not match it -- treat the console as the source of truth there.

### The three Keycloak identities, and who administers what

Three separate accounts exist, and only the master-realm one administers every
realm. They are easy to confuse because two of them are named like
administrators:

| Identity | Created by | Can administer |
|----------|-----------|----------------|
| `admin` (master realm) | the operator, from `spec.bootstrapAdmin.user.secret` | the Admin Console, all realms |
| `oc.admin` (`opencenter` realm) | this realm import | Kubernetes RBAC via its `/cluster-admins` group, and -- on a fresh import only -- the `opencenter` realm's console via the `admin` realm role; its password is generated by `cluster init` and withheld only if you clear it to `CHANGEME` |
| `service-account-opencenter` | this realm import | nothing interactive; the OIDC service account behind the `opencenter` client |

`oc.admin` is both the platform login and, on a realm imported after this grant,
the `opencenter` realm's console administrator. The import gives it the
`/cluster-admins` group and the realm `admin` role: a composite role whose
privileges are client roles (`manage-users`, `manage-realm`, `query-realms`,
`impersonation` and the rest). The role used to exist with nobody assigned to it --
verified on a live cluster, zero users and zero groups held it -- so every
realm-scoped operation meant handing out the cluster-wide master-realm account.
Holding `admin` scopes `oc.admin` to its own realm's console; it still cannot open
`/admin/master/console`. One consequence worth stating plainly: a single
`oc.admin` credential now reaches realm administration and, through the
`/cluster-admins` group, Kubernetes authorization, and its `impersonation`
composite lets it act as any user in the realm -- so treat that password with the
same care as the master-realm one.

Like the credential, the role mapping is create-once: the import runs with
`--override=false` and Keycloak does not merge roles into a user it already
created. So a realm that predates this change does **not** gain it on the next
re-deploy -- upgrading an existing realm means re-creating the `oc.admin` user or
mapping the role in the console. Check the live user's role mappings before
assuming realm administration is available there.

Verified against a running cluster, all seven realm groups -- `/cluster-admins`
included -- carry no realm or client role mappings of their own, so no group
grants console access transitively; the `admin` grant above is a realm role on the
user and is the only path by which the role reaches anybody.

What `/cluster-admins` grants inside the cluster is decided by RBAC Manager,
whose templates live in the base repository under
`applications/base/services/keycloak/30-oidc-rbac` and are therefore not
verifiable from this codebase. Treat the group as the intended hook for
Kubernetes authorization and confirm the mapping in that repository before
relying on it.

The `opencenter` realm's users and groups are realm identities and not the
master-realm operator account. Keycloak's own database credentials come from the
postgres-operator-managed Secret
`keycloak.postgres-cluster.credentials.postgresql.acid.zalan.do`, never from
this config block.

### Renaming or repairing the Keycloak identities

Both Keycloak identities are create-once, so GitOps convergence alone never
renames a live user or re-grants a role. Verified on a live cluster (2026-12-04),
the procedure is:

1. **Pause Flux** for the Keycloak stages so nothing re-applies mid-procedure:
   `kubectl annotate kustomization keycloak-cr keycloak-operator keycloak-postgres -n flux-system reconcile.fluxcd.io/suspend=true`
   (resume with `reconcile.fluxcd.io/suspend-`).
2. **Rename the master-realm admin**: Keycloak refuses to rename a user
   (`PUT` of `username` returns `error-user-attribute-read-only`), so delete the
   old user via the admin API, then patch the rendered Secret
   `keycloak/keycloak-admin-credentials` (`username`) to the new name. Updating
   only Git (via `secrets sync`) leaves the live user untouched until this step
   runs.
3. **Re-bootstrap.** The operator creates the bootstrap admin once and never
   again -- pod bounces, statefulset recreation and operator restarts all fail to
   re-create a deleted bootstrap admin. The working recovery runs `kc.sh`
   directly against the database from a one-off pod of the same Keycloak image:
   scale the `keycloak` statefulset and `keycloak-operator` deployment to zero,
   then run
   `/opt/keycloak/bin/kc.sh bootstrap-admin user --username <name> --password:env <VAR> --db postgres --db-url <jdbc url> --db-username keycloak --db-password <from keycloak.postgres-cluster.credentials.postgresql.acid.zalan.do> --optimized=false`
   and scale both back up.
4. **Repair a stale realm** (a realm whose `oc.admin` predates the `admin` role
   grant and therefore logs in without realm permissions): delete the realm via
   the admin API, delete the `keycloakrealmimport` CR, then resume Flux -- the
   operator regenerates the import and re-creates the realm with the full grant.
   A fresh import seeds `oc.admin`'s password `temporary: true`, forcing a
   change at first login.

Hazards observed on Keycloak 26.x: role composites on realm roles are only
writable through `POST /admin/realms/{realm}/roles-by-id/{role-uuid}/composites`
(the by-name endpoint 404s); a hand-inserted `client` row with a NULL
`not_before` crash-loops every Keycloak pod (`ClientEntity.notBefore` is a
primitive int); and admin-cli tokens are short-lived, so re-mint them before
each round of role checks or probe results silently mislead.

## Descriptor rendering

`service-keycloak.yaml` owns `services/keycloak` and aggregates into the services Flux and sources aggregates. The backup CronJob template is included when `opencenter.services.keycloak.backup_enabled` is true; the HPA template is included when `max_replicas` exists. The descriptor also lists source/config and Flux templates.

## Commands

```bash
opencenter cluster service enable keycloak
opencenter cluster service disable keycloak
opencenter cluster service options keycloak
```
