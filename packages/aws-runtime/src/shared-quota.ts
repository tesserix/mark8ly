import { AwsClient } from "aws4fetch";

type DynamoResult = {
  Item?: { state?: { S?: string } };
  __type?: string;
  conflict?: boolean;
};

type State = { version: string; events: number[]; expires: number };

/** Returns null only for local development without a configured shared store. */
export async function consumeSharedWindow(
  identity: string,
  duration: number,
  limit: number,
): Promise<boolean | null> {
  const table = process.env.RATE_LIMIT_TABLE;
  if (!table) {
    if (
      process.env.RATE_LIMIT_REQUIRE_SHARED === "true" ||
      process.env.AWS_LAMBDA_FUNCTION_NAME
    )
      throw new Error("quota unavailable");
    return null;
  }
  const region = process.env.AWS_REGION;
  if (!region || duration <= 0 || limit < 1)
    throw new Error("quota unavailable");
  const client = new AwsClient({
    accessKeyId: process.env.AWS_ACCESS_KEY_ID ?? "",
    secretAccessKey: process.env.AWS_SECRET_ACCESS_KEY ?? "",
    sessionToken: process.env.AWS_SESSION_TOKEN,
    service: "dynamodb",
    region,
    retries: 0,
  });
  const digest = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(`window:onboarding-visitor\0${identity}`),
  );
  const key = Array.from(new Uint8Array(digest), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
  const signal = AbortSignal.timeout(300);
  async function call(operation: string, body: unknown): Promise<DynamoResult> {
    try {
      const response = await client.fetch(
        `https://dynamodb.${region}.amazonaws.com/`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/x-amz-json-1.0",
            "X-Amz-Target": `DynamoDB_20120810.${operation}`,
          },
          body: JSON.stringify(body),
          signal,
        },
      );
      const result = await response.json();
      if (!response.ok) {
        if (
          operation === "PutItem" &&
          result.__type?.endsWith("#ConditionalCheckFailedException")
        )
          return { conflict: true };
        throw new Error("quota unavailable");
      }
      return result;
    } catch {
      throw new Error("quota unavailable");
    }
  }
  for (let attempt = 0; attempt < 16; attempt++) {
    const result = await call("GetItem", {
      TableName: table,
      Key: { id: { S: key } },
      ConsistentRead: true,
    });
    const old: State | undefined = result.Item?.state?.S
      ? JSON.parse(result.Item.state.S)
      : undefined;
    const now = Date.now();
    const events =
      old && old.expires * 1000 > now
        ? old.events.filter((timestamp) => timestamp > now - duration)
        : [];
    if (events.length >= limit) return false;
    const next = {
      version: crypto.randomUUID(),
      events: [...events, now],
      expires: Math.ceil((now + duration) / 1000),
    };
    const saved = await call("PutItem", {
      TableName: table,
      Item: {
        id: { S: key },
        version: { S: next.version },
        expires: { N: String(next.expires) },
        state: { S: JSON.stringify(next) },
      },
      ConditionExpression: old ? "version = :old" : "attribute_not_exists(id)",
      ...(old
        ? { ExpressionAttributeValues: { ":old": { S: old.version } } }
        : {}),
    });
    if (!saved.conflict) return true;
  }
  throw new Error("quota unavailable");
}
