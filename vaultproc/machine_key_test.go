//go:build linux || darwin || windows

package vaultproc

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/castrowithcee/qatlas-kit/background"
	"github.com/castrowithcee/qatlas-kit/vault"
)

func TestStartHoldsAVaultUnlockedWithItsMachineKey(t *testing.T) {
	opts := vault.Options{
		Dir: filepath.Join(t.TempDir(), "vault"),
		Files: vault.Files{Key: "key.age", MachineKey: "machine.age", Bridge: "bridge.age", PreviousKey: "previous.age",
			Recipient: "recipient", Document: "secrets.age", Pending: "pending"},
		Schemas:    []int{1},
		WorkFactor: 4,
	}
	created, err := vault.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := created.Create("example passphrase", []byte(testDocument)); err != nil {
		t.Fatal(err)
	}
	machineKey, err := created.NewMachineKey()
	if err != nil {
		t.Fatal(err)
	}
	v, err := vault.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.UnlockWithMachineKey(machineKey); err != nil {
		t.Fatalf("UnlockWithMachineKey() error = %v", err)
	}
	snap, err := v.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	recipient, err := v.Recipient()
	if err != nil {
		t.Fatal(err)
	}

	e := testEndpoint(t)
	client := &Client{Endpoint: e, Recipient: recipient, Version: 1, ProofLabel: testLabel}
	ctx := context.Background()
	if _, err := Start(ctx, client, helperCommand("serve", e), snap, background.Options{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Lock(context.Background()) })
	var got string
	if err := client.Call(ctx, "get", nil, &got); err != nil || got != testDocument {
		t.Fatalf("get = %q, %v", got, err)
	}
}
