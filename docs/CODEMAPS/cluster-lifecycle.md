---
last_updated: 2026-12-06
id: cluster-lifecycle-map
title: "Explain the Cluster Lifecycle"
sidebar_label: Cluster Lifecycle
description: "Execution map for cluster initialization, configuration, validation, GitOps generation, provider bootstrap, day-2 operations, and destruction."
doc_type: explanation
audience: "contributors, maintainers, operators"
tags: [clusters, lifecycle, bootstrap, gitops, providers]
---
# Cluster lifecycle

`cmd/` selects an operation and translates flags. `internal/cluster` orchestrates lifecycle services; config, GitOps, cloud, security, and resilience packages perform bounded work.

## Feature → subsystem → symbol

| Feature | Subsystem / package | File → symbol | Dependencies and evidence |
|---|---|---|---|
| Init | lifecycle / `internal/cluster` | [`internal/cluster/init_service.go`](../../internal/cluster/init_service.go) → `InitService.Initialize`, `NewInitServiceWithConfigMgr` | `PathResolver`, defaults, v2 config, SOPS/Age key setup; [`cmd/cluster_init_integration_test.go`](../../cmd/cluster_init_integration_test.go) |
| Configure | guided config / `internal/cluster` | [`internal/cluster/configure_service.go`](../../internal/cluster/configure_service.go) → `ConfigureService.Configure` | orchestration registries, v2 persistence; [`cmd/cluster_configure_test.go`](../../cmd/cluster_configure_test.go) |
| Validate/doctor | readiness / `internal/cluster` | [`internal/cluster/validate_service.go`](../../internal/cluster/validate_service.go) → `ValidateService.Validate`; [`cmd/cluster_validate.go`](../../cmd/cluster_validate.go) → `newClusterValidateCmd` | v2 validator, shared validation, optional provider discovery; [`cmd/cluster_validate_integration_test.go`](../../cmd/cluster_validate_integration_test.go) |
| Generate | GitOps orchestration / `internal/cluster` | [`internal/cluster/setup_service.go`](../../internal/cluster/setup_service.go) → `SetupService.Setup`, `generateGitOpsManifestsWithPromotion` | v2 config, SOPS, `gitops.GenerateClusterTree`, optional OpenTofu; [`cmd/cluster_generate_render_integration_test.go`](../../cmd/cluster_generate_render_integration_test.go) |
| Deploy/bootstrap | lifecycle / `internal/cluster` | [`internal/cluster/bootstrap_service.go`](../../internal/cluster/bootstrap_service.go) → `BootstrapService.Bootstrap`, `buildBootstrapSteps` | provider-specific `lifecycleBootstrapProvider`, `security.CommandRunner`, persisted `bootstrap-state.json`; [`internal/cluster/bootstrap_provider_infra_test.go`](../../internal/cluster/bootstrap_provider_infra_test.go) |
| Destroy | lifecycle / `internal/cluster` + `cmd` | [`cmd/cluster_destroy.go`](../../cmd/cluster_destroy.go) → `destroyClusterInfrastructure` (`:290-`); [`internal/cluster/destroy_service.go`](../../internal/cluster/destroy_service.go) → `DestroyService`, `NewDestroyService`, methods `DestroyInfrastructure`, `getDestroyProvider`, `SupportsInfraDestroy` | Routing splits: **Kind** is destroyed in `cmd` via `kindprovider.DeleteCluster` (`cluster_destroy.go:294-309,543`), never through `DestroyService`; **OpenStack/VMware** use `newOpenStackDestroyProvider` (OpenTofu), **Magnum** uses `newMagnumDestroyProvider`. `DestroyService.getDestroyProvider` itself has no kind branch — Kind support lives in the command, not the service (`destroy_service.go:219-232`); [`internal/cluster/destroy_service_test.go`](../../internal/cluster/destroy_service_test.go) |
| Day-2 service/pool/drift/backup/lock | command + bounded subsystems | [`cmd/cluster_service.go`](../../cmd/cluster_service.go), [`cmd/cluster_pool.go`](../../cmd/cluster_pool.go), [`cmd/cluster_drift.go`](../../cmd/cluster_drift.go), [`cmd/cluster_backup.go`](../../cmd/cluster_backup.go), [`cmd/cluster_lock.go`](../../cmd/cluster_lock.go) | These do not own generation or config loading; see [operations map](import-operations-and-resilience.md) |
| Reconcile | GitOps day-2 / `internal/cluster` | [`internal/cluster/reconcile_service.go`](../../internal/cluster/reconcile_service.go) → `ReconcileService`, `ReconcileWithConfig`; [`cmd/cluster_reconcile.go`](../../cmd/cluster_reconcile.go) → `newClusterReconcileCmd` | Scoped service re-render, git commit/push, optional `SkipFlux`; also called from the deploy `openstack-gitops-push` step; [`cmd/cluster_reconcile_test.go`](../../cmd/cluster_reconcile_test.go) |
| Import entry | adoption / `internal/importer` | [`cmd/cluster_import.go`](../../cmd/cluster_import.go) → scan/report/apply constructors | Separate entry into existing repositories; see [Import map](import-operations-and-resilience.md) |

## Actual paths

```text
cluster init
  -> cmd handler -> InitService.Initialize -> paths/default config/key material -> v2 persistence
cluster configure
  -> ConfigureService -> orchestration capability/provider handlers -> v2 save
cluster validate
  -> ValidateService.Validate -> load/readiness/provider/service/GitOps reports
cluster generate
  -> SetupService.Setup -> load + ValidateForGeneration
  -> gitops.GenerateClusterTree (see GitOps map)
cluster deploy
  -> BootstrapService.Bootstrap -> buildBootstrapSteps provider switch -> provider BuildSteps
  -> bootstrap state + sanitized external commands -> endpoint/readiness
  -> (openstack, and shared vmware/baremetal path) conditional post-deploy steps, appended only when
     a GitOps token + configured git URL exist (bootstrap_provider_infra.go:373-450):
       openstack-install-network-plugin     openstack_network_plugin.go:17,55
       openstack-flux-bootstrap             openstack_flux_bootstrap.go:14
       reconcile-sops-age-secret            sops_age_secret.go:27
       bind-network-outputs                 network_output_binding.go:36
       rerender-ccm-network-values          network_output_binding.go:39
       openstack-gitops-push                bootstrap_provider_infra.go:35
       wait-for-cloud-controller-manager    bootstrap_wait_ccm.go:24   (only when externalOpenStackCCMRuns: kubespray_lifecycle.go:723; same gate on patch-coredns-toleration)
       reconcile-grafana-admin-secret       admin_secrets.go:12
cluster reconcile
  -> cmd/cluster_reconcile.go -> ReconcileService (reconcile_service.go) -> scoped re-render + git push (SkipFlux option)
     also invoked in-process by openstack-gitops-push (bootstrap_provider_infra.go:487)
cluster destroy
  -> DestroyService.DestroyInfrastructure -> destroy provider BuildSteps
```

`SetupService.Setup` resolves organization-aware paths, loads v2 config, requires schema `2.0` and a configured GitOps directory, then passes one staged generation request. `BootstrapService` selects provider steps, records statuses and supports `OnlyStep`/`FromStep`; it is not a renderer. Destroy has its own provider contract.

Provider routing is explicit: [`bootstrap_service.go`](../../internal/cluster/bootstrap_service.go) chooses OpenStack/VMware/Baremetal shared infrastructure steps, Kind steps, or Magnum steps. OpenTofu materialization is skipped for Kind and Magnum during generation. OpenStack provider/storage plan/apply are separate local/provider operations, not deploy or generate.

## Safe-change boundaries

- Keep command flag parsing in `cmd/` and lifecycle orchestration in `internal/cluster`; do not put provider API calls or template writes in handlers.
- Preserve bootstrap step IDs, ordering, persisted state version, resume semantics, sanitized command execution, and log paths.
- Preserve the distinction between `Validate`, `ValidateForGeneration`, and deployment validation; a successful config read is not proof that bootstrap is safe.
- Changes to `PathResolver`, v2 config, generation, or provider routing require checking init, validate, generate, deploy, destroy, and integration tests.
- Keep day-2 drift, backup, import, and locks out of the generation transaction.

## Related maps

[Config system](config-system.md) · [GitOps engine](gitops-engine.md) · [Providers](providers.md) · [OpenStack operations](openstack-provider-storage-operations.md) · [Import and resilience](import-operations-and-resilience.md)
