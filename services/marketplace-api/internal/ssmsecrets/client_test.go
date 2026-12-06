package ssmsecrets

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

type fakeSSM struct {
	m map[string]*ssm.PutParameterInput
}

func (f *fakeSSM) PutParameter(_ context.Context, in *ssm.PutParameterInput, _ ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	f.m[*in.Name] = in
	return &ssm.PutParameterOutput{}, nil
}

func (f *fakeSSM) GetParameter(_ context.Context, in *ssm.GetParameterInput, _ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	p, ok := f.m[*in.Name]
	if !ok {
		return nil, &types.ParameterNotFound{}
	}
	if !aws.ToBool(in.WithDecryption) {
		return nil, errors.New("read without decryption")
	}
	return &ssm.GetParameterOutput{Parameter: &types.Parameter{Value: p.Value}}, nil
}

func (f *fakeSSM) DeleteParameter(_ context.Context, in *ssm.DeleteParameterInput, _ ...func(*ssm.Options)) (*ssm.DeleteParameterOutput, error) {
	if _, ok := f.m[*in.Name]; !ok {
		return nil, &types.ParameterNotFound{}
	}
	delete(f.m, *in.Name)
	return &ssm.DeleteParameterOutput{}, nil
}

func TestRoundTrip(t *testing.T) {
	ctx := context.Background()
	f := &fakeSSM{m: map[string]*ssm.PutParameterInput{}}
	c := New(f, "/mark8ly/dev/app-secrets/")
	name := "kv/mark8ly/marketplace-api/break-glass/t1"

	if _, err := c.AccessLatest(ctx, name); !errors.Is(err, carriersecrets.ErrSecretNotFound) {
		t.Fatalf("missing: got %v, want ErrSecretNotFound", err)
	}
	if err := c.CreateOrAddVersion(ctx, name, []byte("v1")); err != nil {
		t.Fatal(err)
	}
	if err := c.CreateOrAddVersion(ctx, name, []byte("v2")); err != nil {
		t.Fatal(err)
	}
	stored := f.m["/mark8ly/dev/app-secrets/"+name]
	if stored == nil || stored.Type != types.ParameterTypeSecureString || !aws.ToBool(stored.Overwrite) {
		t.Fatalf("want an overwritten SecureString under the prefix, got %+v", f.m)
	}
	got, err := c.AccessLatest(ctx, name)
	if err != nil || string(got) != "v2" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := c.DeleteSecret(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteSecret(ctx, name); err != nil {
		t.Fatalf("second delete should be a no-op, got %v", err)
	}
	if err := c.CreateOrAddVersion(ctx, "../escape", nil); err == nil {
		t.Fatal("want a path with .. rejected")
	}
}
