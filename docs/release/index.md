---
last_updated: 2026-12-07
id: release-index
title: "Release Notes Index"
sidebar_label: Release Notes
description: Index of openCenter CLI release notes, newest first, with the upgrade action each release requires.
doc_type: reference
audience: "operators, platform engineers, contributors"
tags: [release-notes, changelog, releases, index]
---
# Release Notes Index

**Purpose:** For operators and platform engineers, indexes every published
openCenter CLI release note newest-first, and names the upgrade action each one
requires so you can tell whether a release is a re-deploy or needs manual work.

Release notes describe what changed between release candidates. They are not the
installation guide: to install or pin a specific version, use
[Installation](../reference/installation.md).

## Current release

The repository's `VERSION` file reads `1.0.0`. The highest published tag is
`1.0.0-rc10`, tagged 2026-12-07; the newest release note in this tree is
[1.0.0-rc11](1.0.0-rc11.md), pending its tag. Treat rc10 as the current
published pre-release of 1.0.0 and rc11 as the next one. Note that rc10 was
tagged **without** the baremetal CCM credential-gate fix described in the rc11
notes: baremetal operators should skip rc10.

## Release notes

Newest first. Each page lists features, fixes, migrations, and improvements.

| Release | Date | Headline | Upgrade action |
| [1.0.0-rc11](1.0.0-rc11.md) | 2026-12-07 | Baremetal/VMware deploys no longer gated on OpenStack CCM credentials (rc08 regression; the credential check, CoreDNS toleration patch, and CCM wait now share one `externalOpenStackCCMRuns` predicate) | Update the CLI and re-run any failed baremetal deploy; no config change or reconciliation needed. **Baremetal: skip rc10, it lacks this fix** |
| [1.0.0-rc10](1.0.0-rc10.md) | 2026-12-07 | Master-realm admin default renamed `oc-admin` → `admin`, `oc.admin` email derived from the cluster FQDN via `realm_admin_email`, magnum added to the provider-availability message, help text corrected to the `blueprints/` config path, installer fallback moved to 1.0.0-rc09, create-once Keycloak identity repair runbook | Re-deploy; clusters that left `admin_user` unset now render `admin`, and existing master-realm users and realms are **not** renamed or re-emailed -- that requires the documented manual runbook |
| [1.0.0-rc09](1.0.0-rc09.md) | 2026-12-03 | Keycloak credentials moved from the rendered realm manifest into SOPS-encrypted Secrets, `secrets.keycloak.admin_password` wired to the Keycloak CR, policy-compliant realm admin password generated at init, `oc.admin` granted the realm `admin` role, dangling realm client scopes fixed, `secrets sync` symlink fix on macOS, Go 1.27.4 | Re-deploy; run `secrets sync --force` once to adopt the new dedicated Keycloak Secret paths, and note that existing realms are not retroactively updated -- the `oc.admin` credential and role grant land only on a fresh import |
| [1.0.0-rc08](1.0.0-rc08.md) | 2026-11-05 | `cluster reconcile` Day-2 convergence workflow, verified `scripts/install.sh` installer, Headlamp branding plugin, CCM LB naming/subnet/upgrade-stall fixes, Go 1.27.3 | Re-deploy; building from source now requires Go 1.27.3, and re-run `cluster generate` so CCM override values pick up cluster name and `subnet-id` |
| [1.0.0-rc07](1.0.0-rc07.md) | 2026-11-02 | Lifecycle contract v3, automatic OpenTofu network output binding, OpenStack Magnum managed provider, cert-manager Cloudflare DNS automation | Re-deploy; review the Magnum provider and network-binding sections before upgrading a production cluster |
| [1.0.0-rc06](1.0.0-rc06.md) | 2026-11-02 | Transactional ownership-aware GitOps promotion, hardened SOPS Age key lifecycle, explicit provider and per-service storage plan/apply | Re-deploy; storage operations moved from one sync command to explicit plan/apply, so update any scripted calls |
| [1.0.0-rc05](1.0.0-rc05.md) | 2026-11-02 | Provider-agnostic configuration validation with hints, `vip_interface` networking field, SOPS Age secret fix during deploy | Re-deploy |
| [1.0.0-rc04](1.0.0-rc04.md) | 2026-11-02 | OpenStack cluster sync command, GitOps auth selection with base secret reconciliation, GitOps manifest fixes | Re-deploy |
| [1.0.0-rc03](1.0.0-rc03.md) | 2026-11-02 | Release-tag pinning for the base services GitRepository, legacy layout false-positive fix, AsciiDoc-to-Markdown migration | Re-deploy |
| [1.0.0-rc02](1.0.0-rc02.md) | 2026-11-02 | Worker pool management, VMware and Baremetal deployment, v2 configuration system rewrite, cosign artifact signing | **Migration required** -- the configuration system was rewritten to v2; validate existing configurations before deploying |
| [1.0.0-rc01](1.0.0-rc01.md) | 2026-11-02 | First 1.0.0 release candidate | Initial adoption |

The dates above are the release-note page dates. For the authoritative tag date,
use `git log -1 --format=%ci 1.0.0-rc09` or the GitHub release entry at
<https://github.com/opencenter-cloud/opencenter-cli/releases>.

## Behaviour changes that outlive one release

- [Hardening Defaults Changed](hardening-defaults-change.md) -- defaults that
  became stricter, and the configuration you must add to keep a previous
  behaviour. Read this before upgrading an existing cluster, regardless of which
  release introduced the change.

## Related

- [Installation](../reference/installation.md) - install or pin a version.
- [Mise tasks](../reference/mise-tasks.md) - the build and release tasks.
- [Documentation index](../index.md) - all reader-facing documentation.
