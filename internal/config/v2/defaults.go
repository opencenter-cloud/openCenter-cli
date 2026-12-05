package v2

import (
	cryptorand "crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	registrydefaults "github.com/opencenter-cloud/opencenter-cli/internal/config/defaults"
	"github.com/opencenter-cloud/opencenter-cli/internal/config/services"
	"gopkg.in/yaml.v3"
)

// DefaultGitBaseRepoURLSSH is the SSH URL for the shared openCenter-gitops-base repo.
const DefaultGitBaseRepoURLSSH = "ssh://git@github.com/opencenter-cloud/openCenter-gitops-base.git"

// DefaultGitBaseRepoURLHTTPS is the HTTPS URL for the shared openCenter-gitops-base repo.
const DefaultGitBaseRepoURLHTTPS = "https://github.com/opencenter-cloud/openCenter-gitops-base.git"

// InitDefaultRegion is the region `cluster init` bakes into a cluster when no
// CLI default overrides it. It is exported so provider binding can recognise
// the baked guess as replaceable: the cloud selected by --os-cloud is the
// authority on the region once a cluster is bound to one.
const InitDefaultRegion = "DFW3"

const (
	defaultSchemaVersion          = "2.0"
	defaultOrganization           = "opencenter"
	defaultProvider               = "openstack"
	defaultRegion                 = InitDefaultRegion
	defaultEnvironment            = "dev"
	defaultBaseDomain             = "k8s.opencenter.cloud"
	defaultGitBranch              = "main"
	defaultGitURLPlaceholder      = "ssh://git@example.com/opencenter/cluster-config.git"
	defaultHTTPSGitURLPlaceholder = "https://github.com/opencenter/cluster-config.git"
	defaultGitBaseRepoURL         = "ssh://git@github.com/opencenter-cloud/openCenter-gitops-base.git"
	// Base repo (gitops-base) is pinned to the immutable 2026.03-rc05 tag so
	// generated clusters resolve to a reproducible commit. The release (tag) slot
	// takes precedence over branch, so branch is left empty.
	defaultGitBaseRepoRelease = "2026.03-rc05"
	// kubesprayModuleTag pins the gitops-base tag carrying the lifecycle
	// contract v3 kubespray module (inventory_output_dir) and CoreDNS rewrite block.
	kubesprayModuleTag                = "2026.03-rc05"
	DefaultKubesprayModuleSourceURL   = "github.com/opencenter-cloud/openCenter-gitops-base.git//iac/provider/kubespray?ref=" + kubesprayModuleTag
	defaultGitBaseRepoBranch          = ""
	defaultGitopsAuthMethod           = "token"
	defaultDefaultStorageClass        = "standard"
	defaultWorkerVolumeType           = "Performance"
	defaultOpenStackProjectID         = "project-id-placeholder"
	defaultOpenStackProjectName       = "project-name-placeholder"
	defaultOpenStackNetworkID         = ""
	defaultOpenStackSubnetID          = ""
	defaultOpenStackExternalNetworkID = "external-network-id-placeholder"
	defaultOpenStackFloatingPool      = "PUBLICNET"
	defaultOpenStackImageID           = ""
	defaultVMwareVCenter              = "vcenter.example.com"
	defaultVMwareDatacenter           = "Datacenter1"
	defaultVMwareCluster              = "Cluster1"
	defaultVMwareDatastore            = "datastore1"
	defaultVMwareNetwork              = "VM Network"
	defaultVMwareTemplate             = "ubuntu-2404-template"
	defaultSSHKeyPlaceholder          = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExamplePublicKeyDataHere user@example.com"
	defaultAllocationPoolStart        = "10.2.128.10"
	defaultAllocationPoolEnd          = "10.2.131.250"
	defaultGateway                    = "10.2.128.1"
	defaultVRRPIP                     = "10.2.128.5"
	defaultCiliumVersion              = "1.19.3"

	// Kind provider defaults — kept in sync with internal/config/defaults/kind.yaml.
	kindDefaultKubernetesVersion = "1.35.0"
	kindDefaultAPIPort           = 6443
	kindDefaultControlPlaneCount = 1
	kindDefaultWorkerCount       = 2
	kindDefaultPodSubnet         = "10.244.0.0/16"
	kindDefaultServiceSubnet     = "10.96.0.0/16"
)

type cliDefaults struct {
	Organization      string   `yaml:"organization"`
	Provider          string   `yaml:"provider"`
	Region            string   `yaml:"region"`
	Environment       string   `yaml:"environment"`
	GitopsAuthMethod  string   `yaml:"gitops_auth_method"`
	SSHAuthorizedKeys []string `yaml:"ssh_authorized_keys"`
	BaseDomain        string   `yaml:"base_domain"`
	AdminEmail        string   `yaml:"admin_email"`
	KubernetesVersion string   `yaml:"kubernetes_version"`
	CNI               string   `yaml:"cni"`
	SSHUser           string   `yaml:"ssh_user"`
}

type cliConfig struct {
	ClusterDefaults cliDefaults `yaml:"cluster_defaults"`
}

// NewV2Default creates a schema-valid v2 configuration with init defaults.
func NewV2Default(name, provider string) (*Config, error) {
	return NewV2DefaultWithRegion(name, provider, "")
}

// NewV2DefaultWithRegion creates a schema-valid v2 configuration with init defaults
// and an explicit region. When region is empty, it falls back to CLI defaults or
// defaultRegion (DFW3).
func NewV2DefaultWithRegion(name, provider, region string) (*Config, error) {
	defaults := loadCLIDefaults()
	selectedProvider := canonicalInfrastructureProvider(strings.TrimSpace(provider))
	if selectedProvider == "" {
		selectedProvider = canonicalInfrastructureProvider(defaults.Provider)
	}
	if selectedProvider == "" {
		selectedProvider = defaultProvider
	}

	selectedRegion := strings.TrimSpace(region)
	if selectedRegion == "" {
		selectedRegion = strings.TrimSpace(defaults.Region)
	}
	if selectedRegion == "" {
		selectedRegion = defaultRegion
	}
	region = selectedRegion
	environment := strings.TrimSpace(defaults.Environment)
	if environment == "" {
		environment = defaultEnvironment
	}

	organization := strings.TrimSpace(defaults.Organization)
	if organization == "" {
		organization = defaultOrganization
	}

	clusterFQDN := fmt.Sprintf("%s.%s.%s", name, strings.ToLower(region), defaultBaseDomain)
	sshKeyBase := fmt.Sprintf("%s-%s-%s", name, environment, region)
	sshKeyPath := filepath.ToSlash(filepath.Join("secrets", "ssh", sshKeyBase))
	sopsAgeKeyPath := filepath.ToSlash(filepath.Join("secrets", "age", "keys", fmt.Sprintf("%s-key.txt", name)))
	now := time.Now().Format(time.RFC3339Nano)
	availabilityZone := "az1"
	providerDefaults, err := lookupProviderDefaults(selectedProvider, region)
	if err == nil {
		azs := providerDefaults.GetAvailabilityZones()
		if len(azs) > 0 {
			availabilityZone = azs[0]
		}
	}

	bastionEnabled := selectedProvider != "kind" && selectedProvider != "baremetal"
	bastionFlavor := defaultFlavorForProvider(selectedProvider, region, "bastion")
	if bastionFlavor == "" {
		bastionEnabled = false
	}

	grafanaAdminPassword, err := randomSecret(16)
	if err != nil {
		return nil, fmt.Errorf("generating grafana admin password: %w", err)
	}

	cfg := &Config{
		SchemaVersion: defaultSchemaVersion,
		Metadata: ConfigMetadata{
			CreatedAt: now,
			UpdatedAt: now,
			CreatedBy: currentUser(),
		},
		OpenCenter: OpenCenterConfig{
			Meta: MetaConfig{
				Name:         name,
				Organization: organization,
				Env:          environment,
				Region:       region,
				Stage:        "init",
				Status:       "success",
			},
			Secrets: OpenCenterSecrets{
				Backend: "sops",
			},
			Identity: IdentityConfig{
				OIDC: IdentityOIDCConfig{
					Enabled:  true,
					Source:   OIDCSourceInternal,
					Provider: OIDCProviderKeycloak,
				},
			},
			Cluster: ClusterConfig{
				ClusterName: name,
				BaseDomain:  defaultBaseDomain,
				ClusterFQDN: clusterFQDN,
				AdminEmail:  "admin@example.com",
				Kubernetes: KubernetesConfig{
					Version:        "1.35.4",
					APIPort:        443,
					KubeVIPEnabled: selectedProvider != "kind",
					SubnetPods:     "10.42.0.0/16",
					SubnetServices: "10.43.0.0/16",
					NetworkPlugin: NetworkPluginConfig{
						Calico: &CalicoConfig{
							Enabled:       true,
							Version:       "3.31.6",
							VXLANMode:     "Always",
							NetworkPolicy: true,
							InstallMethod: "helm",
						},
					},
					StoragePlugin: storagePluginDefaults(selectedProvider),
					Security: KubernetesSecurityConfig{
						PodSecurityStandards: "baseline",
						AuditLogging:         true,
						EncryptionAtRest:     true,
						K8sHardening:         true,
					},
					OIDC: OIDCConfig{
						Enabled:       false,
						UsernameClaim: "sub",
						GroupsClaim:   "groups",
					},
				},
			},
			Infrastructure: InfrastructureConfig{
				Provider: selectedProvider,
				SSH: SSHConfig{
					AuthorizedKeys: defaultAuthorizedKeys(defaults),
					Username:       "ubuntu",
					User:           "ubuntu",
					KeyPath:        sshKeyPath,
				},
				OSVersion: "24",
				NodeNaming: NodeNamingConfig{
					Prefix: name,
					Suffix: region,
				},
				Bastion: BastionConfig{
					Enabled: bastionEnabled,
					Flavor:  bastionFlavor,
					Image:   defaultImageForProvider(selectedProvider, region),
				},
				Networking: NetworkingConfig{
					SubnetNodes:          "10.2.128.0/22",
					AllocationPoolStart:  defaultAllocationPoolStart,
					AllocationPoolEnd:    defaultAllocationPoolEnd,
					Gateway:              defaultGateway,
					VRRPEnabled:          selectedProvider != "kind",
					VRRPIP:               defaultVRRPIP,
					LoadbalancerProvider: "ovn",
					UseDesignate:         false,
					DNSZoneName:          clusterFQDN,
					DNSNameservers:       defaultDNSServers(selectedProvider, region),
					NTPServers:           defaultNTPServers(selectedProvider, region),
					Security: NetworkSecurityConfig{
						AllowedCIDRs: []string{"0.0.0.0/0"},
						DenyAll:      false,
						OSHardening:  true,
					},
				},
				Compute: ComputeConfig{
					FlavorBastion:         bastionFlavor,
					FlavorMaster:          defaultFlavorForProvider(selectedProvider, region, "master"),
					FlavorWorker:          defaultFlavorForProvider(selectedProvider, region, "worker"),
					FlavorWorkerWindows:   defaultFlavorForProvider(selectedProvider, region, "worker-windows"),
					WorkerGroupAffinity:   []string{"soft-anti-affinity"},
					CpServerGroupAffinity: []string{"soft-anti-affinity"},
					MasterCount:           3,
					WorkerCount:           3,
				},
				Storage: StorageConfig{
					DefaultStorageClass:             defaultStorageClass(selectedProvider, region),
					WorkerVolumeSize:                40,
					WorkerVolumeDestinationType:     "volume",
					WorkerVolumeSourceType:          "image",
					WorkerVolumeType:                defaultStorageType(selectedProvider),
					WorkerVolumeDeleteOnTermination: false,
					MasterVolumeSize:                40,
					MasterVolumeDestinationType:     "volume",
					MasterVolumeSourceType:          "image",
					MasterVolumeType:                defaultStorageType(selectedProvider),
					MasterVolumeDeleteOnTermination: false,
					Profile: StorageProfileConfig{
						Lifecycle:             StorageLifecycleNonProduction,
						PVCProvider:           StoragePVCProviderExternal,
						ObjectStorageProvider: StorageObjectProviderExternalS3,
					},
				},
			},
			GitOps: GitOpsConfig{
				Repository: GitOpsRepository{
					Branch:   defaultGitBranch,
					Path:     filepath.ToSlash(filepath.Join("applications", "overlays", name)),
					LocalDir: filepath.ToSlash(filepath.Join("clusters", organization)),
				},
				BaseRepo: GitOpsBaseRepo{
					URL:     defaultGitBaseRepoURL,
					Release: defaultGitBaseRepoRelease,
					Branch:  defaultGitBaseRepoBranch,
				},
				Auth: GitOpsAuth{},
				Flux: GitOpsFluxConfig{
					Interval: "5m",
					Prune:    true,
				},
			},
			ManagedServices: ServiceMap{
				"alert-proxy": &services.AlertProxyConfig{
					BaseConfig:          services.BaseConfig{Enabled: false},
					HTTPRouteFQDN:       fmt.Sprintf("alerts.%s", clusterFQDN),
					AlertManagerBaseURL: "",
				},
			},
			Services: defaultServiceMap(clusterFQDN),
		},
		Deployment: DeploymentConfig{
			AutoDeploy: true,
			Method:     "kubespray",
			Kubespray: &KubesprayConfig{
				Version:          "2.31.0",
				CloudInitTimeout: defaultKubesprayCloudInitTimeout,
				Modules: map[string]ModuleConfig{
					"kubespray": {
						Enabled: true,
						Source:  DefaultKubesprayModuleSourceURL,
					},
				},
				KubesprayCluster: ModuleConfig{
					Enabled: true,
					Source:  DefaultKubesprayModuleSourceURL,
				},
			},
		},
		OpenTofu: OpenTofuConfig{
			Enabled: selectedProvider != "kind" && selectedProvider != "magnum",
			Path:    "",
			Backend: BackendConfig{
				Type: "local",
				Local: &LocalBackendConfig{
					Path: fmt.Sprintf(".opentofu-local-%s/terraform.tfstate", name),
				},
			},
		},
		Secrets: SecretsConfig{
			SSHKey: SSHKeyConfig{
				Private: sshKeyPath,
				Public:  sshKeyPath + ".pub",
				Cypher:  "ed25519",
			},
			SopsAgeKeyFile: sopsAgeKeyPath,
			Global: GlobalSecrets{
				AWS: AWSGlobalSecrets{
					Application: AWSScopedSecrets{
						AccessKey:       PlaceholderSecret,
						SecretAccessKey: PlaceholderSecret,
						Region:          region,
					},
				},
			},
			CertManager: CertManagerSecrets{
				// One disabled placeholder credential per DNS provider, named after
				// the provider so that `dns_provider: route53` (or cloudflare)
				// resolves to a credential whose rendered ClusterIssuer is
				// letsencrypt-<provider>. Enabled by `cluster configure` once real
				// credentials exist.
				AWS: map[string]CertManagerAWSCredential{
					"route53": {
						Enabled:            false,
						AWSAccessKey:       PlaceholderSecret,
						AWSSecretAccessKey: PlaceholderSecret,
						Region:             "us-east-1",
					},
				},
				Cloudflare: map[string]CertManagerCloudflareCredential{
					"cloudflare": {
						Enabled:  false,
						APIToken: PlaceholderSecret,
					},
				},
			},
			Keycloak: KeycloakSecrets{
				ClientSecret:        PlaceholderSecret,
				GrafanaClientSecret: PlaceholderSecret,
				// The master-realm operator account. The realm's `admin` role and
				// Grafana's admin are distinct identities in distinct realms of
				// Keycloak's model, so sharing the name costs nothing; operators
				// expect the cluster-wide admin to be `admin` (2026-12-04).
				AdminUser:     "admin",
				AdminPassword: PlaceholderSecret,
				// Placeholder on purpose: the realm import omits oc.admin's
				// credential entirely until an operator sets a real value, rather
				// than inventing a password (or shipping the old published one).
				RealmAdminPassword: PlaceholderSecret,
			},
			Headlamp: HeadlampSecrets{
				OIDCClientSecret: PlaceholderSecret,
			},
			Grafana: GrafanaSecrets{
				AdminUser:     "admin",
				AdminPassword: grafanaAdminPassword,
			},
			Harbor: HarborSecrets{
				AdminPassword:     PlaceholderSecret,
				RegistryPassword:  PlaceholderSecret,
				DatabasePassword:  PlaceholderSecret,
				S3AccessKeyID:     PlaceholderSecret,
				S3SecretAccessKey: PlaceholderSecret,
			},
			Mimir: MimirSecrets{
				SwiftApplicationCredentialSecret: PlaceholderSecret,
				S3AccessKeyID:                    PlaceholderSecret,
				S3SecretAccessKey:                PlaceholderSecret,
			},
			Loki: LokiSecrets{
				SwiftApplicationCredentialSecret: PlaceholderSecret,
				S3AccessKeyID:                    PlaceholderSecret,
				S3SecretAccessKey:                PlaceholderSecret,
			},
			Tempo: TempoSecrets{
				SwiftApplicationCredentialSecret: PlaceholderSecret,
				AccessKey:                        PlaceholderSecret,
				SecretKey:                        PlaceholderSecret,
			},
			VSphereCsi: VSphereCsiSecrets{
				VCenterHost:  PlaceholderSecret,
				Username:     PlaceholderSecret,
				Password:     PlaceholderSecret,
				Datacenters:  "Datacenter1",
				InsecureFlag: "true",
				Port:         "443",
				Datastoreurl: PlaceholderSecret,
			},
			AlertProxy: AlertProxySecrets{
				CoreDeviceId:        PlaceholderSecret,
				AccountServiceToken: PlaceholderSecret,
				CoreAccountNumber:   PlaceholderSecret,
			},
			WeaveGitOps: WeaveGitOpsSecrets{
				Password: PlaceholderSecret,
			},
			SOPSConfig: SOPSConfig{
				Enabled:        true,
				AgeKeyFile:     sopsAgeKeyPath,
				EncryptedRegex: DefaultSOPSEncryptedRegex,
			},
		},
	}

	applyProviderCloudDefaults(cfg, availabilityZone)
	applyProviderBehaviorDefaults(cfg)
	applyGitOpsAuthDefaults(cfg, defaults.GitopsAuthMethod, sshKeyPath)

	return cfg, nil
}

// NewV2FullTemplate returns a more explicit v2 template for --full-schema output.
func NewV2FullTemplate(name, provider string) (*Config, error) {
	return NewV2FullTemplateWithRegion(name, provider, "")
}

// NewV2FullTemplateWithRegion returns a more explicit v2 template for --full-schema output
// with an explicit region.
func NewV2FullTemplateWithRegion(name, provider, region string) (*Config, error) {
	cfg, err := NewV2DefaultWithRegion(name, provider, region)
	if err != nil {
		return nil, err
	}

	cfg.Metadata.Version = "template"
	cfg.Metadata.Labels = map[string]string{
		"environment": cfg.OpenCenter.Meta.Env,
		"owner":       "platform-team",
	}
	cfg.Metadata.Annotations = map[string]string{
		"note": "Replace placeholder values before deployment.",
	}

	cfg.OpenCenter.Secrets.Barbican = BarbicanConfig{
		AuthURL:           "https://barbican.example.com/v1",
		ProjectID:         defaultOpenStackProjectID,
		Region:            cfg.OpenCenter.Meta.Region,
		UserDomainName:    "default",
		ProjectDomainName: "default",
		CACert:            "/etc/ssl/certs/ca.pem",
	}

	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Cilium = &CiliumConfig{
		Enabled:       false,
		Version:       "1.16.0",
		TunnelMode:    "vxlan",
		Hubble:        true,
		NetworkPolicy: true,
	}
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.KubeOVN = &KubeOVNConfig{
		Enabled:       false,
		Version:       "1.13.0",
		NetworkPolicy: true,
	}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.AwsEbsCsi = &AwsEbsCsiConfig{Enabled: false, Version: "1.37.0"}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.AzureDiskCsi = &AzureDiskCsiConfig{Enabled: false, Version: "1.30.0"}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.Ceph = &CephCsiConfig{Enabled: false, Version: "3.11.0"}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.GcpComputeCsi = &GcpComputeCsiConfig{Enabled: false, Version: "1.13.0"}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.Trident = &TridentCsiConfig{Enabled: false, Version: "24.06.0"}
	cfg.OpenCenter.Cluster.Kubernetes.Security.AdmissionControllers = []string{"NodeRestriction"}
	cfg.OpenCenter.Cluster.Kubernetes.OIDC.UsernameClaim = "sub"
	cfg.OpenCenter.Cluster.Kubernetes.OIDC.GroupsClaim = "groups"
	cfg.OpenCenter.Infrastructure.Networking.VLAN = VLANConfig{
		Enabled: false,
		ID:      100,
	}
	// Keep Victor's optional GPU pool in the blueprint, but disabled by
	// default. Users can set count > 0 after selecting a real GPU flavor.
	cfg.OpenCenter.Infrastructure.Compute.AdditionalServerPoolsWorker = []WorkerPoolConfig{
		{
			Name:   "gpu-workers",
			Count:  0,
			Flavor: "worker-gpu-placeholder",
			Image:  defaultImageForProvider(cfg.OpenCenter.Infrastructure.Provider, cfg.OpenCenter.Meta.Region),
			BootVolume: VolumeConfig{
				Size:                80,
				Type:                defaultStorageType(cfg.OpenCenter.Infrastructure.Provider),
				DestinationType:     "volume",
				SourceType:          "image",
				DeleteOnTermination: false,
			},
			Labels: map[string]string{"accelerator": "gpu"},
		},
	}
	cfg.OpenCenter.Infrastructure.Compute.AdditionalServerPoolsWorkerWindows = []WindowsWorkerPoolConfig{}
	cfg.OpenCenter.Infrastructure.Storage.AdditionalBlockDevices = []BlockDeviceConfig{
		{
			Name:                "logs",
			Size:                100,
			Type:                defaultStorageType(cfg.OpenCenter.Infrastructure.Provider),
			MountPath:           "/var/log",
			DeleteOnTermination: false,
		},
	}
	// Keep the base repository URL selected by applyGitOpsAuthDefaults.
	cfg.OpenCenter.GitOps.BaseRepo.Release = defaultGitBaseRepoRelease
	cfg.OpenCenter.GitOps.BaseRepo.Branch = defaultGitBaseRepoBranch

	return cfg, nil
}

// RenderFullTemplateYAML renders a commented, schema-valid full template.
func RenderFullTemplateYAML(name, provider string) ([]byte, error) {
	cfg, err := NewV2FullTemplate(name, provider)
	if err != nil {
		return nil, err
	}

	return RenderFullTemplateYAMLFromConfig(cfg)
}

// RenderFullTemplateYAMLFromConfig renders a commented, schema-valid full template
// from an already-populated v2 config.
func RenderFullTemplateYAMLFromConfig(cfg *Config) ([]byte, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	data, err := MarshalPublicConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("marshal v2 full template: %w", err)
	}

	header := strings.Join([]string{
		"# Full v2 cluster configuration template",
		"# Replace placeholder values before deployment.",
		"# Dotted overrides use native v2 paths such as:",
		"#   --opencenter.infrastructure.compute.master_count=5",
		"#   --opencenter.infrastructure.cloud.openstack.project_id=<project-id>",
		"#   --opencenter.gitops.git_url=ssh://git@example.com/org/repo.git",
		"",
	}, "\n")

	return append([]byte(header), ensureDocumentStart(data)...), nil
}

// KeystoneAuthURL returns the identity endpoint for a Rackspace OpenStack
// region. Single source of truth: the endpoint is derived from the region in
// three places (config defaults, the cluster template, and the provider
// binding's stale-value detection), and when those formulas drifted, a
// template shipped a DFW3 keystone beside an SJC3 region - the split that makes
// every in-cluster consumer authenticate in the wrong region.
func KeystoneAuthURL(region string) string {
	return fmt.Sprintf("https://keystone.api.%s.rackspacecloud.com/v3/", strings.ToLower(strings.TrimSpace(region)))
}

func applyProviderCloudDefaults(cfg *Config, availabilityZone string) {
	switch canonicalInfrastructureProvider(cfg.OpenCenter.Infrastructure.Provider) {
	case "openstack":
		cfg.OpenCenter.Infrastructure.Cloud.OpenStack = &OpenStackCloudConfig{
			AuthURL:                     KeystoneAuthURL(cfg.OpenCenter.Meta.Region),
			Region:                      cfg.OpenCenter.Meta.Region,
			ProjectID:                   defaultOpenStackProjectID,
			ProjectName:                 defaultOpenStackProjectName,
			ApplicationCredentialID:     PlaceholderSecret,
			ApplicationCredentialSecret: PlaceholderSecret,
			UserDomainName:              "default",
			ProjectDomainName:           "default",
			ImageID:                     defaultImageForProvider("openstack", cfg.OpenCenter.Meta.Region),
			ImageIDWindows:              defaultImageForProvider("openstack", cfg.OpenCenter.Meta.Region),
			NetworkID:                   defaultOpenStackNetworkID,
			SubnetID:                    defaultOpenStackSubnetID,
			FloatingIPPool:              defaultOpenStackFloatingPool,
			RouterExternalNetworkID:     defaultOpenStackExternalNetworkID,
			AvailabilityZone:            availabilityZone,
			AvailabilityZones:           []string{availabilityZone},
			UseOctavia:                  false,
			UseDesignate:                false,
			Networking: &OpenStackNetworkingConfig{
				FloatingIPPool:          defaultOpenStackFloatingPool,
				NetworkID:               defaultOpenStackNetworkID,
				RouterExternalNetworkID: defaultOpenStackExternalNetworkID,
				SubnetID:                defaultOpenStackSubnetID,
				K8sAPIPortACL:           []string{"0.0.0.0/0"},
				Designate: DesignateConfig{
					DNSZoneName: cfg.OpenCenter.Cluster.ClusterFQDN,
				},
				VLAN: VLANConfigLegacy{
					Provider: "physnet1",
				},
			},
			Modules: OpenStackModulesConfig{
				OpenstackNova: OpenstackNovaModuleConfig{
					Source: "github.com/opencenter-cloud/openCenter-gitops-base.git//iac/cloud/openstack/openstack-nova?ref=2026.03-rc05",
				},
			},
		}
	case "vmware":
		cfg.OpenCenter.Infrastructure.Cloud.VMware = &VMwareCloudConfig{
			VCenterServer: defaultVMwareVCenter,
			Datacenter:    defaultVMwareDatacenter,
			Cluster:       defaultVMwareCluster,
			Datastore:     defaultVMwareDatastore,
			Network:       defaultVMwareNetwork,
			Template:      defaultVMwareTemplate,
			Folder:        "/vm/opencenter",
		}
		cfg.OpenCenter.Infrastructure.Compute.MasterNodes = []StaticNode{
			{ID: "master-0", Name: "3dk8c01", AccessIPv4: "10.249.68.11"},
			{ID: "master-1", Name: "3dk8c02", AccessIPv4: "10.249.68.12"},
			{ID: "master-2", Name: "3dk8c03", AccessIPv4: "10.249.68.13"},
		}
		cfg.OpenCenter.Infrastructure.Compute.WorkerNodes = []StaticNode{
			{ID: "worker-0", Name: "3dk8w01", AccessIPv4: "10.249.68.14"},
			{ID: "worker-1", Name: "3dk8w02", AccessIPv4: "10.249.68.15"},
			{ID: "worker-2", Name: "3dk8w03", AccessIPv4: "10.249.68.16"},
		}
		cfg.OpenCenter.Infrastructure.Bastion.Enabled = false
	case "magnum":
		// Magnum owns node images and networking through its cluster template.
		// Keep only a prompt-ready cloud block here; credentials and the
		// template are intentionally supplied by guided configuration.
		cfg.OpenCenter.Infrastructure.Cloud.Magnum = &MagnumCloudConfig{
			Region: cfg.OpenCenter.Meta.Region,
		}
	default:
		cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{}
	}
}

func applyProviderBehaviorDefaults(cfg *Config) {
	switch canonicalInfrastructureProvider(cfg.OpenCenter.Infrastructure.Provider) {
	case "kind":
		cfg.OpenCenter.Infrastructure.Kind = &KindCompatibilityConfig{
			ClusterNameOverride:  cfg.ClusterName(),
			KubernetesVersion:    kindDefaultKubernetesVersion,
			ControlPlaneCount:    kindDefaultControlPlaneCount,
			WorkerCount:          kindDefaultWorkerCount,
			APIServerAddress:     "127.0.0.1",
			APIServerPort:        kindDefaultAPIPort,
			PodSubnet:            kindDefaultPodSubnet,
			ServiceSubnet:        kindDefaultServiceSubnet,
			DisableDefaultCNI:    false,
			IngressEnabled:       true,
			KubeconfigPathPolicy: "cluster-owned",
			Registry: KindRegistryConfig{
				Enabled: false,
				Name:    "kind-registry",
				Port:    5001,
			},
		}
		cfg.OpenCenter.Infrastructure.Bastion.Enabled = false
		cfg.OpenCenter.Cluster.Kubernetes.KubeVIPEnabled = false
		// Kind uses its built-in default CNI (kindnet) out of the box
		// (DisableDefaultCNI is false above), so Calico is disabled by default to
		// avoid running two CNIs. Managed CNI is opt-in: passing
		// --kind-disable-default-cni at init re-enables Calico (see init_service).
		if cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico != nil {
			cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico.Enabled = false
		}
		cfg.OpenCenter.Infrastructure.Networking.VRRPEnabled = false
		cfg.OpenCenter.Infrastructure.Networking.VRRPIP = ""
		cfg.OpenCenter.Infrastructure.Networking.DNSZoneName = "cluster.local"

		// Kind-specific defaults aligned with internal/config/defaults/kind.yaml.
		// These override the OpenStack-oriented base values so that
		// `cluster init --type kind` produces a config that works out of the box.
		cfg.OpenCenter.Cluster.Kubernetes.Version = kindDefaultKubernetesVersion
		cfg.OpenCenter.Cluster.Kubernetes.APIPort = kindDefaultAPIPort
		cfg.OpenCenter.Cluster.Kubernetes.SubnetPods = kindDefaultPodSubnet
		cfg.OpenCenter.Cluster.Kubernetes.SubnetServices = kindDefaultServiceSubnet
		cfg.OpenCenter.Infrastructure.Compute.MasterCount = kindDefaultControlPlaneCount
		cfg.OpenCenter.Infrastructure.Compute.WorkerCount = kindDefaultWorkerCount

		// Kind defaults to token-based HTTPS auth against local Gitea, not SSH.
		// However, external Git providers (e.g. github) are supported on Kind:
		// if a token provider has already been explicitly configured, preserve
		// it instead of forcing gitea. Only fall back to gitea when unset.
		cfg.OpenCenter.GitOps.Auth.SSH = nil
		if cfg.OpenCenter.GitOps.Auth.Token == nil ||
			strings.TrimSpace(cfg.OpenCenter.GitOps.Auth.Token.Provider) == "" {
			cfg.OpenCenter.GitOps.Auth.Token = &GitOpsTokenAuth{
				Provider: "gitea",
			}
		}
		cfg.OpenCenter.GitOps.BaseRepo.Release = ""

		// The upstream gitops-base repo is public; use HTTPS so no deploy key
		// or opencenter-base secret is needed inside the Kind cluster.
		cfg.OpenCenter.GitOps.BaseRepo.URL = "https://github.com/opencenter-cloud/openCenter-gitops-base.git"

		// Kind-specific service defaults: enable OLM and postgres-operator
		// which are required dependencies for keycloak.
		if svc, ok := cfg.OpenCenter.Services["olm"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = true
			}
		}
		if svc, ok := cfg.OpenCenter.Services["postgres-operator"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = true
			}
		}
		// Disable OpenStack-specific services for Kind provider
		if svc, ok := cfg.OpenCenter.Services["openstack-ccm"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["openstack-csi"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["velero"]; ok {
			if veleroSvc, ok := svc.(*services.VeleroConfig); ok {
				veleroSvc.Enabled = false
			}
		}
	case "baremetal":
		cfg.OpenCenter.Infrastructure.Bastion.Enabled = false
		// Disable OpenStack-specific services for baremetal provider
		if svc, ok := cfg.OpenCenter.Services["openstack-ccm"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["openstack-csi"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["velero"]; ok {
			if veleroSvc, ok := svc.(*services.VeleroConfig); ok {
				veleroSvc.Enabled = false
			}
		}
	case "magnum":
		// Magnum owns cluster infrastructure through its cluster template, so
		// OpenStack infrastructure services that require cloud.openstack are
		// disabled unless explicitly enabled by the user.
		if svc, ok := cfg.OpenCenter.Services["openstack-ccm"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["openstack-csi"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["velero"]; ok {
			if veleroSvc, ok := svc.(*services.VeleroConfig); ok {
				veleroSvc.Enabled = false
			}
		}
	case "vmware":
		cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.VSphereCsi = &VSphereCsiConfig{
			Enabled: true,
			Version: "3.3.0",
		}
		// Disable OpenStack-specific services for VMware provider
		if svc, ok := cfg.OpenCenter.Services["openstack-ccm"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["openstack-csi"]; ok {
			if defaultSvc, ok := svc.(*services.DefaultServiceConfig); ok {
				defaultSvc.Enabled = false
			}
		}
		if svc, ok := cfg.OpenCenter.Services["velero"]; ok {
			if veleroSvc, ok := svc.(*services.VeleroConfig); ok {
				veleroSvc.Enabled = false
			}
		}
	case "openstack":
		cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.CinderCsi = &CinderCsiConfig{
			Enabled: true,
			Version: "1.30.0",
		}
	}
}

func applyGitOpsAuthDefaults(cfg *Config, authMethod, sshKeyPath string) {
	resolvedMethod := normalizeGitopsAuthMethod(authMethod)
	cfg.OpenCenter.GitOps.ResolvedAuthMethod = resolvedMethod

	switch resolvedMethod {
	case "ssh":
		cfg.OpenCenter.GitOps.BaseRepo.URL = DefaultGitBaseRepoURLSSH
		cfg.OpenCenter.GitOps.Repository.URL = defaultGitURLPlaceholder
		cfg.OpenCenter.GitOps.Auth.SSH = &GitOpsSSHAuth{
			PrivateKey: sshKeyPath,
			PublicKey:  sshKeyPath + ".pub",
		}
		cfg.OpenCenter.GitOps.Auth.Token = nil
	default:
		cfg.OpenCenter.GitOps.BaseRepo.URL = DefaultGitBaseRepoURLHTTPS
		cfg.OpenCenter.GitOps.Repository.URL = defaultHTTPSGitURLPlaceholder
		cfg.OpenCenter.GitOps.Auth.SSH = nil
		// Preserve a provider already chosen by provider-behavior defaults
		// (e.g. Kind defaults to gitea). Only fall back to github when no token
		// provider has been set yet, so token auth on other providers keeps its
		// github default without clobbering an intentional per-provider choice.
		if cfg.OpenCenter.GitOps.Auth.Token == nil ||
			strings.TrimSpace(cfg.OpenCenter.GitOps.Auth.Token.Provider) == "" {
			cfg.OpenCenter.GitOps.Auth.Token = &GitOpsTokenAuth{
				Provider: "github",
				Token:    PlaceholderSecret,
			}
		}
	}
}

func normalizeGitopsAuthMethod(authMethod string) string {
	switch strings.ToLower(strings.TrimSpace(authMethod)) {
	case "ssh":
		return "ssh"
	case "token", "":
		return "token"
	default:
		return defaultGitopsAuthMethod
	}
}

// NewDefaultServiceConfig returns the public desired-state defaults for a built-in
// service. Renderer-owned source and image metadata is intentionally left empty.
// The boolean is false for an unknown service, which callers may materialize as a
// generic custom service configuration.
func NewDefaultServiceConfig(serviceName, clusterFQDN string) (any, bool) {
	switch serviceName {
	case "calico":
		return &services.CalicoConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "calico-system"}, KubeAPIServer: ""}, true
	case "cert-manager":
		return &services.CertManagerConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "cert-manager"}}, true
	case "etcd-backup":
		return &services.EtcdBackupConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "kube-system"}}, true
	case "external-snapshotter":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "external-snapshotter"}}, true
	case "fluxcd":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "flux-system"}}, true
	case "gateway":
		return &services.GatewayConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "gateway"}}, true
	case "gateway-api":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "envoy-gateway-system"}}, true
	case "headlamp":
		return &services.HeadlampConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "headlamp"}, Hostname: fmt.Sprintf("dashboard.%s", clusterFQDN)}, true
	case "keycloak":
		return &services.KeycloakConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "keycloak"}, Hostname: fmt.Sprintf("auth.%s", clusterFQDN), StartOptimized: false, ResourceRequestsCPU: "500m", ResourceLimitsCPU: "2", Instances: 3}, true
	case "postgres-operator":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "postgres-operator"}}, true
	case "rbac-manager":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "rbac-system"}}, true
	case "sources":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "flux-system"}}, true
	case "kube-prometheus-stack":
		return &services.PrometheusStackConfig{
			BaseConfig:  services.BaseConfig{Enabled: true, Namespace: services.DefaultPrometheusStackNamespace},
			ReleaseName: services.DefaultPrometheusStackReleaseName,
		}, true
	case "kyverno":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "kyverno"}}, true
	case "loki":
		return &services.LokiConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "observability"}}, true
	case "openstack-ccm":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "openstack-ccm"}}, true
	case "openstack-csi":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "openstack-csi"}}, true
	case "tempo":
		return &services.TempoConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "observability"}}, true
	case "velero":
		return &services.VeleroConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "velero"}}, true
	case "harbor":
		return &services.HarborConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "harbor"}, StorageType: "s3", RegistryVolumeSize: 100, JobserviceVolumeSize: 10, DatabaseVolumeSize: 10, RedisVolumeSize: 10, TrivyVolumeSize: 10}, true
	case "metallb":
		return &services.MetalLBConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "metallb-system"}}, true
	case "olm":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: true, Namespace: "olm"}}, true
	case "kafka-cluster":
		// NOTE: the namespace field is not honored for kafka-cluster — its
		// kustomization and flux templates hardcode the kafka-system namespace.
		// The default is set to match that real deployment location.
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "kafka-system"}}, true
	case "vsphere-csi":
		return &services.VSphereCSIConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "vmware-system-csi"}}, true
	case "weave-gitops":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "flux-system"}}, true
	case "longhorn":
		return &services.LonghornConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "longhorn-system"}, Hostname: fmt.Sprintf("longhorn.%s", clusterFQDN)}, true
	case "mimir":
		return &services.MimirConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "observability"}}, true
	case "opentelemetry-kube-stack":
		return &services.OpenTelemetryConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "observability"}}, true
	case "sealed-secrets":
		return &services.DefaultServiceConfig{BaseConfig: services.BaseConfig{Enabled: false, Namespace: "sealed-secrets"}}, true
	default:
		return nil, false
	}
}

func defaultServiceMap(clusterFQDN string) ServiceMap {
	serviceNames := []string{
		"calico", "cert-manager", "etcd-backup", "external-snapshotter", "fluxcd", "gateway", "gateway-api",
		"headlamp", "keycloak", "postgres-operator", "rbac-manager", "sources", "kube-prometheus-stack", "kyverno",
		"loki", "openstack-ccm", "openstack-csi", "tempo", "velero", "harbor", "metallb", "olm", "kafka-cluster",
		"vsphere-csi", "weave-gitops", "longhorn", "mimir", "opentelemetry-kube-stack", "sealed-secrets",
	}
	result := make(ServiceMap, len(serviceNames))
	for _, serviceName := range serviceNames {
		if service, ok := NewDefaultServiceConfig(serviceName, clusterFQDN); ok {
			result[serviceName] = service
		}
	}
	return result
}

func storagePluginDefaults(provider string) StoragePluginConfig {
	switch canonicalInfrastructureProvider(provider) {
	case "openstack":
		return StoragePluginConfig{
			CinderCsi: &CinderCsiConfig{Enabled: true, Version: "1.30.0"},
		}
	case "vmware":
		return StoragePluginConfig{
			VSphereCsi: &VSphereCsiConfig{Enabled: true, Version: "3.3.0"},
		}
	default:
		return StoragePluginConfig{}
	}
}

func loadCLIDefaults() cliDefaults {
	defaults := cliDefaults{
		Organization:     defaultOrganization,
		Provider:         defaultProvider,
		Region:           defaultRegion,
		Environment:      defaultEnvironment,
		GitopsAuthMethod: defaultGitopsAuthMethod,
	}

	configPath, err := defaultCLIConfigPath()
	if err != nil {
		return defaults
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return defaults
	}

	var cfg cliConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return defaults
	}

	if strings.TrimSpace(cfg.ClusterDefaults.Organization) != "" {
		defaults.Organization = cfg.ClusterDefaults.Organization
	}
	if strings.TrimSpace(cfg.ClusterDefaults.Provider) != "" {
		defaults.Provider = cfg.ClusterDefaults.Provider
	}
	if strings.TrimSpace(cfg.ClusterDefaults.Region) != "" {
		defaults.Region = cfg.ClusterDefaults.Region
	}
	if strings.TrimSpace(cfg.ClusterDefaults.Environment) != "" {
		defaults.Environment = cfg.ClusterDefaults.Environment
	}
	if strings.TrimSpace(cfg.ClusterDefaults.GitopsAuthMethod) != "" {
		defaults.GitopsAuthMethod = normalizeGitopsAuthMethod(cfg.ClusterDefaults.GitopsAuthMethod)
	}
	if len(cfg.ClusterDefaults.SSHAuthorizedKeys) > 0 {
		defaults.SSHAuthorizedKeys = cfg.ClusterDefaults.SSHAuthorizedKeys
	}
	if strings.TrimSpace(cfg.ClusterDefaults.BaseDomain) != "" {
		defaults.BaseDomain = cfg.ClusterDefaults.BaseDomain
	}
	if strings.TrimSpace(cfg.ClusterDefaults.AdminEmail) != "" {
		defaults.AdminEmail = cfg.ClusterDefaults.AdminEmail
	}
	if strings.TrimSpace(cfg.ClusterDefaults.KubernetesVersion) != "" {
		defaults.KubernetesVersion = cfg.ClusterDefaults.KubernetesVersion
	}
	if strings.TrimSpace(cfg.ClusterDefaults.CNI) != "" {
		defaults.CNI = cfg.ClusterDefaults.CNI
	}
	if strings.TrimSpace(cfg.ClusterDefaults.SSHUser) != "" {
		defaults.SSHUser = cfg.ClusterDefaults.SSHUser
	}

	return defaults
}

func defaultCLIConfigPath() (string, error) {
	configDir := os.Getenv("OPENCENTER_CONFIG_DIR")
	if configDir == "" {
		switch runtime.GOOS {
		case "windows":
			base := os.Getenv("APPDATA")
			if base == "" {
				base = os.Getenv("LOCALAPPDATA")
			}
			if base == "" {
				base = os.Getenv("USERPROFILE")
			}
			configDir = filepath.Join(base, "opencenter")
		default:
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			configDir = filepath.Join(home, ".config", "opencenter")
		}
	}

	return filepath.Join(configDir, "config.yaml"), nil
}

func lookupProviderDefaults(provider, region string) (registrydefaults.ProviderDefaults, error) {
	registry := registrydefaults.GetGlobalRegistry()
	return registry.GetDefaults(canonicalInfrastructureProvider(provider), region)
}

func defaultDNSServers(provider, region string) []string {
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err == nil {
		if values := providerDefaults.GetDNSNameservers(); len(values) > 0 {
			return append([]string(nil), values...)
		}
	}
	return []string{"8.8.8.8", "8.8.4.4"}
}

func defaultNTPServers(provider, region string) []string {
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err == nil {
		if values := providerDefaults.GetNTPServers(); len(values) > 0 {
			return append([]string(nil), values...)
		}
	}
	return []string{
		fmt.Sprintf("time.%s.example.com", strings.ToLower(region)),
		fmt.Sprintf("time2.%s.example.com", strings.ToLower(region)),
	}
}

// DefaultNTPServers returns the NTP servers the provider registry prescribes
// for a region. Exported for the OpenStack provider binding: `cluster init`
// bakes region-specific NTP hosts (time.<region>.rackspace.com) long before any
// cloud is chosen, so binding the cluster to a profile in another region has to
// repoint them. Nodes time-sync against these hosts, and a cross-region host is
// resolvable but wrong - clock skew surfaces later as Kerberos/TLS failures that
// point nowhere near the config.
func DefaultNTPServers(provider, region string) []string {
	return defaultNTPServers(provider, region)
}

// DefaultFlavorsForRegion returns the bastion/control-plane/worker flavors the
// provider registry prescribes for a region, keyed by role. Roles the provider
// has no default for are omitted. Exported for the OpenStack provider binding
// for the same reason as DefaultNTPServers.
func DefaultFlavorsForRegion(provider, region string) map[string]string {
	flavors := map[string]string{}
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err != nil {
		return flavors
	}
	defaults := providerDefaults.GetDefaultFlavors()
	for role, value := range map[string]string{
		"bastion":        defaults.Bastion,
		"master":         defaults.Master,
		"worker":         defaults.Worker,
		"worker-windows": defaults.WorkerWindows,
	} {
		if value = strings.TrimSpace(value); value != "" {
			flavors[role] = value
		}
	}
	return flavors
}

func defaultStorageClass(provider, region string) string {
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err == nil {
		if value := strings.TrimSpace(providerDefaults.GetDefaultStorageClass()); value != "" {
			return value
		}
	}

	switch canonicalInfrastructureProvider(provider) {
	case "openstack":
		return "csi-cinder-sc-delete"
	case "vmware":
		return "vsphere-csi"
	default:
		return defaultDefaultStorageClass
	}
}

func defaultFlavorForProvider(provider, region, role string) string {
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err == nil {
		flavors := providerDefaults.GetDefaultFlavors()
		switch role {
		case "bastion":
			if flavors.Bastion != "" {
				return flavors.Bastion
			}
		case "master":
			if flavors.Master != "" {
				return flavors.Master
			}
		case "worker":
			if flavors.Worker != "" {
				return flavors.Worker
			}
		case "worker-windows":
			if flavors.WorkerWindows != "" {
				return flavors.WorkerWindows
			}
		}
	}

	switch canonicalInfrastructureProvider(provider) {
	case "vmware":
		switch role {
		case "bastion":
			return "vmware-bastion"
		case "master":
			return "vmware-master"
		case "worker":
			return "vmware-worker"
		case "worker-windows":
			return "vmware-worker-windows"
		}
	case "baremetal":
		switch role {
		case "bastion":
			return ""
		case "master":
			return "baremetal-master"
		case "worker":
			return "baremetal-worker"
		case "worker-windows":
			return "baremetal-worker-windows"
		}
	case "kind":
		return ""
	}

	return ""
}

func defaultStorageType(provider string) string {
	switch canonicalInfrastructureProvider(provider) {
	case "openstack":
		return "HA-Standard"
	case "vmware":
		return "vsphere-default"
	case "kind":
		return "local-path"
	default:
		return defaultWorkerVolumeType
	}
}

func defaultImageForProvider(provider, region string) string {
	providerDefaults, err := lookupProviderDefaults(provider, region)
	if err == nil {
		if value := strings.TrimSpace(providerDefaults.GetImageID("24")); value != "" {
			return value
		}
	}
	return defaultOpenStackImageID
}

func defaultAuthorizedKeys(defaults cliDefaults) []string {
	if len(defaults.SSHAuthorizedKeys) > 0 {
		return append([]string(nil), defaults.SSHAuthorizedKeys...)
	}
	return []string{defaultSSHKeyPlaceholder}
}

func randomSecret(length int) (string, error) {
	if length < 16 {
		length = 16
	}

	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	randomBytes := make([]byte, length)
	if _, err := cryptorand.Read(randomBytes); err != nil {
		return "", err
	}

	out := make([]byte, length)
	for i, b := range randomBytes {
		out[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(out), nil
}

func currentUser() string {
	if user := strings.TrimSpace(os.Getenv("USER")); user != "" {
		return user
	}
	if user := strings.TrimSpace(os.Getenv("USERNAME")); user != "" {
		return user
	}
	return "unknown"
}
