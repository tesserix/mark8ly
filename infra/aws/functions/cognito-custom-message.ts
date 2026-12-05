// Lambda entry for both pools' CustomMessage trigger. The logic and its tests
// live in packages/aws-runtime; a relative import keeps the bundle to that file.
export { handler } from "../../../packages/aws-runtime/src/cognito-custom-message";
