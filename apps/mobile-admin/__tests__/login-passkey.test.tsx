/**
 * "Sign in with a passkey" on the login screen, and the offer it must not arm.
 */
import { act, fireEvent, render, waitFor } from '@testing-library/react-native';
import { Passkey } from 'react-native-passkey';
import LoginScreen from '../app/login';
import { ZitadelAuthError } from '@repo/mobile-shared/auth/zitadel-client';

const mockReplace = jest.fn();
const mockPasskeySignIn = jest.fn();
const mockSignIn = jest.fn();
const mockArm = jest.fn();
const mockDone = jest.fn();

jest.mock('expo-router', () => ({
  router: { push: jest.fn(), replace: (...args: unknown[]) => mockReplace(...args) },
}));

jest.mock('@repo/mobile-shared/auth/zitadel-signin', () => ({
  createZitadelSignIn: () => ({ passkeySignIn: mockPasskeySignIn, signIn: mockSignIn }),
}));

jest.mock('@/lib/passkey-offer', () => ({
  armPasskeyOffer: () => mockArm(),
  markPasskeyDone: () => mockDone(),
}));

jest.mock('@/lib/native-social', () => ({
  googleIdentity: jest.fn(),
  appleIdentity: jest.fn(),
  googleSignInAvailable: () => true,
}));

jest.mock('@repo/mobile-shared/config/env', () => ({
  useEnvironment: () => ({ apiBaseUrl: 'https://api.mark8ly.test' }),
}));

jest.mock('@repo/mobile-shared/stores/tenant-store', () => ({
  useTenantStore: (selector: (s: unknown) => unknown) => selector({ setTenantId: jest.fn() }),
}));

const supported = Passkey.isSupported as jest.Mock;

beforeEach(() => {
  jest.clearAllMocks();
  supported.mockReturnValue(true);
});

it('login shows the passkey button when supported', async () => {
  const view = await render(<LoginScreen />);
  expect(view.getByLabelText('Sign in with a passkey')).toBeTruthy();
});

it('hides the passkey button when the device has no passkey support', async () => {
  supported.mockReturnValue(false);
  const view = await render(<LoginScreen />);
  expect(view.queryByLabelText('Sign in with a passkey')).toBeNull();
});

it('signs in with a passkey without arming the offer', async () => {
  mockPasskeySignIn.mockResolvedValue({ kind: 'signed_in', email: 'a@b.test', tenantId: 't-1' });

  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByLabelText('Sign in with a passkey'));

  await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/(tabs)'));
  expect(mockPasskeySignIn).toHaveBeenCalledWith(expect.stringMatching(/ios|android/), expect.any(Function), expect.any(Function));
  expect(mockDone).toHaveBeenCalled();
  expect(mockArm).not.toHaveBeenCalled();
});

it('stays silent when the passkey sheet is cancelled', async () => {
  mockPasskeySignIn.mockRejectedValue(new ZitadelAuthError('cancelled', ''));

  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByLabelText('Sign in with a passkey'));

  await waitFor(() => expect(mockPasskeySignIn).toHaveBeenCalled());
  expect(view.queryByRole('alert')).toBeNull();
  expect(mockReplace).not.toHaveBeenCalled();
});

it('arms the offer after a password sign-in', async () => {
  mockSignIn.mockResolvedValue({ kind: 'signed_in', email: 'a@b.test', tenantId: 't-1' });

  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByLabelText('Sign in'));

  await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/(tabs)'));
  expect(mockArm).toHaveBeenCalled();
});

it.each(['invalid_credentials', 'challenge_expired', 'verification_failed'])(
  'says the passkey failed, not that the password was wrong (%s)',
  async (code) => {
    mockPasskeySignIn.mockRejectedValue(new ZitadelAuthError(code, ''));

    const view = await render(<LoginScreen />);
    await fireEvent.press(view.getByLabelText('Sign in with a passkey'));

    await view.findByText("Couldn't sign you in with that passkey. Try again or use your password.");
  },
);

it('names no provider when a passkey account is disabled', async () => {
  mockPasskeySignIn.mockRejectedValue(new ZitadelAuthError('account_disabled', ''));

  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByLabelText('Sign in with a passkey'));

  await view.findByText('This account is disabled. Contact support.');
  expect(view.queryByText(/Google|Apple/)).toBeNull();
});

// With passkeys unusable in this build (Android with no signing key configured,
// or an origin the server refuses), begin is refused: hide the button, say nothing.
it.each(['invalid_request', 'origin_not_allowed'])('hides the passkey button when begin is refused (%s)', async (code) => {
  mockPasskeySignIn.mockRejectedValue(new ZitadelAuthError(code, 'Something was missing from the request. Try again.'));

  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByLabelText('Sign in with a passkey'));

  await act(async () => {});
  expect(mockPasskeySignIn).toHaveBeenCalled();
  expect(view.queryByLabelText('Sign in with a passkey')).toBeNull();
  expect(view.queryByText(/Something was missing/)).toBeNull();
  expect(view.queryByText("Couldn't sign you in with that passkey. Try again or use your password.")).toBeNull();
});
