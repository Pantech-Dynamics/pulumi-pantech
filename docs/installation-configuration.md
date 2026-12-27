---
title: Pantech Installation & Configuration
meta_desc: Information on how to install and configure the Pantech provider for Pulumi.
layout: package
---

## Installation

The Pantech provider is available as a package in these Pulumi languages:

* JavaScript/TypeScript: [`@pantechdynamic/pulumi`](https://www.npmjs.com/package/@pantechdynamic/pulumi)
* Python: [`pulumi_pantech`](https://pypi.org/project/pulumi_pantech/)
* Go: [`github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech`](https://pkg.go.dev/github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech)

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```bash
npm install @pantechdynamic/pulumi
```

{{% /choosable %}}

{{% choosable language python %}}

```bash
pip install pulumi_pantech
```

{{% /choosable %}}

{{% choosable language go %}}

```bash
go get github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech
```

{{% /choosable %}}

{{< /chooser >}}

### Provider binary

Pulumi downloads the provider plugin automatically from the project's GitHub releases the first time a program uses
it. To install it ahead of time, for example when building a CI image:

```bash
pulumi plugin install resource pantech <version> \
  --server github://api.github.com/Pantech-Dynamics/pulumi-pantech
```

Each release publishes a `checksums.txt` file with the SHA-256 of every archive, so you can verify a download you make
yourself.

## Create an API key

The provider signs in with a Pantech API key, which you create in the Pantech console.

* Use a key **made for Pulumi alone**, with an expiry, so you can revoke it without affecting anything else.
* A **Read and write** key is needed to create, change and delete resources. A **Read only** key is enough for
  programs that only call functions such as `getImages` or `getRateCard`.
* In CI, use a separate key per pipeline and store it in the CI system's secret store.

## Configuration

Set the API key as an encrypted stack setting. This is the recommended way: the key is stored encrypted in
`Pulumi.<stack>.yaml` and is never shown in output.

```bash
pulumi config set --secret pantech:apiKey PAN_...
```

Or set it in the environment, which suits CI and keeps it out of the project folder entirely:

```bash
export PANTECH_API_KEY=PAN_...
```

A stack setting wins over the environment. These settings are available:

| Setting | Environment variable | Required | Description |
|---|---|---|---|
| `pantech:apiKey` | `PANTECH_API_KEY` | Yes | The API key, starting with `PAN_`. Always a secret. |
| `pantech:baseUrl` | `PANTECH_BASE_URL` | No | The API address, including the `/public/v1` prefix. Defaults to `https://api.pantechdynamics.com/public/v1`; leave it unset. |
| `pantech:requestTimeout` | `PANTECH_REQUEST_TIMEOUT` | No | How long one API request may take, as a duration such as `90s` or `2m`. Defaults to `60s`. |

The `PANTECHDYNAMICS_API_KEY`, `PANTECHDYNAMICS_BASE_URL` and `PANTECHDYNAMICS_REQUEST_TIMEOUT` names used by the
Terraform provider work too, so one environment can serve both tools.

`requestTimeout` limits a single API call; a call that times out is retried where it is safe to, so one call can take
up to three times as long. It does not limit how long Pulumi waits for a resource to become ready: set that per
resource with the `timeouts` argument where a resource has one (for example `timeouts: { create: "60m" }` on an
`Image`), or with Pulumi's `customTimeouts` resource option.

### Several accounts or keys in one program

Create explicit provider instances and pass them to resources:

{{< chooser language "typescript,python,go" >}}

{{% choosable language typescript %}}

```typescript
import * as pulumi from "@pulumi/pulumi";
import * as pantech from "@pantechdynamic/pulumi";

const config = new pulumi.Config();
const production = new pantech.Provider("production", {
    apiKey: config.requireSecret("productionApiKey"),
});

new pantech.SshKey("admin", { name: "admin", publicKey: config.require("sshPublicKey") }, { provider: production });
```

{{% /choosable %}}

{{% choosable language python %}}

```python
import pulumi
import pulumi_pantech as pantech

config = pulumi.Config()
production = pantech.Provider("production", api_key=config.require_secret("productionApiKey"))

pantech.SshKey(
    "admin",
    name="admin",
    public_key=config.require("sshPublicKey"),
    opts=pulumi.ResourceOptions(provider=production),
)
```

{{% /choosable %}}

{{% choosable language go %}}

```go
cfg := config.New(ctx, "")
production, err := pantech.NewProvider(ctx, "production", &pantech.ProviderArgs{
	ApiKey: cfg.RequireSecret("productionApiKey"),
})
if err != nil {
	return err
}
_, err = pantech.NewSshKey(ctx, "admin", &pantech.SshKeyArgs{
	Name:      pulumi.String("admin"),
	PublicKey: pulumi.String(cfg.Require("sshPublicKey")),
}, pulumi.Provider(production))
```

{{% /choosable %}}

{{< /chooser >}}

## Keeping your stacks safe

* **State holds secrets.** Pulumi stores the inputs and outputs of every resource in the stack's state. The provider
  marks sensitive values as secrets so they are encrypted there: the API key, instance `userData`, database passwords,
  tunnel credential secrets, enrollment codes and login commands, generated SSH private keys, object storage secret
  keys, registry tokens, function keys and secrets, webhook signing secrets, Kubernetes `kubeConfig`, certificate
  private keys and domain contact details. Anyone who can decrypt the state can read them, so limit access to your
  stacks and use a secrets provider you control.
* **Prefer options that keep secrets out of state**, such as `enrollment: true` on `TunnelCredential`, and fetch
  application secrets at boot instead of writing them into `userData`.
* **Use `https://` only.** Leave `baseUrl` unset; a plain `http://` address would send your API key unencrypted.
* **Protect what you cannot recreate.** Use Pulumi's `protect` resource option, and `deletionProtection` on databases,
  for resources whose loss would hurt.

## Errors and how to fix them

| Message | Cause | Fix |
|---|---|---|
| `Missing api_key` | No key in the stack settings or the environment. | `pulumi config set --secret pantech:apiKey PAN_...`, or export `PANTECH_API_KEY`. |
| `401` / the key is missing or invalid | The key was revoked, expired or mistyped. | Create a new key and set it again. |
| `403` / not allowed | The key is read only, or your role lacks the permission. | Use a Read and write key, or ask an owner or admin for the permission named in the message. |
| `404 GATEWAY_NO_ROUTE` on every call | `baseUrl` is wrong. | Unset `pantech:baseUrl` and `PANTECH_BASE_URL`. |
| A product "not enabled for your organization" | The product is still rolling out. | Contact Pantech support to request access. |
| Calls time out | The API took longer than `requestTimeout`. | Raise it, for example `pulumi config set pantech:requestTimeout 2m`. |

## Changes made outside Pulumi

Pulumi compares your program with its state, not with the live account. Run `pulumi up --refresh` (or
`pulumi refresh`) to read the current state of every resource first, so changes made in the console or the API show up
before Pulumi applies yours.

## Importing existing resources

Every resource can be imported by its Pantech id. The registry page of each resource shows the exact command, such as:

```bash
pulumi import pantech:index/instance:Instance web vm_0123456789
```

Values the API shows only once (generated secrets and passwords) are empty after an import.
