//go:build dynamodbintegration

package ratelimit

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

func TestDynamoQuotaAcrossIndependentClients(t *testing.T) {
	endpoint := os.Getenv("DYNAMODB_TEST_ENDPOINT")
	if endpoint != "http://127.0.0.1:18765" {
		t.Fatal("requires the isolated loopback DynamoDB emulator")
	}
	newClient := func() *dynamodb.Client {
		return dynamodb.New(dynamodb.Options{Region: "ap-south-1", BaseEndpoint: aws.String(endpoint), Credentials: credentials.NewStaticCredentialsProvider("synthetic", "synthetic", ""), RetryMaxAttempts: 1})
	}
	client := newClient()
	ctx := context.Background()
	table := "synthetic-quota"
	_, err := client.CreateTable(ctx, &dynamodb.CreateTableInput{TableName: &table, AttributeDefinitions: []types.AttributeDefinition{{AttributeName: aws.String("id"), AttributeType: types.ScalarAttributeTypeS}}, KeySchema: []types.KeySchemaElement{{AttributeName: aws.String("id"), KeyType: types.KeyTypeHash}}, BillingMode: types.BillingModePayPerRequest})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := client.DeleteTable(ctx, &dynamodb.DeleteTableInput{TableName: &table})
		if err != nil {
			t.Error(err)
		}
	})
	a := NewShared(NewDynamoStore(client, table))
	b := NewShared(NewDynamoStore(newClient(), table))
	// Warm the independent HTTP connections before measuring the bounded quota calls.
	for _, lim := range []*Shared{a, b} {
		if _, _, err := lim.Token(ctx, "warm", "synthetic", 1, 2); err != nil {
			t.Fatal(err)
		}
	}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			lim := a
			if i%2 == 1 {
				lim = b
			}
			ok, _, err := lim.Token(ctx, "concurrent", "203.0.113.1", 0.001, 5)
			if err != nil {
				t.Error(err)
			}
			if ok {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 5 {
		t.Fatalf("accepted %d, want exactly 5", accepted.Load())
	}
	for range 2 {
		if ok, _, err := a.Window(ctx, "subscription", "visitor", time.Minute, 2); !ok || err != nil {
			t.Fatalf("window: allowed=%v err=%v", ok, err)
		}
	}
	if ok, _, err := b.Window(ctx, "subscription", "visitor", time.Minute, 2); ok || err != nil {
		t.Fatalf("window exceeded: allowed=%v err=%v", ok, err)
	}
}
