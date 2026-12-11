import * as AppleAuthentication from 'expo-apple-authentication';
import * as Crypto from 'expo-crypto';
import {
  GoogleSignin,
  isErrorWithCode,
  isSuccessResponse,
  statusCodes,
} from '@react-native-google-signin/google-signin';

import { getEnv } from '@repo/mobile-shared/config/env';
import type { NativeIdentity } from '@repo/mobile-shared/auth/zitadel-signin';

/**
 * The phone's own Google and Apple sign-in sheets. Each returns the
 * identity token the server verifies, or null when the merchant closed the
 * sheet. The server never trusts anything here but the signed token.
 */

let googleConfigured = false;

/** True when this build carries the Google client ids the sheet needs. */
export function googleSignInAvailable(): boolean {
  return getEnv().googleWebClientId !== '';
}

export async function googleIdentity(): Promise<NativeIdentity | null> {
  const env = getEnv();
  if (!googleConfigured) {
    // webClientId makes Google mint the ID token for the web client, which
    // is the audience the server accepts; iosClientId is the iOS app's own.
    GoogleSignin.configure({
      webClientId: env.googleWebClientId,
      iosClientId: env.googleIosClientId || undefined,
      scopes: ['email'],
    });
    googleConfigured = true;
  }
  try {
    await GoogleSignin.hasPlayServices({ showPlayServicesUpdateDialog: true });
    const res = await GoogleSignin.signIn();
    if (!isSuccessResponse(res)) return null;
    const idToken = res.data.idToken ?? '';
    // Forget the Google account locally so the next sign-in shows the
    // account picker again (a merchant with two stores may use two emails).
    await GoogleSignin.signOut().catch(() => undefined);
    return { idToken };
  } catch (e) {
    if (isErrorWithCode(e) && e.code === statusCodes.SIGN_IN_CANCELLED) return null;
    throw e;
  }
}

export async function appleSignInAvailable(): Promise<boolean> {
  try {
    return await AppleAuthentication.isAvailableAsync();
  } catch {
    return false;
  }
}

export async function appleIdentity(): Promise<NativeIdentity | null> {
  // The raw nonce goes to our server; Apple gets (and signs) its SHA-256, so
  // a token minted for another request does not verify here.
  const nonce = Crypto.randomUUID();
  const hashed = await Crypto.digestStringAsync(Crypto.CryptoDigestAlgorithm.SHA256, nonce);
  try {
    const cred = await AppleAuthentication.signInAsync({
      requestedScopes: [AppleAuthentication.AppleAuthenticationScope.EMAIL],
      nonce: hashed,
    });
    return { idToken: cred.identityToken ?? '', nonce };
  } catch (e) {
    if ((e as { code?: string })?.code === 'ERR_REQUEST_CANCELED') return null;
    throw e;
  }
}
