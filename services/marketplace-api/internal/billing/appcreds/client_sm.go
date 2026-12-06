package appcreds

import (
	"context"
	"errors"

	"github.com/mark8ly/marketplace-api/internal/carriersecrets"
)

// clientSM stores credentials through any carriersecrets.SecretClient (on
// AWS, SSM Parameter Store), at the same tenant-scoped paths as baoSM.
type clientSM struct {
	client    carriersecrets.SecretClient
	projectID string
}

func NewClientSM(client carriersecrets.SecretClient, projectID string) SM {
	return &clientSM{client: client, projectID: projectID}
}

func (c *clientSM) CreateOrAddVersion(ctx context.Context, name string, payload []byte) error {
	path, err := credPath(name, c.projectID)
	if err != nil {
		return err
	}
	return c.client.CreateOrAddVersion(ctx, path, payload)
}

func (c *clientSM) AccessLatest(ctx context.Context, name string) ([]byte, error) {
	path, err := credPath(name, c.projectID)
	if err != nil {
		return nil, err
	}
	payload, err := c.client.AccessLatest(ctx, path)
	if errors.Is(err, carriersecrets.ErrSecretNotFound) {
		return nil, ErrSMNotFound
	}
	return payload, err
}

func (c *clientSM) Delete(ctx context.Context, name string) error {
	path, err := credPath(name, c.projectID)
	if err != nil {
		return err
	}
	return c.client.DeleteSecret(ctx, path)
}
