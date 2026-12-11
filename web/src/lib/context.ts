import { createContext, useContext } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Api } from "../api";

export const ApiContext = createContext<Api | null>(null);

export function useApi(): Api {
  const api = useContext(ApiContext);
  if (!api) throw new Error("useApi outside ApiContext");
  return api;
}

/** Set by the Verbund layout when the person may only read this Verbund:
 * inside it, useMe() then reports the reader role only, so every
 * permission check of the pages shows read-only views. The server enforces
 * the same (row level security). */
export const NurLesenContext = createContext(false);

export function useMe() {
  const api = useApi();
  const nurLesen = useContext(NurLesenContext);
  const q = useQuery({
    queryKey: ["me"],
    queryFn: api.me,
    staleTime: Infinity,
  });
  if (!nurLesen || !q.data) return q;
  return { ...q, data: { ...q.data, roles: ["reader"] } } as typeof q;
}
