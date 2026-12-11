import type { createApiClient } from "./client";

/**
 * Product personalisation fields (#959): what a buyer may supply with a
 * product. Same API as the web admin's editor. The phone authors the
 * common parts (kind, label, required, limits, choices and prices); the
 * mockup image, print area, fonts and colours stay on the web.
 */
export type PersonalisationKind = "image" | "text" | "textarea" | "select" | "checkbox";

export interface PersonalisationOption {
  id: string;
  value: string;
  label: string;
  /** Decimal string: what choosing it adds to the line. */
  price_delta: string;
  position: number;
}

export interface PersonalisationField {
  id: string;
  product_id: string;
  key: string;
  label: string;
  kind: PersonalisationKind;
  required: boolean;
  position: number;
  help_text?: string;
  max_length?: number;
  max_images?: number;
  min_px?: number;
  mockup_storage_key?: string;
  price_delta?: string;
  options?: PersonalisationOption[];
  text_fonts?: string[];
  text_colours?: { label: string; hex: string }[];
}

export interface CreatePersonalisationFieldBody {
  key: string;
  label: string;
  kind: PersonalisationKind;
  required?: boolean;
  help_text?: string;
  max_length?: number;
  max_images?: number;
  price_delta?: string;
  options?: { value: string; label: string; price_delta?: string; position?: number }[];
}

export interface UpdatePersonalisationFieldBody {
  label?: string;
  required?: boolean;
  help_text?: string;
  max_length?: number;
  max_images?: number;
  price_delta?: string;
}

export function createPersonalisationApi(client: ReturnType<typeof createApiClient>) {
  const base = (productId: string) => `/products/${productId}/personalisation-fields`;
  return {
    list: async (productId: string): Promise<PersonalisationField[]> =>
      (await client.get<{ fields: PersonalisationField[] }>(base(productId)))?.fields ?? [],
    create: (productId: string, body: CreatePersonalisationFieldBody) =>
      client.post<PersonalisationField>(base(productId), body),
    update: (productId: string, fieldId: string, body: UpdatePersonalisationFieldBody) =>
      client.patch<PersonalisationField>(`${base(productId)}/${fieldId}`, body),
    remove: (productId: string, fieldId: string) => client.delete(`${base(productId)}/${fieldId}`),
    addOption: (productId: string, fieldId: string, body: { value: string; label: string; price_delta?: string }) =>
      client.post<PersonalisationField>(`${base(productId)}/${fieldId}/options`, body),
    removeOption: (productId: string, fieldId: string, optionId: string) =>
      client.delete(`${base(productId)}/${fieldId}/options/${optionId}`),
  };
}
