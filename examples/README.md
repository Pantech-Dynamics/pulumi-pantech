# Examples

Each folder is a complete Pulumi program with the same five examples: a web server configured with user data, a custom
image, Managed Valkey, Pantech Tunnel with an enrollment credential, and an HTTPS load balancer behind Cloudflare with
the web application firewall. They also declare an alert rule of Monitoring and alerts, which needs Pantech Pro.

| Folder | Language |
|---|---|
| [typescript](typescript) | TypeScript (Node.js) |
| [python](python) | Python |
| [go](go) | Go |

## Running one

These programs create billable resources. Read them first, and remove what you do not need.

```bash
cd typescript                     # or python, or go
pulumi stack init dev
pulumi config set --secret pantech:apiKey PAN_...
pulumi config set sshPublicKey "$(cat ~/.ssh/id_ed25519.pub)"
pulumi config set --secret valkeyPassword "$(openssl rand -base64 24)"
pulumi up
```

Destroy everything with `pulumi destroy` when you are done.

## Testing without an account

The Python and Go programs include tests that run with Pulumi mocks, so they need no API key and create nothing:

```bash
cd python && python -m pip install -r requirements.txt && python -m unittest test_main.py
cd go && go test ./...
```
