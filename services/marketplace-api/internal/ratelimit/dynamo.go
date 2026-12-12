package ratelimit

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type DynamoStore struct {
	client *dynamodb.Client
	table  string
}

func NewDynamoStore(client *dynamodb.Client, table string) *DynamoStore {
	return &DynamoStore{client: client, table: table}
}
func (s *DynamoStore) Load(ctx context.Context, key string) (State, error) {
	result, err := s.client.GetItem(ctx, &dynamodb.GetItemInput{TableName: aws.String(s.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: key}}, ConsistentRead: aws.Bool(true)})
	if err != nil {
		return State{}, err
	}
	if len(result.Item) == 0 {
		return State{}, nil
	}
	raw, ok := result.Item["state"].(*types.AttributeValueMemberS)
	if !ok {
		return State{}, errQuotaUnavailable
	}
	var state State
	err = json.Unmarshal([]byte(raw.Value), &state)
	return state, err
}
func (s *DynamoStore) Save(ctx context.Context, key, version string, next State) (bool, error) {
	raw, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	condition := "attribute_not_exists(id)"
	var values map[string]types.AttributeValue
	if version != "" {
		condition = "version = :old"
		values = map[string]types.AttributeValue{":old": &types.AttributeValueMemberS{Value: version}}
	}
	_, err = s.client.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(s.table), Item: map[string]types.AttributeValue{
		"id": &types.AttributeValueMemberS{Value: key}, "version": &types.AttributeValueMemberS{Value: next.Version}, "expires": &types.AttributeValueMemberN{Value: strconv.FormatInt(next.Expires, 10)}, "state": &types.AttributeValueMemberS{Value: string(raw)}}, ConditionExpression: aws.String(condition), ExpressionAttributeValues: values})
	var conflict *types.ConditionalCheckFailedException
	if errors.As(err, &conflict) {
		return false, nil
	}
	return err == nil, err
}
