// Package ssmsecrets stores named secrets as SSM Parameter Store
// SecureStrings (KMS-encrypted with the account's aws/ssm key). It
// implements carriersecrets.SecretClient, the same three-call shape the
// OpenBao client has, so break-glass and white-label app credentials move
// to AWS by swapping the client. Names are kept verbatim under prefix, so
// paths already stored in the database (break_glass_accounts.secret_path)
// stay valid.
package ssmsecrets

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

// API is the part of *ssm.Client this package calls.
type API interface {
	PutParameter(context.Context, *ssm.PutParameterInput, ...func(*ssm.Options)) (*ssm.PutParameterOutput, error)
	GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
	DeleteParameter(context.Context, *ssm.DeleteParameterInput, ...func(*ssm.Options)) (*ssm.DeleteParameterOutput, error)
}

type Client struct {
	api    API
	prefix string
}

// New returns a client writing under prefix (e.g. "/mark8ly/dev/app-secrets").
func New(api API, prefix string) *Client {
	return &Client{api: api, prefix: strings.TrimSuffix(prefix, "/")}
}

func (c *Client) param(name string) (*string, error) {
	name = strings.Trim(name, "/")
	if name == "" || strings.Contains(name, "..") {
		return nil, errors.New("ssmsecrets: invalid secret name")
	}
	return aws.String(c.prefix + "/" + name), nil
}

// CreateOrAddVersion writes payload, replacing any earlier value. SSM keeps
// the previous 100 versions itself. Intelligent tiering stays on the free
// standard tier up to 4 KB and moves larger values to advanced.
func (c *Client) CreateOrAddVersion(ctx context.Context, name string, payload []byte) error {
	p, err := c.param(name)
	if err != nil {
		return err
	}
	_, err = c.api.PutParameter(ctx, &ssm.PutParameterInput{
		Name:      p,
		Value:     aws.String(string(payload)),
		Type:      types.ParameterTypeSecureString,
		Overwrite: aws.Bool(true),
		Tier:      types.ParameterTierIntelligentTiering,
	})
	return err
}

func (c *Client) AccessLatest(ctx context.Context, name string) ([]byte, error) {
	p, err := c.param(name)
	if err != nil {
		return nil, err
	}
	out, err := c.api.GetParameter(ctx, &ssm.GetParameterInput{Name: p, WithDecryption: aws.Bool(true)})
	var nf *types.ParameterNotFound
	if errors.As(err, &nf) {
		return nil, carriersecrets.ErrSecretNotFound
	}
	if err != nil {
		return nil, err
	}
	return []byte(aws.ToString(out.Parameter.Value)), nil
}

func (c *Client) DeleteSecret(ctx context.Context, name string) error {
	p, err := c.param(name)
	if err != nil {
		return err
	}
	_, err = c.api.DeleteParameter(ctx, &ssm.DeleteParameterInput{Name: p})
	var nf *types.ParameterNotFound
	if errors.As(err, &nf) {
		return nil
	}
	return err
}

var _ carriersecrets.SecretClient = (*Client)(nil)
