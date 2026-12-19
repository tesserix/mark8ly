// getSentryExpoConfig is a thin wrapper around expo's getDefaultConfig: it
// adds a Debug ID to the bundle so the source maps uploaded at build time can
// be matched to the JS that actually crashed. Without it a stack trace
// arrives as minified bundle offsets, which is no more useful than the native
// frames Apple already gives us — i.e. the whole reason for the SDK is lost.
//
// Swapped by hand rather than by `npx @sentry/wizard`. The wizard rewrites
// this file, and everything below is load-bearing: the NativeWind symlink
// resolution, package-exports (off under SDK 56, where enabling it crashed
// setUpDefaultReactNativeEnvironment at launch), hierarchical lookup staying
// on (disabling it broke nested resolution outright), and the @expo/ui
// mapping. Each was arrived at by debugging a specific failure.
const { getSentryExpoConfig } = require('@sentry/react-native/metro');

// `getSentryExpoConfig` must be handed THIS app's `getDefaultConfig`. Left to
// itself it does a bare `require('expo/metro-config')` from its own location,
// and npm hoists `@sentry/react-native` to the monorepo root — where
// mobile-storefront's Expo SDK 52 lives. Metro then transforms this app's
// React Native 0.85 sources with the SDK 52 toolchain, whose hermes-parser
// (0.23.1) predates Flow's `match` expression, and the bundle dies on
// react-native/src/private/components/virtualview/VirtualView.js:119
// with "';' expected" — a parse error in a file nobody here wrote.
// The `require` below resolves from this directory, i.e. Expo SDK 56 and
// hermes-parser 0.33.3.
const { getDefaultConfig } = require('expo/metro-config');

// NativeWind's tailwindcss@3 requirement is satisfied by a symlink created in
// the `postinstall` (scripts/link-nativewind-tailwind.js): npm hoists
// `nativewind` to the monorepo root where the web apps' tailwindcss@4 lives, so
// the postinstall points nativewind at this app's nested v3 copy. A previous
// approach patched `Module._resolveFilename` here, but that global override
// deadlocked Metro's graph build — the symlink keeps resolution untouched.

const { withNativeWind } = require('nativewind/metro');
const { FileStore } = require('metro-cache');
const path = require('path');

const projectRoot = __dirname;
const monorepoRoot = path.resolve(projectRoot, '../..');

const config = getSentryExpoConfig(projectRoot, { getDefaultConfig });

config.watchFolders = [monorepoRoot];
config.resolver.nodeModulesPaths = [
  path.resolve(projectRoot, 'node_modules'),
  path.resolve(monorepoRoot, 'node_modules'),
];
config.resolver.unstable_enableSymlinks = true;
// On for SDK 58: React Native 0.88 and its @react-native/* packages publish
// entry points only through package.json exports. (Off under SDK 56, where
// enabling it crashed setUpDefaultReactNativeEnvironment at launch.)
config.resolver.unstable_enablePackageExports = true;
// Hierarchical lookup stays ON. It was previously disabled on the theory that
// crawling the monorepo-root node_modules made Metro hang. That diagnosis was
// wrong: the hang came from NativeWind's Tailwind CLI child process dying on a
// v4 install and never being reported (its `fork` handles only `message`, not
// `error`/`exit`), which is now prevented by the postinstall guard. Disabling it
// actively broke resolution of any NESTED dependency — Metro then sees only the
// two `nodeModulesPaths` roots — e.g. `color` requires color-string@^1.9.1,
// which npm nests because the root has 2.x, and bundling failed outright.
// With it enabled the bundle resolves and is FASTER (13.7s vs a 26.3s failure).
config.resolver.disableHierarchicalLookup = false;

// expo-router@56 imported `@expo/ui` unconditionally and npm nested it under
// expo-router, out of reach of the lookup above, so it was mapped here.
// expo-router@58 makes it an optional peer it loads only when installed, so
// the mapping applies only if it resolves.
const expoRouterDir = path.dirname(
  require.resolve('expo-router/package.json', { paths: [projectRoot] }),
);
let expoUiDir;
try {
  expoUiDir = path.dirname(require.resolve('@expo/ui/package.json', { paths: [expoRouterDir, projectRoot] }));
} catch {
  expoUiDir = undefined;
}
if (expoUiDir) {
  config.resolver.extraNodeModules = { ...(config.resolver.extraNodeModules || {}), '@expo/ui': expoUiDir };
}

config.cacheStores = [
  new FileStore({ root: path.join(projectRoot, '.metro-cache') }),
];

module.exports = withNativeWind(config, {
  input: './global.css',
});
