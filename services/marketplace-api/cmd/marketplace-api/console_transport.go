package main

import (
	"context"
	"fmt"
	"net/http"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"

	"github.com/mark8ly/marketplace-api/internal/awssign"
)

// consoleTransport returns a RoundTripper that SigV4-signs requests to
// Tesserix platform-api's IAM-only function URL with this process's own AWS
// role. The region comes from AWS_REGION, which Lambda and ECS set.
func consoleTransport(ctx context.Context) (http.RoundTripper, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	return awssign.NewTransport(nil, awsCfg.Credentials, awsCfg.Region), nil
}
