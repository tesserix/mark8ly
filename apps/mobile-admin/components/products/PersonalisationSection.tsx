import { StyleSheet, View } from "react-native";
import { useRouter } from "expo-router";
import { Card, Eyebrow, PressableRow, Text } from "@/components/ui";
import { usePersonalisationFields } from "@/lib/admin-api/personalisation-actions";
import { theme } from "@/lib/theme";

/** Product detail entry to the personalisation editor (#959). */
export function PersonalisationSection({ productId, currencyCode }: { productId: string; currencyCode: string }) {
  const router = useRouter();
  const fields = usePersonalisationFields(productId);
  const count = fields.data?.length ?? 0;
  const summary = count === 0 ? "Names, photos, messages and add-ons" : count === 1 ? "1 field" : `${count} fields`;

  return (
    <View>
      <Eyebrow label="Personalisation" style={styles.gutter} />
      <Card padding={0} style={styles.card}>
        <PressableRow
          onPress={() =>
            router.push({ pathname: "/products/personalisation/[id]", params: { id: productId, currency: currencyCode } })
          }
          accessibilityLabel={`Personalisation, ${summary}`}
          accessibilityHint="What buyers can add to this product"
        >
          <Text preset="body">{summary}</Text>
        </PressableRow>
      </Card>
    </View>
  );
}

const styles = StyleSheet.create({
  // Matches the product screen's eyebrowGutter and card inset.
  gutter: { paddingHorizontal: theme.spacing.xl },
  card: { marginHorizontal: theme.spacing.xl },
});
