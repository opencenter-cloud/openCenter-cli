---
id: "opencenter-cluster"
title: "Opencenter_Cluster"
sidebar_label: "Opencenter_Cluster"
description: "Manage cluster configurations"
doc_type: reference
audience: "operators, developers"
tags: [cli, reference]
last_updated: "2026-12-07"
---
## opencenter cluster

**Purpose:** For operators, developers, documents `opencenter cluster`: what it does, its flags, and its examples.

Manage cluster configurations

### Synopsis

Manage Kubernetes cluster configurations throughout their lifecycle.

The cluster command provides subcommands for initializing, validating, updating,
and managing cluster configurations. It supports organization-based multi-tenancy
and integrates with GitOps workflows.

Common Workflow:
  1. Create a cluster config
     opencenter cluster init prod --org acme
  2. Complete provider-specific settings
     opencenter cluster configure acme/prod
  3. Audit local prerequisites (independent of cluster configuration)
     opencenter cluster doctor
  4. Validate cluster configuration
     opencenter cluster validate acme/prod
  5. Generate GitOps assets
     opencenter cluster generate acme/prod
  6. Deploy the cluster
     opencenter cluster deploy acme/prod

Configuration files are stored in organization-based directories:
  ~/.config/opencenter/clusters/blueprints/<organization>/<cluster>/

```
opencenter cluster [flags]
```

### Examples

```
  # Create a cluster config
  opencenter cluster init prod --org acme

  # Set active cluster
  opencenter cluster use acme/prod

  # Show active cluster
  opencenter cluster active

  # Generate GitOps assets
  opencenter cluster generate acme/prod

  # Deploy the cluster
  opencenter cluster deploy acme/prod

  # Describe configuration and state
  opencenter cluster describe acme/prod
```

### Options

```
  -h, --help   help for cluster
```

### Options inherited from parent commands

```
      --config-dir string   configuration directory (defaults to ~/.config/opencenter on Linux/macOS)
      --dry-run             preview mutating operations without writing or acting
      --log-level string    set log level explicitly (debug, info, warn, error) (default "warn")
      --output string       output format for supported commands: text, json, yaml (default "text")
      --quiet               suppress nonessential human output
      --yes                 answer yes to confirmation prompts
```

### SEE ALSO

* [opencenter](opencenter.md)	 - opencenter CLI manages cluster configurations and GitOps scaffolding
* [opencenter cluster active](opencenter_cluster_active.md)	 - Show the active cluster
* [opencenter cluster backup](opencenter_cluster_backup.md)	 - Manage cluster backups
* [opencenter cluster configure](opencenter_cluster_configure.md)	 - Guided cluster configuration for supported providers
* [opencenter cluster deploy](opencenter_cluster_deploy.md)	 - Deploy a cluster from its openCenter configuration
* [opencenter cluster describe](opencenter_cluster_describe.md)	 - Describe cluster configuration, paths, locks, and state
* [opencenter cluster destroy](opencenter_cluster_destroy.md)	 - Destroy a cluster
* [opencenter cluster doctor](opencenter_cluster_doctor.md)	 - Audit local executable prerequisites
* [opencenter cluster drift](opencenter_cluster_drift.md)	 - Detect and reconcile infrastructure drift
* [opencenter cluster edit](opencenter_cluster_edit.md)	 - Edit a cluster configuration in your preferred editor
* [opencenter cluster env](opencenter_cluster_env.md)	 - Export cluster environment variables
* [opencenter cluster export](opencenter_cluster_export.md)	 - Export effective cluster configuration
* [opencenter cluster generate](opencenter_cluster_generate.md)	 - Generate the GitOps repository and rendered manifests
* [opencenter cluster import](opencenter_cluster_import.md)	 - Import running clusters into openCenter config
* [opencenter cluster init](opencenter_cluster_init.md)	 - Initialize a new cluster configuration (non-interactive)
* [opencenter cluster list](opencenter_cluster_list.md)	 - List configured clusters
* [opencenter cluster lock](opencenter_cluster_lock.md)	 - Lock a cluster to prevent modifications
* [opencenter cluster migrate-layout](opencenter_cluster_migrate-layout.md)	 - Migrate legacy cluster files into secure GitOps, state, and secrets zones
* [opencenter cluster normalize](opencenter_cluster_normalize.md)	 - Add missing default fields to a cluster configuration
* [opencenter cluster observe](opencenter_cluster_observe.md)	 - Report differences between the deployed cluster and its config
* [opencenter cluster pool](opencenter_cluster_pool.md)	 - Manage worker pools
* [opencenter cluster provider](opencenter_cluster_provider.md)	 - Manage provider configuration
* [opencenter cluster reconcile](opencenter_cluster_reconcile.md)	 - Push GitOps manifests and reconcile Flux resources
* [opencenter cluster service](opencenter_cluster_service.md)	 - Manage cluster services
* [opencenter cluster set](opencenter_cluster_set.md)	 - Set fields in an existing cluster configuration
* [opencenter cluster status](opencenter_cluster_status.md)	 - Show cluster status information
* [opencenter cluster unlock](opencenter_cluster_unlock.md)	 - Unlock a cluster to allow modifications
* [opencenter cluster use](opencenter_cluster_use.md)	 - Set the active cluster
* [opencenter cluster validate](opencenter_cluster_validate.md)	 - Validate cluster configuration
