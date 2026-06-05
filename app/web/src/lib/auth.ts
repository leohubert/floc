import { useQuery } from "@tanstack/react-query";
import { Code, ConnectError } from "@connectrpc/connect";

import type { User } from "@gen/floc/iam/v1/iam_pb";
import { iamClient } from "@/lib/connect";

// L'instance a-t-elle déjà un compte ? (sinon → écran Setup). Public, sans session.
export function useSetupStatus() {
  return useQuery({
    queryKey: ["setup-status"],
    queryFn: () => iamClient.getSetupStatus({}),
    retry: false,
    staleTime: Infinity,
  });
}

// Utilisateur courant (session). null = non authentifié (≠ undefined = en cours).
export function useCurrentUser(enabled = true) {
  return useQuery<User | null>({
    queryKey: ["me"],
    enabled,
    retry: false,
    staleTime: 60_000,
    queryFn: async () => {
      try {
        return (await iamClient.getCurrentUser({})).user ?? null;
      } catch (e) {
        if (ConnectError.from(e).code === Code.Unauthenticated) return null;
        throw e;
      }
    },
  });
}
