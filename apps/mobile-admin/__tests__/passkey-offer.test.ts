import {
  markPasskeyDone,
  readOfferState,
  recordDismissal,
  shouldOfferPasskey,
} from '@/lib/passkey-offer';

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
const KEY = 'mark8ly_passkey_offer_v1';

beforeEach(() => {
  for (const k of Object.keys(mem)) delete mem[k];
});

describe('shouldOfferPasskey', () => {
  const now = new Date('2026-12-14T00:00:00Z');
  const daysAgo = (d: number) => new Date(now.getTime() - d * 86_400_000).toISOString();

  it('offers on a fresh device', () => {
    expect(shouldOfferPasskey({ dismissals: 0, lastDismissedAt: null, done: false }, now)).toBe(true);
  });

  it('waits after the first "Not now"', () => {
    expect(shouldOfferPasskey({ dismissals: 1, lastDismissedAt: daysAgo(29), done: false }, now)).toBe(false);
  });

  it('offers again 30 days after the first "Not now"', () => {
    expect(shouldOfferPasskey({ dismissals: 1, lastDismissedAt: daysAgo(30), done: false }, now)).toBe(true);
  });

  it('never offers again after the second "Not now"', () => {
    expect(shouldOfferPasskey({ dismissals: 2, lastDismissedAt: daysAgo(400), done: false }, now)).toBe(false);
  });

  it('never offers once a passkey is set up', () => {
    expect(shouldOfferPasskey({ dismissals: 0, lastDismissedAt: null, done: true }, now)).toBe(false);
  });
});

describe('offer storage', () => {
  it('defaults when nothing or something corrupt is stored', async () => {
    expect(await readOfferState()).toEqual({ dismissals: 0, lastDismissedAt: null, done: false });
    mem[KEY] = '{not json';
    expect(await readOfferState()).toEqual({ dismissals: 0, lastDismissedAt: null, done: false });
  });

  it('records dismissals and done under the secure-store key', async () => {
    const now = new Date('2026-12-14T00:00:00Z');
    await recordDismissal(now);
    await markPasskeyDone();
    expect(JSON.parse(mem[KEY]!)).toEqual({ dismissals: 1, lastDismissedAt: now.toISOString(), done: true });
  });
});
