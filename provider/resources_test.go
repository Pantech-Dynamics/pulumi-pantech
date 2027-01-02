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

package pantech

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	pftfgen "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfgen"
	shim "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfshim"
	pschema "github.com/pulumi/pulumi/pkg/v3/codegen/schema"
	"github.com/pulumi/pulumi/sdk/v3/go/common/diag"
	"github.com/pulumi/pulumi/sdk/v3/go/common/diag/colors"
)

const committedSchemaPath = "cmd/pulumi-resource-pantech/schema.json"

var tokenPattern = regexp.MustCompile(`^pantech:index/[a-z][A-Za-z0-9]*:[A-Za-z][A-Za-z0-9]*$`)

func loadCommittedSchema(t *testing.T) pschema.PackageSpec {
	t.Helper()
	raw, err := os.ReadFile(committedSchemaPath)
	if err != nil {
		t.Fatalf("read committed schema: %v", err)
	}
	var spec pschema.PackageSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatalf("parse committed schema: %v", err)
	}
	return spec
}

// TestEveryUpstreamResourceIsMapped fails when the Terraform provider gains a
// resource or data source that has no Pulumi token.
func TestEveryUpstreamResourceIsMapped(t *testing.T) {
	prov := Provider()
	count := 0
	prov.P.ResourcesMap().Range(func(name string, _ shim.Resource) bool {
		count++
		info, ok := prov.Resources[name]
		if !ok || info == nil || info.Tok == "" {
			t.Errorf("resource %s has no Pulumi token", name)
			return true
		}
		if !tokenPattern.MatchString(string(info.Tok)) {
			t.Errorf("resource %s has malformed token %q", name, info.Tok)
		}
		return true
	})
	if count == 0 {
		t.Fatal("upstream provider reports no resources")
	}
	dsCount := 0
	prov.P.DataSourcesMap().Range(func(name string, _ shim.Resource) bool {
		dsCount++
		info, ok := prov.DataSources[name]
		if !ok || info == nil || info.Tok == "" {
			t.Errorf("data source %s has no Pulumi token", name)
			return true
		}
		if !tokenPattern.MatchString(string(info.Tok)) || !strings.Contains(string(info.Tok), "/get") {
			t.Errorf("data source %s has malformed token %q", name, info.Tok)
		}
		return true
	})
	if dsCount == 0 {
		t.Fatal("upstream provider reports no data sources")
	}
	if len(prov.Resources) != count {
		t.Errorf("%d resource mappings for %d upstream resources: remove mappings for resources that no longer exist",
			len(prov.Resources), count)
	}
	if len(prov.DataSources) != dsCount {
		t.Errorf("%d data source mappings for %d upstream data sources", len(prov.DataSources), dsCount)
	}
}

func TestExpectedTokens(t *testing.T) {
	prov := Provider()
	resources := map[string]string{
		"pantechdynamics_instance":                 "pantech:index/instance:Instance",
		"pantechdynamics_image":                    "pantech:index/image:Image",
		"pantechdynamics_tunnel":                   "pantech:index/tunnel:Tunnel",
		"pantechdynamics_tunnel_domain":            "pantech:index/tunnelDomain:TunnelDomain",
		"pantechdynamics_tunnel_credential":        "pantech:index/tunnelCredential:TunnelCredential",
		"pantechdynamics_load_balancer":            "pantech:index/loadBalancer:LoadBalancer",
		"pantechdynamics_database":                 "pantech:index/database:Database",
		"pantechdynamics_security_group":           "pantech:index/securityGroup:SecurityGroup",
		"pantechdynamics_ssh_key":                  "pantech:index/sshKey:SshKey",
		"pantechdynamics_network":                  "pantech:index/network:Network",
		"pantechdynamics_firewall_rule":            "pantech:index/firewallRule:FirewallRule",
		"pantechdynamics_bucket":                   "pantech:index/bucket:Bucket",
		"pantechdynamics_kubernetes_cluster":       "pantech:index/kubernetesCluster:KubernetesCluster",
		"pantechdynamics_access_policy":            "pantech:index/accessPolicy:AccessPolicy",
		"pantechdynamics_alert_rule":               "pantech:index/alertRule:AlertRule",
		"pantechdynamics_kubernetes_cost_insights": "pantech:index/kubernetesCostInsights:KubernetesCostInsights",
	}
	for tf, want := range resources {
		info := prov.Resources[tf]
		if info == nil {
			t.Errorf("resource %s is not mapped", tf)
			continue
		}
		if string(info.Tok) != want {
			t.Errorf("resource %s: token %q, want %q", tf, info.Tok, want)
		}
	}
	functions := map[string]string{
		"pantechdynamics_image":                    "pantech:index/getImage:getImage",
		"pantechdynamics_images":                   "pantech:index/getImages:getImages",
		"pantechdynamics_apps":                     "pantech:index/getApps:getApps",
		"pantechdynamics_rate_card":                "pantech:index/getRateCard:getRateCard",
		"pantechdynamics_ip_preset":                "pantech:index/getIpPreset:getIpPreset",
		"pantechdynamics_tunnels":                  "pantech:index/getTunnels:getTunnels",
		"pantechdynamics_tunnel_summary":           "pantech:index/getTunnelSummary:getTunnelSummary",
		"pantechdynamics_iam_actions":              "pantech:index/getIamActions:getIamActions",
		"pantechdynamics_regions":                  "pantech:index/getRegions:getRegions",
		"pantechdynamics_plans":                    "pantech:index/getPlans:getPlans",
		"pantechdynamics_kubernetes_cluster_costs": "pantech:index/getKubernetesClusterCosts:getKubernetesClusterCosts",
		"pantechdynamics_alert_types":              "pantech:index/getAlertTypes:getAlertTypes",
	}
	for tf, want := range functions {
		info := prov.DataSources[tf]
		if info == nil {
			t.Errorf("data source %s is not mapped", tf)
			continue
		}
		if string(info.Tok) != want {
			t.Errorf("data source %s: token %q, want %q", tf, info.Tok, want)
		}
	}
}

func TestPulumiNamesPreferResources(t *testing.T) {
	prov := Provider()
	names := pulumiNames(&prov)
	cases := map[string]string{
		"pantechdynamics_instance":  "pantech.Instance",
		"pantechdynamics_image":     "pantech.Image",
		"pantechdynamics_images":    "pantech.getImages",
		"pantechdynamics_ip_preset": "pantech.getIpPreset",
	}
	for tf, want := range cases {
		if got := names[tf]; got != want {
			t.Errorf("pulumiNames[%s] = %q, want %q", tf, got, want)
		}
	}
}

func TestSecretFieldsAreMarked(t *testing.T) {
	prov := Provider()
	for res, fields := range secretResourceFields {
		for _, f := range fields {
			fi := prov.Resources[res].Fields[f]
			if fi == nil || fi.Secret == nil || !*fi.Secret {
				t.Errorf("%s.%s is not marked secret", res, f)
			}
		}
	}
	for ds, fields := range secretDataSourceFields {
		for _, f := range fields {
			fi := prov.DataSources[ds].Fields[f]
			if fi == nil || fi.Secret == nil || !*fi.Secret {
				t.Errorf("data source %s.%s is not marked secret", ds, f)
			}
		}
	}
	if c := prov.Config["api_key"]; c == nil || c.Secret == nil || !*c.Secret {
		t.Error("config api_key is not marked secret")
	}
	want := []string{"PANTECH_API_KEY", "PANTECHDYNAMICS_API_KEY"}
	if got := prov.Config["api_key"].Default.EnvVars; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("api_key env vars %v, want %v", got, want)
	}
}

// TestFieldNames checks that the listed fields keep their names, in the
// provider and in the committed schema, and that an unknown name fails.
func TestFieldNames(t *testing.T) {
	prov := Provider()
	for ds, fields := range dataSourceFieldNames {
		for field, name := range fields {
			if fi := prov.DataSources[ds].Fields[field]; fi == nil || fi.Name != name {
				t.Errorf("data source %s.%s is not named %q", ds, field, name)
			}
		}
	}
	spec := loadCommittedSchema(t)
	fn, ok := spec.Functions["pantech:index/getKubernetesClusterCosts:getKubernetesClusterCosts"]
	outs := fn.Outputs
	if outs == nil && fn.ReturnType != nil {
		outs = fn.ReturnType.ObjectTypeSpec
	}
	if !ok || outs == nil {
		t.Fatal("getKubernetesClusterCosts is not in the committed schema")
	}
	if _, ok := outs.Properties["daily"]; !ok {
		t.Error("getKubernetesClusterCosts has no daily output in the committed schema")
	}
	for _, bad := range []map[string]map[string]string{
		{"pantechdynamics_nope": {"x": "x"}},
		{"pantechdynamics_kubernetes_cluster_costs": {"nope": "nope"}},
	} {
		p := Provider()
		if err := nameFields(&p, bad); err == nil {
			t.Errorf("nameFields(%v) did not fail", bad)
		}
	}
}

func TestMarkSecretsRejectsUnknownNames(t *testing.T) {
	cases := []struct {
		name string
		res  map[string][]string
		ds   map[string][]string
	}{
		{name: "unknown resource", res: map[string][]string{"pantechdynamics_nope": {"x"}}},
		{name: "unknown resource field", res: map[string][]string{"pantechdynamics_instance": {"no_such_field"}}},
		{name: "unknown data source", ds: map[string][]string{"pantechdynamics_nope": {"x"}}},
		{name: "unknown data source field", ds: map[string][]string{"pantechdynamics_certificate_export": {"nope"}}},
	}
	origRes, origDS := secretResourceFields, secretDataSourceFields
	t.Cleanup(func() { secretResourceFields, secretDataSourceFields = origRes, origDS })
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() { secretResourceFields, secretDataSourceFields = origRes, origDS }()
			secretResourceFields, secretDataSourceFields = origRes, origDS
			prov := Provider()
			secretResourceFields, secretDataSourceFields = tc.res, tc.ds
			if err := markSecrets(&prov); err == nil {
				t.Fatal("markSecrets accepted an unknown name")
			}
		})
	}
}

// committedSecretPaths lists the schema properties that must carry
// "secret": true in the committed schema.json.
var committedSecretPaths = map[string][]string{
	"pantech:index/instance:Instance":                             {"userData"},
	"pantech:index/tunnelCredential:TunnelCredential":             {"secret", "enrollmentCode", "loginCommand"},
	"pantech:index/database:Database":                             {"passwordWo"},
	"pantech:index/certificateImport:CertificateImport":           {"privateKeyPem"},
	"pantech:index/containerRegistryToken:ContainerRegistryToken": {"secret"},
	"pantech:index/function:Function":                             {"secretEnvironment"},
	"pantech:index/functionKey:FunctionKey":                       {"key"},
	"pantech:index/functionSecret:FunctionSecret":                 {"value"},
	"pantech:index/kubernetesCluster:KubernetesCluster":           {"kubeConfig"},
	"pantech:index/objectStorageKey:ObjectStorageKey":             {"secretAccessKey"},
	"pantech:index/sshKey:SshKey":                                 {"privateKey"},
	"pantech:index/webhook:Webhook":                               {"secret"},
}

func TestCommittedSchemaSecrets(t *testing.T) {
	spec := loadCommittedSchema(t)
	for tok, fields := range committedSecretPaths {
		res, ok := spec.Resources[tok]
		if !ok {
			t.Errorf("committed schema has no %s", tok)
			continue
		}
		for _, f := range fields {
			out, ok := res.Properties[f]
			if !ok || !out.Secret {
				t.Errorf("%s output %s is not secret in the committed schema", tok, f)
			}
			if in, ok := res.InputProperties[f]; ok && !in.Secret {
				t.Errorf("%s input %s is not secret in the committed schema", tok, f)
			}
		}
	}
	if !spec.Config.Variables["apiKey"].Secret {
		t.Error("config apiKey is not secret in the committed schema")
	}
	if !spec.Provider.InputProperties["apiKey"].Secret {
		t.Error("provider input apiKey is not secret in the committed schema")
	}
	fn := spec.Functions["pantech:index/getCertificateExport:getCertificateExport"]
	outs := fn.Outputs
	if outs == nil && fn.ReturnType != nil {
		outs = fn.ReturnType.ObjectTypeSpec
	}
	if outs == nil || !outs.Properties["privateKeyPem"].Secret {
		t.Error("getCertificateExport privateKeyPem is not secret in the committed schema")
	}
}

// TestCommittedSchemaMatchesProvider regenerates the schema in memory with the
// bridge (which also runs the bridge's own provider checks) and compares its
// shape with the committed schema.json, so a stale schema fails the build.
// Descriptions are not compared: they come from the upstream docs, which are
// not read in memory.
func TestCommittedSchemaMatchesProvider(t *testing.T) {
	sink := diag.DefaultSink(os.Stderr, os.Stderr, diag.FormatOptions{Color: colors.Never})
	info := Provider()
	// pulumi-tfgen-pantech names the package "pantech"; do the same here.
	info.ResourcePrefix = info.Name
	info.Name = mainPkg
	res, err := pftfgen.GenerateSchema(context.Background(), pftfgen.GenerateSchemaOptions{
		ProviderInfo:    info,
		DiagnosticsSink: sink,
		XInMemoryDocs:   true,
	})
	if err != nil {
		t.Fatalf("generate schema: %v", err)
	}
	var fresh pschema.PackageSpec
	if err := json.Unmarshal(res.ProviderMetadata.PackageSchema, &fresh); err != nil {
		t.Fatalf("parse generated schema: %v", err)
	}
	committed := loadCommittedSchema(t)

	if a, b := keys(fresh.Resources), keys(committed.Resources); a != b {
		t.Fatalf("resources differ: run `make tfgen`\ngenerated: %s\ncommitted: %s", a, b)
	}
	if a, b := keys(fresh.Functions), keys(committed.Functions); a != b {
		t.Fatalf("functions differ: run `make tfgen`\ngenerated: %s\ncommitted: %s", a, b)
	}
	if a, b := keys(fresh.Types), keys(committed.Types); a != b {
		t.Fatalf("types differ: run `make tfgen`")
	}
	for tok, r := range fresh.Resources {
		c := committed.Resources[tok]
		if a, b := propShape(r.InputProperties), propShape(c.InputProperties); a != b {
			t.Errorf("%s inputs differ: run `make tfgen`\ngenerated: %s\ncommitted: %s", tok, a, b)
		}
		if a, b := propShape(r.Properties), propShape(c.Properties); a != b {
			t.Errorf("%s outputs differ: run `make tfgen`", tok)
		}
		if a, b := strings.Join(r.RequiredInputs, ","), strings.Join(c.RequiredInputs, ","); a != b {
			t.Errorf("%s required inputs differ: %s vs %s", tok, a, b)
		}
	}
	for tok, f := range fresh.Functions {
		c := committed.Functions[tok]
		if f.Inputs != nil && c.Inputs != nil {
			if a, b := propShape(f.Inputs.Properties), propShape(c.Inputs.Properties); a != b {
				t.Errorf("%s inputs differ: run `make tfgen`", tok)
			}
		}
		if f.Outputs != nil && c.Outputs != nil {
			if a, b := propShape(f.Outputs.Properties), propShape(c.Outputs.Properties); a != b {
				t.Errorf("%s outputs differ: run `make tfgen`", tok)
			}
		}
	}
}

func keys[V any](m map[string]V) string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func propShape(m map[string]pschema.PropertySpec) string {
	out := make([]string, 0, len(m))
	for k, p := range m {
		ty := p.Type + p.Ref
		if p.Items != nil {
			ty += "[" + p.Items.Type + p.Items.Ref + "]"
		}
		if p.AdditionalProperties != nil {
			ty += "{" + p.AdditionalProperties.Type + p.AdditionalProperties.Ref + "}"
		}
		if p.Secret {
			ty += "!secret"
		}
		out = append(out, k+":"+ty)
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

// TestCommittedSchemaWording checks the public docs carried in the schema.
func TestCommittedSchemaWording(t *testing.T) {
	raw, err := os.ReadFile(committedSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, p := range protectedPhrases {
		text = strings.ReplaceAll(text, p, "")
	}
	if n := strings.Count(text, "Terraform"); n != 0 {
		i := strings.Index(text, "Terraform")
		t.Errorf("%d unexpected mentions of Terraform, first near %q", n, text[max(0, i-80):min(len(text), i+40)])
	}
	if loc := mangledPrefix.FindStringIndex(text); loc != nil {
		t.Errorf("mangled id prefix near %q", text[max(0, loc[0]-40):min(len(text), loc[1]+40)])
	}
	if loc := mangledUnderscore.FindStringIndex(text); loc != nil {
		t.Errorf("mangled underscore near %q", text[max(0, loc[0]-40):min(len(text), loc[1]+40)])
	}
	for _, banned := range []string{"localhost", "127.0.0.1"} {
		if strings.Contains(text, banned) {
			t.Errorf("schema mentions %q", banned)
		}
	}
}
