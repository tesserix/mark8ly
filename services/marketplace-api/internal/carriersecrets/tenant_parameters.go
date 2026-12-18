package carriersecrets

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

var tenantParameter = regexp.MustCompile(`^/mark8ly/development/tenants/[a-f0-9-]{36}/shipping/[a-f0-9-]{36}/[a-f0-9-]{36}/shippit/test/[a-f0-9-]{36}/api-key$`)

type RoleAssumer interface {
	AssumeRole(context.Context, *sts.AssumeRoleInput, ...func(*sts.Options)) (*sts.AssumeRoleOutput, error)
}

// TenantParameterConfig obtains an exact-path, short-lived read session; it cannot write.
func TenantParameterConfig(ctx context.Context, api RoleAssumer, role, region, account, stage, name string) (aws.Config, error) {
	return ParameterSession(ctx, api, role, region, account, stage, name, "ssm:GetParameter")
}

func ParameterSession(ctx context.Context, api RoleAssumer, role, region, account, stage, name, action string) (aws.Config, error) {
	if action != "ssm:GetParameter" && action != "ssm:PutParameter" {
		return aws.Config{}, errors.New("carriersecrets: invalid credential operation")
	}
	kmsAction := "kms:Decrypt"
	if action == "ssm:PutParameter" {
		kmsAction = "kms:Encrypt"
	}
	if stage != "development" || region != "ap-south-1" || account != "737498657979" || (!tenantParameter.MatchString(name) && !stationPath(name) && !sandboxPath(name)) || strings.Contains(name, "..") || api == nil {
		return aws.Config{}, errors.New("carriersecrets: invalid tenant parameter")
	}
	arn := "arn:aws:ssm:" + region + ":" + account + ":parameter" + name
	policy, _ := json.Marshal(map[string]any{"Version": "2012-10-17", "Statement": []any{
		map[string]any{"Effect": "Allow", "Action": []string{action}, "Resource": []string{arn}},
		map[string]any{"Effect": "Allow", "Action": []string{kmsAction}, "Resource": "*", "Condition": map[string]any{"StringEquals": map[string]string{"kms:ViaService": "ssm." + region + ".amazonaws.com", "kms:EncryptionContext:PARAMETER_ARN": arn}}},
	}})
	out, err := api.AssumeRole(ctx, &sts.AssumeRoleInput{RoleArn: aws.String(role), RoleSessionName: aws.String("shipping-credential-session"), DurationSeconds: aws.Int32(900), Policy: aws.String(string(policy))})
	if err != nil || out == nil || out.Credentials == nil || aws.ToString(out.Credentials.AccessKeyId) == "" || aws.ToString(out.Credentials.SecretAccessKey) == "" || aws.ToString(out.Credentials.SessionToken) == "" {
		return aws.Config{}, errors.New("carriersecrets: credential session unavailable")
	}
	cred := aws.Credentials{AccessKeyID: aws.ToString(out.Credentials.AccessKeyId), SecretAccessKey: aws.ToString(out.Credentials.SecretAccessKey), SessionToken: aws.ToString(out.Credentials.SessionToken), CanExpire: true, Expires: aws.ToTime(out.Credentials.Expiration)}
	if cred.Expires.IsZero() {
		cred.Expires = time.Now().Add(15 * time.Minute)
	}
	return aws.Config{Region: region, Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return cred, nil }), RetryMaxAttempts: 1}, nil
}

type tenantParameterStore struct {
	Store
	api                          RoleAssumer
	role, region, account, stage string
}

func NewTenantParameterReader(fallback Store, api RoleAssumer, role, region, account, stage string) Store {
	return &tenantParameterStore{fallback, api, role, region, account, stage}
}
func (s *tenantParameterStore) Get(ctx context.Context, ref string) (string, error) {
	const prefix = "ssm:///mark8ly/development/tenants/"
	if !strings.HasPrefix(ref, prefix) || !strings.Contains(ref, "/shippit/test/") {
		return s.Store.Get(ctx, ref)
	}
	if strings.HasSuffix(ref, "/shippit/test/api-key") {
		return s.Store.Get(ctx, ref)
	}
	return s.readParameter(ctx, ref)
}
func (s *tenantParameterStore) readParameter(ctx context.Context, ref string) (string, error) {
	cfg, err := TenantParameterConfig(ctx, s.api, s.role, s.region, s.account, s.stage, strings.TrimPrefix(ref, "ssm://"))
	if err != nil {
		return "", err
	}
	out, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(strings.TrimPrefix(ref, "ssm://")), WithDecryption: aws.Bool(true)})
	if err != nil || out == nil || out.Parameter == nil || out.Parameter.Type != types.ParameterTypeSecureString || aws.ToString(out.Parameter.Value) == "" {
		return "", errors.New("carriersecrets: credential unavailable")
	}
	return aws.ToString(out.Parameter.Value), nil
}
func (s *tenantParameterStore) Destroy(ctx context.Context, ref string) error {
	if strings.HasPrefix(ref, "ssm://") {
		return errors.New("carriersecrets: credentials require control-plane retirement")
	}
	return s.Store.Destroy(ctx, ref)
}

// ValidateTenantShippingReference binds a persisted reference to its owning row before any read.
func ValidateTenantShippingReference(ref, tenant, store, warehouse string) error {
	name := strings.TrimPrefix(ref, "ssm://")
	prefix := "/mark8ly/development/tenants/" + tenant + "/shipping/" + store + "/" + warehouse + "/shippit/test/"
	if !strings.HasPrefix(ref, "ssm://") || !tenantParameter.MatchString(name) || !strings.HasPrefix(name, prefix) {
		return errors.New("carriersecrets: credential ownership mismatch")
	}
	return nil
}
func (s *tenantParameterStore) Put(ctx context.Context, scope Scope, plaintext string) (string, error) {
	if scope.Provider == "shippit" {
		return "", errors.New("carriersecrets: Shippit writes require the provisioning boundary")
	}
	return s.Store.Put(ctx, scope, plaintext)
}
