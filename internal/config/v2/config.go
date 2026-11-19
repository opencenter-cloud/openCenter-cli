// Copyright 2025 Victor Palma <victor.palma@rackspace.com>
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package v2

import overlaycfg "github.com/opencenter-cloud/opencenter-cli/internal/config/overlay"

// Config represents the root v2 configuration structure.
// Requirements: 1.1, 1.3, 1.4, 1.5, 1.6, 1.7
type Config struct {
	SchemaVersion string           `yaml:"schema_version" json:"schema_version" validate:"required,eq=2.0"`
	Metadata      ConfigMetadata   `yaml:"metadata,omitempty" json:"metadata,omitempty"`
	OpenCenter    OpenCenterConfig `yaml:"opencenter" json:"opencenter" validate:"required"`
	Deployment    DeploymentConfig `yaml:"deployment,omitempty" json:"deployment,omitempty"`
	OpenTofu      OpenTofuConfig   `yaml:"opentofu,omitempty" json:"opentofu,omitempty" validate:"required"`
	Secrets       SecretsConfig    `yaml:"secrets" json:"secrets" validate:"required"`

	// RepairedHostnameFields lists the hostname field paths loader stage 4c
	// rewrote during this load. It is runtime reporting state, never config:
	// it carries no yaml tag so MarshalPublicConfig cannot persist it, and it
	// is what lets `cluster generate`/`cluster status` tell the operator that
	// TLS DNS names moved on their own.
	RepairedHostnameFields []string `yaml:"-" json:"-"`
}

// ConfigMetadata holds system-managed metadata about the configuration.
type ConfigMetadata struct {
	CreatedAt   string            `yaml:"created_at,omitempty" json:"created_at,omitempty"`
	UpdatedAt   string            `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`
	CreatedBy   string            `yaml:"created_by,omitempty" json:"created_by,omitempty"`
	Version     string            `yaml:"version,omitempty" json:"version,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty" json:"annotations,omitempty"`
	// GenerationID identifies this particular creation of the cluster. It is
	// minted by 'cluster init' and never rewritten by load, save, edit, or
	// generate, so it survives every operation short of a fresh init. A
	// destroy/recreate cycle mints a new one. Bootstrap resume state is stored
	// under it, which makes it structurally impossible for a new generation to
	// read the previous generation's step statuses: the old file is not at the
	// path the new generation looks at. Name-keyed state could not tell two
	// generations of the same cluster apart, and resumed a wiped cluster into
	// "already completed" steps whose artifacts were gone.
	GenerationID string `yaml:"generation_id,omitempty" json:"generation_id,omitempty"`
}

// OpenCenterConfig represents the main opencenter configuration with five domains.
// Requirements: 1.1, 1.3, 1.4, 1.5, 1.6, 1.7
type OpenCenterConfig struct {
	Meta            MetaConfig           `yaml:"meta" json:"meta" validate:"required"`
	Cluster         ClusterConfig        `yaml:"cluster" json:"cluster" validate:"required"`
	Infrastructure  InfrastructureConfig `yaml:"infrastructure" json:"infrastructure" validate:"required"`
	Secrets         OpenCenterSecrets    `yaml:"secrets,omitempty" json:"secrets,omitempty"`
	Identity        IdentityConfig       `yaml:"identity,omitempty" json:"identity,omitempty"`
	Services        ServiceMap           `yaml:"services,omitempty" json:"services,omitempty"`
	ManagedServices ServiceMap           `yaml:"managed_services,omitempty" json:"managed_services,omitempty"`
	LegacyManaged   ServiceMap           `yaml:"managed-service,omitempty" json:"managed-service,omitempty"`
	LegacyTalos     map[string]any       `yaml:"talos,omitempty" json:"-"`
	GitOps          GitOpsConfig         `yaml:"gitops,omitempty" json:"gitops,omitempty" validate:"required"`
}

// MetaConfig contains cluster identity and organizational context.
// Requirements: 1.3
type MetaConfig struct {
	Name         string `yaml:"name" json:"name" validate:"required,dns1123"`
	Organization string `yaml:"organization" json:"organization" validate:"required"`
	Env          string `yaml:"env" json:"env" validate:"required,oneof=dev staging production"`
	Region       string `yaml:"region" json:"region" validate:"required"`
	Stage        string `yaml:"stage,omitempty" json:"stage,omitempty"`
	Status       string `yaml:"status,omitempty" json:"status,omitempty"`
	Locked       bool   `yaml:"locked,omitempty" json:"locked,omitempty"`
	LockReason   string `yaml:"lock_reason,omitempty" json:"lock_reason,omitempty"`
}

// OpenTofuConfig represents OpenTofu/Terraform backend configuration.
// Requirements: 20.1
type OpenTofuConfig struct {
	Enabled bool          `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Path    string        `yaml:"path,omitempty" json:"path,omitempty"`
	Backend BackendConfig `yaml:"backend,omitempty" json:"backend,omitempty" validate:"required"`
}

// BackendConfig represents OpenTofu backend configuration.
// Requirements: 20.1, 20.2, 20.3, 20.4
type BackendConfig struct {
	Type   string              `yaml:"type" json:"type" validate:"required,oneof=s3 local remote"`
	Local  *LocalBackendConfig `yaml:"local,omitempty" json:"local,omitempty"`
	S3     *S3BackendConfig    `yaml:"s3,omitempty" json:"s3,omitempty"`
	Config map[string]any      `yaml:"config,omitempty" json:"config,omitempty"`
}

// LocalBackendConfig represents local backend configuration.
// Requirements: 20.2
type LocalBackendConfig struct {
	Path string `yaml:"path" json:"path" validate:"required"`
}

// S3BackendConfig represents S3 backend configuration.
// Requirements: 20.3
type S3BackendConfig struct {
	Bucket string `yaml:"bucket" json:"bucket" validate:"required"`
	Key    string `yaml:"key" json:"key" validate:"required"`
	Region string `yaml:"region" json:"region" validate:"required"`
}

// SecretsConfig represents secrets configuration.
// Requirements: 18.1, 18.2, 18.3
type SecretsConfig struct {
	SopsAgeKeyFile string             `yaml:"sops_age_key_file,omitempty" json:"sops_age_key_file,omitempty"`
	SSHKey         SSHKeyConfig       `yaml:"ssh_key,omitempty" json:"ssh_key,omitempty"`
	Global         GlobalSecrets      `yaml:"global,omitempty" json:"global,omitempty"`
	CertManager    CertManagerSecrets `yaml:"cert_manager,omitempty" json:"cert_manager,omitempty"`
	Loki           LokiSecrets        `yaml:"loki,omitempty" json:"loki,omitempty"`
	Mimir          MimirSecrets       `yaml:"mimir,omitempty" json:"mimir,omitempty"`
	Keycloak       KeycloakSecrets    `yaml:"keycloak,omitempty" json:"keycloak,omitempty"`
	Headlamp       HeadlampSecrets    `yaml:"headlamp,omitempty" json:"headlamp,omitempty"`
	WeaveGitOps    WeaveGitOpsSecrets `yaml:"weave_gitops,omitempty" json:"weave_gitops,omitempty"`
	Grafana        GrafanaSecrets     `yaml:"grafana,omitempty" json:"grafana,omitempty"`
	Harbor         HarborSecrets      `yaml:"harbor,omitempty" json:"harbor,omitempty"`
	Tempo          TempoSecrets       `yaml:"tempo,omitempty" json:"tempo,omitempty"`
	EtcdBackup     EtcdBackupSecrets  `yaml:"etcd_backup,omitempty" json:"etcd_backup,omitempty"`
	Velero         VeleroSecrets      `yaml:"velero,omitempty" json:"velero,omitempty"`
	AlertProxy     AlertProxySecrets  `yaml:"alert_proxy,omitempty" json:"alert_proxy,omitempty"`
	VSphereCsi     VSphereCsiSecrets  `yaml:"vsphere_csi,omitempty" json:"vsphere_csi,omitempty"`
	ServiceSecrets map[string]any     `yaml:"service_secrets,omitempty" json:"service_secrets,omitempty"`
	SOPSConfig     SOPSConfig         `yaml:"sops,omitempty" json:"sops,omitempty"`
	OverlayUnits   overlaycfg.Secrets `yaml:"overlay_units,omitempty" json:"overlay_units,omitempty"`
}

// GlobalSecrets holds infrastructure-wide credentials.
// Requirements: 18.2
type GlobalSecrets struct {
	AWS                AWSGlobalSecrets `yaml:"aws,omitempty" json:"aws,omitempty"`
	AWSAccessKey       string           `yaml:"aws_access_key,omitempty" json:"aws_access_key,omitempty"`
	AWSSecretKey       string           `yaml:"aws_secret_key,omitempty" json:"aws_secret_key,omitempty"`
	OpenStackAuthURL   string           `yaml:"openstack_auth_url,omitempty" json:"openstack_auth_url,omitempty"`
	OpenStackUsername  string           `yaml:"openstack_username,omitempty" json:"openstack_username,omitempty"`
	OpenStackPassword  string           `yaml:"openstack_password,omitempty" json:"openstack_password,omitempty"`
	OpenStackProjectID string           `yaml:"openstack_project_id,omitempty" json:"openstack_project_id,omitempty"`
}

type AWSGlobalSecrets struct {
	Infrastructure AWSScopedSecrets `yaml:"infrastructure,omitempty" json:"infrastructure,omitempty"`
	Application    AWSScopedSecrets `yaml:"application,omitempty" json:"application,omitempty"`
}

type AWSScopedSecrets struct {
	AccessKey       string `yaml:"access_key,omitempty" json:"access_key,omitempty"`
	SecretAccessKey string `yaml:"secret_access_key,omitempty" json:"secret_access_key,omitempty"`
	Region          string `yaml:"region,omitempty" json:"region,omitempty"`
}

type SSHKeyConfig struct {
	Private string `yaml:"private,omitempty" json:"private,omitempty"`
	Public  string `yaml:"public,omitempty" json:"public,omitempty"`
	Cypher  string `yaml:"cypher,omitempty" json:"cypher,omitempty"`
}

type CertManagerSecrets struct {
	// Dynamic multi-credential support: map of named credentials per provider.
	AWS        map[string]CertManagerAWSCredential        `yaml:"aws,omitempty" json:"aws,omitempty"`
	Cloudflare map[string]CertManagerCloudflareCredential `yaml:"cloudflare,omitempty" json:"cloudflare,omitempty"`

	// Deprecated: legacy flat fields kept for migration compatibility.
	AWSAccessKey       string `yaml:"aws_access_key,omitempty" json:"aws_access_key,omitempty"`
	AWSSecretAccessKey string `yaml:"aws_secret_access_key,omitempty" json:"aws_secret_access_key,omitempty"`
	CloudflareAPIToken string `yaml:"cloudflare_api_token,omitempty" json:"cloudflare_api_token,omitempty"`
}

// CertManagerAWSCredential holds a named AWS Route53 credential for cert-manager.
type CertManagerAWSCredential struct {
	Enabled            bool     `yaml:"enabled" json:"enabled" jsonschema:"description=Enable this AWS credential for cert-manager"`
	AWSAccessKey       string   `yaml:"aws_access_key" json:"aws_access_key" jsonschema:"secret=true,description=AWS access key for Route53 DNS validation"`
	AWSSecretAccessKey string   `yaml:"aws_secret_access_key" json:"aws_secret_access_key" jsonschema:"secret=true,description=AWS secret access key for Route53 DNS validation"`
	Region             string   `yaml:"region,omitempty" json:"region,omitempty" jsonschema:"description=AWS region for Route53"`
	DNSZones           []string `yaml:"dns_zones,omitempty" json:"dns_zones,omitempty" jsonschema:"description=DNS zones this credential validates"`
}

// CertManagerCloudflareCredential holds a named Cloudflare credential for cert-manager.
type CertManagerCloudflareCredential struct {
	Enabled  bool     `yaml:"enabled" json:"enabled" jsonschema:"description=Enable this Cloudflare credential for cert-manager"`
	APIToken string   `yaml:"api_token" json:"api_token" jsonschema:"secret=true,description=Cloudflare API token for DNS validation"`
	DNSZones []string `yaml:"dns_zones,omitempty" json:"dns_zones,omitempty" jsonschema:"description=DNS zones this credential validates"`
}

type LokiSecrets struct {
	SwiftPassword                    string `yaml:"swift_password,omitempty" json:"swift_password,omitempty"`
	SwiftApplicationCredentialSecret string `yaml:"swift_application_credential_secret,omitempty" json:"swift_application_credential_secret,omitempty"`
	S3AccessKeyID                    string `yaml:"s3_access_key_id,omitempty" json:"s3_access_key_id,omitempty"`
	S3SecretAccessKey                string `yaml:"s3_secret_access_key,omitempty" json:"s3_secret_access_key,omitempty"`
}

type KeycloakSecrets struct {
	ClientSecret string `yaml:"client_secret,omitempty" json:"client_secret,omitempty" jsonschema:"secret=true,description=Client secret of the opencenter OIDC client"`
	// GrafanaClientSecret is the client secret of the realm's dedicated
	// `grafana-oauth` OIDC client. It is deliberately separate from
	// ClientSecret (the `opencenter` client used by the Kubernetes API,
	// Headlamp and the Envoy Gateway OIDC policies): Keycloak validates a
	// token exchange against the secret of the client that is named in
	// client_id, so reusing ClientSecret makes Grafana's exchange fail with
	// invalid_client.
	GrafanaClientSecret string `yaml:"grafana_client_secret,omitempty" json:"grafana_client_secret,omitempty"`
	// AdminUser and AdminPassword are the master-realm administrator the
	// Keycloak operator bootstraps through the CR's
	// spec.bootstrapAdmin.user.secret. They are materialized as the
	// SOPS-encrypted Secret
	// services/keycloak/20-keycloak/keycloak-admin-credentials.yaml, which that
	// stage's Flux Kustomization decrypts with the sops-age key. The Secret must
	// carry the keys `username` and `password`: the operator resolves those key
	// names itself, so they are a fixed contract, not a free choice.
	//
	// Naming a Secret here also stops the operator from creating its own
	// `<name>-initial-admin` Secret with a random `temp-admin` password.
	//
	// The operator creates the user once and never updates it from the Secret,
	// so changing admin_password later does not rotate the live credential;
	// delete the master-realm user (or its credential) to re-apply.
	AdminUser     string `yaml:"admin_user,omitempty" json:"admin_user,omitempty" jsonschema:"description=Master-realm bootstrap admin username"`
	AdminPassword string `yaml:"admin_password,omitempty" json:"admin_password,omitempty" jsonschema:"secret=true,description=Master-realm bootstrap admin password"`
	// RealmAdminPassword is the password of the realm-level `oc.admin` user that
	// the opencenter realm import creates. Unlike AdminPassword it is not consumed
	// by the CR: the realm import resolves it at import time through
	// spec.placeholders, which the operator turns into an environment variable in
	// the import Job and Keycloak then substitutes into the realm JSON (see
	// secretartifacts.KeycloakRealmAdminSecretFilename). This is NOT the
	// master-realm account; absent a realmRoles grant oc.admin is a platform login
	// whose reach is the /cluster-admins group, not the Admin Console.
	//
	// Two consequences of the import path that are easy to miss:
	//   - The import runs with --override=false and Keycloak applies a credential
	//     only when it creates the user, so changing this value does NOT reset an
	//     existing oc.admin password. The first import wins, and a forced
	//     first-login change is never reverted by a later deploy.
	//   - Keycloak's placeholder substitution leaves ${KEY} verbatim when the
	//     environment variable is absent, so this field and the Secret that feeds
	//     it are gated on the same condition as the credentials block itself: a
	//     literal "${...}" must never reach the realm as a password.
	RealmAdminPassword string `yaml:"realm_admin_password,omitempty" json:"realm_admin_password,omitempty" jsonschema:"secret=true,description=Password of the opencenter realm oc.admin user"`
}

type HeadlampSecrets struct {
	OIDCClientSecret string `yaml:"oidc_client_secret,omitempty" json:"oidc_client_secret,omitempty"`
}

type WeaveGitOpsSecrets struct {
	Password     string `yaml:"password,omitempty" json:"password,omitempty"`
	PasswordHash string `yaml:"password_hash,omitempty" json:"password_hash,omitempty"`
}

type GrafanaSecrets struct {
	AdminUser     string `yaml:"admin_user,omitempty" json:"admin_user,omitempty"`
	AdminPassword string `yaml:"admin_password,omitempty" json:"admin_password,omitempty"`
}

type HarborSecrets struct {
	AdminPassword     string `yaml:"admin_password,omitempty" json:"admin_password,omitempty" jsonschema:"secret=true,description=Harbor administrator password"`
	RegistryPassword  string `yaml:"registry_password,omitempty" json:"registry_password,omitempty" jsonschema:"secret=true,description=Harbor registry password"`
	DatabasePassword  string `yaml:"database_password,omitempty" json:"database_password,omitempty" jsonschema:"secret=true,description=Harbor database password"`
	S3AccessKeyID     string `yaml:"s3_access_key_id,omitempty" json:"s3_access_key_id,omitempty" jsonschema:"secret=true,description=OpenStack EC2 access key for Harbor Swift S3 API"`
	S3SecretAccessKey string `yaml:"s3_secret_access_key,omitempty" json:"s3_secret_access_key,omitempty" jsonschema:"secret=true,description=OpenStack EC2 secret access key for Harbor Swift S3 API"`
}

type MimirSecrets struct {
	SwiftApplicationCredentialSecret string `yaml:"swift_application_credential_secret,omitempty" json:"swift_application_credential_secret,omitempty" jsonschema:"secret=true,description=Swift application credential secret for Mimir blocks storage"`
	S3AccessKeyID                    string `yaml:"s3_access_key_id,omitempty" json:"s3_access_key_id,omitempty" jsonschema:"secret=true,description=S3 access key ID for Mimir blocks storage"`
	S3SecretAccessKey                string `yaml:"s3_secret_access_key,omitempty" json:"s3_secret_access_key,omitempty" jsonschema:"secret=true,description=S3 secret access key for Mimir blocks storage"`
}

// GetMimirS3Credentials resolves Mimir S3 credentials, falling back to the
// cluster's application credentials for compatibility with other S3 services.
func (c Config) GetMimirS3Credentials() (accessKey, secretKey string) {
	if c.Secrets.Mimir.S3AccessKeyID != "" && c.Secrets.Mimir.S3SecretAccessKey != "" {
		return c.Secrets.Mimir.S3AccessKeyID, c.Secrets.Mimir.S3SecretAccessKey
	}
	return c.GetAWSApplicationCredentials()
}

// GetMimirS3AccessKey returns the Mimir S3 access key for renderers.
func (c Config) GetMimirS3AccessKey() string {
	accessKey, _ := c.GetMimirS3Credentials()
	return accessKey
}

// GetMimirS3SecretKey returns the Mimir S3 secret key for renderers.
func (c Config) GetMimirS3SecretKey() string {
	_, secretKey := c.GetMimirS3Credentials()
	return secretKey
}

type TempoSecrets struct {
	AccessKey                        string `yaml:"access_key,omitempty" json:"access_key,omitempty"`
	SecretKey                        string `yaml:"secret_key,omitempty" json:"secret_key,omitempty"`
	SwiftApplicationCredentialSecret string `yaml:"swift_application_credential_secret,omitempty" json:"swift_application_credential_secret,omitempty"`
}

type EtcdBackupSecrets struct {
	AccessKeyID     string `yaml:"access_key_id,omitempty" json:"access_key_id,omitempty"`
	SecretAccessKey string `yaml:"secret_access_key,omitempty" json:"secret_access_key,omitempty"`
}

type VeleroSecrets struct {
	AccessKeyID     string `yaml:"access_key_id,omitempty" json:"access_key_id,omitempty"`
	SecretAccessKey string `yaml:"secret_access_key,omitempty" json:"secret_access_key,omitempty"`
}

type AlertProxySecrets struct {
	CoreDeviceId        string `yaml:"core_device_id,omitempty" json:"core_device_id,omitempty"`
	AccountServiceToken string `yaml:"account_service_token,omitempty" json:"account_service_token,omitempty"`
	CoreAccountNumber   string `yaml:"core_account_number,omitempty" json:"core_account_number,omitempty"`
}

type VSphereCsiSecrets struct {
	VCenterHost  string `yaml:"vcenter_host,omitempty" json:"vcenter_host,omitempty"`
	Username     string `yaml:"username,omitempty" json:"username,omitempty"`
	Password     string `yaml:"password,omitempty" json:"password,omitempty"`
	Datacenters  string `yaml:"datacenters,omitempty" json:"datacenters,omitempty"`
	InsecureFlag string `yaml:"insecure_flag,omitempty" json:"insecure_flag,omitempty"`
	Port         string `yaml:"port,omitempty" json:"port,omitempty"`
	Datastoreurl string `yaml:"datastoreurl,omitempty" json:"datastoreurl,omitempty"`
}

// DefaultSOPSEncryptedRegex is the selective regex used to encrypt
// credential-bearing fields in SOPS-managed service override-values files.
//
// SOPS matches this against each mapping key name, and the match is anchored
// (^...$), so every sensitive spelling has to be enumerated: a bare `secret`
// does NOT match `secretAccessKey`, `secret_key`, or the one-word `secretkey`.
// The list is derived from the leaf keys actually rendered into the files this
// regex is applied to (see sops.serviceOverrideValuesFilesToEncrypt):
// Kubernetes Secret containers (data/stringData), the generic credential
// blocks (credentials, password, secret, token), and the camel/snake/one-word
// AWS, OpenStack, Swift and Harbor key pairs. TestDefaultSOPSEncryptedRegex-
// MatchesCredentialKeys enumerates them so a new spelling that reaches an
// override-values file must be added here or it ships in plaintext.
//
// Deliberately absent: bare `key`, `cert`, `ca`, `crt`, `tls`. They matched
// benign configuration keys (`ca_bundle`, `keys`, `kubeconfig`) without ever
// being the only carrier of a credential, and encrypting a non-secret key
// makes the file unreadable to tools that only need the plain value. Also
// absent: `datastoreurl` — a vCenter endpoint, not a credential.
const DefaultSOPSEncryptedRegex = `^(data|stringData|credentials|password|passwordHash|htpasswdString|secret|token|clientSecret|client_secret|accessKeyId|access_key_id|access_key|accesskey|secretAccessKey|secret_access_key|secret_key|secretkey|application_credential_secret|application-credential-secret|tls\.crt|tls\.key)$`

// SOPSConfig represents SOPS encryption configuration.
// Requirements: 18.5, 18.6
type SOPSConfig struct {
	Enabled        bool   `yaml:"enabled" json:"enabled"`
	AgeKeyFile     string `yaml:"age_key_file,omitempty" json:"age_key_file,omitempty" validate:"required_if=Enabled true"`
	EncryptedRegex string `yaml:"encrypted_regex,omitempty" json:"encrypted_regex,omitempty"`
}

type OpenCenterSecrets struct {
	Backend  string         `yaml:"backend,omitempty" json:"backend,omitempty"`
	Barbican BarbicanConfig `yaml:"barbican,omitempty" json:"barbican,omitempty"`
}

const (
	OIDCSourceInternal = "internal"
	OIDCSourceExternal = "external"

	OIDCProviderKeycloak = "keycloak"
	OIDCProviderEntra    = "entra"
	OIDCProviderGeneric  = "generic"
)

type IdentityConfig struct {
	OIDC IdentityOIDCConfig `yaml:"oidc,omitempty" json:"oidc,omitempty"`
}

type IdentityOIDCConfig struct {
	Enabled  bool   `yaml:"enabled" json:"enabled"`
	Source   string `yaml:"source,omitempty" json:"source,omitempty" validate:"omitempty,oneof=internal external"`
	Provider string `yaml:"provider,omitempty" json:"provider,omitempty" validate:"omitempty,oneof=keycloak entra generic"`
}

type BarbicanConfig struct {
	AuthURL           string `yaml:"auth_url,omitempty" json:"auth_url,omitempty"`
	ProjectID         string `yaml:"project_id,omitempty" json:"project_id,omitempty"`
	Region            string `yaml:"region,omitempty" json:"region,omitempty"`
	UserDomainName    string `yaml:"user_domain_name,omitempty" json:"user_domain_name,omitempty"`
	ProjectDomainName string `yaml:"project_domain_name,omitempty" json:"project_domain_name,omitempty"`
	CACert            string `yaml:"ca_cert,omitempty" json:"ca_cert,omitempty"`
}

// GitOpsConfig represents GitOps repository and FluxCD configuration.
// Requirements: 19.1
type GitOpsConfig struct {
	// Repository holds cluster-specific GitOps repository settings.
	Repository GitOpsRepository `yaml:"repository" json:"repository" validate:"required"`

	// BaseRepo holds upstream template repository settings.
	BaseRepo GitOpsBaseRepo `yaml:"base_repo,omitempty" json:"base_repo,omitempty"`

	// Auth holds authentication configuration (SSH or Token).
	Auth GitOpsAuth `yaml:"auth,omitempty" json:"auth,omitempty"`

	// ResolvedAuthMethod carries the run-only source-rendering selection. It is
	// deliberately excluded from persisted cluster configuration.
	ResolvedAuthMethod string `yaml:"-" json:"-"`

	// Flux holds FluxCD reconciliation settings.
	Flux GitOpsFluxConfig `yaml:"flux,omitempty" json:"flux,omitempty"`

	// OverlayUnits holds service overlay customization.
	OverlayUnits overlaycfg.UnitsConfig `yaml:"overlay_units,omitempty" json:"overlay_units,omitempty"`
}

// GitOpsRepository holds cluster-specific repository settings.
type GitOpsRepository struct {
	// URL is the remote repository URL (SSH or HTTPS).
	URL string `yaml:"url" json:"url" validate:"required,url"`

	// Branch is the target branch (default: main).
	Branch string `yaml:"branch,omitempty" json:"branch,omitempty"`

	// Path is the directory within the repo for this cluster's manifests.
	Path string `yaml:"path,omitempty" json:"path,omitempty"`

	// LocalDir is the local checkout directory.
	LocalDir string `yaml:"local_dir,omitempty" json:"local_dir,omitempty"`

	// SecretName is the K8s secret name for repository access.
	SecretName string `yaml:"secret_name,omitempty" json:"secret_name,omitempty"`
}

// GitOpsBaseRepo holds upstream template repository settings.
type GitOpsBaseRepo struct {
	// URL is the base GitOps templates repository.
	URL string `yaml:"url,omitempty" json:"url,omitempty" validate:"omitempty,url"`

	// Release is the version tag to use (e.g., v0.1.0).
	Release string `yaml:"release,omitempty" json:"release,omitempty"`

	// Branch is the branch to track (alternative to Release).
	Branch string `yaml:"branch,omitempty" json:"branch,omitempty"`
}

// GitOpsAuth holds authentication configuration.
type GitOpsAuth struct {
	// SSH holds SSH key authentication settings.
	SSH *GitOpsSSHAuth `yaml:"ssh,omitempty" json:"ssh,omitempty"`

	// Token holds token-based authentication settings.
	Token *GitOpsTokenAuth `yaml:"token,omitempty" json:"token,omitempty"`
}

// GitOpsSSHAuth holds SSH key authentication settings.
type GitOpsSSHAuth struct {
	// PrivateKey is the path to the SSH private key file.
	PrivateKey string `yaml:"private_key,omitempty" json:"private_key,omitempty"`

	// PublicKey is the path to the SSH public key file.
	PublicKey string `yaml:"public_key,omitempty" json:"public_key,omitempty"`
}

// GitOpsTokenAuth holds token-based authentication settings.
type GitOpsTokenAuth struct {
	// Provider is the Git provider: github, gitlab, gitea.
	Provider string `yaml:"provider" json:"provider" validate:"required,oneof=github gitlab gitea"`

	// Token is an inline access token value.
	Token string `yaml:"token,omitempty" json:"token,omitempty"`

	// TokenFile is the path to the file containing the access token.
	// Required when using token authentication for bootstrap.
	TokenFile string `yaml:"token_file,omitempty" json:"token_file,omitempty"`

	// Owner is the repository owner (username or organization).
	// If empty, extracted from repository URL.
	Owner string `yaml:"owner,omitempty" json:"owner,omitempty"`

	// Organization is the git organization used as the username in
	// authenticated HTTPS URLs (e.g., https://<organization>:<token>@host/path).
	Organization string `yaml:"organization,omitempty" json:"organization,omitempty"`

	// Personal indicates the GitHub repository is owned by a personal account
	// rather than an organization. When true, `flux bootstrap github` is invoked
	// with `--personal`. Defaults to false (organization-owned), which matches
	// the common enterprise case. Only applies to the github provider.
	Personal bool `yaml:"personal,omitempty" json:"personal,omitempty"`
}

type GitOpsFluxConfig struct {
	Interval string `yaml:"interval,omitempty" json:"interval,omitempty"`
	Prune    bool   `yaml:"prune" json:"prune"`
}

// ServiceMap is a polymorphic map of service configurations.
// Requirements: 17.1, 17.2, 17.7
//
// Stability: the overlay unit types referenced by GitOpsConfig.OverlayUnits
// and SecretsConfig.OverlayUnits (defined in internal/config/overlay/types.go)
// are considered stable as of schema_version 2.0. Changes to those types
// require a schema version bump. ServiceMap itself remains map[string]any
// with custom YAML unmarshaling via the service registry; typed service
// configs are resolved at unmarshal time through registered service types.
type ServiceMap map[string]any
