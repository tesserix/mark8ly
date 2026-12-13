export function buildEnvironment(environment = {}) {
  return Object.fromEntries(
    Object.entries(environment).filter(
      ([name]) =>
        name.startsWith("NEXT_PUBLIC_") ||
        !(
          /TOKEN|PASSWORD|SECRET|CREDENTIAL/i.test(name) ||
          /(?:^|_)API_KEY$/i.test(name) ||
          name === "AWS_ACCESS_KEY_ID" ||
          name === "DEV_RECIPIENTS"
        ),
    ),
  );
}
