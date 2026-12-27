# Pantech Resource Provider

The Pantech resource provider for [Pulumi](https://www.pulumi.com) lets you create and manage
[Pantech](https://pantechdynamics.com) cloud resources (instances, custom images, managed databases including Valkey,
load balancers with a web application firewall, Pantech Tunnel, DNS, object storage, Kubernetes and more) from
TypeScript, JavaScript, Python and Go.

It is built from the official
[Pantech Terraform provider](https://github.com/Pantech-Dynamics/terraform-provider-pantechdynamics), so every
resource and data source there is available here, with the same behaviour and the same API rules.

> **Status: pre-release.** The first release (0.1.0) is being prepared. Until it is published, the packages below
> cannot be installed from npm, PyPI or the Go proxy.

## Installing

The provider has an SDK for each language and a plugin binary that Pulumi downloads by itself the first time a
program uses it.

### Node.js (TypeScript or JavaScript)

```bash
npm install @pantechdynamic/pulumi
```

### Python

```bash
pip install pulumi_pantech
```

### Go

```bash
go get github.com/Pantech-Dynamics/pulumi-pantech/sdk/go/pantech
```

### The plugin binary

`pulumi up` installs the plugin automatically from this repository's GitHub releases. To install it by hand, for
example on a machine without internet access to GitHub during deploys:

```bash
pulumi plugin install resource pantech 0.1.0 \
  --server github://api.github.com/Pantech-Dynamics/pulumi-pantech
```

## Configuration

The provider needs an API key, which you create in the Pantech console. Use a key made for Pulumi alone,
with an expiry, so you can revoke it without affecting anything else. A **Read and write** key is needed to create
resources; a **Read only** key is enough for programs that only look things up.

Store the key as an encrypted Pulumi secret (recommended):

```bash
pulumi config set --secret pantech:apiKey PAN_...
```

or provide it in the environment, which suits CI:

```bash
export PANTECH_API_KEY=PAN_...
```

| Setting | Environment variable | Default | What it does |
|---|---|---|---|
| `pantech:apiKey` (secret) | `PANTECH_API_KEY` | none, required | API key, starting with `PAN_`. |
| `pantech:baseUrl` | `PANTECH_BASE_URL` | `https://api.pantechdynamics.com/public/v1` | API address. Leave it unset. |
| `pantech:requestTimeout` | `PANTECH_REQUEST_TIMEOUT` | `60s` | How long one API request may take, such as `90s`. |

The `PANTECHDYNAMICS_*` names used by the Terraform provider work too.

## Example

```typescript
import * as fs from "fs";
import * as pantech from "@pantechdynamic/pulumi";

const admin = new pantech.SshKey("admin", {
    name: "admin",
    publicKey: fs.readFileSync(`${process.env.HOME}/.ssh/id_ed25519.pub`, "utf8"),
});

const web = new pantech.Instance("web", {
    name: "web-1",
    planSlug: "individual",
    imageSlug: "ubuntu-24-04",
    region: "af-abj",
    sshKeyId: admin.id,
    // Runs once, on first boot. Pulumi stores it as an encrypted secret.
    userData: fs.readFileSync("cloud-init.yaml", "utf8"),
});

export const publicIp = web.publicIpv4;
```

Full guides with Python and Go versions, and examples for custom images, Managed Valkey, Pantech Tunnel and HTTPS load
balancers with a web application firewall, are in [docs/_index.md](docs/_index.md) and
[docs/installation-configuration.md](docs/installation-configuration.md).

## Secrets and state

Pulumi stores what it manages in the stack's state. The provider marks every sensitive value as a **Pulumi secret**,
so it is encrypted in the state and hidden in CLI output: the API key, instance `userData`, database passwords,
tunnel credential secrets, enrollment codes and login commands, generated SSH private keys, object storage secret keys,
registry tokens, function keys and secrets, webhook signing secrets, Kubernetes `kubeConfig`, imported certificate
private keys and domain contact details. Anyone who can decrypt a stack's state can read these values, so limit who
can access your stacks and use a secrets provider you control.

## Reference

The full list of resources and functions, with every argument, is in the generated SDKs and in the Pulumi package
schema at [provider/cmd/pulumi-resource-pantech/schema.json](provider/cmd/pulumi-resource-pantech/schema.json).

## Contributing and security

- [CONTRIBUTING.md](CONTRIBUTING.md) explains how to build and test the provider.
- [SECURITY.md](SECURITY.md) explains how to report a vulnerability. Please do not open public issues for security
  problems.

## License

Apache License 2.0, see [LICENSE](LICENSE). This provider includes the Pantech Terraform provider, which is licensed
under the Mozilla Public License 2.0; see [NOTICE](NOTICE).
