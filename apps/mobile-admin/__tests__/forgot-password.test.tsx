// Forgot password on the Cognito seller pool. Migrated sellers are emailed a
// reset code, so this screen is how they first get in on AWS.
import { fireEvent, render, waitFor } from '@testing-library/react-native';
import ForgotPasswordScreen from '../app/forgot-password';
import { meetsPasswordRule } from '@repo/mobile-shared/auth/password-reset';

const mockReplace = jest.fn();
let mockParams: Record<string, string> = {};

jest.mock('expo-router', () => ({
  router: { replace: (...a: unknown[]) => mockReplace(...a), back: jest.fn(), push: jest.fn() },
  useLocalSearchParams: () => mockParams,
}));

jest.mock('@repo/mobile-shared/config/env', () => ({
  useEnvironment: () => ({ apiBaseUrl: 'https://api.mark8ly.test' }),
}));

function respond(status: number, body: object = { data: {} }) {
  return { ok: status < 300, status, json: async () => body } as unknown as Response;
}

beforeEach(() => {
  mockReplace.mockReset();
  mockParams = {};
  globalThis.fetch = jest.fn() as unknown as typeof fetch;
});

it('applies the seller password rule', () => {
  expect(meetsPasswordRule('short1A!')).toBe(false);
  expect(meetsPasswordRule('alllowercase1!x')).toBe(false);
  expect(meetsPasswordRule('Str0ng!Passw0rd')).toBe(true);
});

it('requests a code, then sets the new password with it', async () => {
  const f = globalThis.fetch as jest.Mock;
  f.mockResolvedValue(respond(200));
  mockParams = { email: 'seller@store.com' };
  const s = render(<ForgotPasswordScreen />);

  fireEvent.press(s.getByLabelText('Email me a code'));
  await waitFor(() => expect(s.getByLabelText('Code from the email')).toBeTruthy());
  expect(f.mock.calls[0][0]).toBe('https://api.mark8ly.test/api/v1/mobile/admin/auth/password/forgot');
  expect(JSON.parse(f.mock.calls[0][1].body)).toEqual({ email: 'seller@store.com' });

  fireEvent.changeText(s.getByLabelText('Code from the email'), '123456');
  fireEvent.changeText(s.getByLabelText('New password'), 'weak');
  fireEvent.press(s.getByLabelText('Set new password'));
  expect(s.getByRole('alert')).toHaveTextContent(/At least 12 characters/);
  expect(f).toHaveBeenCalledTimes(1);

  fireEvent.changeText(s.getByLabelText('New password'), 'Str0ng!Passw0rd');
  fireEvent.press(s.getByLabelText('Set new password'));
  await waitFor(() => expect(s.getByText('Password changed')).toBeTruthy());
  expect(JSON.parse(f.mock.calls[1][1].body)).toEqual({ email: 'seller@store.com', code: '123456', password: 'Str0ng!Passw0rd' });

  fireEvent.press(s.getByLabelText('Back to sign in'));
  expect(mockReplace).toHaveBeenCalledWith('/login');
});

it('explains an expired code', async () => {
  const f = globalThis.fetch as jest.Mock;
  f.mockResolvedValueOnce(respond(200)).mockResolvedValueOnce(respond(400, { error: 'invalid_code' }));
  mockParams = { email: 'seller@store.com' };
  const s = render(<ForgotPasswordScreen />);
  fireEvent.press(s.getByLabelText('Email me a code'));
  await waitFor(() => expect(s.getByLabelText('Code from the email')).toBeTruthy());
  fireEvent.changeText(s.getByLabelText('Code from the email'), '1');
  fireEvent.changeText(s.getByLabelText('New password'), 'Str0ng!Passw0rd');
  fireEvent.press(s.getByLabelText('Set new password'));
  await waitFor(() => expect(s.getByRole('alert')).toHaveTextContent(/expired/));
});

it('tells a migrated seller why they are here', () => {
  mockParams = { email: 'seller@store.com', reason: 'reset_required' };
  const s = render(<ForgotPasswordScreen />);
  expect(s.getByText(/needs a new password/)).toBeTruthy();
});
