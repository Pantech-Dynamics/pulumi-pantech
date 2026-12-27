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
	"strings"
	"testing"
)

var testNames = map[string]string{
	"pantechdynamics_tunnel_credential": "pantech.TunnelCredential",
	"pantechdynamics_function_key":      "pantech.FunctionKey",
	"pantechdynamics_ip_preset":         "pantech.getIpPreset",
}

func TestRewordText(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"state", "It is kept in Terraform state: treat the state as a secret.",
			"It is kept in Pulumi state: treat the state as a secret."},
		{"outside", "A change made outside Terraform is not detected.",
			"A change made outside Pulumi is not detected."},
		{"state rm", "so run `terraform state rm` on it instead of destroying it.",
			"so run `pulumi state delete` on it instead of destroying it."},
		{"write-only", "Write-only: Terraform sends it to the API and never stores it in plan or state, and the API never returns it. Requires Terraform 1.11 or later. It is required.",
			"Write-only: the API never returns it, and Pulumi keeps it in the stack's state only as an encrypted secret. It is required."},
		{"env var", "Can also be set with the PANTECHDYNAMICS_API_KEY environment variable.",
			"Can also be set with the PANTECH_API_KEY environment variable (PANTECHDYNAMICS_API_KEY also works)."},
		{"file functions", "Use file() or templatefile() to keep it in its own file.",
			"Keep it in its own file and read it in your program (for example fs.readFileSync in TypeScript, open() in Python or os.ReadFile in Go)."},
		{"hash function", `A hash, such as filebase64sha256("function.zip"), so`,
			`A hash, such as the base64-encoded SHA-256 of "function.zip", so`},
		{"mangled enum", `"every*12*hours", "daily" or "ENGINE*FEATURE*UNSUPPORTED"`,
			`"every_12_hours", "daily" or "ENGINE_FEATURE_UNSUPPORTED"`},
		{"mangled id prefix", "an image's id (cimg*..., from x) or vm*...", "an image's id (cimg_..., from x) or vm_..."},
		{"bold kept", "**Destroying this resource** does not *delete* it.",
			"**Destroying this resource** does not *delete* it."},
		{"wildcard kept", `actions such as "instances:*" or "*".`, `actions such as "instances:*" or "*".`},
		{"type rename", "logged in with a pantechdynamics_tunnel_credential.",
			"logged in with a pantech.TunnelCredential."},
		{"mangled type rename", "callers send one of its pantechdynamics*function*key keys",
			"callers send one of its pantech.FunctionKey keys"},
		{"markup kept", `<span pulumi-lang-hcl=" pantechdynamics_ip_preset " pulumi-lang-go=" getIpPreset ">`,
			`<span pulumi-lang-hcl=" pantechdynamics_ip_preset " pulumi-lang-go=" getIpPreset ">`},
		{"unknown type kept", "the pantechdynamics_unknown_thing value", "the pantechdynamics_unknown_thing value"},
		{"attribution kept", "derived work of the [Terraform Provider](https://github.com/Pantech-Dynamics/terraform-provider-pantechdynamics)",
			"derived work of the [Terraform Provider](https://github.com/Pantech-Dynamics/terraform-provider-pantechdynamics)"},
		{"code untouched but comments reworded",
			"Example:\n```terraform\n# Kept in the Terraform state.\nresource \"pantechdynamics_tunnel_credential\" \"a\" {\n  name = \"every*x\"\n}\n```\nAfter Terraform runs.",
			"Example:\n```terraform\n# Kept in the Pulumi state.\nresource \"pantechdynamics_tunnel_credential\" \"a\" {\n  name = \"every*x\"\n}\n```\nAfter Pulumi runs."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rewordText(tc.in, testNames); got != tc.want {
				t.Errorf("rewordText(%q)\n got: %q\nwant: %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRewordTextIsIdempotent(t *testing.T) {
	in := "Terraform keeps it in Terraform state; see pantechdynamics_ip_preset and every*12*hours."
	once := rewordText(in, testNames)
	if twice := rewordText(once, testNames); twice != once {
		t.Errorf("not idempotent:\n once: %q\ntwice: %q", once, twice)
	}
}

func TestDropForeignExamples(t *testing.T) {
	own := "```terraform\nresource \"pantechdynamics_instance\" \"web\" {}\n```\n"
	foreign := "```terraform\ndata \"archive_file\" \"api\" {}\nresource \"pantechdynamics_function\" \"f\" {}\n```\n"
	shell := "```shell\n$ pulumi import x y\n```\n"
	in := "Intro\n\n" + own + "\nMiddle\n\n" + foreign + "\n" + shell
	out, err := dropForeignExamples("x.md", []byte(in))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.Contains(got, own) || !strings.Contains(got, shell) {
		t.Errorf("own example or shell block was removed:\n%s", got)
	}
	if strings.Contains(got, "archive_file") {
		t.Errorf("foreign example was kept:\n%s", got)
	}
	if !strings.Contains(got, "Intro") || !strings.Contains(got, "Middle") {
		t.Errorf("prose was removed:\n%s", got)
	}
}

func TestCodeAttributeNames(t *testing.T) {
	known := map[string]bool{"desired_state": true, "image_slug": true, "paused_by_member": true, "pantechdynamics_instance": true}
	edit := codeAttributeNames(known)
	cases := []struct{ in, want string }{
		{`Stop it first (desired_state = "stopped").`, "Stop it first (`desired_state` = \"stopped\")."},
		{"Set image_slug, or image_id.", "Set `image_slug`, or image_id."},
		{`Why: "paused_by_member" or not.`, `Why: "paused_by_member" or not.`},
		{"Already `desired_state` here.", "Already `desired_state` here."},
		{"See `the desired_state flag` here.", "See `the desired_state flag` here."},
		{"From pantechdynamics_instance.", "From pantechdynamics_instance."},
		{"An unknown foo_bar stays.", "An unknown foo_bar stays."},
		{"```terraform\n  desired_state = \"stopped\"\n```", "```terraform\n  desired_state = \"stopped\"\n```"},
		{"- `desired_state` (String) Set image_slug first.", "- `desired_state` (String) Set `image_slug` first."},
	}
	for _, tc := range cases {
		out, err := edit("x.md", []byte(tc.in))
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != tc.want {
			t.Errorf("edit(%q)\n got: %q\nwant: %q", tc.in, out, tc.want)
		}
	}
}
