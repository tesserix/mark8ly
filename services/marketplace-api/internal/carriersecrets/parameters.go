package carriersecrets

import (
	"context"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"strings"
)

// ParameterReader requires read access only; it cannot create or delete credentials.
type ParameterReader interface {
	GetParameter(context.Context, *ssm.GetParameterInput, ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

type parameterStore struct {
	Store
	reader  ParameterReader
	allowed map[string]bool
}

// NewParameterReader routes exact platform SSM references without changing legacy storage.
func NewParameterReader(fallback Store, reader ParameterReader, parameters []string) Store {
	allowed := make(map[string]bool, len(parameters))
	for _, name := range parameters {
		allowed[name] = true
	}
	return &parameterStore{Store: fallback, reader: reader, allowed: allowed}
}

func (s *parameterStore) Get(ctx context.Context, ref string) (string, error) {
	if !strings.HasPrefix(ref, "ssm://") {
		return s.Store.Get(ctx, ref)
	}
	name := strings.TrimPrefix(ref, "ssm://")
	if !s.allowed[name] || s.reader == nil {
		return "", errors.New("carriersecrets: parameter is not permitted")
	}
	out, err := s.reader.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name), WithDecryption: aws.Bool(true)})
	if err != nil {
		return "", errors.New("carriersecrets: parameter read failed")
	}
	if out == nil || out.Parameter == nil || out.Parameter.Type != types.ParameterTypeSecureString || aws.ToString(out.Parameter.Value) == "" {
		return "", errors.New("carriersecrets: expected a nonempty SecureString")
	}
	return aws.ToString(out.Parameter.Value), nil
}

func (s *parameterStore) Destroy(ctx context.Context, ref string) error {
	if strings.HasPrefix(ref, "ssm://") {
		return errors.New("carriersecrets: platform parameters are read-only")
	}
	return s.Store.Destroy(ctx, ref)
}
