---
title: Pantech
meta_desc: Provides an overview of the Pantech Provider for Pulumi.
layout: package
---

The Pantech provider lets you create and manage [Pantech](https://pantechdynamics.com) cloud resources with Pulumi, in
TypeScript, JavaScript, Python or Go: instances with first-boot user data, custom images, managed databases (PostgreSQL,
MySQL, MariaDB and Valkey), load balancers with a web application firewall, Pantech Tunnel, networks and firewalls, DNS,
domains, certificates, object storage, container registry, Kubernetes with cost insights, functions, IAM, Monitoring
and alerts and more.

The provider is built from the official Pantech Terraform provider, so it offers every resource and data source of it,
with the same validation and the same API behaviour. Data sources are functions here: the `pantechdynamics_images` data
source is `pantech.getImages()`.

Before you start, [install and configure the provider](./installation-configuration). Every example below assumes the
API key is set with `pulumi config set --secret pantech:apiKey PAN_...` or in `PANTECH_API_KEY`.

## What you should know first

- **Secrets are encrypted, but they are in your state.** Pulumi keeps what it manages in the stack's state. The
  provider marks sensitive values (user data, passwords, credential secrets, private keys) as Pulumi secrets, so they
  are encrypted there and hidden in output. Anyone who can decrypt the state can still read them, so restrict access to
  your stacks, and prefer options that keep secrets out of state entirely (shown below where they exist).
- **Names are explicit.** Pantech names often become host names or must be unique, so the provider does not invent
  names: set `name` on every resource.
- **Changes made outside Pulumi.** Run `pulumi up --refresh` (or `pulumi refresh`) to see changes someone made in the
  console or the API before Pulumi changes anything.
- **Some products must be enabled for your organization** (for example Managed Valkey, custom images and Pantech Tunnel
  while they roll out). A resource for a product that is not enabled fails with a message that says so.

## Example: a web server configured on first boot

`userData` is a cloud-init file or script that runs once, on the instance's first boot, after Pantech's own setup. It
is the simplest way to get a server that is ready to serve as soon as it starts.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
import * as fs from "fs";
import * as pulumi from "@pulumi/pulumi";
import * as pantech from "@pantechdynamic/pulumi";

const config = new pulumi.Config();

// The SSH key you log in with. Images have no password login.
const admin = new pantech.SshKey("admin", {
    name: "admin",
    publicKey: config.require("sshPublicKey"),
});

const web = new pantech.Instance("web", {
    name: "web-1",
    planSlug: "individual",
    imageSlug: "ubuntu-24-04",
    region: "af-abj",
    sshKeyId: admin.id,
    userData: fs.readFileSync("cloud-init.yaml", "utf8"),
});

export const webIp = web.publicIpv4;
```

{{% /choosable %}}

{{% choosable language python %}}

```python
from pathlib import Path

import pulumi
import pulumi_pantech as pantech

config = pulumi.Config()

# The SSH key you log in with. Images have no password login.
admin = pantech.SshKey("admin", name="admin", public_key=config.require("sshPublicKey"))

web = pantech.Instance(
    "web",
    name="web-1",
    plan_slug="individual",
    image_slug="ubuntu-24-04",
    region="af-abj",
    ssh_key_id=admin.id,
    user_data=Path("cloud-init.yaml").read_text(),
)

pulumi.export("web_ip", web.public_ipv4)
```

{{% /choosable %}}

{{% choosable language go %}}

```go
package main

import (
	"os"

	"github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func main() {
	pulumi.Run(func(ctx *pulumi.Context) error {
		cfg := config.New(ctx, "")
		userData, err := os.ReadFile("cloud-init.yaml")
		if err != nil {
			return err
		}
		// The SSH key you log in with. Images have no password login.
		admin, err := pantech.NewSshKey(ctx, "admin", &pantech.SshKeyArgs{
			Name:      pulumi.String("admin"),
			PublicKey: pulumi.String(cfg.Require("sshPublicKey")),
		})
		if err != nil {
			return err
		}
		web, err := pantech.NewInstance(ctx, "web", &pantech.InstanceArgs{
			Name:      pulumi.String("web-1"),
			PlanSlug:  pulumi.String("individual"),
			ImageSlug: pulumi.String("ubuntu-24-04"),
			Region:    pulumi.String("af-abj"),
			SshKeyId:  admin.ID(),
			UserData:  pulumi.String(string(userData)),
		})
		if err != nil {
			return err
		}
		ctx.Export("webIp", web.PublicIpv4)
		return nil
	})
}
```

{{% /choosable %}}

{{< /chooser >}}

`cloud-init.yaml`:

```yaml
#cloud-config
package_update: true
packages:
  - nginx
runcmd:
  - systemctl enable --now nginx
```

What happens: Pulumi creates the key and the instance; on first boot the instance installs and starts nginx. User data
is at most 10 KiB and must start with `#cloud-config`, `#!` (a script), `#cloud-boothook`, `## template: jinja` or
`Content-Type: multipart/mixed`. It is not for Windows images. Changing `userData` later replaces the instance, because
it only ever runs on the first boot.

**Keep real secrets out of user data.** It is encrypted in your state, but it is a long-lived copy. Have the script
fetch secrets at boot from your secret store instead.

## Example: a custom image to launch identical servers

A custom image is a copy of a configured server's disk. Build and configure one server, stop it, image it, and launch as
many identical servers from the image as you need, without repeating the setup on each.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
// Set up by user data, then kept stopped: an image is made from a stopped instance.
const builder = new pantech.Instance("builder", {
    name: "image-builder",
    planSlug: "individual",
    imageSlug: "ubuntu-24-04",
    region: "af-abj",
    sshKeyId: admin.id,
    userData: fs.readFileSync("cloud-init.yaml", "utf8"),
    desiredState: "stopped",
});

const golden = new pantech.Image("golden", {
    name: "web-golden",
    description: "Ubuntu 24.04 + nginx",
    sourceInstanceId: builder.id,
    timeouts: { create: "60m" },
});

// A custom image launches only in the region it was made in.
const fromImage = new pantech.Instance("from-image", {
    name: "web-2",
    planSlug: "individual",
    imageId: golden.id,
    region: "af-abj",
    sshKeyId: admin.id,
});
```

{{% /choosable %}}

{{% choosable language python %}}

```python
# Set up by user data, then kept stopped: an image is made from a stopped instance.
builder = pantech.Instance(
    "builder",
    name="image-builder",
    plan_slug="individual",
    image_slug="ubuntu-24-04",
    region="af-abj",
    ssh_key_id=admin.id,
    user_data=Path("cloud-init.yaml").read_text(),
    desired_state="stopped",
)

golden = pantech.Image(
    "golden",
    name="web-golden",
    description="Ubuntu 24.04 + nginx",
    source_instance_id=builder.id,
    timeouts=pantech.ImageTimeoutsArgs(create="60m"),
)

# A custom image launches only in the region it was made in.
from_image = pantech.Instance(
    "from-image",
    name="web-2",
    plan_slug="individual",
    image_id=golden.id,
    region="af-abj",
    ssh_key_id=admin.id,
)
```

{{% /choosable %}}

{{% choosable language go %}}

```go
// Set up by user data, then kept stopped: an image is made from a stopped instance.
builder, err := pantech.NewInstance(ctx, "builder", &pantech.InstanceArgs{
	Name:         pulumi.String("image-builder"),
	PlanSlug:     pulumi.String("individual"),
	ImageSlug:    pulumi.String("ubuntu-24-04"),
	Region:       pulumi.String("af-abj"),
	SshKeyId:     admin.ID(),
	UserData:     pulumi.String(string(userData)),
	DesiredState: pulumi.String("stopped"),
})
if err != nil {
	return err
}
golden, err := pantech.NewImage(ctx, "golden", &pantech.ImageArgs{
	Name:             pulumi.String("web-golden"),
	Description:      pulumi.String("Ubuntu 24.04 + nginx"),
	SourceInstanceId: builder.ID(),
	Timeouts:         &pantech.ImageTimeoutsArgs{Create: pulumi.String("60m")},
})
if err != nil {
	return err
}
// A custom image launches only in the region it was made in.
_, err = pantech.NewInstance(ctx, "from-image", &pantech.InstanceArgs{
	Name:     pulumi.String("web-2"),
	PlanSlug: pulumi.String("individual"),
	ImageId:  golden.ID(),
	Region:   pulumi.String("af-abj"),
	SshKeyId: admin.ID(),
})
```

{{% /choosable %}}

{{< /chooser >}}

**Before you image a server, remove anything that must not be copied to every server made from it**: secrets, shell
history, temporary credentials. Everything on the disk is in the image. To image a running server without stopping it,
set `sourceSnapshotId` to a `pantech.Snapshot` of its main disk instead of `sourceInstanceId`.

## Example: Managed Valkey for caches, sessions and queues

Valkey is an in-memory key-value store that speaks the Redis protocol. Put it in a private network so only your servers
can reach it.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
const network = new pantech.Network("main", { name: "main", cidr: "10.0.0.0/16" });
const data = new pantech.Subnet("data", { networkId: network.id, name: "data", cidr: "10.0.2.0/24" });

const cache = new pantech.Database("cache", {
    name: "sessions",
    engine: "valkey",
    version: "8",
    planSlug: "starter",
    zoneId: "af-abj-2",
    subnetId: data.id,
    accessRules: ["10.0.0.0/16"],
    // "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
    evictionPolicy: "allkeys-lru",
    // pulumi config set --secret valkeyPassword <16 to 128 characters>
    passwordWo: config.requireSecret("valkeyPassword"),
    passwordWoVersion: 1, // increase it whenever you change the password
});

export const cacheUri = cache.connectionUri; // rediss://dbadmin@<host>:6379/0, without the password
```

{{% /choosable %}}

{{% choosable language python %}}

```python
network = pantech.Network("main", name="main", cidr="10.0.0.0/16")
data = pantech.Subnet("data", network_id=network.id, name="data", cidr="10.0.2.0/24")

cache = pantech.Database(
    "cache",
    name="sessions",
    engine="valkey",
    version="8",
    plan_slug="starter",
    zone_id="af-abj-2",
    subnet_id=data.id,
    access_rules=["10.0.0.0/16"],
    # "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
    eviction_policy="allkeys-lru",
    # pulumi config set --secret valkeyPassword <16 to 128 characters>
    password_wo=config.require_secret("valkeyPassword"),
    password_wo_version=1,  # increase it whenever you change the password
)

pulumi.export("cache_uri", cache.connection_uri)
```

{{% /choosable %}}

{{% choosable language go %}}

```go
network, err := pantech.NewNetwork(ctx, "main", &pantech.NetworkArgs{
	Name: pulumi.String("main"),
	Cidr: pulumi.String("10.0.0.0/16"),
})
if err != nil {
	return err
}
data, err := pantech.NewSubnet(ctx, "data", &pantech.SubnetArgs{
	NetworkId: network.ID(),
	Name:      pulumi.String("data"),
	Cidr:      pulumi.String("10.0.2.0/24"),
})
if err != nil {
	return err
}
cache, err := pantech.NewDatabase(ctx, "cache", &pantech.DatabaseArgs{
	Name:        pulumi.String("sessions"),
	Engine:      pulumi.String("valkey"),
	Version:     pulumi.String("8"),
	PlanSlug:    pulumi.String("starter"),
	ZoneId:      pulumi.String("af-abj-2"),
	SubnetId:    data.ID(),
	AccessRules: pulumi.StringArray{pulumi.String("10.0.0.0/16")},
	// "allkeys-lru" for a cache; keep the default "noeviction" for job queues.
	EvictionPolicy: pulumi.String("allkeys-lru"),
	// pulumi config set --secret valkeyPassword <16 to 128 characters>
	PasswordWo:        cfg.RequireSecret("valkeyPassword"),
	PasswordWoVersion: pulumi.Int(1), // increase it whenever you change the password
})
if err != nil {
	return err
}
ctx.Export("cacheUri", cache.ConnectionUri)
```

{{% /choosable %}}

{{< /chooser >}}

Connections use TLS (`rediss://`). The password is yours: choose it, keep it in your secret store, and give it to your
application from there. The API never returns it. To change it, set a new `passwordWo` **and** increase
`passwordWoVersion` in the same update; changing only the password does nothing. The SQL-only features (pooling,
extensions, read replicas and so on) are refused on Valkey.

## Example: Pantech Tunnel, a public address for a private machine

A tunnel gives a service on a machine with no public IP (a laptop, a server behind a router, a private instance) a
public HTTPS address, without opening any inbound port. The `pantech-tunnel` client on the machine makes an outbound
connection to Pantech, and requests travel down it.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
const tunnel = new pantech.Tunnel("app", { name: "my-app", description: "Staff dashboard" });

// Recommended: a one-time login code, valid 15 minutes, typed on the machine.
// The long-lived secret is then made on the machine and never enters Pulumi state.
const laptop = new pantech.TunnelCredential("laptop", { name: "dev-laptop", enrollment: true });

export const tunnelUrl = tunnel.url;
export const tunnelRunCommand = tunnel.runCommand;
export const tunnelLoginCode = laptop.enrollmentCode; // a secret
```

{{% /choosable %}}

{{% choosable language python %}}

```python
tunnel = pantech.Tunnel("app", name="my-app", description="Staff dashboard")

# Recommended: a one-time login code, valid 15 minutes, typed on the machine.
# The long-lived secret is then made on the machine and never enters Pulumi state.
laptop = pantech.TunnelCredential("laptop", name="dev-laptop", enrollment=True)

pulumi.export("tunnel_url", tunnel.url)
pulumi.export("tunnel_run_command", tunnel.run_command)
pulumi.export("tunnel_login_code", laptop.enrollment_code)  # a secret
```

{{% /choosable %}}

{{% choosable language go %}}

```go
tunnel, err := pantech.NewTunnel(ctx, "app", &pantech.TunnelArgs{
	Name:        pulumi.String("my-app"),
	Description: pulumi.String("Staff dashboard"),
})
if err != nil {
	return err
}
// Recommended: a one-time login code, valid 15 minutes, typed on the machine.
// The long-lived secret is then made on the machine and never enters Pulumi state.
laptop, err := pantech.NewTunnelCredential(ctx, "laptop", &pantech.TunnelCredentialArgs{
	Name:       pulumi.String("dev-laptop"),
	Enrollment: pulumi.Bool(true),
})
if err != nil {
	return err
}
ctx.Export("tunnelUrl", tunnel.Url)
ctx.Export("tunnelRunCommand", tunnel.RunCommand)
ctx.Export("tunnelLoginCode", laptop.EnrollmentCode) // a secret
```

{{% /choosable %}}

{{< /chooser >}}

Then, on the machine, within 15 minutes:

```bash
pulumi stack output tunnelLoginCode --show-secrets   # on your workstation
pantech-tunnel login --code <code>                   # on the machine
pantech-tunnel http 3000 --name my-app               # serve local port 3000; see tunnelRunCommand
```

**Why enrollment:** without it, the API returns a long-lived secret once, at creation, and Pulumi has to keep it in
state. With `enrollment: true` only a short-lived code passes through Pulumi. For automation that cannot type a code (a
CI runner, a container), leave `enrollment` unset and pass `secret` to the machine through your secret store.
Destroying a credential revokes it and disconnects the clients that used it. To serve the tunnel on your own host name,
add a `pantech.TunnelDomain`.

## Example: an HTTPS load balancer behind Cloudflare, with the WAF

An HTTPS appliance load balancer ends TLS with a certificate Pantech issues and renews, and spreads requests across your
instances. The web application firewall inspects each request for common attacks (SQL injection, cross-site scripting
and others). Behind Cloudflare, `trustedProxies` makes the load balancer read the real visitor address from
Cloudflare's header, so rate limits, IP rules and the WAF apply to visitors rather than to Cloudflare, and
`cidrPresets` lets only Cloudflare connect.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
const certificate = new pantech.Certificate("shop", { names: ["shop.example.com"] });

const shop = new pantech.LoadBalancer("shop", {
    name: "shop",
    zoneId: "af-abj-1",
    protocol: "https",
    publicPort: 443,
    certificateId: certificate.id,
    redirectHttp: true,
    instanceIds: [web.id, fromImage.id],
    // The WAF must be enabled when the load balancer is created.
    waf: { mode: "detect", paranoia: 1 },
    trustedProxies: { preset: "cloudflare" },
    cidrPresets: ["cloudflare"],
    rateLimits: [{ pathPrefix: "/login", requests: 10, windowSeconds: 60 }],
});

export const shopAddress = shop.publicIpAddress;
```

{{% /choosable %}}

{{% choosable language python %}}

```python
certificate = pantech.Certificate("shop", names=["shop.example.com"])

shop = pantech.LoadBalancer(
    "shop",
    name="shop",
    zone_id="af-abj-1",
    protocol="https",
    public_port=443,
    certificate_id=certificate.id,
    redirect_http=True,
    instance_ids=[web.id, from_image.id],
    # The WAF must be enabled when the load balancer is created.
    waf=pantech.LoadBalancerWafArgs(mode="detect", paranoia=1),
    trusted_proxies=pantech.LoadBalancerTrustedProxiesArgs(preset="cloudflare"),
    cidr_presets=["cloudflare"],
    rate_limits=[pantech.LoadBalancerRateLimitArgs(path_prefix="/login", requests=10, window_seconds=60)],
)

pulumi.export("shop_address", shop.public_ip_address)
```

{{% /choosable %}}

{{% choosable language go %}}

```go
certificate, err := pantech.NewCertificate(ctx, "shop", &pantech.CertificateArgs{
	Names: pulumi.StringArray{pulumi.String("shop.example.com")},
})
if err != nil {
	return err
}
shop, err := pantech.NewLoadBalancer(ctx, "shop", &pantech.LoadBalancerArgs{
	Name:          pulumi.String("shop"),
	ZoneId:        pulumi.String("af-abj-1"),
	Protocol:      pulumi.String("https"),
	PublicPort:    pulumi.Int(443),
	CertificateId: certificate.ID(),
	RedirectHttp:  pulumi.Bool(true),
	InstanceIds:   pulumi.StringArray{web.ID(), fromImage.ID()},
	// The WAF must be enabled when the load balancer is created.
	Waf: &pantech.LoadBalancerWafArgs{
		Mode:     pulumi.String("detect"),
		Paranoia: pulumi.Int(1),
	},
	TrustedProxies: &pantech.LoadBalancerTrustedProxiesArgs{Preset: pulumi.String("cloudflare")},
	CidrPresets:    pulumi.StringArray{pulumi.String("cloudflare")},
	RateLimits: pantech.LoadBalancerRateLimitArray{
		&pantech.LoadBalancerRateLimitArgs{
			PathPrefix:    pulumi.String("/login"),
			Requests:      pulumi.Int(10),
			WindowSeconds: pulumi.Int(60),
		},
	},
})
if err != nil {
	return err
}
ctx.Export("shopAddress", shop.PublicIpAddress)
```

{{% /choosable %}}

{{< /chooser >}}

How to roll it out safely:

1. **Create it with `waf` set.** The WAF needs a load balancer built for it; adding it to an existing load balancer is
   refused.
2. **Start in `detect` mode.** Requests are logged, not blocked. Review the WAF events in the console and add
   `exclusions` (a path prefix and rule ids) for false positives, such as a CMS editor.
3. **Switch to `block`** once the events show only real attacks.
4. Point `shop.example.com` at `shopAddress` in Cloudflare, with the proxy on.

The targets receive plain HTTP on port 80 with `X-Forwarded-*` headers, and their security groups must allow it. The
WAF and country rules are billed per hour while they are on; rate limits, IP lists and trusted proxies are free. See the
`pantech.getRateCard()` function for current prices.

## Example: Monitoring and alerts, and what a Kubernetes cluster costs

An alert rule (part of Pantech Pro) tells people when something unusual happens in your organization, such as many
servers created in a short time, a spend spike, a sign-in from a new country or SSH open to the internet. Alerts only
tell: nothing is ever blocked or changed. Each type is one rule per organization, so a second rule of a type is refused
with an error that names the existing rule; import it with `pulumi import pantech:index/alertRule:AlertRule <name>
<type or id>`. Collection of a Kubernetes cluster's costs is on for every cluster until you turn it off, and
`getKubernetesClusterCosts` reads what each namespace or workload costs.

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
// Parameters left out keep their defaults (windowMinutes is 10 here).
const servers = new pantech.AlertRule("servers", {
    type: "vm_burst",
    parameters: { count: 10 },
    channels: { email: true, inbox: true, webhook: true },
    cooldownMinutes: 120,
});

const costs = pantech.getKubernetesClusterCostsOutput({ clusterId: cluster.id, groupBy: "workload" });

export const idleMinor = costs.idleMinor; // null when the nodes cannot be priced right now
```

{{% /choosable %}}

{{% choosable language python %}}

```python
# Parameters left out keep their defaults (window_minutes is 10 here).
servers = pantech.AlertRule(
    "servers",
    type="vm_burst",
    parameters={"count": 10},
    channels=pantech.AlertRuleChannelsArgs(email=True, inbox=True, webhook=True),
    cooldown_minutes=120,
)

costs = pantech.get_kubernetes_cluster_costs_output(cluster_id=cluster.id, group_by="workload")

pulumi.export("idle_minor", costs.idle_minor)  # null when the nodes cannot be priced right now
```

{{% /choosable %}}

{{% choosable language go %}}

```go
// Parameters left out keep their defaults (windowMinutes is 10 here).
_, err = pantech.NewAlertRule(ctx, "servers", &pantech.AlertRuleArgs{
	Type:       pulumi.String("vm_burst"),
	Parameters: pulumi.IntMap{"count": pulumi.Int(10)},
	Channels: &pantech.AlertRuleChannelsArgs{
		Email:   pulumi.Bool(true),
		Inbox:   pulumi.Bool(true),
		Webhook: pulumi.Bool(true),
	},
	CooldownMinutes: pulumi.Int(120),
})
if err != nil {
	return err
}
costs := pantech.GetKubernetesClusterCostsOutput(ctx, pantech.GetKubernetesClusterCostsOutputArgs{
	ClusterId: cluster.ID(),
	GroupBy:   pulumi.String("workload"),
})
ctx.Export("idleMinor", costs.IdleMinor()) // 0 when the nodes cannot be priced right now; check costs.Priced()
```

{{% /choosable %}}

{{< /chooser >}}

Removing a parameter from `parameters` puts it back to its default; `effectiveParameters` shows every parameter as
the rule uses it, and the `pantech.getAlertTypes()` function lists every type with its parameters, defaults and ranges. To stop collecting a cluster's costs, add a
`pantech.KubernetesCostInsights` with `enabled: false`; this removes the cluster's read-only cost add-on. Amounts are
in minor units of your currency (kobo, cents), excluding VAT.

## More examples

The [examples folder](https://github.com/Pantech-Dynamics/pulumi-pantech/tree/main/examples) has complete, runnable
programs in TypeScript, Python and Go with every example on this page. Every resource and function page in this
registry has its own examples and the full list of arguments.
