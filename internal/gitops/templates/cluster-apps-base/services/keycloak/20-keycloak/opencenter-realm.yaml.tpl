{{- $kc := index .OpenCenter.Services "keycloak" -}}
{{- $realmAdminEmail := printf "admin@%s" .OpenCenter.Cluster.ClusterFQDN -}}
{{- if $kc -}}
  {{- with $kc.RealmAdminEmail -}}
    {{- $realmAdminEmail = . -}}
  {{- end -}}
{{- end -}}
{{- $kps := index .OpenCenter.Services "kube-prometheus-stack" -}}
{{- $grafanaHost := printf "grafana.%s" .OpenCenter.Cluster.ClusterFQDN -}}
{{- if $kps -}}
  {{- if $kps.GrafanaHostname -}}
    {{- $grafanaHost = $kps.GrafanaHostname -}}
  {{- else if $kps.Hostname -}}
    {{- $grafanaHost = $kps.Hostname -}}
  {{- end -}}
{{- end -}}
apiVersion: k8s.keycloak.org/v2alpha1
kind: KeycloakRealmImport
metadata:
  name: opencenter-realm
  namespace: keycloak
spec:
  keycloakCRName: keycloak
  # Credentials are never written into this manifest. Each entry below becomes an
  # environment variable in the realm-import Job (valueFrom.secretKeyRef, so the
  # Secret must live in this namespace), and Keycloak substitutes ${NAME} into the
  # realm JSON while reading it. Two behaviours drive the gating:
  #   - the operator marks these env vars optional:false, so a placeholders entry
  #     whose Secret is missing stops the import Job outright;
  #   - StringPropertyReplacer leaves "${NAME}" verbatim when the variable is
  #     unset, so an ungated reference would seed a literal "${...}" as a password.
  # Therefore every ${NAME} used below is emitted under exactly the same condition
  # as its placeholders entry here.
  {{- if or keycloakRealmAdminConfigured oidcClientSecretsConfigured }}
  placeholders:
    {{- if keycloakRealmAdminConfigured }}
    OC_ADMIN_PASSWORD:
      secret:
        name: {{ dedicatedSecretFilename "keycloak-realm-admin" | trimSuffix ".yaml" }}
        key: password
    {{- end }}
    {{- if oidcClientSecretsConfigured }}
    OPENCENTER_CLIENT_SECRET:
      secret:
        name: {{ dedicatedSecretFilename "keycloak-realm-client-secrets" | trimSuffix ".yaml" }}
        key: client-secret
    GRAFANA_CLIENT_SECRET:
      secret:
        name: {{ dedicatedSecretFilename "keycloak-realm-client-secrets" | trimSuffix ".yaml" }}
        key: grafana-client-secret
    {{- end }}
  {{- end }}
  realm:
    id: opencenter
    realm: opencenter
    enabled: true
    displayName: opencenter
    {{- if .OpenCenter.Services.keycloak.IsThemeEnabled }}
    loginTheme: opencenter
    {{- end }}
    sslRequired: external
    registrationAllowed: false
    loginWithEmailAllowed: true
    duplicateEmailsAllowed: false
    resetPasswordAllowed: false
    editUsernameAllowed: false
    bruteForceProtected: true
    permanentLockout: false
    maxFailureWaitSeconds: 900
    minimumQuickLoginWaitSeconds: 60
    waitIncrementSeconds: 60
    quickLoginCheckMilliSeconds: 1000
    maxDeltaTimeSeconds: 43200
    failureFactor: 30
    passwordPolicy: length(12) and upperCase(1) and lowerCase(1) and digits(1) and specialChars(1)
    defaultSignatureAlgorithm: RS256
    accessTokenLifespan: 28800
    ssoSessionIdleTimeout: 28800
    ssoSessionMaxLifespan: 3600
    eventsEnabled: true
    eventsListeners:
      - jboss-logging
    adminEventsEnabled: false
    adminEventsDetailsEnabled: false
    attributes:
      frontendUrl: https://{{ .OpenCenter.Services.keycloak.Hostname | default (printf "auth.%s" .OpenCenter.Cluster.ClusterFQDN) }}
    roles:
      realm:
        - name: default-roles-opencenter
          description: ${role_default-roles}
          composite: true
          composites:
            realm:
              - offline_access
              - uma_authorization
            client:
              account:
                - manage-account
                - view-profile
          clientRole: false
        - name: offline_access
          description: ${role_offline-access}
          composite: false
          clientRole: false
        - name: admin
          description: ""
          composite: true
          # No `realm:` composites: this role used to list itself, which Keycloak
          # tolerated but which is a self-reference, not a grant. Its privileges
          # are the client roles below.
          composites:
            client:
              realm-management:
                - manage-identity-providers
                - query-clients
                - manage-clients
                - manage-users
                - create-client
                - impersonation
                - query-groups
                - manage-events
                - manage-realm
                - manage-authorization
                - query-realms
              broker:
                - read-token
              account:
                - manage-consent
                - manage-account
                - delete-account
                - view-profile
                - view-consent
                - manage-account-links
                - view-groups
                - view-applications
          clientRole: false
        - name: uma_authorization
          description: ${role_uma_authorization}
          composite: false
          clientRole: false
      client:
        grafana-oauth:
          - name: grafana-admin
            description: ""
            composite: false
            clientRole: true
          - name: grafana-editor
            description: ""
            composite: false
            clientRole: true
          - name: grafana-viewer
            description: ""
            composite: false
            clientRole: true
    defaultRole:
      name: default-roles-opencenter
      description: ${role_default-roles}
      composite: true
      clientRole: false
    groups:
      - name: cluster-admins
        path: /cluster-admins
      - name: k8s-ops
        path: /k8s-ops
      - name: namespace-admins
        path: /namespace-admins
      - name: observability
        path: /observability
      - name: platform-team
        path: /platform-team
      - name: read-only
        path: /read-only
      - name: security-team
        path: /security-team
    defaultGroups:
      - /read-only
    scopeMappings:
      - clientScope: offline_access
        roles:
          - offline_access
    clientScopes:
      - name: profile
        description: 'OpenID Connect built-in scope: profile'
        protocol: openid-connect
        attributes:
          include.in.token.scope: "true"
          display.on.consent.screen: "true"
          consent.screen.text: ${profileScopeConsentText}
        protocolMappers:
          - name: username
            protocol: openid-connect
            protocolMapper: oidc-usermodel-attribute-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              user.attribute: username
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: preferred_username
              jsonType.label: String
          - name: given name
            protocol: openid-connect
            protocolMapper: oidc-usermodel-attribute-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              user.attribute: firstName
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: given_name
              jsonType.label: String
          - name: family name
            protocol: openid-connect
            protocolMapper: oidc-usermodel-attribute-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              user.attribute: lastName
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: family_name
              jsonType.label: String
          - name: full name
            protocol: openid-connect
            protocolMapper: oidc-full-name-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              id.token.claim: "true"
              access.token.claim: "true"
              userinfo.token.claim: "true"
      - name: email
        description: 'OpenID Connect built-in scope: email'
        protocol: openid-connect
        attributes:
          include.in.token.scope: "true"
          display.on.consent.screen: "true"
          consent.screen.text: ${emailScopeConsentText}
        protocolMappers:
          - name: email
            protocol: openid-connect
            protocolMapper: oidc-usermodel-attribute-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              user.attribute: email
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: email
              jsonType.label: String
          - name: email verified
            protocol: openid-connect
            protocolMapper: oidc-usermodel-property-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              user.attribute: emailVerified
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: email_verified
              jsonType.label: boolean
      - name: roles
        description: OpenID Connect scope for add user roles to the access token
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "true"
          consent.screen.text: ${rolesScopeConsentText}
        protocolMappers:
          - name: realm roles
            protocol: openid-connect
            protocolMapper: oidc-usermodel-realm-role-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              multivalued: "true"
              user.attribute: foo
              access.token.claim: "true"
              claim.name: realm_access.roles
              jsonType.label: String
          - name: client roles
            protocol: openid-connect
            protocolMapper: oidc-usermodel-client-role-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              multivalued: "true"
              user.attribute: foo
              access.token.claim: "true"
              claim.name: resource_access.${client_id}.roles
              jsonType.label: String
          - name: audience resolve
            protocol: openid-connect
            protocolMapper: oidc-audience-resolve-mapper
            consentRequired: false
      - name: web-origins
        description: OpenID Connect scope for add allowed web origins to the access token
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "false"
        protocolMappers:
          - name: allowed web origins
            protocol: openid-connect
            protocolMapper: oidc-allowed-origins-mapper
            consentRequired: false
      - name: acr
        description: OpenID Connect scope for add acr (authentication context class reference) to the token
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "false"
        protocolMappers:
          - name: acr loa level
            protocol: openid-connect
            protocolMapper: oidc-acr-mapper
            consentRequired: false
            config:
              id.token.claim: "true"
              introspection.token.claim: "true"
              access.token.claim: "true"
              userinfo.token.claim: "true"
      - name: basic
        description: OpenID Connect scope for add all basic claims to the token
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "false"
        protocolMappers:
          - name: sub
            protocol: openid-connect
            protocolMapper: oidc-sub-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              access.token.claim: "true"
      - name: groups
        description: ""
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "true"
        protocolMappers:
          - name: name
            protocol: openid-connect
            protocolMapper: oidc-usermodel-attribute-mapper
            consentRequired: false
            config:
              aggregate.attrs: "false"
              introspection.token.claim: "true"
              multivalued: "false"
              userinfo.token.claim: "true"
              user.attribute: username
              id.token.claim: "true"
              lightweight.claim: "false"
              access.token.claim: "true"
              claim.name: name
              jsonType.label: String
          - name: groups
            protocol: openid-connect
            protocolMapper: oidc-group-membership-mapper
            consentRequired: false
            config:
              full.path: "false"
              introspection.token.claim: "true"
              userinfo.token.claim: "true"
              multivalued: "true"
              id.token.claim: "true"
              lightweight.claim: "false"
              access.token.claim: "true"
              claim.name: groups
      # Declared because the template declares its own clientScopes list, which
      # Keycloak treats as the complete set: it does not install its built-in
      # scopes alongside a declared one. Every scope referenced below or by any
      # client must appear here (guarded by TestRealmClientScopeReferencesAreDeclared).
      - name: service_account
        description: 'Specific mapper to enable the OpenID Connect Service Account feature. FYI-Only installs a client level role. Works only on REST endpoints. Cannot be used to grant access to any resource servers.'
        protocol: openid-connect
        attributes:
          include.in.token.scope: "false"
          display.on.consent.screen: "false"
        protocolMappers:
          - name: service_account
            protocol: openid-connect
            protocolMapper: oidc-userserviceaccountstore-mapper
            consentRequired: false
            config:
              access.token.claim: "true"
              id.token.claim: "true"
              userinfo.token.claim: "true"
    defaultDefaultClientScopes:
      - profile
      - email
      - roles
      - web-origins
      - acr
      - basic
      - groups
    # offline_access keeps its reference without being declared as a client scope
    # below: it was verified present on a live cluster even though the template has
    # never declared it here (the realm role and the scopeMappings entry above are
    # declared); its import warning was attributed to declaration order. Exempted in
    # TestRealmClientScopeReferencesAreDeclared.
    defaultOptionalClientScopes:
      - offline_access
    clients:
      - clientId: opencenter
        name: openCenter Cluster
        description: OIDC client for Kubernetes API authentication
        enabled: true
        publicClient: false
        {{- if oidcClientSecretsConfigured }}
        # Resolved from the keycloak-namespace Secret at import time; see
        # spec.placeholders. Never inline the value here: this manifest is a
        # rendered file in Git and is not a kind: Secret, so neither SOPS nor
        # ScanGitOpsSecrets would protect a literal.
        secret: "${OPENCENTER_CLIENT_SECRET}"
        {{- end }}
        standardFlowEnabled: true
        directAccessGrantsEnabled: false
        serviceAccountsEnabled: true
        protocol: openid-connect
        frontchannelLogout: true
        attributes:
          post.logout.redirect.uris: +
          oauth2.device.authorization.grant.enabled: "true"
          use.refresh.tokens: "true"
        redirectUris:
          - http://*
          - https://*
        webOrigins:
          - http://*
          - https://*
        defaultClientScopes:
          - service_account
          - web-origins
          - acr
          - roles
          - profile
          - groups
          - basic
          - email
        # Pruned: address, phone, organization, microprofile-jwt. Nothing in this
        # repository consumes their claims (street_address, phone_number, org), and
        # they were never declared as client scopes, so the import only warned.
        optionalClientScopes:
          - offline_access
        protocolMappers:
          - name: groups
            protocol: openid-connect
            protocolMapper: oidc-group-membership-mapper
            consentRequired: false
            config:
              full.path: "false"
              id.token.claim: "true"
              access.token.claim: "true"
              claim.name: groups
              userinfo.token.claim: "true"
              multivalued: "true"
          - name: audience
            protocol: openid-connect
            protocolMapper: oidc-audience-mapper
            consentRequired: false
            config:
              included.client.audience: kubernetes
              id.token.claim: "true"
              access.token.claim: "true"
              userinfo.token.claim: "true"
          - name: email
            protocol: openid-connect
            protocolMapper: oidc-usermodel-property-mapper
            consentRequired: false
            config:
              usermodel.attribute: email
              claim.name: email
              id.token.claim: "true"
              access.token.claim: "true"
              userinfo.token.claim: "true"
      - clientId: grafana-oauth
        name: grafana
        description: ""
        rootUrl: https://{{ $grafanaHost }}
        adminUrl: https://{{ $grafanaHost }}
        baseUrl: https://{{ $grafanaHost }}
        enabled: true
        publicClient: false
        {{- if oidcClientSecretsConfigured }}
        secret: "${GRAFANA_CLIENT_SECRET}"
        {{- end }}
        standardFlowEnabled: true
        implicitFlowEnabled: false
        directAccessGrantsEnabled: true
        serviceAccountsEnabled: false
        frontchannelLogout: true
        protocol: openid-connect
        attributes:
          oidc.ciba.grant.enabled: "false"
          backchannel.logout.session.required: "true"
          standard.token.exchange.enabled: "false"
          oauth2.device.authorization.grant.enabled: "false"
          backchannel.logout.revoke.offline.tokens: "false"
        redirectUris:
          - https://{{ $grafanaHost }}/login/generic_oauth/*
          - https://{{ $grafanaHost }}/*
        webOrigins:
          - https://{{ $grafanaHost }}
        defaultClientScopes:
          - web-origins
          - acr
          - roles
          - profile
          - groups
          - basic
          - email
        # Pruned with the same reasoning as the opencenter client above.
        optionalClientScopes:
          - offline_access
        protocolMappers:
          - name: client-roles
            protocol: openid-connect
            protocolMapper: oidc-usermodel-client-role-mapper
            consentRequired: false
            config:
              introspection.token.claim: "true"
              multivalued: "true"
              userinfo.token.claim: "true"
              id.token.claim: "true"
              lightweight.claim: "false"
              access.token.claim: "true"
              claim.name: roles
              jsonType.label: JSON
              usermodel.clientRoleMapping.clientId: grafana-oauth
    users:
      - username: service-account-opencenter
        enabled: true
        serviceAccountClientId: opencenter
        realmRoles:
          - default-roles-opencenter
        groups:
          - /read-only
      - username: oc.admin
        enabled: true
        email: {{ $realmAdminEmail }}
        emailVerified: true
        firstName: Admin
        lastName: User
        # The realm defines an `admin` realm role whose privileges are its
        # client-role composites (manage-users, manage-realm, query-realms,
        # impersonation, ...). Before this grant no user and no group held it --
        # verified on a live cluster: zero users, zero groups. Granting it to
        # oc.admin makes it a realm-scoped console administrator, so day-2 realm
        # operations no longer need the cluster-wide master-realm credential.
        # The grant is unconditional: it does not depend on a credential being
        # configured, and no group carries role mappings, so this is the only
        # path by which the role reaches anybody.
        realmRoles:
          - admin
        groups:
          - /cluster-admins
        # The credential is emitted only when secrets.keycloak.realm_admin_password
        # holds a real value, and then only as a placeholder resolved from the
        # keycloak-namespace Secret. A literal password here would ship in this
        # repository and be public on every cluster. With no password set the user
        # is still created (so /cluster-admins group mapping and RBAC keep working)
        # but cannot log in, which is the safe default. Note the import runs with
        # --override=false and applies a credential only when creating the user, so
        # neither a later value change nor a re-deploy resets an existing password,
        # including one changed at forced first login.
        {{- if keycloakRealmAdminConfigured }}
        credentials:
          - type: password
            temporary: true
            value: "${OC_ADMIN_PASSWORD}"
        {{- end }}
    browserSecurityHeaders:
      contentSecurityPolicyReportOnly: ""
      xContentTypeOptions: nosniff
      referrerPolicy: no-referrer
      xRobotsTag: none
      xFrameOptions: SAMEORIGIN
      contentSecurityPolicy: frame-src 'self'; frame-ancestors 'self'; object-src 'none';
      strictTransportSecurity: max-age=31536000; includeSubDomains
