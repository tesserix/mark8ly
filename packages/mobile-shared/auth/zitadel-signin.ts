import {
  createZitadelAuthClient,
  ZitadelAuthError,
  type CompleteSignIn,
  type IdpProvider,
  type PasskeyPlatform,
  type SignInResult,
  type StepUpRequired,
} from "./zitadel-client";
import { zitadelSession } from "./zitadel-session";

/**
 * The sign-in flow, joining the wire client to persistence (#686).
 *
 * Which provider a build uses is decided in the APP (see
 * lib/auth-provider.ts), not here: reading process.env from a shared
 * package pulls in Expo's virtual env module, which is not resolvable
 * outside an app's bundler context.
 */

export interface SignInOutcome {
  /**
   * "otp" means a code was emailed; "totp" means the merchant must read one
   * from their authenticator app. Distinct because the screens and the copy
   * differ — "check your email" on a TOTP challenge sends someone looking
   * for a message that will never arrive.
   */
  kind: "signed_in" | "otp" | "totp";
  email: string;
  tenantId: string;
  pendingToken?: string;
}

/**
 * What the platform's native sign-in sheet hands back: an identity token
 * minted by Google or Apple for this app, plus (Apple only) the raw nonce
 * whose SHA-256 the app put on the request. `null` means the merchant
 * closed the sheet.
 *
 * Injected rather than imported so this package stays free of the native
 * SDKs, and so the flow's mapping of a cancelled sheet to silent copy can
 * be tested with a plain function.
 */
export interface NativeIdentity {
  idToken: string;
  nonce?: string;
}

export type NativeIdentityGetter = () => Promise<NativeIdentity | null>;

/**
 * The platform's passkey sheet: takes the server's WebAuthn options as JSON
 * and returns the credential as JSON, or "" when the merchant closed the
 * sheet. Injected for the same reason as NativeIdentityGetter.
 */
export type PasskeyCeremony = (optionsJSON: string) => Promise<string>;

const PASSKEY_FAILED = "Couldn't sign you in with that passkey. Try again or use your password.";

/**
 * The per-provider half of the federated flow: everything about it that is
 * NOT shared logic.
 *
 * `failureCode` must be distinct per provider, because the screen maps copy
 * from the code alone — a merchant who tapped Apple and is told "Couldn't
 * sign you in with Google" is being told something false about which of the
 * two buttons failed.
 */
interface FederatedProviderCopy {
  provider: IdpProvider;
  failureCode: string;
  failureMessage: string;
}

const GOOGLE: FederatedProviderCopy = {
  provider: "google",
  failureCode: "google_sign_in_failed",
  failureMessage: "Couldn't sign you in with Google. Try again.",
};

const APPLE: FederatedProviderCopy = {
  provider: "apple",
  failureCode: "apple_sign_in_failed",
  failureMessage: "Couldn't sign you in with Apple. Try again.",
};

/**
 * Maps a step-up to the outcome the screens branch on. One function so the
 * password and federated paths cannot route the same challenge to different
 * screens.
 */
function stepUpOutcome(res: StepUpRequired): SignInOutcome {
  return {
    kind: res.challenge === "totp" ? "totp" : "otp",
    email: res.email,
    tenantId: res.tenantId,
    pendingToken: res.pendingToken,
  };
}

export function createZitadelSignIn(baseUrl: string) {
  const client = createZitadelAuthClient({ baseUrl });

  // Tokens and the tenant are persisted TOGETHER, and only on completion.
  // Writing the tenant earlier would leave a half-signed-in app that sends
  // X-Acting-Tenant-Id with no bearer token, which reads as a server fault
  // rather than an unfinished login.
  async function persist(res: CompleteSignIn, setTenantId: (id: string) => void): Promise<void> {
    await zitadelSession.save(
      res.tokens.accessToken,
      res.tokens.refreshToken,
      res.tokens.expiresIn,
    );
    if (res.tenantId) setTenantId(res.tenantId);
  }

  /**
   * A native Google or Apple sign-in, end to end.
   *
   * The phone's own sheet proves the identity and returns a token minted
   * for this app; the server verifies it against the provider's keys,
   * finds the seller by the VERIFIED email (it never creates one), and
   * runs the same checks as a password sign-in. Shared by both providers
   * so the failure code stays provider-specific in exactly one place.
   *
   * Returns the same union as `signIn`, including a step-up: a fresh
   * install is always an unrecognised device.
   */
  async function federatedSignIn(
    copy: FederatedProviderCopy,
    getIdentity: NativeIdentityGetter,
    setTenantId: (id: string) => void,
  ): Promise<SignInOutcome> {
    let identity: NativeIdentity | null;
    try {
      identity = await getIdentity();
    } catch (e) {
      if (e instanceof ZitadelAuthError) throw e;
      throw new ZitadelAuthError(copy.failureCode, copy.failureMessage);
    }
    // Closing the sheet is a decision, not a failure: the screen stays quiet.
    if (!identity) throw new ZitadelAuthError("cancelled", "");
    if (!identity.idToken) throw new ZitadelAuthError(copy.failureCode, copy.failureMessage);

    const res: SignInResult = await client.socialSignIn(copy.provider, identity.idToken, identity.nonce);
    if (res.status === "step_up_required") return stepUpOutcome(res);
    await persist(res, setTenantId);
    return { kind: "signed_in", email: res.email, tenantId: res.tenantId };
  }

  return {
    async signIn(
      email: string,
      password: string,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      const res: SignInResult = await client.signIn(email, password);
      if (res.status === "step_up_required") return stepUpOutcome(res);
      await persist(res, setTenantId);
      return { kind: "signed_in", email: res.email, tenantId: res.tenantId };
    },

    /** "Continue with Google" (#686 item 1). */
    async signInWithGoogle(
      getIdentity: NativeIdentityGetter,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      return federatedSignIn(GOOGLE, getIdentity, setTenantId);
    },

    /**
     * "Sign in with Apple" (#771).
     *
     * Same flow as Google, and that is the point: Apple's guideline 4.8
     * requires Sign in with Apple wherever another social provider is
     * offered, so this had to become as real as the Google path rather
     * than a button that authenticates against something the app no
     * longer reads.
     *
     * Apple private relay ("Hide My Email") yields an
     * @privaterelay.appleid.com address, which will not match a
     * merchant's account email — the server refuses it as no_account
     * with copy saying why. That refusal is correct and arrives here as the server's own
     * code, not as apple_sign_in_failed.
     */
    async signInWithApple(
      getIdentity: NativeIdentityGetter,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      return federatedSignIn(APPLE, getIdentity, setTenantId);
    },

    /** "Sign in with a passkey". Never a step-up: the passkey is the second factor. */
    async passkeySignIn(
      platform: PasskeyPlatform,
      getCredential: PasskeyCeremony,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      const { challengeId, options } = await client.passkeyLoginBegin(platform);
      let credential: string;
      try {
        credential = await getCredential(JSON.stringify(options));
      } catch {
        throw new ZitadelAuthError("passkey_failed", PASSKEY_FAILED);
      }
      if (!credential) throw new ZitadelAuthError("cancelled", "");
      const res = await client.passkeyLoginFinish(challengeId, JSON.parse(credential), platform);
      await persist(res, setTenantId);
      return { kind: "signed_in", email: res.email, tenantId: res.tenantId };
    },

    /**
     * Adds a passkey for the signed-in merchant. Server refusals arrive as
     * ZitadelAuthError codes; the sheet's own errors (cancel, a passkey that
     * already exists) are left as thrown so the caller can tell them apart.
     */
    /** Whether the signed-in merchant may add a passkey; false when signed out. */
    async passkeyEligible(): Promise<boolean> {
      const bearer = await zitadelSession.accessTokenIfFresh();
      return bearer ? client.passkeyEligible(bearer) : false;
    },

    async registerPasskey(platform: PasskeyPlatform, createCredential: PasskeyCeremony): Promise<void> {
      const bearer = await zitadelSession.accessTokenIfFresh();
      if (!bearer) throw new ZitadelAuthError("reauthentication_required", "");
      const { challengeId, options } = await client.passkeyRegisterBegin(bearer, platform);
      const credential = await createCredential(JSON.stringify(options));
      if (!credential) throw new ZitadelAuthError("cancelled", "");
      await client.passkeyRegisterFinish(bearer, challengeId, JSON.parse(credential), platform);
    },

    async verifyOtp(
      pendingToken: string,
      code: string,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      const res = await client.verifyOtp(pendingToken, code);
      await persist(res, setTenantId);
      return { kind: "signed_in", email: res.email, tenantId: res.tenantId };
    },

    /**
     * Completes an authenticator-app challenge (#686 item 2).
     *
     * Shares `persist` with verifyOtp deliberately: both end a sign-in, and
     * two copies of "save the tokens, then set the tenant" is exactly how
     * one surface ends up half-signed-in.
     */
    async verifyTotp(
      pendingToken: string,
      code: string,
      setTenantId: (id: string) => void,
    ): Promise<SignInOutcome> {
      const res = await client.verifyTotp(pendingToken, code);
      await persist(res, setTenantId);
      return { kind: "signed_in", email: res.email, tenantId: res.tenantId };
    },

    /**
     * Sends a fresh emailed code and returns the pending token that
     * replaces the caller's (#686 item 3).
     *
     * Nothing is persisted here: no sign-in has completed, and the only
     * state that changes is the token the screen holds. Callers MUST store
     * what comes back — verifying with the original afterwards submits the
     * stale half of a re-sealed pair.
     */
    async resendOtp(pendingToken: string): Promise<string> {
      return client.resendOtp(pendingToken);
    },

    async signOut(): Promise<void> {
      await zitadelSession.clear();
    },
  };
}
