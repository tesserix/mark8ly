import { identityChanged } from '@/lib/session-reset';

describe('identityChanged', () => {
  it('fires when a Zitadel session ends (uid is always null there)', () => {
    // Signed in as one store, session lapsed: the next sign-in may be another account.
    expect(identityChanged({ uid: null, signedIn: true }, { uid: null, signedIn: false })).toBe(true);
  });

  it('does not fire on first launch or while staying signed in', () => {
    expect(identityChanged({ uid: null, signedIn: null }, { uid: null, signedIn: false })).toBe(false);
    expect(identityChanged({ uid: null, signedIn: false }, { uid: null, signedIn: true })).toBe(false);
    expect(identityChanged({ uid: null, signedIn: true }, { uid: null, signedIn: true })).toBe(false);
  });

  it('fires when the uid changes', () => {
    expect(identityChanged({ uid: 'a', signedIn: true }, { uid: 'b', signedIn: true })).toBe(true);
  });
});
