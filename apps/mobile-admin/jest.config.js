const path = require('node:path');
const expoPreset = require('jest-expo/jest-preset');
const { createRequire } = require('node:module');

// Resolve SDK dependencies from this workspace after npm hoisting.
const packageRoot = (name) => path.dirname(require.resolve(`${name}/package.json`));
const expoRequire = createRequire(require.resolve('expo/package.json'));
const expoDependencyRoot = (name) => path.dirname(expoRequire.resolve(`${name}/package.json`));

// RN 0.88 moved some public subpaths (setup-env, asset-registry, ...) behind
// package.json exports; the directory catch-all below would miss them.
function rnExportMappers() {
  const root = packageRoot('react-native');
  const { exports } = require(`${root}/package.json`);
  return Object.fromEntries(
    Object.entries(exports)
      .map(([key, target]) => [key, typeof target === 'string' ? target : target?.default])
      .filter(([key, target]) => key.startsWith('./') && !key.includes('*') && typeof target === 'string' && key !== './package.json')
      .map(([key, target]) => [`^react-native/${key.slice(2)}$`, path.join(root, target)]),
  );
}

module.exports = {
  preset: 'jest-expo',
  // The native Google sheet has no TurboModule under Jest; its own mock
  // stands in for it.
  setupFiles: [
    ...(expoPreset.setupFiles ?? []),
    `${packageRoot('@react-native-google-signin/google-signin')}/jest/build/jest/setup.js`,
  ],
  // Transform the ESM decoder behind the legacy CommonJS navigation bridge.
  transformIgnorePatterns: expoPreset.transformIgnorePatterns.map((pattern) =>
    pattern.replace('(?!(.pnpm|', '(?!(safe-decode-uri-component|.pnpm|'),
  ),
  moduleNameMapper: {
    '^react-native$': packageRoot('react-native'),
    ...rnExportMappers(),
    '^react-native/(.*)$': `${packageRoot('react-native')}/$1`,
    '^react$': packageRoot('react'),
    '^react/(.*)$': `${packageRoot('react')}/$1`,
    '^expo-haptics$': packageRoot('expo-haptics'),
    '^expo-haptics/(.*)$': `${packageRoot('expo-haptics')}/$1`,
    '^expo-secure-store$': packageRoot('expo-secure-store'),
    '^expo-secure-store/(.*)$': `${packageRoot('expo-secure-store')}/$1`,
    '^expo/virtual/(.*)$': `${packageRoot('expo')}/virtual/$1`,
    '^expo-modules-core$': expoDependencyRoot('expo-modules-core'),
    '^expo-modules-core/(.*)$': `${expoDependencyRoot('expo-modules-core')}/$1`,
    '^expo-asset$': expoDependencyRoot('expo-asset'),
    '^expo-asset/(.*)$': `${expoDependencyRoot('expo-asset')}/$1`,
    '^expo$': packageRoot('expo'),
    '^expo/(.*)$': `${packageRoot('expo')}/$1`,
    '^@gorhom/bottom-sheet$': '<rootDir>/lib/test-support/gorhom-bottom-sheet-mock',
  },
};
