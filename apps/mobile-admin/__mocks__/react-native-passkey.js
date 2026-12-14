// Global manual mock for react-native-passkey, applied automatically by Jest
// (same convention as the sibling mocks). The real module reaches for a native
// module jest does not have. Tests drive it through `Passkey.*` jest.fns.
const Passkey = {
  isSupported: jest.fn(() => true),
  get: jest.fn(),
  create: jest.fn(),
  createPlatformKey: jest.fn(),
};

module.exports = { Passkey };
