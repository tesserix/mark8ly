package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
	"github.com/mark8ly/marketplace-api/internal/crypto"
)

func testAES(t *testing.T) crypto.Encryptor {
	t.Helper()
	enc, err := crypto.NewAESEncryptor([]byte(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	return enc
}

// AWS reads only inline (AES) references. -to=inline copies every bao://
// value into an inline ciphertext under the shared ENCRYPTION_KEY, so both
// GKE (ChainStore reads inline) and AWS can read the row.
func TestBackfillToInline_RewritesBaoRefsToReadableCiphertext(t *testing.T) {
	ctx := context.Background()
	enc := testAES(t)
	// GKE's real chain carries the same Encryptor, which is how it reads inline refs.
	chain := carriersecrets.NewChainStore(carriersecrets.ChainConfig{
		Bao: carriersecrets.NewFakeClient(), Encryptor: enc, Primary: carriersecrets.BackendBao,
	})
	scope := scopeFor("secret_key")
	baoRef, err := chain.Put(ctx, scope, "sk_test_123")
	if err != nil || !carriersecrets.IsBaoRef(baoRef) {
		t.Fatalf("seed: %q %v", baoRef, err)
	}

	rows := &recordingRowStore{rows: []Row{
		{Table: "shipping_carrier_configs", Column: "api_key_encrypted", ID: "r1", Ref: baoRef, Scope: scope},
		{Table: "payment_gateway_configs", Column: "api_key_encrypted", ID: "r2", Ref: "", Scope: scope},
	}}
	b := &Backfiller{Rows: rows, Store: chain, Inline: carriersecrets.NewInlineStore(enc), ToInline: true}
	res, err := b.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Migrated != 1 || res.Skipped != 1 || res.Failed != 0 {
		t.Fatalf("result %+v", res)
	}
	if len(rows.updates) != 1 {
		t.Fatalf("updates %d", len(rows.updates))
	}
	newRef := rows.updates[0].newRef
	if carriersecrets.IsBaoRef(newRef) || strings.Contains(newRef, "sk_test_123") {
		t.Fatalf("new ref is not an opaque inline ciphertext: %q", newRef)
	}
	if got, err := enc.Decrypt(newRef); err != nil || got != "sk_test_123" {
		t.Fatalf("AWS-side decrypt: %q %v", got, err)
	}
	if got, err := chain.Get(ctx, newRef); err != nil || got != "sk_test_123" {
		t.Fatalf("GKE-side read: %q %v", got, err)
	}

	// Idempotent: a second run finds nothing left on bao://.
	rows.rows[0].Ref = newRef
	rows.updates = nil
	res, _ = b.Run(ctx)
	if res.Migrated != 0 || len(rows.updates) != 0 {
		t.Fatalf("second run migrated %+v", res)
	}
}

func TestBackfillToInline_DryRunWritesNothing(t *testing.T) {
	ctx := context.Background()
	chain, _ := newTestChainStore()
	scope := scopeFor("api_key")
	baoRef, _ := chain.Put(ctx, scope, "v")
	rows := &recordingRowStore{rows: []Row{{Table: "t", Column: "c", ID: "r", Ref: baoRef, Scope: scope}}}
	b := &Backfiller{Rows: rows, Store: chain, Inline: carriersecrets.NewInlineStore(testAES(t)), ToInline: true, DryRun: true}
	res, _ := b.Run(ctx)
	if res.Migrated != 1 || len(rows.updates) != 0 {
		t.Fatalf("dry run: %+v updates=%d", res, len(rows.updates))
	}
}

// A no-op encryptor would write the plaintext key into the column.
func TestRequireRealEncryption(t *testing.T) {
	if requireAES("noop") == nil || requireAES("") == nil {
		t.Fatal("must refuse without AES")
	}
	if requireAES("aes") != nil {
		t.Fatal("aes must pass")
	}
}
