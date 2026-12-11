import { zitadelSession } from "./zitadel-session";

/**
 * Keeps the merchant's sign-in alive on the Cognito backend.
 *
 * The API issues a one-hour access token and a 60-day refresh token
 * (marketplace-api internal/auth/mobileauth). Each refresh is checked against
 * the server's session list, so revoking this phone on the web ends its
 * sign-in at the next refresh.
 *
 * One refresh at a time: the dashboard fires several queries at once, and a
 * burst of 401s must cost one round trip, not one per query.
 */
export const REFRESH_PATH = "/api/v1/mobile/admin/auth/refresh";
export const LOGOUT_PATH = "/api/v1/mobile/admin/auth/logout";

interface RefreshWire {
  data?: { access_token?: string; refresh_token?: string; expires_in?: number };
}

export function createSessionRefresher(baseUrl: string, fetchImpl: typeof fetch = fetch) {
  let inflight: Promise<string | null> | null = null;

  async function exchange(): Promise<string | null> {
    const s = await zitadelSession.read();
    if (!s?.refreshToken) return null;
    let res: Response;
    try {
      res = await fetchImpl(baseUrl + REFRESH_PATH, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ refresh_token: s.refreshToken }),
      });
    } catch {
      // Offline is not signed out: keep the session and let the caller's
      // request fail as a network error the screen can retry.
      return null;
    }
    if (!res.ok) {
      // A refused refresh token is a session the server has ended (expired,
      // or revoked from the web). Forget it so the gate routes to /login.
      if (res.status === 401) await zitadelSession.clear();
      return null;
    }
    const body = (await res.json().catch(() => ({}))) as RefreshWire;
    const d = body.data ?? {};
    if (!d.access_token || !d.refresh_token) return null;
    await zitadelSession.save(d.access_token, d.refresh_token, d.expires_in ?? 0);
    return d.access_token;
  }

  function forceRefresh(): Promise<string | null> {
    if (!inflight) {
      inflight = exchange().finally(() => {
        inflight = null;
      });
    }
    return inflight;
  }

  return {
    /** A usable access token: the stored one while fresh, else a refreshed one. */
    async accessToken(): Promise<string | null> {
      const fresh = await zitadelSession.accessTokenIfFresh();
      if (fresh) return fresh;
      return forceRefresh();
    },
    /** Always asks the server. Use after a 401 before treating the session as over. */
    forceRefresh,
    /**
     * Ends this phone's session on the server. Best effort: the caller clears
     * local tokens whatever happens here, and an offline sign-out must still
     * sign the user out of the app.
     */
    async revoke(): Promise<void> {
      const s = await zitadelSession.read();
      if (!s?.refreshToken) return;
      try {
        await fetchImpl(baseUrl + LOGOUT_PATH, {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ refresh_token: s.refreshToken }),
        });
      } catch {
        // Ignored on purpose; see above.
      }
    },
  };
}

export type SessionRefresher = ReturnType<typeof createSessionRefresher>;
