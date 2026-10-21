import { useEffect } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { WorkspaceService, events, type PageNode } from "../lib/api";

export function usePageTree() {
  const queryClient = useQueryClient();

  useEffect(() => {
    const unsub = events.treeUpdated.on(() => {
      queryClient.invalidateQueries({ queryKey: ["pageTree"] });
    });
    return unsub;
  }, [queryClient]);

  return useQuery<PageNode[]>({
    queryKey: ["pageTree"],
    queryFn: () => WorkspaceService.getPageTree(),
  });
}

export function useWorkspaceMutations() {
  const queryClient = useQueryClient();

  const createPage = useMutation({
    mutationFn: ({ parentId = "", title = "Untitled" }: { parentId?: string; title?: string }) =>
      WorkspaceService.createPage(parentId, title),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["pageTree"] }),
  });

  const renamePage = useMutation({
    mutationFn: ({ id, title }: { id: string; title: string }) =>
      WorkspaceService.renamePage(id, title),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["pageTree"] }),
  });

  const deletePage = useMutation({
    mutationFn: (id: string) => WorkspaceService.deletePage(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["pageTree"] }),
  });
  const movePage = useMutation({
    mutationFn: ({ id, newParentId, newSortOrder }: { id: string; newParentId: string; newSortOrder: number }) =>
      WorkspaceService.movePage(id, newParentId, newSortOrder),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["pageTree"] }),
  });
  const rebuildIndex = useMutation({
    mutationFn: () => WorkspaceService.rebuildIndex(),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["pageTree"] }),
  });

  return { createPage, renamePage, deletePage, movePage, rebuildIndex };
}
