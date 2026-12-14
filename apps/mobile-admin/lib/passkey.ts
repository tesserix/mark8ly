import { Platform } from 'react-native';
import { Passkey } from 'react-native-passkey';
import type { PasskeyPlatform } from '@repo/mobile-shared/auth/zitadel-client';

/**
 * The phone's passkey sheets (react-native-passkey), shaped as the JSON-in,
 * JSON-out ceremonies the shared sign-in flow takes. "" means the merchant
 * closed the sheet; any other native failure is thrown as the module's
 * `{ error, message }` object.
 */

export const passkeySupported = (): boolean => Passkey.isSupported();

export const passkeyPlatform = (): PasskeyPlatform => (Platform.OS === 'ios' ? 'ios' : 'android');

export function passkeyErrorCode(e: unknown): string {
  return typeof e === 'object' && e !== null && 'error' in e ? String((e as { error: unknown }).error) : '';
}

async function ceremony(run: () => Promise<object>): Promise<string> {
  try {
    return JSON.stringify(await run());
  } catch (e) {
    if (passkeyErrorCode(e) === 'UserCancelled') return '';
    throw e;
  }
}

export const passkeyAssertion = (optionsJSON: string) => ceremony(() => Passkey.get(JSON.parse(optionsJSON)));

// A platform key: the offer promises Face ID or a fingerprint, not a security key.
export const passkeyAttestation = (optionsJSON: string) =>
  ceremony(() => Passkey.createPlatformKey(JSON.parse(optionsJSON)));
