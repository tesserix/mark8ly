import { useMutation, useQuery } from "@tanstack/react-query";
import { createAssistedApi } from "@repo/mobile-shared/api/assisted";
import { useApiClient } from "@/lib/api-client";

export function useAssistedStatus() {
  const api = createAssistedApi(useApiClient());
  return useQuery({ queryKey: ["assisted", "status"], queryFn: () => api.status(), refetchOnWindowFocus: true });
}

export function useEmailSetupLink() {
  const api = createAssistedApi(useApiClient());
  return useMutation({ mutationFn: () => api.emailLink() });
}
