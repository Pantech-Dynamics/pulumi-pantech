# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

- Regenerated from the Terraform provider's 0.19.0 branch (`provider/go.mod` still pins v0.18.0 until 0.19.0 is
  released):
  - New resource `AlertRule`: a rule of Monitoring and alerts (part of Pantech Pro) that tells people when something
    unusual happens, such as many servers created or deleted, a spend spike or budget, a sign-in from a new country,
    failed sign-ins, an API key used from a new address, a team change, SSH or RDP open to the internet, or high
    outbound traffic. `enabled`, `parameters`, `channels` and `cooldownMinutes` change in place; `effectiveParameters`
    reports every parameter with its default. One rule per type per organization: a second one is refused with an
    error that names the existing rule to import (by id or by type). The type and each parameter are checked in
    preview against the catalogue the API publishes, and removing a parameter puts it back to its default. Without
    Pantech Pro it fails with "Pantech Pro required"; while a Pro renewal is unpaid and in grace, changes fail with
    "Pantech Pro renewal failed" and the date to renew by, and a refresh keeps the state with a warning.
  - New function `getAlertTypes`: every alert type with its parameters, defaults and ranges.
  - New resource `KubernetesCostInsights`: turns collection of a Kubernetes cluster's costs off (or on again) and
    reports how collection is going. Deleting it leaves the setting as it is.
  - New function `getKubernetesClusterCosts`: what a cluster's nodes cost over a window of days, split between
    namespaces or workloads, idle capacity and the cluster itself, with each day (`daily`) and a forecast.
  - `getAccessPolicy` mentions the new managed policy `pol_pantech_alerts_manager`; access policies accept
    `alerts:Read`, `alerts:Manage`, `kubernetes:ReadCosts` and `kubernetes:ManageInsights`.
  - The examples gain an `AlertRule`.
- `Function.runtime` accepts `go1.27` (Go 1.27); `go1.25` is deprecated but still deploys.
- Regenerated from the Terraform provider's 0.18.0 branch: `getDiskOfferings` takes `currency` and reports
  `monthlyPriceMinor`, `getInstance` reports `userDataPresent` and `customImageId`, and the `baseUrl` description
  says it must use https.
- Regenerated again from that branch: `Instance.app` reports `subnetId`, `subnetAccess`, `requiredSubnetRules`
  (`InstanceAppRequiredSubnetRule`: ports, source, suggested `number`, `present`) and `addedSubnetRuleIds` for a
  one-click app in a VPC subnet. A subnet rule admits traffic to every server in the subnet, so the platform never
  adds these rules by itself and the provider never asks it to: add them with `FirewallRule`, or through the API or
  CLI, which require you to acknowledge the subnet-wide effect. Deleting such an instance waits until the instance
  itself is gone. `TunnelCredential.loginCommand` never carries a secret (it stays secret), and a `TunnelDomain`
  whose host name is verified on another tunnel ends `failed`.

## [0.1.0] - unreleased

First release, built from version 0.18.0 of the Pantech Terraform provider.

### Added

- Every resource of the Terraform provider (51), including `Instance` with `userData`, custom `Image`,
  `Database` (PostgreSQL, MySQL, MariaDB and Valkey), `LoadBalancer` with WAF, rate limits, country rules and
  trusted proxies, `Tunnel`, `TunnelDomain` and `TunnelCredential`.
- Every data source as a function (42), including `getImage`, `getImages`, `getApps`, `getRateCard`,
  `getIpPreset`, `getTunnels`, `getTunnelSummary` and `getIamActions`.
- SDKs for Node.js (`@pantechdynamic/pulumi`), Python (`pulumi_pantech`) and Go
  (`github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech`).
- Configuration through `pantech:apiKey` (a secret) or `PANTECH_API_KEY`.
- Sensitive values (API key, user data, passwords, credential secrets, private keys and others) are Pulumi secrets.
- API calls identify themselves as `pulumi-pantech/<version>` in the User-Agent, ahead of the Terraform
  provider's own token. The API key must be sent over https: a plain-http `baseUrl` is refused except for
  `localhost`, `127.0.0.1` and `::1`.
