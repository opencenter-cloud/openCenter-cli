package v2

import (
	"strings"
	"testing"

	"github.com/opencenter-cloud/opencenter-cli/internal/config/services"
	"github.com/opencenter-cloud/opencenter-cli/internal/util/passwordpolicy"
)

func TestValidateReadinessOpenStackOfflineRules(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.AuthURL = "http://openstack.example.com/v3"
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.NetworkID = ""
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.NetworkName = ""
	cfg.OpenCenter.Infrastructure.Compute.FlavorWorker = ""
	cfg.OpenCenter.Infrastructure.Compute.AdditionalServerPoolsWorker = []WorkerPoolConfig{
		{Name: "gpu", Count: 1, Flavor: ""},
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.infrastructure.cloud.openstack.auth_url")
	assertNoIssue(t, report, "opencenter.infrastructure.cloud.openstack.network_id")
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.flavor_worker")
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.additional_server_pools_worker[0].flavor")
	if report.Valid {
		t.Fatalf("expected readiness validation to fail, got valid report: %#v", report)
	}
}

func TestValidateReadinessOpenStackAllowsOpenTofuManagedNetwork(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.NetworkID = ""
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.NetworkName = ""

	report := ValidateReadiness(cfg)

	assertNoIssue(t, report, "opencenter.infrastructure.cloud.openstack.network_id")
}

func TestValidateReadinessNetworkPluginAllowsOneEnabledPlugin(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")

	report := ValidateReadiness(cfg)

	assertNoIssue(t, report, "opencenter.cluster.kubernetes.network_plugin")
	assertNoIssue(t, report, "opencenter.cluster.kubernetes.network_plugin.calico.install_method")
	if !report.Valid {
		t.Fatalf("expected readiness validation to pass, got:\n%s", renderIssues(report.Issues))
	}
}

func TestValidateReadinessNetworkPluginRequiresOneEnabledPlugin(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico.Enabled = false

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategorySchema, "opencenter.cluster.kubernetes.network_plugin")
}

func TestValidateReadinessNetworkPluginRejectsMultipleEnabledPlugins(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Cilium = &CiliumConfig{Enabled: true}

	report := ValidateReadiness(cfg)

	issue := assertIssue(t, report, SeverityError, CategorySchema, "opencenter.cluster.kubernetes.network_plugin")
	if !strings.Contains(issue.Message, "calico") || !strings.Contains(issue.Message, "cilium") {
		t.Fatalf("expected multiple-plugin issue to name enabled plugins, got: %q", issue.Message)
	}
}

func TestValidateReadinessOpenStackRejectsKubesprayNetworkPluginInstall(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico.InstallMethod = "kubespray"

	report := ValidateReadiness(cfg)

	issue := assertIssue(t, report, SeverityError, CategorySchema, "opencenter.cluster.kubernetes.network_plugin.calico.install_method")
	if !strings.Contains(issue.Message, "kubespray") || !strings.Contains(issue.Suggestion, "helm") || !strings.Contains(issue.Suggestion, "kustomize-helm") {
		t.Fatalf("expected kubespray migration guidance, got issue: %#v", issue)
	}
}

func TestValidateReadinessOpenStackAcceptsKustomizeHelmNetworkPluginInstall(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico.InstallMethod = "kustomize-helm"

	report := ValidateReadiness(cfg)

	assertNoIssue(t, report, "opencenter.cluster.kubernetes.network_plugin.calico.install_method")
	if !report.Valid {
		t.Fatalf("expected readiness validation to pass, got:\n%s", renderIssues(report.Issues))
	}
}

func TestValidateReadinessOpenStackRejectsUnsupportedNetworkPluginInstall(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.Cluster.Kubernetes.NetworkPlugin.Calico.InstallMethod = "flux"

	report := ValidateReadiness(cfg)

	issue := assertIssue(t, report, SeverityError, CategorySchema, "opencenter.cluster.kubernetes.network_plugin.calico.install_method")
	if !strings.Contains(issue.Message, "flux") || !strings.Contains(issue.Message, "helm") || !strings.Contains(issue.Message, "kustomize-helm") {
		t.Fatalf("expected unsupported install method issue to name accepted values, got: %#v", issue)
	}
}

func TestValidateReadinessGitOpsHTTPSRequiresMatchingTokenProvider(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.GitOps.Repository.URL = "https://github.com/example/cluster.git"
	cfg.OpenCenter.GitOps.Auth.SSH = nil
	cfg.OpenCenter.GitOps.Auth.Token = &GitOpsTokenAuth{
		Provider:  "gitlab",
		TokenFile: "secrets/github-token.txt",
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryGitOps, "opencenter.gitops.auth.token.provider")
}

func TestValidateReadinessGitOpsSSHRequiresKeyPaths(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.OpenCenter.GitOps.Repository.URL = "ssh://git@github.com/example/cluster.git"
	cfg.OpenCenter.GitOps.Auth.Token = nil
	cfg.OpenCenter.GitOps.Auth.SSH = &GitOpsSSHAuth{PrivateKey: "", PublicKey: PlaceholderSecret}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryGitOps, "opencenter.gitops.auth.ssh.private_key")
	assertIssue(t, report, SeverityError, CategoryGitOps, "opencenter.gitops.auth.ssh.public_key")
}

func TestValidateReadinessServiceSecretsOnlyForEnabledServices(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	cfg.Secrets.Keycloak.AdminPassword = ""
	cfg.Secrets.Grafana.AdminPassword = PlaceholderSecret

	if svc, ok := cfg.OpenCenter.Services["weave-gitops"].(*services.DefaultServiceConfig); ok {
		svc.Enabled = true
	}
	cfg.Secrets.WeaveGitOps.Password = ""
	cfg.Secrets.WeaveGitOps.PasswordHash = ""

	if svc, ok := cfg.OpenCenter.Services["kube-prometheus-stack"].(*services.PrometheusStackConfig); ok {
		svc.Enabled = false
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryServices, "secrets.keycloak.admin_password")
	assertIssue(t, report, SeverityError, CategoryServices, "secrets.weave_gitops.password")
	assertNoIssue(t, report, "secrets.grafana.admin_password")
}

func TestValidateReadinessLokiNoneSkipsObjectStorageChecks(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	loki := cfg.OpenCenter.Services["loki"].(*services.LokiConfig)
	loki.StorageType = "none"
	loki.S3Endpoint = "not-an-endpoint"
	loki.BucketName = "must-not-be-required"
	cfg.Secrets.Loki.S3AccessKeyID = ""
	cfg.Secrets.Loki.S3SecretAccessKey = ""

	report := ValidateReadiness(cfg)
	assertNoIssue(t, report, "opencenter.services.loki.s3_endpoint")
	assertNoIssue(t, report, "secrets.loki.s3_access_key_id")
	assertNoIssue(t, report, "secrets.loki.s3_secret_access_key")
}

func TestValidateReadinessMimirUsesBackendSpecificCredentials(t *testing.T) {
	tests := []struct {
		name       string
		storage    string
		wantIssues []string
		noIssues   []string
	}{
		{
			name:       "s3",
			storage:    "s3",
			wantIssues: []string{"opencenter.services.mimir.s3_endpoint", "secrets.mimir.s3_access_key_id", "secrets.mimir.s3_secret_access_key"},
			noIssues:   []string{"secrets.mimir.swift_application_credential_secret"},
		},
		{
			name:       "swift",
			storage:    "swift",
			wantIssues: []string{"secrets.mimir.swift_application_credential_secret"},
			noIssues:   []string{"opencenter.services.mimir.s3_endpoint", "secrets.mimir.s3_access_key_id", "secrets.mimir.s3_secret_access_key"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validReadinessConfig(t, "kind")
			mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
			mimir.Enabled = true
			mimir.StorageType = tt.storage
			mimir.S3Endpoint = ""
			cfg.Secrets.Mimir.S3AccessKeyID = ""
			cfg.Secrets.Mimir.S3SecretAccessKey = ""
			cfg.Secrets.Mimir.SwiftApplicationCredentialSecret = ""

			report := ValidateReadiness(cfg)
			for _, path := range tt.wantIssues {
				assertIssue(t, report, SeverityError, CategoryServices, path)
			}
			for _, path := range tt.noIssues {
				assertNoIssue(t, report, path)
			}
		})
	}
}

func TestResolveMimirSwiftCredentialsRequiresAtomicOverrides(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
	mimir.Enabled = true
	mimir.StorageType = "swift"
	openstack := cfg.OpenCenter.Infrastructure.Cloud.OpenStack
	openstack.ApplicationCredentialID = "global-id"
	openstack.ApplicationCredentialSecret = "global-secret"
	cfg.Secrets.Mimir.SwiftApplicationCredentialSecret = ""

	tests := []struct {
		name       string
		serviceID  string
		serviceKey string
		wantID     string
		wantSecret string
		wantErr    bool
	}{
		{name: "service ID only", serviceID: "service-id", wantErr: true},
		{name: "service secret only", serviceKey: "service-secret", wantErr: true},
		{name: "complete service pair", serviceID: "service-id", serviceKey: "service-secret", wantID: "service-id", wantSecret: "service-secret"},
		{name: "complete global fallback", wantID: "global-id", wantSecret: "global-secret"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mimir.SwiftApplicationCredentialID = tt.serviceID
			cfg.Secrets.Mimir.SwiftApplicationCredentialSecret = tt.serviceKey
			id, secret, err := cfg.ResolveMimirSwiftCredentials()
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveMimirSwiftCredentials() error = %v, wantErr %t", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if id != tt.wantID || secret != tt.wantSecret {
				t.Fatalf("resolved credentials = (%q, %q), want (%q, %q)", id, secret, tt.wantID, tt.wantSecret)
			}
		})
	}

	// A partial global pair is rejected when no service-specific override is
	// active; it must not be completed from any other credential source.
	mimir.SwiftApplicationCredentialID = ""
	cfg.Secrets.Mimir.SwiftApplicationCredentialSecret = ""
	openstack.ApplicationCredentialSecret = ""
	if _, _, err := cfg.ResolveMimirSwiftCredentials(); err == nil {
		t.Fatal("ResolveMimirSwiftCredentials() accepted a partial global pair")
	}
}

func TestMimirSwiftPartialOverrideFailsValidationAndReadiness(t *testing.T) {
	cfg := validReadinessConfig(t, "openstack")
	mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
	mimir.Enabled = true
	mimir.StorageType = "swift"
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.ApplicationCredentialID = "global-id"
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack.ApplicationCredentialSecret = "global-secret"
	mimir.SwiftApplicationCredentialID = "service-id"
	cfg.Secrets.Mimir.SwiftApplicationCredentialSecret = ""

	report := ValidateReadiness(cfg)
	assertIssue(t, report, SeverityError, CategoryServices, "opencenter.services.mimir.swift_application_credential_id")
	if err := ValidateForDeployment(cfg); err == nil || !strings.Contains(err.Error(), "service-specific application credential") {
		t.Fatalf("ValidateForDeployment() error = %v, want atomic Mimir Swift pairing error", err)
	}
}

func TestValidateReadinessMimirBucketsDoNotConstrainTempo(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
	mimir.Enabled = true
	mimir.StorageType = "s3"
	mimir.BucketName = "x"

	// This is intentionally an invalid Mimir blocks bucket, while the existing
	// Tempo default is intentionally left untouched. OCTR-784 bucket rules must
	// reject the former without changing established non-Mimir behavior.
	report := ValidateReadiness(cfg)
	assertIssue(t, report, SeverityError, CategoryServices, "opencenter.services.mimir.bucket_name")
	assertNoIssue(t, report, "opencenter.services.tempo.bucket_name")

	mimir.BucketName = "mimir-blocks"
	mimir.RulerBucketName = "mimir-blocks"
	report = ValidateReadiness(cfg)
	assertIssue(t, report, SeverityError, CategoryServices, "opencenter.services.mimir.ruler_bucket_name")
	assertNoIssue(t, report, "opencenter.services.tempo.bucket_name")
}

func TestValidateMimirS3EndpointContract(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{name: "root URL", value: "https://seaweedfs.example:8333", wantErr: false},
		{name: "root slash", value: "http://s3.example/", wantErr: false},
		{name: "path is unsupported", value: "http://seaweedfs.example:8333/s3", wantErr: true},
		{name: "query is unsupported", value: "https://s3.example?bucket=x", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateMimirS3Endpoint(tt.value)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateMimirS3Endpoint(%q) error = %v, wantErr %t", tt.value, err, tt.wantErr)
			}
			if !tt.wantErr {
				host, err := MimirS3EndpointHost(tt.value)
				if err != nil {
					t.Fatal(err)
				}
				if host == "" || strings.Contains(host, "://") || strings.Contains(host, "/") {
					t.Fatalf("MimirS3EndpointHost(%q) = %q, want host[:port]", tt.value, host)
				}
			}
		})
	}
}

func TestValidateReadinessMimirManagedRustFSRequiresItsEffectiveBackendInputs(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Storage.Profile = StorageProfileConfig{
		Lifecycle:             StorageLifecycleNonProduction,
		PVCProvider:           StoragePVCProviderLonghorn,
		ObjectStorageProvider: StorageObjectProviderRustFS,
	}
	cfg.OpenCenter.Services["longhorn"].(*services.LonghornConfig).Enabled = true
	mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
	mimir.Enabled = true
	mimir.StorageType = "s3"
	mimir.S3Endpoint = ""
	cfg.Secrets.Mimir.S3AccessKeyID = ""
	cfg.Secrets.Mimir.S3SecretAccessKey = ""

	report := ValidateReadiness(cfg)
	for _, path := range []string{
		"opencenter.services.mimir.s3_endpoint",
		"secrets.mimir.s3_access_key_id",
		"secrets.mimir.s3_secret_access_key",
	} {
		assertIssue(t, report, SeverityError, CategoryServices, path)
	}
}

func TestValidateReadinessFilesystemAndNoneSkipObjectStorageChecks(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	harbor := cfg.OpenCenter.Services["harbor"].(*services.HarborConfig)
	harbor.Enabled, harbor.StorageType, harbor.S3Endpoint = true, "filesystem", "not-an-endpoint"
	cfg.Secrets.Harbor = HarborSecrets{AdminPassword: "admin", RegistryPassword: "registry", DatabasePassword: "database"}
	velero := cfg.OpenCenter.Services["velero"].(*services.VeleroConfig)
	velero.StorageType, velero.S3Endpoint = "none", "not-an-endpoint"
	cfg.Secrets.Velero = VeleroSecrets{}
	etcd := cfg.OpenCenter.Services["etcd-backup"].(*services.EtcdBackupConfig)
	etcd.Enabled, etcd.StorageType, etcd.S3Endpoint = true, "none", "not-an-endpoint"
	cfg.Secrets.EtcdBackup = EtcdBackupSecrets{}

	report := ValidateReadiness(cfg)
	for _, path := range []string{
		"opencenter.services.harbor.s3_endpoint", "secrets.harbor.s3_access_key_id", "secrets.harbor.s3_secret_access_key",
		"opencenter.services.velero.s3_endpoint", "secrets.etcd_backup.access_key_id",
	} {
		assertNoIssue(t, report, path)
	}
}

func TestValidateServicesAllowsEnabledVeleroNone(t *testing.T) {
	cfg, err := NewV2Default("velero-none", "kind")
	if err != nil {
		t.Fatal(err)
	}
	cfg.OpenCenter.Services["velero"].(*services.VeleroConfig).StorageType = "none"
	cfg.OpenCenter.Services["velero"].(*services.VeleroConfig).Enabled = true

	err = NewValidator().ValidateServices(cfg)
	if err != nil {
		t.Fatalf("expected enabled Velero none to be valid, got %v", err)
	}
}

func TestValidateReadinessInternalOIDCDefersBootstrapGeneratedClientSecrets(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Identity.OIDC.Enabled = true
	cfg.OpenCenter.Identity.OIDC.Source = OIDCSourceInternal
	cfg.OpenCenter.Identity.OIDC.Provider = OIDCProviderKeycloak
	cfg.Secrets.Keycloak.ClientSecret = ""
	cfg.Secrets.Keycloak.AdminPassword = ""
	cfg.Secrets.Headlamp.OIDCClientSecret = ""

	report := ValidateReadiness(cfg)

	assertNoIssue(t, report, "secrets.keycloak.client_secret")
	assertNoIssue(t, report, "secrets.headlamp.oidc_client_secret")
	assertIssue(t, report, SeverityError, CategoryServices, "secrets.keycloak.admin_password")
}

func TestValidateReadinessExternalOIDCRequiresOperatorProvidedClientSecrets(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Identity.OIDC.Enabled = true
	cfg.OpenCenter.Identity.OIDC.Source = OIDCSourceExternal
	cfg.OpenCenter.Identity.OIDC.Provider = OIDCProviderGeneric
	cfg.Secrets.Keycloak.ClientSecret = ""
	cfg.Secrets.Headlamp.OIDCClientSecret = ""

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryServices, "secrets.keycloak.client_secret")
	assertIssue(t, report, SeverityError, CategoryServices, "secrets.headlamp.oidc_client_secret")
	assertNoIssue(t, report, "secrets.keycloak.admin_password")
}

func TestValidateForDeploymentInternalOIDCSkipsBootstrapClientSecretPlaceholders(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Identity.OIDC.Enabled = true
	cfg.OpenCenter.Identity.OIDC.Source = OIDCSourceInternal
	cfg.OpenCenter.Identity.OIDC.Provider = OIDCProviderKeycloak
	cfg.Secrets.Keycloak.ClientSecret = PlaceholderSecret
	cfg.Secrets.Headlamp.OIDCClientSecret = PlaceholderSecret

	if err := ValidateForDeployment(cfg); err != nil {
		t.Fatalf("ValidateForDeployment() returned unexpected error: %v", err)
	}
}

func TestValidateForDeploymentExternalOIDCRequiresClientSecretPlaceholders(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Identity.OIDC.Enabled = true
	cfg.OpenCenter.Identity.OIDC.Source = OIDCSourceExternal
	cfg.OpenCenter.Identity.OIDC.Provider = OIDCProviderGeneric
	cfg.Secrets.Keycloak.ClientSecret = PlaceholderSecret
	cfg.Secrets.Headlamp.OIDCClientSecret = PlaceholderSecret

	err := ValidateForDeployment(cfg)
	if err == nil {
		t.Fatal("expected ValidateForDeployment() to fail for external OIDC client secret placeholders")
	}
	errMsg := err.Error()
	for _, want := range []string{
		"secrets.keycloak.client_secret",
		"secrets.headlamp.oidc_client_secret",
	} {
		if !strings.Contains(errMsg, want) {
			t.Fatalf("expected error to contain %q, got: %v", want, err)
		}
	}
	if strings.Contains(errMsg, "secrets.keycloak.admin_password") {
		t.Fatalf("did not expect admin password placeholder error, got: %v", err)
	}
}

func validReadinessConfig(t *testing.T, provider string) *Config {
	t.Helper()

	cfg, err := NewV2Default("readiness-test", provider)
	if err != nil {
		t.Fatalf("create config: %v", err)
	}

	cfg.Secrets.Keycloak.ClientSecret = "keycloak-client-secret"
	cfg.Secrets.Keycloak.AdminPassword = "keycloak-admin-password"
	cfg.Secrets.Headlamp.OIDCClientSecret = "headlamp-oidc-secret"
	cfg.Secrets.Grafana.AdminPassword = "grafana-admin-password"
	cfg.Secrets.Loki.SwiftApplicationCredentialSecret = "loki-swift-secret"
	cfg.Secrets.Loki.S3AccessKeyID = "loki-s3-access"
	cfg.Secrets.Loki.S3SecretAccessKey = "loki-s3-secret"
	cfg.OpenCenter.Services["loki"].(*services.LokiConfig).S3Endpoint = "https://loki-s3.example"
	cfg.Secrets.Tempo.SwiftApplicationCredentialSecret = "tempo-swift-secret"
	cfg.Secrets.Tempo.AccessKey = "tempo-s3-access"
	cfg.Secrets.Tempo.SecretKey = "tempo-s3-secret"
	cfg.OpenCenter.Services["tempo"].(*services.TempoConfig).S3Endpoint = "https://tempo-s3.example"
	mimir := cfg.OpenCenter.Services["mimir"].(*services.MimirConfig)
	mimir.S3Endpoint = "https://mimir-s3.example"
	cfg.Secrets.Mimir.S3AccessKeyID = "mimir-s3-access"
	cfg.Secrets.Mimir.S3SecretAccessKey = "mimir-s3-secret"
	cfg.OpenCenter.Services["harbor"].(*services.HarborConfig).S3Endpoint = "https://harbor-s3.example"
	cfg.OpenCenter.Services["velero"].(*services.VeleroConfig).S3Endpoint = "https://velero-s3.example"

	cfg.OpenCenter.GitOps.Repository.URL = "ssh://git@github.com/example/cluster.git"
	cfg.OpenCenter.GitOps.Auth.Token = nil
	cfg.OpenCenter.GitOps.Auth.SSH = &GitOpsSSHAuth{
		PrivateKey: "secrets/gitops/id_ed25519",
		PublicKey:  "secrets/gitops/id_ed25519.pub",
	}

	if cfg.OpenCenter.Infrastructure.Cloud.OpenStack != nil {
		os := cfg.OpenCenter.Infrastructure.Cloud.OpenStack
		os.ApplicationCredentialID = "app-cred-id"
		os.ApplicationCredentialSecret = "app-cred-secret"
		os.NetworkID = "network-id"
		os.SubnetID = "subnet-id"
		os.FloatingNetworkID = "external-network-id"
		os.RouterExternalNetworkID = "router-external-network-id"
		os.ImageID = "ubuntu-2404-image-id"
	}
	if cfg.OpenCenter.Infrastructure.Bastion.Enabled {
		cfg.OpenCenter.Infrastructure.Bastion.Image = "ubuntu-2404-image-id"
	}

	return cfg
}

func assertIssue(t *testing.T, report ReadinessReport, severity ValidationSeverity, category ValidationCategory, path string) ValidationIssue {
	t.Helper()
	for _, issue := range report.Issues {
		if issue.Severity == severity && issue.Category == category && issue.Path == path {
			return issue
		}
	}
	t.Fatalf("expected %s %s issue at %s, got:\n%s", severity, category, path, renderIssues(report.Issues))
	return ValidationIssue{}
}

func assertNoIssue(t *testing.T, report ReadinessReport, path string) {
	t.Helper()
	for _, issue := range report.Issues {
		if issue.Path == path {
			t.Fatalf("did not expect issue at %s, got:\n%s", path, renderIssues(report.Issues))
		}
	}
}

func renderIssues(issues []ValidationIssue) string {
	var b strings.Builder
	for _, issue := range issues {
		b.WriteString(string(issue.Severity))
		b.WriteString(" ")
		b.WriteString(string(issue.Category))
		b.WriteString(" ")
		b.WriteString(issue.Path)
		b.WriteString(": ")
		b.WriteString(issue.Message)
		b.WriteString("\n")
	}
	return b.String()
}

// --- Baremetal provider validation tests ---

func TestValidateReadinessBaremetalRequiresMasterNodes(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Compute.MasterCount = 3
	cfg.OpenCenter.Infrastructure.Compute.MasterNodes = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.master_nodes")
}

func TestValidateReadinessBaremetalRequiresWorkerNodes(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Compute.WorkerCount = 2
	cfg.OpenCenter.Infrastructure.Compute.WorkerNodes = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.worker_nodes")
}

func TestValidateReadinessBaremetalValidatesStaticNodeFields(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Compute.MasterCount = 1
	cfg.OpenCenter.Infrastructure.Compute.MasterNodes = []StaticNode{
		{Name: "", AccessIPv4: ""},
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.master_nodes[0].name")
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.compute.master_nodes[0].access_ip_v4")
}

func TestValidateReadinessBaremetalCountMismatchWarning(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Compute.MasterCount = 3
	cfg.OpenCenter.Infrastructure.Compute.MasterNodes = []StaticNode{
		{Name: "master-1", AccessIPv4: "10.0.0.1"},
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.infrastructure.compute.master_count")
}

func TestValidateReadinessBaremetalRejectsCloudSections(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack = &OpenStackCloudConfig{
		AuthURL: "https://keystone.example.com/v3",
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud")
}

func TestValidateReadinessBaremetalBastionWarning(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Bastion.Enabled = true

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.infrastructure.bastion.enabled")
}

func TestValidateReadinessBaremetalVIPInterfaceWarning(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Cluster.Kubernetes.KubeVIPEnabled = true
	cfg.OpenCenter.Infrastructure.Networking.VIPInterface = ""

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.infrastructure.networking.vip_interface")
}

func TestValidateReadinessBaremetalValidConfigPasses(t *testing.T) {
	cfg := validReadinessConfig(t, "baremetal")
	cfg.OpenCenter.Infrastructure.Compute.MasterCount = 1
	cfg.OpenCenter.Infrastructure.Compute.MasterNodes = []StaticNode{
		{Name: "master-1", AccessIPv4: "10.0.0.1"},
	}
	cfg.OpenCenter.Infrastructure.Compute.WorkerCount = 1
	cfg.OpenCenter.Infrastructure.Compute.WorkerNodes = []StaticNode{
		{Name: "worker-1", AccessIPv4: "10.0.0.2"},
	}
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{}
	cfg.OpenCenter.Infrastructure.Bastion.Enabled = false
	cfg.OpenCenter.Cluster.Kubernetes.KubeVIPEnabled = false

	report := ValidateReadiness(cfg)

	// Should have no provider errors (may have other warnings from services etc.)
	for _, issue := range report.Issues {
		if issue.Severity == SeverityError && issue.Category == CategoryProvider {
			t.Fatalf("unexpected provider error: %s — %s", issue.Path, issue.Message)
		}
	}
}

// --- VMware provider validation tests ---

func TestValidateReadinessVMwareRequiresCloudSection(t *testing.T) {
	cfg := validReadinessConfig(t, "vmware")
	cfg.OpenCenter.Infrastructure.Cloud.VMware = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.vmware")
}

func TestValidateReadinessVMwareRequiresVCenterServer(t *testing.T) {
	cfg := validReadinessConfig(t, "vmware")

	if cfg.OpenCenter.Infrastructure.Cloud.VMware == nil {
		cfg.OpenCenter.Infrastructure.Cloud.VMware = &VMwareCloudConfig{}
	}
	cfg.OpenCenter.Infrastructure.Cloud.VMware.VCenterServer = ""

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.vmware.vcenter_server")
}

func TestValidateReadinessVMwareRejectsOtherCloudSections(t *testing.T) {
	cfg := validReadinessConfig(t, "vmware")
	if cfg.OpenCenter.Infrastructure.Cloud.VMware == nil {
		cfg.OpenCenter.Infrastructure.Cloud.VMware = &VMwareCloudConfig{
			VCenterServer: "vcenter.example.com",
			Datacenter:    "DC1",
			Datastore:     "datastore1",
			Network:       "VM Network",
			Template:      "ubuntu-22.04",
		}
	}
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack = &OpenStackCloudConfig{
		AuthURL: "https://keystone.example.com/v3",
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud")
}

func TestValidateReadinessVMwareWarnsNoVSphereCSI(t *testing.T) {
	cfg := validReadinessConfig(t, "vmware")
	if cfg.OpenCenter.Infrastructure.Cloud.VMware == nil {
		cfg.OpenCenter.Infrastructure.Cloud.VMware = &VMwareCloudConfig{
			VCenterServer: "vcenter.example.com",
			Datacenter:    "DC1",
			Datastore:     "datastore1",
			Network:       "VM Network",
			Template:      "ubuntu-22.04",
		}
	}
	cfg.OpenCenter.Cluster.Kubernetes.StoragePlugin.VSphereCsi = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.cluster.kubernetes.storage_plugin.vsphere_csi")
}

// --- Kind provider validation tests ---

func TestValidateReadinessKindRejectsBastionEnabled(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Bastion.Enabled = true

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.bastion.enabled")
}

func TestValidateReadinessKindRejectsKubeVIP(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Cluster.Kubernetes.KubeVIPEnabled = true

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.cluster.kubernetes.kube_vip_enabled")
}

func TestValidateReadinessKindRejectsVRRP(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Networking.VRRPEnabled = true

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.networking.vrrp_enabled")
}

func TestValidateReadinessKindWarnsCloudSections(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Cloud.OpenStack = &OpenStackCloudConfig{
		AuthURL: "https://keystone.example.com/v3",
	}

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityWarning, CategoryProvider, "opencenter.infrastructure.cloud")
}

func TestValidateReadinessKindValidConfigPasses(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Bastion.Enabled = false
	cfg.OpenCenter.Cluster.Kubernetes.KubeVIPEnabled = false
	cfg.OpenCenter.Infrastructure.Networking.VRRPEnabled = false
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{}

	report := ValidateReadiness(cfg)

	for _, issue := range report.Issues {
		if issue.Severity == SeverityError && issue.Category == CategoryProvider {
			t.Fatalf("unexpected provider error: %s — %s", issue.Path, issue.Message)
		}
	}
}

// --- AWS provider validation tests ---

func TestValidateReadinessAWSRequiresCloudSection(t *testing.T) {
	cfg := validReadinessConfig(t, "aws")
	cfg.OpenCenter.Infrastructure.Cloud.AWS = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.aws")
}

func TestValidateReadinessAWSRequiresRegion(t *testing.T) {
	cfg := validReadinessConfig(t, "aws")
	if cfg.OpenCenter.Infrastructure.Cloud.AWS == nil {
		cfg.OpenCenter.Infrastructure.Cloud.AWS = &AWSCloudConfig{}
	}
	cfg.OpenCenter.Infrastructure.Cloud.AWS.Region = ""

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.aws.region")
}

// --- GCP provider validation tests ---

func TestValidateReadinessGCPRequiresCloudSection(t *testing.T) {
	cfg := validReadinessConfig(t, "gcp")
	cfg.OpenCenter.Infrastructure.Cloud.GCP = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.gcp")
}

// --- Azure provider validation tests ---

func TestValidateReadinessAzureRequiresCloudSection(t *testing.T) {
	cfg := validReadinessConfig(t, "azure")
	cfg.OpenCenter.Infrastructure.Cloud.Azure = nil

	report := ValidateReadiness(cfg)

	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.azure")
}

func TestValidateReadinessMagnumUsesManagedCloudContract(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Provider = "magnum"
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{
		Magnum: &MagnumCloudConfig{
			AuthURL:                     "https://keystone.example.com/v3",
			Region:                      "RegionOne",
			ProjectID:                   "project-id",
			ApplicationCredentialID:     "application-credential-id",
			ApplicationCredentialSecret: "application-credential-secret",
			ClusterTemplate:             "kubernetes-template",
		},
	}

	report := ValidateReadiness(cfg)
	for _, issue := range report.Issues {
		if issue.Severity == SeverityError && issue.Category == CategoryProvider {
			t.Fatalf("unexpected Magnum provider error: %s — %s", issue.Path, issue.Message)
		}
	}
}

func TestValidateReadinessMagnumRequiresCloudAndCredentials(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Provider = "magnum"
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{Magnum: &MagnumCloudConfig{}}

	report := ValidateReadiness(cfg)
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.magnum.auth_url")
	// With neither authentication method configured, readiness reports that
	// either application credentials or username/password are required.
	authIssue := assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.magnum.application_credential_id")
	if !strings.Contains(strings.ToLower(authIssue.Message), "username/password") {
		t.Fatalf("expected either-method message, got %q", authIssue.Message)
	}
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.magnum.cluster_template")
}

func TestValidateReadinessMagnumAcceptsPasswordAuth(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Provider = "magnum"
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{
		Magnum: &MagnumCloudConfig{
			AuthURL:         "https://keystone.example.com/v3",
			Region:          "RegionOne",
			ProjectID:       "project-id",
			Username:        "svc-user",
			Password:        "svc-pass",
			UserDomainName:  "Default",
			ClusterTemplate: "kubernetes-template",
		},
	}

	report := ValidateReadiness(cfg)
	for _, issue := range report.Issues {
		if issue.Severity == SeverityError && issue.Category == CategoryProvider {
			t.Fatalf("unexpected Magnum provider error for password auth: %s — %s", issue.Path, issue.Message)
		}
	}
}

func TestValidateReadinessMagnumRejectsIncompletePasswordAuth(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Infrastructure.Provider = "magnum"
	cfg.OpenCenter.Infrastructure.Cloud = CloudConfig{
		Magnum: &MagnumCloudConfig{
			AuthURL:         "https://keystone.example.com/v3",
			Region:          "RegionOne",
			ProjectID:       "project-id",
			Username:        "svc-user",
			ClusterTemplate: "kubernetes-template",
		},
	}

	report := ValidateReadiness(cfg)
	assertIssue(t, report, SeverityError, CategoryProvider, "opencenter.infrastructure.cloud.magnum.username")
}

// TestValidateReadinessKeycloakRealmAdminPasswordShape covers A4: the realm admin
// password is validated by shape, never by presence. Empty and PlaceholderSecret are
// valid on purpose (the renderers then withhold oc.admin's credential entirely, so
// the user exists for /cluster-admins RBAC but cannot log in); a supplied value must
// satisfy the realm's own password policy and survive the realm-import substitution.
func TestValidateReadinessKeycloakRealmAdminPasswordShape(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{name: "empty is valid", password: "", want: false},
		{name: "whitespace is empty", password: "   ", want: false},
		{name: "placeholder is valid", password: PlaceholderSecret, want: false},
		// The lowercase placeholder pins the case-insensitive comparison: the render
		// gates (isConfiguredSecret / isPlaceholderSecret) are EqualFold on CHANGEME
		// and withhold the credential for "changeme" too, so readiness must accept it
		// as well. A "simplification" back to == PlaceholderSecret passes the other
		// cases and silently breaks that gate symmetry.
		{name: "lowercase placeholder is valid", password: "changeme", want: false},
		{name: "compliant value is valid", password: "CorrectHorse3!", want: false},
		{name: "missing digit fails", password: "CorrectHorseXy!", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validReadinessConfig(t, "kind")
			cfg.Secrets.Keycloak.RealmAdminPassword = tt.password

			report := ValidateReadiness(cfg)

			if !tt.want {
				assertNoIssue(t, report, "secrets.keycloak.realm_admin_password")
				return
			}
			issue := assertIssue(t, report, SeverityError, CategoryServices, "secrets.keycloak.realm_admin_password")
			if !strings.Contains(strings.ToLower(issue.Message), "digit") {
				t.Fatalf("expected message to mention the missing digit class, got: %q", issue.Message)
			}
			if !strings.Contains(issue.Suggestion, passwordpolicy.KeycloakRealmPasswordPolicyString) {
				t.Fatalf("expected suggestion to name the realm policy, got: %q", issue.Suggestion)
			}
			if report.Valid {
				t.Fatalf("expected readiness to be invalid, got valid report")
			}
		})
	}
}

// TestValidateReadinessKeycloakRealmAdminPasswordQuote checks the quote rejection
// separately: its message is about the realm-JSON substitution, not the character
// classes, so it shares nothing with the missing-digit case above.
func TestValidateReadinessKeycloakRealmAdminPasswordQuote(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.Secrets.Keycloak.RealmAdminPassword = "CorrectH0rse!x\""

	report := ValidateReadiness(cfg)

	issue := assertIssue(t, report, SeverityError, CategoryServices, "secrets.keycloak.realm_admin_password")
	if !strings.Contains(strings.ToLower(issue.Message), "quote") {
		t.Fatalf("expected message to mention the double quote, got: %q", issue.Message)
	}
}

// TestValidateReadinessKeycloakRealmAdminPasswordNotCheckedWhenKeycloakDisabled
// pins that the shape check lives inside the keycloak-enabled gate: a disabled
// keycloak must not fail readiness over a value nothing will ever render.
func TestValidateReadinessKeycloakRealmAdminPasswordNotCheckedWhenKeycloakDisabled(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Services["keycloak"].(*services.KeycloakConfig).Enabled = false
	cfg.Secrets.Keycloak.RealmAdminPassword = "short"

	report := ValidateReadiness(cfg)

	assertNoIssue(t, report, "secrets.keycloak.realm_admin_password")
}

func TestValidateReadinessKeycloakStrictHostnameSchedulingCapacity(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	keycloak := cfg.OpenCenter.Services["keycloak"].(*services.KeycloakConfig)
	keycloak.Instances = 3
	cfg.OpenCenter.Infrastructure.Compute.WorkerCount = 2
	cfg.OpenCenter.Infrastructure.Compute.AdditionalServerPoolsWorker = nil

	report := ValidateReadiness(cfg)
	issue := assertIssue(t, report, SeverityError, CategoryServices, "opencenter.services.keycloak.instances")
	if !strings.Contains(issue.Message, "3") || !strings.Contains(issue.Message, "2") || !strings.Contains(issue.Message, "DoNotSchedule") {
		t.Fatalf("capacity issue = %#v, want replicas, workers, and strict scheduling semantics", issue)
	}
}

func TestValidateReadinessKeycloakCapacityIncludesAdditionalLinuxWorkerPools(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	cfg.OpenCenter.Services["keycloak"].(*services.KeycloakConfig).Instances = 3
	cfg.OpenCenter.Infrastructure.Compute.WorkerCount = 2
	cfg.OpenCenter.Infrastructure.Compute.AdditionalServerPoolsWorker = []WorkerPoolConfig{{Name: "extra", Count: 1, Flavor: "worker"}}

	report := ValidateReadiness(cfg)
	assertNoIssue(t, report, "opencenter.services.keycloak.instances")
}

func TestValidateReadinessDoesNotApplyStrictCapacityToDisabledKeycloak(t *testing.T) {
	cfg := validReadinessConfig(t, "kind")
	keycloak := cfg.OpenCenter.Services["keycloak"].(*services.KeycloakConfig)
	keycloak.Enabled = false
	keycloak.Instances = 10
	cfg.OpenCenter.Infrastructure.Compute.WorkerCount = 1

	report := ValidateReadiness(cfg)
	assertNoIssue(t, report, "opencenter.services.keycloak.instances")
}
