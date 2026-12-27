import { useState } from "react";
import { Alert, Pressable, StyleSheet } from "react-native";
import { Card, Text } from "@/components/ui";
import { useAssistedStatus, useEmailSetupLink } from "@/lib/hooks/use-assisted-setup";
import { setupStatusCopy } from "@/lib/setup-status";
import { theme } from "@/lib/theme";

/** Home card while a set-up-from-files run is open. The setup itself is on the web; no prices here. */
export function SetupStatusCard() {
  const { data } = useAssistedStatus();
  const emailLink = useEmailSetupLink();
  const [pressed, setPressed] = useState(false);
  if (!data?.open) return null;
  const copy = setupStatusCopy(data.status);
  return (
    <Card style={styles.card}>
      <Text testID="setup-status-card" preset="bodyEmphasis" color="text">
        {copy.title}
      </Text>
      <Text preset="caption" color="textTertiary" style={styles.message}>
        {copy.message}
      </Text>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Email me the link"
        disabled={emailLink.isPending}
        onPress={() =>
          emailLink.mutate(undefined, {
            onSuccess: () => Alert.alert("Link sent", "Open the email on a computer to continue your setup."),
            onError: () => Alert.alert("Couldn't send", "Open admin.mark8ly.com on a computer and go to Support › Assisted setup."),
          })
        }
        onPressIn={() => setPressed(true)}
        onPressOut={() => setPressed(false)}
        style={[styles.action, pressed && styles.actionPressed]}
      >
        <Text preset="bodyEmphasis" color="text">
          Email me the link
        </Text>
      </Pressable>
    </Card>
  );
}

const styles = StyleSheet.create({
  card: { marginHorizontal: theme.spacing.xl, marginBottom: theme.spacing.lg, gap: theme.spacing.xs },
  message: { marginBottom: theme.spacing.sm },
  action: { minHeight: theme.touchTarget, justifyContent: "center", alignSelf: "flex-start" },
  actionPressed: { opacity: 0.6 },
});
