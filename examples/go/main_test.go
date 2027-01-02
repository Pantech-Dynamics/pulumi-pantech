package main

import (
	"sync"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/common/resource"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

// mocks answers the engine without calling the cloud.
type mocks struct {
	mu      sync.Mutex
	created []string
}

func (m *mocks) NewResource(args pulumi.MockResourceArgs) (string, resource.PropertyMap, error) {
	m.mu.Lock()
	m.created = append(m.created, args.TypeToken)
	m.mu.Unlock()
	return args.Name + "_id", args.Inputs, nil
}

func (m *mocks) Call(args pulumi.MockCallArgs) (resource.PropertyMap, error) {
	return args.Args, nil
}

func TestProgram(t *testing.T) {
	t.Setenv("PULUMI_CONFIG", `{"pantech-example-go:sshPublicKey":"ssh-ed25519 AAAA test","pantech-example-go:valkeyPassword":"a-long-test-password"}`)
	m := &mocks{}
	err := pulumi.RunErr(program, pulumi.WithMocks("pantech-example-go", "dev", m))
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if len(m.created) != 13 {
		t.Errorf("created %d resources, want 13: %v", len(m.created), m.created)
	}
}
