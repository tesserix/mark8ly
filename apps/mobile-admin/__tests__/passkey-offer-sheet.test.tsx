import { act, fireEvent, render, waitFor } from '@testing-library/react-native';
import { Alert } from 'react-native';
import { ZitadelAuthError } from '@repo/mobile-shared/auth/zitadel-client';
import { PasskeyOfferSheet } from '@/components/auth/PasskeyOfferSheet';
import { armPasskeyOffer, openPasskeySetup, recordDismissal } from '@/lib/passkey-offer';

// The ui barrel pulls in lucide's ESM build, which jest does not transform.
jest.mock('react-native-safe-area-context', () => {
  const mock = require('react-native-safe-area-context/jest/mock');
  return { __esModule: true, ...mock.default };
});
jest.mock('lucide-react-native', () => new Proxy({}, { get: () => () => null }));

const mockRegister = jest.fn();
const mockEligible = jest.fn();
const mockPresent = jest.fn();
const mockDismiss = jest.fn();
const mockSnapPoints = jest.fn();

// The shared mock renders children unconditionally; this one also records
// present/dismiss so the offer's show and hide are observable.
jest.mock('@gorhom/bottom-sheet', () => {
  const React = jest.requireActual('react');
  return {
    BottomSheetBackdrop: () => null,
    BottomSheetScrollView: ({ children }: { children: React.ReactNode }) => children,
    BottomSheetModal: React.forwardRef(
      ({ children, snapPoints }: { children: React.ReactNode; snapPoints: unknown }, ref: React.Ref<unknown>) => {
        mockSnapPoints(snapPoints);
        React.useImperativeHandle(ref, () => ({ present: mockPresent, dismiss: mockDismiss }));
        return children;
      },
    ),
  };
});

jest.mock('@repo/mobile-shared/auth/zitadel-signin', () => ({
  createZitadelSignIn: () => ({ registerPasskey: mockRegister, passkeyEligible: mockEligible }),
}));

jest.mock('@repo/mobile-shared/config/env', () => ({
  useEnvironment: () => ({ apiBaseUrl: 'https://api.mark8ly.test' }),
}));

jest.mock('expo-secure-store', () => {
  const mem: Record<string, string> = {};
  return {
    __mem: mem,
    getItemAsync: jest.fn(async (k: string) => mem[k] ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => {
      mem[k] = v;
    }),
  };
});

const mem = (jest.requireMock('expo-secure-store') as { __mem: Record<string, string> }).__mem;

beforeEach(() => {
  jest.clearAllMocks();
  for (const k of Object.keys(mem)) delete mem[k];
});

it('presents after a sign-in arms it, and only then', async () => {
  mockEligible.mockResolvedValue(true);
  await render(<PasskeyOfferSheet />);
  expect(mockPresent).not.toHaveBeenCalled();
  await act(() => armPasskeyOffer());
  await waitFor(() => expect(mockPresent).toHaveBeenCalled());
});

it('is never presented to an account that cannot add a passkey', async () => {
  mockEligible.mockResolvedValue(false);
  await render(<PasskeyOfferSheet />);
  await act(() => armPasskeyOffer());
  await waitFor(() => expect(mockEligible).toHaveBeenCalled());
  await act(async () => {});
  expect(mockPresent).not.toHaveBeenCalled();
});

it('adds a passkey and says so', async () => {
  mockRegister.mockResolvedValue(undefined);
  const view = await render(<PasskeyOfferSheet />);
  await fireEvent.press(view.getByLabelText('Set up'));
  await view.findByText('Passkey added.');
  expect(JSON.parse(mem.mark8ly_passkey_offer_v1!).done).toBe(true);
});

it('goes back to the offer, silently, when the sheet is cancelled', async () => {
  mockRegister.mockRejectedValue(new ZitadelAuthError('cancelled', ''));
  const view = await render(<PasskeyOfferSheet />);
  await fireEvent.press(view.getByLabelText('Set up'));
  await waitFor(() => expect(mockRegister).toHaveBeenCalled());
  expect(view.getByText('Sign in faster next time')).toBeTruthy();
  expect(view.queryByRole('alert')).toBeNull();
});

it('hides silently when the session is too old or passkeys are off', async () => {
  for (const code of ['reauthentication_required', 'http_404']) {
    mockDismiss.mockClear();
    mockRegister.mockRejectedValue(new ZitadelAuthError(code, 'never shown'));
    const view = await render(<PasskeyOfferSheet />);
    await fireEvent.press(view.getByLabelText('Set up'));
    await waitFor(() => expect(mockDismiss).toHaveBeenCalled());
    expect(view.queryByRole('alert')).toBeNull();
    await view.unmount();
  }
});

it('says a passkey already exists on this device', async () => {
  mockRegister.mockRejectedValue({ error: 'CredentialAlreadyExists', message: '' });
  const view = await render(<PasskeyOfferSheet />);
  await fireEvent.press(view.getByLabelText('Set up'));
  await view.findByText('You already have a passkey on this device.');
});

it('shows the generic copy for an unexpected failure', async () => {
  mockRegister.mockRejectedValue({ error: 'UnknownError', message: 'native detail' });
  const view = await render(<PasskeyOfferSheet />);
  await fireEvent.press(view.getByLabelText('Set up'));
  await view.findByText('Something went wrong. Try again later.');
});

// A fixed "36%" left empty space under the buttons on tall iPhones; the sheet
// is now exactly as tall as what it shows, plus the grabber.
it('sizes the sheet to its measured content', async () => {
  mockEligible.mockResolvedValue(true);
  const { getByTestId } = await render(<PasskeyOfferSheet />);
  await act(() => armPasskeyOffer());
  await waitFor(() => expect(mockPresent).toHaveBeenCalled());
  await fireEvent(getByTestId('passkey-offer-content'), 'layout', { nativeEvent: { layout: { height: 220 } } });
  expect(mockSnapPoints).toHaveBeenLastCalledWith([244]);
});

// After "Not now" the offer stays away on its own, but the seller can still
// open it from Account, any time.
it('opens on request even after the offer was dismissed', async () => {
  mockEligible.mockResolvedValue(true);
  await recordDismissal(new Date());
  await recordDismissal(new Date());
  await render(<PasskeyOfferSheet />);
  await act(() => openPasskeySetup());
  await waitFor(() => expect(mockPresent).toHaveBeenCalled());
});

it('says so when a passkey cannot be added to this account', async () => {
  mockEligible.mockResolvedValue(false);
  const alert = jest.spyOn(Alert, 'alert').mockImplementation(() => {});
  await render(<PasskeyOfferSheet />);
  await act(() => openPasskeySetup());
  await waitFor(() => expect(alert).toHaveBeenCalled());
  expect(mockPresent).not.toHaveBeenCalled();
  alert.mockRestore();
});
