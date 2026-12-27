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
	"regexp"
	"strings"

	"github.com/pulumi/pulumi-terraform-bridge/v3/pkg/tfbridge"
	pschema "github.com/pulumi/pulumi/pkg/v3/codegen/schema"
)

// The upstream descriptions are written for Terraform users. The functions in
// this file reword them for Pulumi users after the bridge has built the
// schema, so the registry docs and every SDK's doc comments describe what a
// Pulumi program actually does.

// protectedPhrases are left exactly as they are: they describe the upstream
// project or an API response, not the tool the reader is using.
var protectedPhrases = []string{
	"a Terraform version of the setup",
	"This function returns a Terraform config object with terraform-namecased keys,to be used with the Terraform Module Provider.",
	"[Terraform Provider](",
	"` Terraform Provider](",
	"`terraform-provider-pantechdynamics` repo",
	"terraform-provider-pantechdynamics",
}

type rewrite struct {
	re   *regexp.Regexp
	with string
}

// rewrites run in order, before the generic "Terraform" -> "Pulumi" pass.
var rewrites = []rewrite{
	{
		re: regexp.MustCompile(`\*\*Prefer the [^\n]*?ephemeral resource \(Terraform 1\.10 and later\)\*\*: ` +
			`it never writes the key to the plan or state\. This data source is for older Terraform\.`),
		with: "**The private key is returned as a Pulumi secret:** it is encrypted in the stack's state, " +
			"but anyone who can decrypt that state can read it, so limit who can access the stack.",
	},
	{
		re: regexp.MustCompile(`Write-only: Terraform sends it to the API and never stores it in plan or state, ` +
			`and the API never returns it\.( Requires Terraform 1\.11 or later\.)?`),
		with: "Write-only: the API never returns it, and Pulumi keeps it in the stack's state only as an encrypted secret.",
	},
	{
		re: regexp.MustCompile(`The admin password is the write-only argument password_wo, so it is never stored ` +
			`in plan or state; this needs Terraform 1\.11 or later\.`),
		with: "The admin password is the write-only argument passwordWo: the API never returns it, and Pulumi " +
			"keeps it in the stack's state only as an encrypted secret.",
	},
	{re: regexp.MustCompile(` ?Requires Terraform 1\.1[0-9] or later\.`), with: ""},
	{re: regexp.MustCompile("run `terraform state rm` on it"), with: "run `pulumi state delete` on it"},
	{re: regexp.MustCompile(`Terraform reserves the name; run`), with: "Run"},
	{re: regexp.MustCompile(`provider is a name Terraform reserves`), with: "provider is a reserved name"},
	{re: regexp.MustCompile(`Terraform only; not sent to the API`), with: "Kept by the provider only; not sent to the API"},
	{
		re:   regexp.MustCompile(`Can also be set with the PANTECHDYNAMICS_([A-Z_]+) environment variable\.`),
		with: "Can also be set with the PANTECH_${1} environment variable (PANTECHDYNAMICS_${1} also works).",
	},
	{
		re: regexp.MustCompile(`Use file\(\) or templatefile\(\) to keep it in its own file\.`),
		with: "Keep it in its own file and read it in your program (for example fs.readFileSync in TypeScript, " +
			"open() in Python or os.ReadFile in Go).",
	},
	{
		re:   regexp.MustCompile(`such as filebase64sha256\("([^"]+)"\)`),
		with: "such as the base64-encoded SHA-256 of \"${1}\"",
	},
	{re: regexp.MustCompile(`\bthe timeouts block\b`), with: "the timeouts argument"},
	{re: regexp.MustCompile(`\bthe next plan\b`), with: "the next refreshed preview"},
	{re: regexp.MustCompile(`\bthe next apply\b`), with: "the next update"},
	{re: regexp.MustCompile(`\bTerraform\b`), with: "Pulumi"},
}

// mangledUnderscore matches an underscore the docs converter turned into an
// asterisk inside an identifier, such as every*12*hours or ENGINE*FEATURE.
var mangledUnderscore = regexp.MustCompile(`([A-Za-z0-9])\*([A-Za-z0-9])`)

// mangledPrefix matches an id prefix whose underscore became an asterisk,
// such as cimg*... for cimg_...
var mangledPrefix = regexp.MustCompile(`\b([a-z]{2,5})\*\.\.\.`)

// anyFence matches one fenced code block of any language.
var anyFence = regexp.MustCompile("(?s)```.*?```")

// commentLine matches a whole-line comment in an example (HCL, shell, Go...).
var commentLine = regexp.MustCompile(`(?m)^[ \t]*(#|//).*$`)

// rewordText rewords one description. names maps Terraform type names
// (pantechdynamics_instance) to what a Pulumi user writes (pantech.Instance).
// Code examples are left alone, except their comments, because the bridge
// translates them into every language after this runs.
func rewordText(s string, names map[string]string) string {
	if s == "" {
		return s
	}
	var b strings.Builder
	last := 0
	for _, loc := range anyFence.FindAllStringIndex(s, -1) {
		b.WriteString(rewordProse(s[last:loc[0]], names))
		b.WriteString(commentLine.ReplaceAllStringFunc(s[loc[0]:loc[1]], applyRewrites))
		last = loc[1]
	}
	b.WriteString(rewordProse(s[last:], names))
	return b.String()
}

// rewordProse rewords text outside code examples.
func rewordProse(s string, names map[string]string) string {
	for prev := ""; prev != s; {
		prev = s
		s = mangledUnderscore.ReplaceAllString(s, "${1}_${2}")
	}
	s = mangledPrefix.ReplaceAllString(s, "${1}_...")
	return applyRewrites(renameTerraformTypes(s, names))
}

// applyRewrites runs the rewrites, leaving the protected phrases untouched.
func applyRewrites(s string) string {
	placeholders := make([]string, 0, 2*len(protectedPhrases))
	for i, p := range protectedPhrases {
		if strings.Contains(s, p) {
			ph := "\x00" + string(rune('A'+i)) + "\x00"
			s = strings.ReplaceAll(s, p, ph)
			placeholders = append(placeholders, ph, p)
		}
	}
	for _, r := range rewrites {
		s = r.re.ReplaceAllString(s, r.with)
	}
	if len(placeholders) == 0 {
		return s
	}
	return strings.NewReplacer(placeholders...).Replace(s)
}

// renameTerraformTypes replaces Terraform type names in prose with the Pulumi
// names. Names inside the bridge's per-language markup (pulumi-lang-hcl="..."
// attributes) and inside identifiers are left alone.
func renameTerraformTypes(s string, names map[string]string) string {
	const prefix = "pantechdynamics_"
	var b strings.Builder
	for {
		i := strings.Index(s, prefix)
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := i + len(prefix)
		for j < len(s) && (s[j] == '_' || (s[j] >= 'a' && s[j] <= 'z')) {
			j++
		}
		word := strings.TrimRight(s[i:j], "_")
		j = i + len(word)
		replacement, known := names[word]
		inMarkup := strings.HasSuffix(s[:i], `=" `) || strings.HasSuffix(s[:i], `="`) ||
			strings.HasSuffix(s[:i], "data.")
		inIdent := i > 0 && isIdentByte(s[i-1])
		b.WriteString(s[:i])
		if known && !inMarkup && !inIdent {
			b.WriteString(replacement)
		} else {
			b.WriteString(word)
		}
		s = s[j:]
	}
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '-' || c == '.' || c == '/' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// rewordSpec applies rewordText to every description in the package.
func rewordSpec(spec *pschema.PackageSpec, names map[string]string) {
	r := func(s string) string { return rewordText(s, names) }
	props := func(m map[string]pschema.PropertySpec) {
		for k, p := range m {
			p.Description = r(p.Description)
			p.DeprecationMessage = r(p.DeprecationMessage)
			m[k] = p
		}
	}
	object := func(o *pschema.ObjectTypeSpec) {
		if o == nil {
			return
		}
		o.Description = r(o.Description)
		props(o.Properties)
	}
	resource := func(res *pschema.ResourceSpec) {
		object(&res.ObjectTypeSpec)
		props(res.InputProperties)
		if res.StateInputs != nil {
			object(res.StateInputs)
		}
		res.DeprecationMessage = r(res.DeprecationMessage)
	}

	spec.Description = r(spec.Description)
	props(spec.Config.Variables)
	if spec.Provider != nil {
		resource(spec.Provider)
	}
	for k, res := range spec.Resources {
		resource(&res)
		spec.Resources[k] = res
	}
	for k, fn := range spec.Functions {
		fn.Description = r(fn.Description)
		fn.DeprecationMessage = r(fn.DeprecationMessage)
		object(fn.Inputs)
		object(fn.Outputs)
		if fn.ReturnType != nil {
			object(fn.ReturnType.ObjectTypeSpec)
		}
		spec.Functions[k] = fn
	}
	for k, t := range spec.Types {
		object(&t.ObjectTypeSpec)
		for i := range t.Enum {
			t.Enum[i].Description = r(t.Enum[i].Description)
		}
		spec.Types[k] = t
	}
}

// foreignDeclaration matches a resource or data block of another provider in
// an HCL example, such as `data "archive_file" "api" {`.
var foreignDeclaration = regexp.MustCompile(`(?m)^\s*(resource|data)\s+"([a-z0-9]+)_[a-z0-9_]*"`)

// fencedBlock matches one fenced code block in the upstream markdown.
var fencedBlock = regexp.MustCompile("(?s)```(terraform|hcl)\n.*?```\n?")

// dropForeignExamples removes upstream examples that declare resources of
// other providers. The bridge cannot translate them without fetching those
// providers, and code generation must work offline and give the same output
// every time.
func dropForeignExamples(_ string, content []byte) ([]byte, error) {
	return fencedBlock.ReplaceAllFunc(content, func(block []byte) []byte {
		for _, m := range foreignDeclaration.FindAllSubmatch(block, -1) {
			if string(m[2]) != "pantechdynamics" {
				return nil
			}
		}
		return block
	}), nil
}

// editRules returns the upstream markdown edits, in front of the bridge's
// default edits.
func editRules(known map[string]bool) tfbridge.MakeEditRules {
	return func(defaults []tfbridge.DocsEdit) []tfbridge.DocsEdit {
		return append([]tfbridge.DocsEdit{
			{Path: "*", Edit: dropForeignExamples},
			{Path: "*", Edit: codeAttributeNames(known)},
		}, defaults...)
	}
}

// snakeIdent matches a snake_case identifier with at least one underscore.
var snakeIdent = regexp.MustCompile(`[a-z][a-z0-9]*(?:_[a-z0-9]+)+`)

// codeAttributeNames returns an edit that puts backticks around bare
// attribute names (desired_state) in the upstream markdown. The bridge then
// shows each in the reader's language (desiredState in TypeScript,
// desired_state in Python) instead of the Terraform spelling everywhere.
func codeAttributeNames(known map[string]bool) func(string, []byte) ([]byte, error) {
	return func(_ string, content []byte) ([]byte, error) {
		lines := strings.Split(string(content), "\n")
		inFence := false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			lines[i] = backtickKnown(line, known)
		}
		return []byte(strings.Join(lines, "\n")), nil
	}
}

func backtickKnown(line string, known map[string]bool) string {
	var b strings.Builder
	last := 0
	for _, loc := range snakeIdent.FindAllStringIndex(line, -1) {
		start, end := loc[0], loc[1]
		word := line[start:end]
		if !known[word] || strings.HasPrefix(word, "pantechdynamics_") ||
			(start > 0 && strings.ContainsRune("`\"'_./-*=<>[{", rune(line[start-1]))) ||
			(end < len(line) && strings.ContainsRune("`\"'_/-*(=<>]}", rune(line[end]))) ||
			insideInlineCode(line, start) {
			continue
		}
		b.WriteString(line[last:start])
		b.WriteString("`" + word + "`")
		last = end
	}
	b.WriteString(line[last:])
	return b.String()
}

// insideInlineCode reports whether position i of line is inside `code`.
func insideInlineCode(line string, i int) bool {
	return strings.Count(line[:i], "`")%2 == 1
}
