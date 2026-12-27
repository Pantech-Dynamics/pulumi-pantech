# Security policy

## Reporting a vulnerability

Please report security vulnerabilities privately by email to
[info@pantechdynamics.com](mailto:info@pantechdynamics.com). **Do not open a public GitHub issue, discussion or pull
request** for a suspected vulnerability.

Include the provider version (`pulumi plugin ls`), your Pulumi CLI version, the SDK language, a description of the
issue and its impact, and steps or a minimal program to reproduce it. We will acknowledge your report within three
business days, keep you informed while we work on a fix, and credit you in the release notes if you would like. Please
give us a reasonable amount of time to release a fix before any public disclosure.

Never include real API keys, stack state or customer data in a report. If a key may have been exposed, revoke it in the
Pantech console straight away.

## Supported versions

Security fixes are made in the latest release.

## How the provider handles your data

- **API key.** Read from the `pantech:apiKey` stack setting (store it with `pulumi config set --secret`) or from the
  `PANTECH_API_KEY` environment variable. It is a Pulumi secret, so it is encrypted in the stack's state and hidden in
  CLI output. It is sent only to the configured API address, only in the `Authorization` header, over HTTPS with
  certificates verified. Keep `pantech:baseUrl` unset, or set it to an `https://` address: a plain `http://` address
  would send the key unencrypted. Use a key made for Pulumi alone, with an expiry, so it can be revoked without
  affecting anything else.
- **Secrets in state.** Pulumi stores the inputs and outputs of every resource in the stack's state. Every sensitive
  value is marked as a Pulumi secret and encrypted there: instance `userData`, database passwords (`passwordWo`),
  tunnel credential `secret`, `enrollmentCode` and `loginCommand`, generated SSH `privateKey`, object storage
  `secretAccessKey`, registry token `secret`, function `key`, `secretEnvironment` and secret `value`, webhook
  `secret`, Kubernetes `kubeConfig`, imported certificate `privateKeyPem`, exported certificate private keys and
  domain `contact` details. Anyone who can decrypt a stack's state can read them: limit who can access your stacks,
  use a secrets provider you control, and prefer fetching real secrets at boot over writing them into `userData`.
- **Values shown once.** Some secrets (tunnel credential secrets, generated passwords, object storage secret keys) are
  returned by the API only when they are created, so they exist only in your stack's state. Where you can, use the
  safer option the resource offers, such as `enrollment: true` on `TunnelCredential`, which keeps the long-lived secret
  off your machine and out of state entirely.
- **Logging.** The provider never logs secret values. Pulumi's own verbose logs (`-v` with `--logtostderr`) can include
  request details; do not share them publicly.

## Supply chain

- Release binaries are built by GitHub Actions from a tagged commit, with every action pinned to a commit SHA, and
  published with a SHA-256 checksums file.
- npm packages are published with provenance; Python packages are published with PyPI trusted publishing.
- Dependencies are checked with `govulncheck`, `npm audit` and `pip-audit` before each release.
