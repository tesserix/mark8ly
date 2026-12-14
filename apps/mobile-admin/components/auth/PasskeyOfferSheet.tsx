import { useCallback, useEffect, useRef, useState, type ComponentType, type ReactNode } from "react";
import { StyleSheet, type StyleProp, type ViewStyle } from "react-native";
import {
  BottomSheetBackdrop,
  BottomSheetModal,
  BottomSheetScrollView,
  type BottomSheetBackdropProps,
} from "@gorhom/bottom-sheet";
import { createZitadelSignIn } from "@repo/mobile-shared/auth/zitadel-signin";
import { ZitadelAuthError } from "@repo/mobile-shared/auth/zitadel-client";
import { useEnvironment } from "@repo/mobile-shared/config/env";
import { SheetActionButton, SheetActions, Text } from "@/components/ui";
import { theme } from "@/lib/theme";
import { sheetChrome } from "@/lib/material";
import { passkeyAttestation, passkeyErrorCode, passkeyPlatform, passkeySupported } from "@/lib/passkey";
import {
  markPasskeyDone,
  readOfferState,
  recordDismissal,
  shouldOfferPasskey,
  usePasskeyOfferArmed,
} from "@/lib/passkey-offer";

// Same TS2786 dodge as BlockReasonSheet's: gorhom ships its own @types/react.
const Backdrop = BottomSheetBackdrop as unknown as ComponentType<
  BottomSheetBackdropProps & {
    appearsOnIndex?: number;
    disappearsOnIndex?: number;
    pressBehavior?: "none" | "close";
    opacity?: number;
    style?: StyleProp<ViewStyle>;
  }
>;
const ScrollBody = BottomSheetScrollView as unknown as ComponentType<{
  contentContainerStyle?: StyleProp<ViewStyle>;
  children?: ReactNode;
}>;

type Phase = "offer" | "busy" | "added" | "already";

const GENERIC = "Something went wrong. Try again later.";
// Refusals that mean "not now, not here": passkeys off on this stage (404),
// a session too old to add one, an account that cannot have one.
const HIDE_SILENTLY = ["http_404", "not_found", "reauthentication_required", "not_allowed"];

/**
 * The app's one-time "add a passkey" offer after a non-passkey sign-in: the
 * web card's copy and rules (apps/admin/components/auth/PasskeyOffer.tsx).
 * Armed by the sign-in screens, mounted once inside the signed-in tabs.
 */
export function PasskeyOfferSheet() {
  const armed = usePasskeyOfferArmed((s) => s.armed);
  const env = useEnvironment();
  const modalRef = useRef<BottomSheetModal>(null);
  const [phase, setPhase] = useState<Phase>("offer");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!armed) return;
    usePasskeyOfferArmed.setState({ armed: false });
    if (!passkeySupported()) return;
    void (async () => {
      if (!shouldOfferPasskey(await readOfferState(), new Date())) return;
      // Demo accounts and stages with passkeys off answer false: no offer that can only be refused.
      if (await createZitadelSignIn(env.apiBaseUrl).passkeyEligible()) modalRef.current?.present();
    })();
  }, [armed, env.apiBaseUrl]);

  async function setUp() {
    setPhase("busy");
    setError("");
    try {
      await createZitadelSignIn(env.apiBaseUrl).registerPasskey(passkeyPlatform(), passkeyAttestation);
      await markPasskeyDone();
      setPhase("added");
    } catch (e) {
      const code = e instanceof ZitadelAuthError ? e.code : passkeyErrorCode(e);
      if (code === "cancelled") return setPhase("offer");
      if (HIDE_SILENTLY.includes(code)) return modalRef.current?.dismiss();
      if (code === "already_registered" || code === "CredentialAlreadyExists") {
        await markPasskeyDone();
        return setPhase("already");
      }
      setError(e instanceof ZitadelAuthError && e.message ? e.message : GENERIC);
      setPhase("offer");
    }
  }

  // Every close while the offer is up counts as "Not now": the button, a
  // swipe and a backdrop tap are the same decision.
  function onDismiss() {
    if (phase === "offer") void recordDismissal(new Date());
    setPhase("offer");
    setError("");
  }

  const busy = phase === "busy";
  const renderBackdrop = useCallback(
    (props: BottomSheetBackdropProps): ReactNode => (
      <Backdrop
        {...props}
        appearsOnIndex={0}
        disappearsOnIndex={-1}
        pressBehavior={busy ? "none" : "close"}
        opacity={1}
        style={styles.backdrop}
      />
    ),
    [busy],
  );

  const done = phase === "added" || phase === "already";

  return (
    <BottomSheetModal
      {...sheetChrome}
      ref={modalRef}
      snapPoints={["36%"]}
      enablePanDownToClose={!busy}
      enableDynamicSizing={false}
      onDismiss={onDismiss}
      backdropComponent={renderBackdrop}
    >
      <ScrollBody contentContainerStyle={styles.root}>
        {done ? (
          <Text preset="body" color="text" accessibilityRole="alert">
            {phase === "added" ? "Passkey added." : "You already have a passkey on this device."}
          </Text>
        ) : (
          <>
            <Text preset="h3" color="text">
              Sign in faster next time
            </Text>
            <Text preset="body" color="textSecondary">
              Use Face ID or your fingerprint instead of your password.
            </Text>
            {error ? (
              <Text preset="caption" color="danger" accessibilityRole="alert">
                {error}
              </Text>
            ) : null}
          </>
        )}
        <SheetActions>
          {done ? (
            <SheetActionButton label="Close" onPress={() => modalRef.current?.dismiss()} />
          ) : (
            <>
              <SheetActionButton label="Not now" onPress={() => modalRef.current?.dismiss()} disabled={busy} />
              <SheetActionButton label="Set up" tone="ink" onPress={() => void setUp()} busy={busy} />
            </>
          )}
        </SheetActions>
      </ScrollBody>
    </BottomSheetModal>
  );
}

const styles = StyleSheet.create({
  root: { padding: theme.spacing.lg, gap: theme.spacing.md, paddingBottom: theme.spacing.xxl },
  backdrop: { backgroundColor: theme.colors.overlay },
});
