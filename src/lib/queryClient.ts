import { QueryCache, QueryClient, MutationCache } from "@tanstack/react-query";
import { log } from "./logger";

export const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error, query) => log.error("query", "Query failed", error, { key: query.queryHash }),
  }),
  mutationCache: new MutationCache({
    onError: (error, _variables, _context, mutation) =>
      log.error("mutation", "Mutation failed", error, {
        key: mutation.options.mutationKey?.join(".") ?? "anonymous",
      }),
  }),
  defaultOptions: {
    queries: {
      staleTime: 5 * 60 * 1000,
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});
