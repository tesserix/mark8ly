import { useState } from "react";
import {
  Platform,
  View,
  FlatList,
  Pressable,
  RefreshControl,
  ActivityIndicator,
  StyleSheet,
} from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { useRouter } from "expo-router";
import { useNotifications, useMarkAllRead } from "@/lib/hooks/use-notifications";
import {
  BackHeader,
  EmptyState,
  Hairline,
  Screen,
  Text,
} from "@/components/ui";
import { theme } from "@/lib/theme";
import type { Notification } from "@repo/mobile-shared/api/types";

// Real values from notification/models.go:16-30. The previous map used
// order/payment/alert/system, which match NOTHING the backend emits, so every
// notification silently fell through to the default colour.
// new_order/order_fulfilled use a neutral ink tone, not moss — a per-row dot
// repeats once per notification, and moss is reserved for the single "Mark
// all" header action (one-accent-per-view).
const TYPE_DOT: Record<string, string> = {
  new_order: theme.colors.textSecondary,
  order_fulfilled: theme.colors.textSecondary,
  order_cancelled: theme.colors.danger,
  payment_received: theme.colors.warning,
  low_stock: theme.colors.warning,
  return_requested: theme.colors.warning,
  review_submitted: theme.colors.text,
  system_alert: theme.colors.danger,
};

function formatRelativeTime(dateString: string): string {
  const now = Date.now();
  const date = new Date(dateString).getTime();
  const diffMs = now - date;
  const diffMin = Math.floor(diffMs / 60_000);
  const diffHr = Math.floor(diffMs / 3_600_000);
  const diffDay = Math.floor(diffMs / 86_400_000);
  if (diffMin < 1) return "just now";
  if (diffMin < 60) return `${diffMin}m ago`;
  if (diffHr < 24) return `${diffHr}h ago`;
  if (diffDay < 30) return `${diffDay}d ago`;
  return new Date(dateString).toLocaleDateString();
}

function NotificationItem({
  notification,
}: {
  notification: Notification;
}) {
  const dotColor = TYPE_DOT[notification.type] ?? theme.colors.text;
  const isUnread = !notification.is_read;
  const message = notification.message ?? "";

  return (
    <View
      style={[styles.row, isUnread && styles.rowUnread]}
      accessible={true}
      accessibilityLabel={`${notification.title}, ${message}, ${isUnread ? "unread" : "read"}`}
    >
      {/* Not interactive: the wire has no deep_link (it sends resource_type/ */}
      {/* resource_id), so there is nowhere to navigate. Rendered as a plain View — */}
      {/* a pressable with a no-op onPress would still show press feedback and */}
      {/* announce itself as a "button" to screen readers while doing nothing. */}
      {isUnread ? <View style={[styles.unreadBar, { backgroundColor: dotColor }]} /> : null}
      <View style={[styles.dot, { backgroundColor: dotColor }]} />
      <View style={styles.content}>
        <Text
          preset="bodyEmphasis"
          color="text"
          numberOfLines={1}
          style={isUnread ? styles.unreadTitle : undefined}
        >
          {notification.title}
        </Text>
        <Text preset="caption" color="textSecondary" numberOfLines={2} style={styles.body}>
          {message}
        </Text>
        <Text preset="caption" color="textTertiary">
          {formatRelativeTime(notification.created_at)}
        </Text>
      </View>
    </View>
  );
}

// NO settings shortcut here. This screen is a ROOT route that sits ABOVE the
// tabs, so `router.push("/(tabs)/more/settings/notification-settings")` was a
// cross-hierarchy push: it planted the settings screen in the MORE tab's
// stack from outside it. Back then fell through to the Dashboard and the More
// tab reopened settings ever after, because the tab was faithfully showing the
// top of the stack something else had pushed onto it. Reported from a device,
// and the same shape `(tabs)/more/_layout.tsx` already records once.
//
// Notification settings live at More > Notification settings, which is inside
// the tab that owns them and reaches them without crossing navigators.
export default function NotificationsScreen() {
  const { data, isLoading, isRefetching, refetch } = useNotifications();
  const markAllRead = useMarkAllRead();
  const insets = useSafeAreaInsets();
  const router = useRouter();

  const hasUnread = data?.notifications.some((n) => !n.is_read) ?? false;

  // NativeWind's JSX interop doesn't resolve a function `style` prop the way
  // it resolves a plain array — press state is tracked explicitly instead.
  const [markAllPressed, setMarkAllPressed] = useState(false);

  return (
    <Screen>
      <BackHeader
        eyebrow="NOTIFICATIONS"
        title="Inbox"
        rightSlot={
          <View style={styles.headerActions}>
            {hasUnread ? (
              <Pressable
                onPress={() => markAllRead.mutate()}
                onPressIn={() => setMarkAllPressed(true)}
                onPressOut={() => setMarkAllPressed(false)}
                disabled={markAllRead.isPending}
                hitSlop={8}
                accessibilityRole="button"
                accessibilityLabel={
                  markAllRead.isPending ? "Marking all as read" : "Mark all as read"
                }
                android_ripple={{ ...theme.press.rippleInk, borderless: true }}
                style={[
                  markAllPressed && Platform.OS === "ios" ? { opacity: theme.press.opacityStandard } : null,
                ]}
              >
                <Text preset="caption" color="accent">
                  {markAllRead.isPending ? "Marking…" : "Mark all"}
                </Text>
              </Pressable>
            ) : null}
          </View>
        }
      />

      {isLoading && !isRefetching ? (
        <View style={styles.centered}>
          <ActivityIndicator size="small" color={theme.colors.text} />
        </View>
      ) : (
        <FlatList
          data={data?.notifications ?? []}
          renderItem={({ item }) => <NotificationItem notification={item} />}
          keyExtractor={(item) => item.id}
          ItemSeparatorComponent={() => <Hairline />}
          contentContainerStyle={[
            styles.list,
            { paddingBottom: insets.bottom + theme.spacing.huge },
          ]}
          refreshControl={
            <RefreshControl
              refreshing={isRefetching}
              onRefresh={() => void refetch()}
              tintColor={theme.colors.text}
            />
          }
          ListEmptyComponent={
            <EmptyState align="left" title="No notifications" message="You're all caught up." />
          }
        />
      )}
    </Screen>
  );
}

const styles = StyleSheet.create({
  headerActions: {
    flexDirection: "row",
    alignItems: "center",
    gap: theme.spacing.md,
  },
  list: { flexGrow: 1 },
  centered: { flex: 1, alignItems: "center", justifyContent: "center" },
  // Screen gutter: theme.spacing.xl (20), matching theme.row.paddingH used
  // by every other row in the app. Not theme.spacing.lg.
  row: {
    flexDirection: "row",
    backgroundColor: theme.colors.elevated,
    paddingVertical: theme.spacing.md,
    paddingHorizontal: theme.spacing.xl,
    gap: theme.spacing.md,
  },
  rowUnread: { backgroundColor: theme.colors.surfaceAlt },
  unreadBar: {
    position: "absolute",
    left: 0,
    top: 0,
    bottom: 0,
    width: 3,
  },
  dot: {
    width: 8,
    height: 8,
    borderRadius: 4,
    marginTop: 6,
  },
  content: { flex: 1, gap: 2 },
  unreadTitle: { fontWeight: "700" },
  body: { marginVertical: 2 },
});
