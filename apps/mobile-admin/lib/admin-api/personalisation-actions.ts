import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createPersonalisationApi,
  type CreatePersonalisationFieldBody,
  type UpdatePersonalisationFieldBody,
} from "@repo/mobile-shared/api/personalisation";
import { useApiClient } from "@/lib/api-client";

const key = (productId: string) => ["product", productId, "personalisation"] as const;

export function usePersonalisationFields(productId: string) {
  const api = createPersonalisationApi(useApiClient());
  return useQuery({ queryKey: key(productId), queryFn: () => api.list(productId), enabled: !!productId });
}

function useFieldMutation<TVars>(productId: string, run: (api: ReturnType<typeof createPersonalisationApi>, v: TVars) => Promise<unknown>) {
  const api = createPersonalisationApi(useApiClient());
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: TVars) => run(api, v),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: key(productId) });
    },
  });
}

export const useCreateField = (productId: string) =>
  useFieldMutation<CreatePersonalisationFieldBody>(productId, (api, body) => api.create(productId, body));
export const useUpdateField = (productId: string) =>
  useFieldMutation<{ fieldId: string; body: UpdatePersonalisationFieldBody }>(productId, (api, v) =>
    api.update(productId, v.fieldId, v.body),
  );
export const useDeleteField = (productId: string) =>
  useFieldMutation<string>(productId, (api, fieldId) => api.remove(productId, fieldId));
