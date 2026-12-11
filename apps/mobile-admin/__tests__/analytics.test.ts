const mockCapture = jest.fn();
const mockRegister = jest.fn();
const mockCtor = jest.fn();
jest.mock('posthog-react-native', () => ({
  PostHog: jest.fn().mockImplementation((...args: unknown[]) => {
    mockCtor(...args);
    return { capture: mockCapture, register: mockRegister, identify: jest.fn(), screen: jest.fn(), reset: jest.fn() };
  }),
}));
jest.mock('@react-native-async-storage/async-storage', () => ({ default: { getItem: jest.fn(), setItem: jest.fn() } }));

function load(extra: Record<string, string>) {
  jest.resetModules();
  jest.doMock('expo-constants', () => ({ __esModule: true, default: { expoConfig: { version: '1.2.3', extra } } }));
  return require('@/lib/analytics') as typeof import('@/lib/analytics');
}

beforeEach(() => {
  mockCapture.mockReset();
  mockRegister.mockReset();
  mockCtor.mockReset();
});

it('is a no-op without a key', () => {
  const a = load({});
  expect(a.analytics()).toBeNull();
  a.trackEvent('sign_in_completed', { method: 'password' });
  expect(mockCtor).not.toHaveBeenCalled();
});

it('tags every event with the environment and never enables replay', () => {
  const a = load({ posthogKey: 'phc_x', posthogEnvironment: 'development' });
  a.trackEvent('sign_in_completed', { method: 'google' });
  expect(mockCtor).toHaveBeenCalledWith('phc_x', expect.objectContaining({ enableSessionReplay: false }));
  expect(mockRegister).toHaveBeenCalledWith(expect.objectContaining({ environment: 'development', app: 'mobile-admin' }));
  expect(mockCapture).toHaveBeenCalledWith('sign_in_completed', { method: 'google' });
});
