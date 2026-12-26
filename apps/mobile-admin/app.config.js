const fs = require('fs');
const path = require('path');

// Demo-auth builds (EXPO_PUBLIC_AUTH_BACKEND=demo) skip the native Google and
// Apple sign-in plugins: the demo backend never uses them.
const USE_DEMO_AUTH = process.env.EXPO_PUBLIC_AUTH_BACKEND === 'demo';

// Only the public callback scheme is needed on iOS. EAS profiles supply it.
const IOS_GOOGLE_URL_SCHEME =
  process.env.EXPO_PUBLIC_GOOGLE_IOS_URL_SCHEME ||
  require('./eas.json').build.production.env.EXPO_PUBLIC_GOOGLE_IOS_URL_SCHEME;

// The CI file is created only while EAS packages a trusted Android build.
const androidConfig = fs.existsSync(path.join(__dirname, '.eas-android-input.json'))
  ? './.eas-android-input.json'
  : './google-services.json';

const PRODUCTION = {
  name: 'Mark8ly Admin',
  bundleIdentifier: 'com.mark8ly.admin',
  androidPackage: 'com.mark8ly.admin',
  extra: {
    apiBaseUrl: process.env.EXPO_PUBLIC_API_URL || 'https://api.mark8ly.com',
    storefrontUrl: 'https://mark8ly.com',
    adminWebUrl: 'https://admin.mark8ly.com',
    signupUrl: 'https://mark8ly.com',
    // Native Google sign-in. Public client ids, not secrets; the server
    // accepts ID tokens for these in MOBILE_GOOGLE_CLIENT_IDS.
    googleWebClientId: process.env.EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID || '',
    googleIosClientId: process.env.EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID || '',
    // PostHog (public project key, same project as the web apps). Every build
    // sends; only the production profile is tagged production, the rest are
    // environment=development and hidden by the project's test filter.
    posthogKey: process.env.EXPO_PUBLIC_POSTHOG_KEY || '',
    posthogHost: 'https://eu.i.posthog.com',
    posthogEnvironment:
      process.env.EAS_BUILD_PROFILE === 'production' ? 'production' : 'development',
  },
};

module.exports = {
  expo: {
    name: PRODUCTION.name,
    // Expo account that owns the EAS project — same org as the Home-Chef
    // apps, so `eas login` / credentials are shared. `eas init` creates the
    // mark8ly-admin project under this org and fills extra.eas.projectId.
    owner: 'tesserix-org',
    slug: 'mark8ly-admin',
    scheme: 'mark8ly-admin',
    version: '1.0.0',
    orientation: 'portrait',
    icon: './assets/icon.png',
    userInterfaceStyle: 'light',
    newArchEnabled: true,
    jsEngine: 'hermes',
    splash: {
      image: './assets/splash.png',
      resizeMode: 'contain',
      backgroundColor: '#F7F6F2',
    },
    ios: {
      supportsTablet: false,
      bundleIdentifier: PRODUCTION.bundleIdentifier,
      infoPlist: {
        NSPhotoLibraryUsageDescription:
          'Select product images from your library',
        ITSAppUsesNonExemptEncryption: false,
      },
      // webcredentials: lets iOS offer this app's passkeys for the relying
      // party the server names (mark8ly.com, or dev.mark8ly.com on development).
      associatedDomains: [
        'applinks:admin.mark8ly.com',
        'webcredentials:mark8ly.com',
        'webcredentials:dev.mark8ly.com',
      ],
      usesAppleSignIn: true,
    },
    android: {
      adaptiveIcon: {
        foregroundImage: './assets/adaptive-icon.png',
        backgroundColor: '#F7F6F2',
      },
      package: PRODUCTION.androidPackage,
      // google-services.json carries the FCM sender expo-notifications uses
      // for Android push. Firebase Auth is gone (sign-in is Cognito via the
      // mark8ly API); only push still reads this file.
      ...(USE_DEMO_AUTH
        ? {}
        : {
            googleServicesFile:
              process.env.GOOGLE_SERVICES_JSON || androidConfig,
          }),
      intentFilters: [
        {
          action: 'VIEW',
          autoVerify: true,
          data: [
            // Same sections the iOS AASA claims (apps/admin/app/.well-known/
            // apple-app-site-association/route.ts). Not '/': reset-password and
            // accept-invite links must stay in the browser.
            ...[
              'dashboard',
              'orders',
              'products',
              'customers',
              'marketing',
              'settings',
              'support',
            ].map((section) => ({
              scheme: 'https',
              host: 'admin.mark8ly.com',
              pathPrefix: `/${section}`,
            })),
          ],
          category: ['BROWSABLE', 'DEFAULT'],
        },
      ],
    },
    plugins: [
      'expo-router',
      // Adds the native crash handler and, at build time, uploads the JS
      // source maps EAS produces — without those a JS stack trace arrives
      // as minified bundle offsets and is no more useful than Apple's.
      //
      // organization/project are identifiers, not secrets, so they live here
      // rather than in an EAS secret. The credential that pairs with them is
      // SENTRY_AUTH_TOKEN, which the build reads from the environment and
      // which must never be written into this repo or a sentry.properties
      // file — it can write releases across the whole org.
      [
        '@sentry/react-native',
        { organization: 'tesserix', project: 'mark8ly-mobile-admin' },
      ],
      'expo-font',
      // expo-image ships a config plugin as of 56.0.13 and `expo install
      // --check` now expects it declared. It only writes the Podfile property
      // `expo-image.disable-libdav1d`, and we want its default, so this is a
      // no-op today — it is here so the doctor check passes cleanly rather
      // than because anything depends on it.
      'expo-image',
      'expo-secure-store',
      // Library only: no screen opens the camera, and a declared camera with no
      // visible use is an App Review 5.1.1 rejection. false strips the iOS keys
      // and blocks CAMERA/RECORD_AUDIO on Android.
      ['expo-image-picker', { cameraPermission: false, microphonePermission: false }],
      'expo-notifications',
      [
        'expo-build-properties',
        {
          ios: { newArchEnabled: true, useFrameworks: 'static' },
          // R8. Play rejected nothing without it, but it warned on every
          // upload that the bundle carries no deobfuscation file — with
          // minification off there is no mapping.txt for AGP to embed, so
          // Play-side crashes and ANRs arrive as unreadable frames. AGP puts
          // the mapping into the AAB itself once this is on, which is the only
          // route Play accepts for an app bundle.
          //
          // shrinkResources is deliberately NOT enabled alongside it. It
          // strips resources reachable only by name, which is exactly how
          // react-native resolves drawables, and the size win is not worth
          // debugging a missing icon in a release build.
          android: { enableMinifyInReleaseBuilds: true },
        },
      ],
      // Must come after expo-build-properties: it edits the Podfile that
      // plugin's `post_install` block lives in. Without it @sentry/react-native
      // builds against the monorepo root's React Native 0.76.9 rather than this
      // app's 0.85.3, and the iOS archive fails inside RNSentry — on a missing
      // folly/coro/Coroutine.h, then on the pre-0.81 Hermes profiler API.
      './plugins/with-sentry-monorepo-hoisting',
      ...(USE_DEMO_AUTH
        ? []
        : [
            'expo-apple-authentication',
            [
              '@react-native-google-signin/google-signin',
              { iosUrlScheme: IOS_GOOGLE_URL_SCHEME },
            ],
          ]),
    ],
    extra: {
      // EAS project @tesserix-org/mark8ly-admin (created via `eas init`).
      eas: { projectId: '91d5bf29-4062-401d-b19d-170bb97ce5cc' },
      ...PRODUCTION.extra,
    },
  },
};
