/**
 * The Apple button's Zitadel sign-in path (#771).
 *
 * It used to authenticate against Firebase and set the provider's `user`,
 * which AuthGate ignores (it reads zitadelSignedIn) and api-client ignores
 * too (it reads zitadelSession) — a silent bounce back to /login. The button
 * was hidden for exactly that reason; these tests are what let it come back.
 */
import { fireEvent, render, waitFor } from '@testing-library/react-native';
import LoginScreen from '../app/login';
import { ZitadelAuthError } from '@repo/mobile-shared/auth/zitadel-client';

const mockPush = jest.fn();
const mockReplace = jest.fn();
const mockSignInWithApple = jest.fn();

jest.mock('expo-router', () => ({
  router: {
    push: (...args: unknown[]) => mockPush(...args),
    replace: (...args: unknown[]) => mockReplace(...args),
  },
}));

jest.mock('@repo/mobile-shared/auth/zitadel-signin', () => ({
  createZitadelSignIn: () => ({ signInWithApple: mockSignInWithApple }),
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

beforeEach(() => {
  mockPush.mockReset();
  mockReplace.mockReset();
  mockSignInWithApple.mockReset();
});

async function pressApple() {
  const view = await render(<LoginScreen />);
  await fireEvent.press(view.getByTestId('provider-apple'));
  return view;
}

it('signs in with the native Apple sheet', async () => {
  mockSignInWithApple.mockResolvedValue({ kind: 'signed_in', email: 'a@b.test', tenantId: 't-1' });

  await pressApple();

  await waitFor(() => expect(mockReplace).toHaveBeenCalledWith('/(tabs)'));
  expect(mockSignInWithApple).toHaveBeenCalledWith(
    jest.requireMock('@/lib/native-social').appleIdentity,
    expect.any(Function),
  );
});

it('routes an emailed step-up to /otp, like the Google path', async () => {
  mockSignInWithApple.mockResolvedValue({
    kind: 'otp',
    email: 'a@b.test',
    tenantId: 't-1',
    pendingToken: 'sealed',
  });

  await pressApple();

  await waitFor(() =>
    expect(mockPush).toHaveBeenCalledWith({
      pathname: '/otp',
      params: { pendingToken: 'sealed', email: 'a@b.test' },
    }),
  );
  expect(mockReplace).not.toHaveBeenCalled();
});

it('routes an authenticator step-up to /totp', async () => {
  mockSignInWithApple.mockResolvedValue({
    kind: 'totp',
    email: 'a@b.test',
    tenantId: 't-1',
    pendingToken: 'sealed',
  });

  await pressApple();

  await waitFor(() =>
    expect(mockPush).toHaveBeenCalledWith({
      pathname: '/totp',
      params: { pendingToken: 'sealed' },
    }),
  );
});

// The copy is the point: this screen renders its own mapping of the error
// CODE and never the server's message, so an Apple failure shown as a Google
// one tells the merchant the wrong button broke.
it('names Apple, not Google, when the Apple sign-in fails', async () => {
  mockSignInWithApple.mockRejectedValue(
    new ZitadelAuthError('apple_sign_in_failed', 'server copy that is never rendered'),
  );

  const view = await pressApple();

  const msg = await view.findByText(/Couldn't sign you in with Apple/i);
  expect(msg).toBeTruthy();
  expect(await view.queryByText(/with Google/i)).toBeNull();
});

it('names Apple in the unverified-email refusal too', async () => {
  mockSignInWithApple.mockRejectedValue(new ZitadelAuthError('email_not_verified', ''));

  const view = await pressApple();

  await view.findByText(/Apple hasn't verified that email address/i);
  expect(await view.queryByText(/Google hasn't verified/i)).toBeNull();
});

// Dismissing the browser sheet is a decision, not a failure.
it('stays silent when the merchant cancels', async () => {
  mockSignInWithApple.mockRejectedValue(new ZitadelAuthError('cancelled', ''));

  const view = await pressApple();

  await waitFor(() => expect(mockSignInWithApple).toHaveBeenCalled());
  expect(await view.queryByRole('alert')).toBeNull();
});
