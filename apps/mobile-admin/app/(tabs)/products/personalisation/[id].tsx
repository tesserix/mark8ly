import { useState } from "react";
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Switch } from "@/components/ui/Switch";
import { useLocalSearchParams } from "expo-router";
import { ApiError } from "@repo/mobile-shared/api/client";
import type { PersonalisationField } from "@repo/mobile-shared/api/personalisation";
import { BackHeader, Card, EmptyState, Eyebrow, FieldInput, Screen, Text } from "@/components/ui";
import { useDockClearance } from "@/components/navigation/dock-metrics";
import {
  useCreateField,
  useDeleteField,
  usePersonalisationFields,
  useUpdateField,
} from "@/lib/admin-api/personalisation-actions";
import { KIND_CHOICES, buildCreateBody, emptyDraft, fieldSummary, kindLabel, type FieldDraft } from "@/lib/personalisation";
import { theme } from "@/lib/theme";
import { controlOutline, controlShape } from "@/lib/material";

/**
 * What a buyer can personalise on one product (#959): add, require or remove
 * fields. The mockup image, print area, fonts and colours need a bigger
 * screen and stay in the web admin; fields that use them still list here.
 */
export default function PersonalisationScreen() {
  const { id, currency } = useLocalSearchParams<{ id: string; currency?: string }>();
  const productId = id ?? "";
  const dockPad = useDockClearance();
  const fields = usePersonalisationFields(productId);
  const update = useUpdateField(productId);
  const remove = useDeleteField(productId);
  const [adding, setAdding] = useState(false);

  const fail = (title: string) => (err: unknown) =>
    Alert.alert(title, err instanceof ApiError ? err.message : "Please try again.");

  const confirmDelete = (f: PersonalisationField) =>
    Alert.alert(`Remove "${f.label}"?`, "Buyers won't be asked for it any more. Past orders keep what was entered.", [
      { text: "Cancel", style: "cancel" },
      { text: "Remove", style: "destructive", onPress: () => remove.mutate(f.id, { onError: fail("Couldn't remove it") }) },
    ]);

  return (
    <Screen>
      <BackHeader eyebrow="PRODUCT" title="Personalisation" />
      <ScrollView contentContainerStyle={[styles.scroll, { paddingBottom: dockPad }]} keyboardShouldPersistTaps="handled">
        {fields.isLoading ? (
          <ActivityIndicator color={theme.colors.text} />
        ) : fields.isError ? (
          <EmptyState align="left" title="Couldn't load fields" message="Go back and try again." />
        ) : (fields.data ?? []).length === 0 && !adding ? (
          <EmptyState
            align="left"
            title="No personalisation yet"
            message="Let buyers add a name, a photo, a gift message or a paid extra to this product."
          />
        ) : (
          (fields.data ?? []).map((f) => (
            <Card key={f.id} padding="md" style={styles.field}>
              <View style={styles.fieldHead}>
                <View style={styles.flex}>
                  <Text preset="bodyEmphasis">{f.label}</Text>
                  <Text preset="caption" color="textTertiary">
                    {kindLabel(f.kind)} · {fieldSummary(f, currency ?? "")}
                  </Text>
                </View>
                <Pressable
                  onPress={() => confirmDelete(f)}
                  accessibilityRole="button"
                  accessibilityLabel={`Remove ${f.label}`}
                  hitSlop={8}
                >
                  <Text preset="caption" color="danger">
                    Remove
                  </Text>
                </Pressable>
              </View>
              {f.kind !== "checkbox" ? (
                <View style={styles.row}>
                  <Text preset="body">Required</Text>
                  <Switch
                    value={f.required}
                    accessibilityLabel={`${f.label} required`}
                    onValueChange={(required) =>
                      update.mutate({ fieldId: f.id, body: { required } }, { onError: fail("Couldn't save") })
                    }
                  />
                </View>
              ) : null}
            </Card>
          ))
        )}

        {adding ? (
          <AddField productId={productId} onDone={() => setAdding(false)} />
        ) : (
          <Pressable style={styles.btn} onPress={() => setAdding(true)} accessibilityRole="button">
            <Text preset="bodyEmphasis" color="inverse">
              Add a field
            </Text>
          </Pressable>
        )}

        <Text preset="caption" color="textTertiary">
          Mockup previews, print areas, fonts and colours are set in the web admin.
        </Text>
      </ScrollView>
    </Screen>
  );
}

function AddField({ productId, onDone }: { productId: string; onDone: () => void }) {
  const create = useCreateField(productId);
  const [d, setD] = useState<FieldDraft>(emptyDraft());
  const set = (patch: Partial<FieldDraft>) => setD((prev) => ({ ...prev, ...patch }));

  const save = () => {
    const built = buildCreateBody(d);
    if ("error" in built) {
      Alert.alert("Check the field", built.error);
      return;
    }
    create.mutate(built.body, {
      onSuccess: onDone,
      onError: (err) => Alert.alert("Couldn't add it", err instanceof ApiError ? err.message : "Please try again."),
    });
  };

  return (
    <Card padding="md" style={styles.field}>
      <Eyebrow label="New field" />
      <View style={styles.kinds}>
        {KIND_CHOICES.map((k) => {
          const selected = k.value === d.kind;
          return (
            <Pressable
              key={k.value}
              onPress={() => set({ kind: k.value })}
              style={[styles.kind, selected && styles.kindSelected]}
              accessibilityRole="button"
              accessibilityState={{ selected }}
              accessibilityLabel={`${k.label}. ${k.blurb}`}
            >
              <Text preset="caption" color={selected ? "inverse" : "text"}>
                {k.label}
              </Text>
            </Pressable>
          );
        })}
      </View>
      <Text preset="caption" color="textTertiary">
        {KIND_CHOICES.find((k) => k.value === d.kind)?.blurb}
      </Text>

      <FieldInput label="Label buyers see" value={d.label} onChangeText={(label) => set({ label })} placeholder="Name to engrave" />

      {d.kind === "text" || d.kind === "textarea" ? (
        <FieldInput label="Character limit (optional)" value={d.maxLength} onChangeText={(maxLength) => set({ maxLength })} keyboardType="number-pad" placeholder="100" />
      ) : null}
      {d.kind === "image" ? (
        <FieldInput label="How many images" value={d.maxImages} onChangeText={(maxImages) => set({ maxImages })} keyboardType="number-pad" />
      ) : null}
      {d.kind === "checkbox" ? (
        <FieldInput label="Adds to the price" value={d.price} onChangeText={(price) => set({ price })} keyboardType="decimal-pad" placeholder="0.00" />
      ) : null}
      {d.kind === "select" ? (
        <View style={styles.options}>
          {d.options.map((o, i) => (
            <View key={i} style={styles.optionRow}>
              <View style={styles.flex}>
                <FieldInput
                  label={`Choice ${i + 1}`}
                  value={o.label}
                  onChangeText={(label) => set({ options: d.options.map((x, j) => (j === i ? { ...x, label } : x)) })}
                />
              </View>
              <View style={styles.price}>
                <FieldInput
                  label="+ price"
                  value={o.price}
                  keyboardType="decimal-pad"
                  placeholder="0"
                  onChangeText={(price) => set({ options: d.options.map((x, j) => (j === i ? { ...x, price } : x)) })}
                />
              </View>
            </View>
          ))}
          <Pressable onPress={() => set({ options: [...d.options, { label: "", price: "" }] })} accessibilityRole="button">
            <Text preset="caption" color="accent">
              Add a choice
            </Text>
          </Pressable>
        </View>
      ) : null}

      {d.kind !== "checkbox" ? (
        <View style={styles.row}>
          <Text preset="body">Required</Text>
          <Switch value={d.required} onValueChange={(required) => set({ required })} accessibilityLabel="Required" />
        </View>
      ) : null}

      <View style={styles.actions}>
        <Pressable onPress={onDone} accessibilityRole="button" style={styles.secondary}>
          <Text preset="bodyEmphasis">Cancel</Text>
        </Pressable>
        <Pressable onPress={save} disabled={create.isPending} accessibilityRole="button" style={[styles.btn, styles.flex]}>
          {create.isPending ? (
            <ActivityIndicator size="small" color={theme.colors.inverse} />
          ) : (
            <Text preset="bodyEmphasis" color="inverse">
              Save field
            </Text>
          )}
        </Pressable>
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  scroll: { padding: theme.spacing.lg, gap: theme.spacing.md },
  field: { gap: theme.spacing.sm },
  fieldHead: { flexDirection: "row", alignItems: "flex-start", gap: theme.spacing.sm },
  flex: { flex: 1 },
  row: { flexDirection: "row", alignItems: "center", justifyContent: "space-between" },
  kinds: { flexDirection: "row", flexWrap: "wrap", gap: theme.spacing.xs },
  kind: {
    borderWidth: controlOutline.width,
    borderColor: controlOutline.color,
    borderRadius: controlShape.chip,
    paddingHorizontal: theme.spacing.sm,
    paddingVertical: theme.spacing.xs,
  },
  kindSelected: { backgroundColor: theme.colors.text, borderColor: theme.colors.text },
  options: { gap: theme.spacing.xs },
  optionRow: { flexDirection: "row", gap: theme.spacing.sm },
  price: { width: 96 },
  actions: { flexDirection: "row", gap: theme.spacing.sm, marginTop: theme.spacing.sm },
  secondary: {
    height: 48,
    paddingHorizontal: theme.spacing.lg,
    borderRadius: theme.radii.md,
    borderWidth: theme.hairline,
    borderColor: theme.colors.border,
    alignItems: "center",
    justifyContent: "center",
  },
  btn: {
    height: 48,
    borderRadius: controlShape.button,
    backgroundColor: theme.colors.text,
    alignItems: "center",
    justifyContent: "center",
  },
});
