# Contributing

Thanks for helping improve the Pantech resource provider for Pulumi. This guide explains how the repository is laid
out, how to build and test it, and how releases work.

## How the provider is built

The provider is generated from the
[Pantech Terraform provider](https://github.com/Pantech-Dynamics/terraform-provider-pantechdynamics) with the
[Pulumi Terraform Bridge](https://github.com/pulumi/pulumi-terraform-bridge). Resource behaviour, validation and API
calls all live in the Terraform provider; this repository maps it to Pulumi names, marks secrets, rewords the docs for
Pulumi users and generates the SDKs.

```
provider/
  resources.go                      mapping: tokens, secrets, configuration, SDK package names
  docs.go                           rewording of upstream docs for Pulumi users
  *_test.go                         mapping, schema, wording and in-process provider tests
  cmd/pulumi-tfgen-pantech/         code generator (schema and SDKs)
  cmd/pulumi-resource-pantech/      the provider plugin; schema.json is generated
sdk/
  nodejs/  python/  go/pantech/     generated SDKs: never edit by hand
docs/                               Pulumi Registry pages
examples/                           example programs
```

Resources and data sources are mapped automatically: `pantechdynamics_load_balancer` becomes
`pantech:index/loadBalancer:LoadBalancer` (`pantech.LoadBalancer` in code) and the `pantechdynamics_image` data source
becomes the `pantech.getImage` function. A test fails if the Terraform provider gains a resource that is not mapped.

## Prerequisites

- Go (the version in `provider/go.mod`)
- Node.js 20 or later with npm
- Python 3.9 or later
- The Pulumi CLI, to run examples
- `golangci-lint`, for `make lint`

## Building

```bash
make tfgen        # regenerate provider/cmd/pulumi-resource-pantech/schema.json
make provider     # build bin/pulumi-resource-pantech
make build_sdks   # regenerate and build the Node.js, Python and Go SDKs
make test         # run the provider tests
```

Code generation works offline and never downloads plugins. Commit the regenerated `schema.json`,
`bridge-metadata.json` and `sdk/` together with the change that caused them; the tests fail when the committed schema
does not match the provider.

The docs inside the schema come from the Terraform provider's `docs/` folder. Go finds them in its module cache; to use
a local checkout instead, set `PANTECH_TF_REPO=/path/to/terraform-provider-pantechdynamics`.

## Working against a local Terraform provider

`provider/go.mod` requires a released version of the Terraform provider. Never commit a `replace` directive that
points at a local path. To build against a local checkout, use a Go workspace file kept **outside** this repository:

```bash
scripts/dev-workspace.sh /path/to/terraform-provider-pantechdynamics ../pulumi-pantech.work
export GOWORK=$PWD/../pulumi-pantech.work
make tfgen provider test
unset GOWORK
```

The script only writes the workspace file you name; `go.work` files inside the repository are ignored by git.

The bridge needs the Terraform provider's constructor from a package outside `internal/`:
`github.com/Pantech-Dynamics/terraform-provider-pantechdynamics/provider`, with
`func New(version string) func() provider.Provider`.

## Updating to a new Terraform provider release

1. Bump `github.com/Pantech-Dynamics/terraform-provider-pantechdynamics` in `provider/go.mod` and run
   `cd provider && go mod tidy`.
2. Run `make tfgen build_sdks test`.
3. If a test reports a new secret-looking field, add it to `secretResourceFields` or `secretDataSourceFields` in
   `provider/resources.go`. If it reports leftover Terraform wording, add a rewrite in `provider/docs.go`.
4. Add a `CHANGELOG.md` entry.

## Pull requests

- Keep each pull request to one change and explain why it is needed.
- Run `make test` and `make lint` before you push, and include the regenerated files.
- Never commit API keys, stack state or `Pulumi.<stack>.yaml` files with real values.

## Releases

Releases are made by pushing a tag `vX.Y.Z` on `main`. The release workflow builds the plugin for Linux, macOS and
Windows with GoReleaser, creates the GitHub release with checksums, publishes the npm and PyPI packages, and tags the
Go SDK as `sdk/vX.Y.Z`.
