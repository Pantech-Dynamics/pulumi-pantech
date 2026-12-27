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
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	pfbridge "github.com/pulumi/pulumi-terraform-bridge/v3/pkg/pf/tfbridge"
	"github.com/pulumi/pulumi-terraform-bridge/v3/unstable/propertyvalue"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/common/resource/plugin"
	"github.com/pulumi/pulumi/sdk/v3/go/common/tokens"
)

// These tests run the bridged provider in-process against a fake Pantech API
// served by httptest, the way the Pulumi engine drives it. They never call the
// real API.

const testAPIKey = "PAN_test_key_not_real"

type fakeAPI struct {
	mu       sync.Mutex
	requests []string
	authOK   bool
}

func newFakeAPI(t *testing.T) (*fakeAPI, *httptest.Server) {
	t.Helper()
	f := &fakeAPI{authOK: true}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /public/v1/tunnel-credentials", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name       string `json:"name"`
			Enrollment bool   `json:"enrollment"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		writeJSON(w, http.StatusCreated, map[string]any{
			"id": "tuc_123", "name": body.Name, "status": "active",
			"enrollment_expires_at": nil, "last_used_at": nil, "created_at": "2026-12-27T10:00:00Z", "revoked_at": nil,
			"secret": "ptc_super_secret_value", "enrollment_code": nil,
			"login_command": "pantech-tunnel login --secret ptc_super_secret_value",
		})
	})
	mux.HandleFunc("GET /public/v1/tunnel-credentials", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"data": []map[string]any{{
			"id": "tuc_123", "name": "laptop", "status": "active", "created_at": "2026-12-27T10:00:00Z",
		}}, "next_cursor": nil})
	})
	mux.HandleFunc("GET /public/v1/tunnel-summary", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"domain": "tunnels.example.com", "edges": []any{}, "tunnels": 2, "free_tunnels": 1,
			"billable_tunnels": 1, "max_tunnels": 10, "data_bytes": 0, "free_data_bytes": 0, "billable_data_bytes": 0,
		})
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		ok := f.authOK
		f.mu.Unlock()
		if !ok || r.Header.Get("Authorization") != "Bearer "+testAPIKey {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": map[string]any{
				"code": "UNAUTHORIZED", "message": "The API key is missing or invalid.",
			}})
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func newTestProvider(t *testing.T) plugin.Provider {
	t.Helper()
	schema, err := os.ReadFile(committedSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	info := Provider()
	info.Version = "0.0.0-test"
	p, err := pfbridge.NewProvider(context.Background(), info, pfbridge.ProviderMetadata{PackageSchema: schema})
	if err != nil {
		t.Fatalf("start provider: %v", err)
	}
	return p
}

func configure(t *testing.T, p plugin.Provider, baseURL, apiKey string) error {
	t.Helper()
	inputs := resource.PropertyMap{"baseUrl": resource.NewStringProperty(baseURL + "/public/v1")}
	if apiKey != "" {
		// The gRPC layer unwraps secrets before the bridge sees them, so the
		// in-process provider takes plain values.
		inputs["apiKey"] = resource.NewStringProperty(apiKey)
	}
	checked, err := p.CheckConfig(context.Background(), plugin.CheckConfigRequest{
		URN:  resource.NewURN("test", "test", "", "pulumi:providers:pantech", "default"),
		News: inputs,
	})
	if err != nil {
		return err
	}
	if len(checked.Failures) > 0 {
		t.Fatalf("CheckConfig failures: %+v", checked.Failures)
	}
	// The engine strips secret markers before Configure; do the same.
	plain := propertyvalue.RemoveSecrets(resource.NewObjectProperty(checked.Properties)).ObjectValue()
	_, err = p.Configure(context.Background(), plugin.ConfigureRequest{Inputs: plain})
	return err
}

func TestTunnelCredentialSecretsStaySecret(t *testing.T) {
	t.Setenv("PANTECH_API_KEY", "")
	t.Setenv("PANTECHDYNAMICS_API_KEY", "")
	api, srv := newFakeAPI(t)
	p := newTestProvider(t)
	if err := configure(t, p, srv.URL, testAPIKey); err != nil {
		t.Fatalf("configure: %v", err)
	}
	typ := tokens.Type("pantech:index/tunnelCredential:TunnelCredential")
	urn := resource.NewURN("test", "test", "", typ, "laptop")
	checked, err := p.Check(context.Background(), plugin.CheckRequest{
		URN: urn, Name: "laptop", Type: typ,
		News: resource.PropertyMap{"name": resource.NewStringProperty("laptop")},
	})
	if err != nil || len(checked.Failures) > 0 {
		t.Fatalf("check: %v %+v", err, checked.Failures)
	}
	created, err := p.Create(context.Background(), plugin.CreateRequest{
		URN: urn, Name: "laptop", Type: typ, Properties: checked.Properties,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID != "tuc_123" {
		t.Errorf("id %q, want tuc_123", created.ID)
	}
	for _, k := range []resource.PropertyKey{"secret", "loginCommand"} {
		v, ok := created.Properties[k]
		if !ok {
			t.Errorf("output %s missing", k)
			continue
		}
		if !v.IsSecret() {
			t.Errorf("output %s is not a secret", k)
		}
	}
	if !strings.Contains(strings.Join(api.requests, ","), "POST /public/v1/tunnel-credentials") {
		t.Errorf("create did not call the API: %v", api.requests)
	}
}

func TestInvokeTunnelSummary(t *testing.T) {
	_, srv := newFakeAPI(t)
	p := newTestProvider(t)
	if err := configure(t, p, srv.URL, testAPIKey); err != nil {
		t.Fatalf("configure: %v", err)
	}
	resp, err := p.Invoke(context.Background(), plugin.InvokeRequest{
		Tok:  "pantech:index/getTunnelSummary:getTunnelSummary",
		Args: resource.PropertyMap{},
	})
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if len(resp.Failures) > 0 {
		t.Fatalf("invoke failures: %+v", resp.Failures)
	}
	if got := resp.Properties["maxTunnels"]; !got.IsNumber() || got.NumberValue() != 10 {
		t.Errorf("maxTunnels = %v, want 10", got)
	}
}

func TestWrongAPIKeyIsReportedWithoutLeakingIt(t *testing.T) {
	api, srv := newFakeAPI(t)
	api.authOK = false
	p := newTestProvider(t)
	if err := configure(t, p, srv.URL, testAPIKey); err != nil {
		t.Fatalf("configure: %v", err)
	}
	_, err := p.Invoke(context.Background(), plugin.InvokeRequest{
		Tok: "pantech:index/getTunnelSummary:getTunnelSummary", Args: resource.PropertyMap{},
	})
	resp, _ := p.Invoke(context.Background(), plugin.InvokeRequest{
		Tok: "pantech:index/getTunnelSummary:getTunnelSummary", Args: resource.PropertyMap{},
	})
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	for _, f := range resp.Failures {
		msg += f.Reason
	}
	if msg == "" {
		t.Fatal("a rejected API key did not fail the call")
	}
	if strings.Contains(msg, testAPIKey) {
		t.Errorf("error message leaks the API key: %s", msg)
	}
}

func TestMissingAPIKeyFailsClearly(t *testing.T) {
	t.Setenv("PANTECH_API_KEY", "")
	t.Setenv("PANTECHDYNAMICS_API_KEY", "")
	_, srv := newFakeAPI(t)
	p := newTestProvider(t)
	err := configure(t, p, srv.URL, "")
	if err == nil {
		_, err = p.Invoke(context.Background(), plugin.InvokeRequest{
			Tok: "pantech:index/getTunnelSummary:getTunnelSummary", Args: resource.PropertyMap{},
		})
	}
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "api_key") && !strings.Contains(err.Error(), "apiKey") {
		t.Fatalf("missing API key: got %v, want an error naming the API key", err)
	}
}

func TestAPIKeyFromEnvironment(t *testing.T) {
	t.Setenv("PANTECHDYNAMICS_API_KEY", "")
	t.Setenv("PANTECH_API_KEY", testAPIKey)
	_, srv := newFakeAPI(t)
	p := newTestProvider(t)
	if err := configure(t, p, srv.URL, ""); err != nil {
		t.Fatalf("configure: %v", err)
	}
	resp, err := p.Invoke(context.Background(), plugin.InvokeRequest{
		Tok: "pantech:index/getTunnelSummary:getTunnelSummary", Args: resource.PropertyMap{},
	})
	if err != nil || len(resp.Failures) > 0 {
		t.Fatalf("invoke with PANTECH_API_KEY: %v %+v", err, resp.Failures)
	}
}
