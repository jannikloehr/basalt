import { createContext, useContext } from "react";
import { useQuery } from "@tanstack/react-query";
import type { Api } from "../api";

export const ApiContext = createContext<Api | null>(null);

export function useApi(): Api {
  const api = useContext(ApiContext);
  if (!api) throw new Error("useApi outside ApiContext");
  return api;
}

export function useMe() {
  const api = useApi();
  return useQuery({ queryKey: ["me"], queryFn: api.me, staleTime: Infinity });
}
