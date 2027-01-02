// Copyright 2026, Pantech Dynamics.
//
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

// Package pantech maps the Pantech Terraform provider into a Pulumi provider.
//
// Every Terraform resource becomes a Pulumi resource in the "index" module
// (pantechdynamics_instance -> pantech:index/instance:Instance) and every
// data source becomes a function (pantechdynamics_image ->
// pantech:index/getImage:getImage). Values that are sensitive upstream stay
// Pulumi secrets; the fields in secretResourceFields and
// secretDataSourceFields are forced to be secrets here as well, so they stay
// encrypted even if the upstream schema ever changes.
package pantech

import (
	"context"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	tfprovider "github.com/Pantech-Dynamics/terraform-provider-pantechdynamics/provider"
	pfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge/tokens"
	shim "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"
	pschema "github.com/pulumi/pulumi/pkg/v3/codegen/schema"

	// Allow embedding bridge-metadata.json in the provider.
	_ "embed"

	"github.com/Pantech-Dynamics/pulumi-pantech/provider/pkg/version"
)

const (
	// mainPkg is the package name in every registry and the first part of every token.
	mainPkg = "pantech"
	// mainMod is the single module that every resource and function lives in.
	mainMod = "index"
	// tfPrefix is the prefix of every Terraform type name in the upstream provider.
	tfPrefix = "pantechdynamics_"
)

//go:embed cmd/pulumi-resource-pantech/bridge-metadata.json
var metadata []byte

// secretResourceFields lists, per Terraform resource, the top-level fields
// that must always be Pulumi secrets: credentials, keys, passwords, boot
// scripts and personal data.
var secretResourceFields = map[string][]string{
	"pantechdynamics_instance":                 {"user_data"},
	"pantechdynamics_tunnel_credential":        {"secret", "enrollment_code", "login_command"},
	"pantechdynamics_database":                 {"password_wo"},
	"pantechdynamics_certificate_import":       {"private_key_pem"},
	"pantechdynamics_container_registry_token": {"secret"},
	"pantechdynamics_function":                 {"secret_environment"},
	"pantechdynamics_function_key":             {"key"},
	"pantechdynamics_function_secret":          {"value"},
	"pantechdynamics_kubernetes_cluster":       {"kube_config"},
	"pantechdynamics_object_storage_key":       {"secret_access_key"},
	"pantechdynamics_ssh_key":                  {"private_key"},
	"pantechdynamics_webhook":                  {"secret"},
	"pantechdynamics_domain":                   {"contact"},
}

// secretDataSourceFields is the same list for data sources (functions).
var secretDataSourceFields = map[string][]string{
	"pantechdynamics_certificate_export": {"private_key_pem"},
}

// dataSourceFieldNames keeps, per Terraform data source, the Pulumi name of a
// list field the bridge would otherwise make plural in a way that reads
// badly (daily would become dailies).
var dataSourceFieldNames = map[string]map[string]string{
	"pantechdynamics_kubernetes_cluster_costs": {"daily": "daily"},
}

// Provider returns the mapping from the Terraform provider to the Pulumi provider.
func Provider() tfbridge.ProviderInfo {
	return providerInfo(context.Background())
}

func providerInfo(ctx context.Context) tfbridge.ProviderInfo {
	prov := tfbridge.ProviderInfo{
		// Its API calls identify as pulumi-pantech first, then the provider.
		P: pfbridge.ShimProviderWithContext(ctx,
			tfprovider.NewWithUserAgent(version.Version, "pulumi-pantech/"+version.Version)()),
		Name:              "pantechdynamics",
		Version:           version.Version,
		DisplayName:       "Pantech",
		Publisher:         "Pantech Dynamics",
		PluginDownloadURL: "github://api.github.com/Pantech-Dynamics/pulumi-pantech",
		Description:       "A Pulumi package for creating and managing Pantech cloud resources.",
		Keywords:          []string{"pantech", "category/cloud"},
		License:           "Apache-2.0",
		Homepage:          "https://pantechdynamics.com",
		Repository:        "https://github.com/Pantech-Dynamics/pulumi-pantech",
		GitHubOrg:         "Pantech-Dynamics",
		// UpstreamRepoPath lets code generation read the Terraform docs from a
		// local checkout. Empty means "use the module Go downloaded".
		UpstreamRepoPath: os.Getenv("PANTECH_TF_REPO"),
		MetadataInfo:     tfbridge.NewProviderMetadata(metadata),
		Config: map[string]*tfbridge.SchemaInfo{
			"api_key": {
				Default: &tfbridge.DefaultInfo{EnvVars: []string{"PANTECH_API_KEY", "PANTECHDYNAMICS_API_KEY"}},
				Secret:  tfbridge.True(),
			},
			"base_url": {
				Default: &tfbridge.DefaultInfo{EnvVars: []string{"PANTECH_BASE_URL", "PANTECHDYNAMICS_BASE_URL"}},
			},
			"request_timeout": {
				Default: &tfbridge.DefaultInfo{EnvVars: []string{"PANTECH_REQUEST_TIMEOUT", "PANTECHDYNAMICS_REQUEST_TIMEOUT"}},
			},
		},
		JavaScript: &tfbridge.JavaScriptInfo{
			PackageName:          "@pantechdynamic/pulumi",
			RespectSchemaVersion: true,
		},
		Python: &tfbridge.PythonInfo{
			PackageName:          "pulumi_pantech",
			RespectSchemaVersion: true,
			PyProject:            struct{ Enabled bool }{true},
		},
		Golang: &tfbridge.GolangInfo{
			ImportBasePath: path.Join(
				"github.com/Pantech-Dynamics/pulumi-pantech/sdk/",
				goModuleMajorVersion(version.Version),
				"go",
				mainPkg,
			),
			GenerateResourceContainerTypes: true,
			GenerateExtraInputTypes:        true,
			RespectSchemaVersion:           true,
		},
	}

	prov.DocRules = &tfbridge.DocRuleInfo{EditRules: editRules(attributeNames(prov.P))}
	prov.MustComputeTokens(tokens.SingleModule(tfPrefix, mainMod, tokens.MakeStandard(mainPkg)))
	mustMarkSecrets(&prov)
	mustNameFields(&prov)
	names := pulumiNames(&prov)
	prov.SchemaPostProcessor = func(spec *pschema.PackageSpec) { rewordSpec(spec, names) }
	prov.MustApplyAutoAliases()

	return prov
}

// mustMarkSecrets applies secretResourceFields and secretDataSourceFields. It
// panics when a listed resource or field no longer exists upstream, so a
// rename cannot silently drop a secret marking.
func mustMarkSecrets(prov *tfbridge.ProviderInfo) {
	if err := markSecrets(prov); err != nil {
		panic(err)
	}
}

func markSecrets(prov *tfbridge.ProviderInfo) error {
	resources := prov.P.ResourcesMap()
	for _, name := range sortedKeys(secretResourceFields) {
		res, ok := resources.GetOk(name)
		if !ok {
			return fmt.Errorf("secret marking: resource %q is not in the upstream provider", name)
		}
		info := prov.Resources[name]
		if info == nil {
			return fmt.Errorf("secret marking: resource %q has no token", name)
		}
		if info.Fields == nil {
			info.Fields = map[string]*tfbridge.SchemaInfo{}
		}
		for _, field := range secretResourceFields[name] {
			if _, ok := res.Schema().GetOk(field); !ok {
				return fmt.Errorf("secret marking: resource %q has no field %q", name, field)
			}
			markFieldSecret(info.Fields, field)
		}
	}
	dataSources := prov.P.DataSourcesMap()
	for _, name := range sortedKeys(secretDataSourceFields) {
		ds, ok := dataSources.GetOk(name)
		if !ok {
			return fmt.Errorf("secret marking: data source %q is not in the upstream provider", name)
		}
		info := prov.DataSources[name]
		if info == nil {
			return fmt.Errorf("secret marking: data source %q has no token", name)
		}
		if info.Fields == nil {
			info.Fields = map[string]*tfbridge.SchemaInfo{}
		}
		for _, field := range secretDataSourceFields[name] {
			if _, ok := ds.Schema().GetOk(field); !ok {
				return fmt.Errorf("secret marking: data source %q has no field %q", name, field)
			}
			markFieldSecret(info.Fields, field)
		}
	}
	return nil
}

// mustNameFields applies dataSourceFieldNames. Like mustMarkSecrets it panics
// when a listed data source or field no longer exists upstream.
func mustNameFields(prov *tfbridge.ProviderInfo) {
	if err := nameFields(prov, dataSourceFieldNames); err != nil {
		panic(err)
	}
}

func nameFields(prov *tfbridge.ProviderInfo, names map[string]map[string]string) error {
	dataSources := prov.P.DataSourcesMap()
	for _, ds := range sortedNameKeys(names) {
		upstream, ok := dataSources.GetOk(ds)
		if !ok {
			return fmt.Errorf("field names: data source %q is not in the upstream provider", ds)
		}
		info := prov.DataSources[ds]
		if info == nil {
			return fmt.Errorf("field names: data source %q has no token", ds)
		}
		if info.Fields == nil {
			info.Fields = map[string]*tfbridge.SchemaInfo{}
		}
		for field, name := range names[ds] {
			if _, ok := upstream.Schema().GetOk(field); !ok {
				return fmt.Errorf("field names: data source %q has no field %q", ds, field)
			}
			if info.Fields[field] == nil {
				info.Fields[field] = &tfbridge.SchemaInfo{}
			}
			info.Fields[field].Name = name
		}
	}
	return nil
}

func sortedNameKeys(m map[string]map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// attributeNames returns every attribute name, at any depth, of every
// resource and data source, for the docs edit that formats them as code.
func attributeNames(p shim.Provider) map[string]bool {
	names := map[string]bool{}
	var walk func(m shim.SchemaMap)
	walk = func(m shim.SchemaMap) {
		m.Range(func(key string, s shim.Schema) bool {
			names[key] = true
			if r, ok := s.Elem().(shim.Resource); ok {
				walk(r.Schema())
			}
			return true
		})
	}
	each := func(_ string, r shim.Resource) bool {
		walk(r.Schema())
		return true
	}
	p.ResourcesMap().Range(each)
	p.DataSourcesMap().Range(each)
	return names
}

// pulumiNames maps each Terraform type name to the name a Pulumi program
// uses, such as pantech.Instance or pantech.getImages. When a resource and a
// data source share a name, the upstream prose means the resource, so the
// resource wins.
func pulumiNames(prov *tfbridge.ProviderInfo) map[string]string {
	names := map[string]string{}
	short := func(tok string) string {
		parts := strings.Split(tok, ":")
		return mainPkg + "." + parts[len(parts)-1]
	}
	for tf, d := range prov.DataSources {
		names[tf] = short(string(d.Tok))
	}
	for tf, r := range prov.Resources {
		names[tf] = short(string(r.Tok))
	}
	return names
}

func markFieldSecret(fields map[string]*tfbridge.SchemaInfo, field string) {
	if fields[field] == nil {
		fields[field] = &tfbridge.SchemaInfo{}
	}
	fields[field].Secret = tfbridge.True()
}

func sortedKeys(m map[string][]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// goModuleMajorVersion returns the Go module major version suffix ("" for
// v0 and v1, "v2" for 2.x and so on). Builds without a linker-set version,
// such as plain `go test`, are treated as v0.
func goModuleMajorVersion(v string) string {
	if v == "" {
		return ""
	}
	return tfbridge.GetModuleMajorVersion(v)
}
