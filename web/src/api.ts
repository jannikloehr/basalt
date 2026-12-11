// Thin typed client for the grc-tool REST API (see api/openapi.yaml).

export type Vorgehensweise = "basis" | "standard" | "kern";

export interface Verbund {
  id: string;
  name: string;
  beschreibung: string;
  vorgehensweise: Vorgehensweise;
  version: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface VerbundInput {
  name: string;
  beschreibung: string;
  vorgehensweise: Vorgehensweise;
  version?: number;
}

export interface Me {
  username: string;
  name: string;
  email: string;
  tenantId: string;
  roles: string[];
}

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

export function createApi(getToken: () => string | undefined) {
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetch(`/api/v1${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${getToken() ?? ""}`,
        ...(body !== undefined && { "Content-Type": "application/json" }),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (!res.ok) {
      const problem = await res.json().catch(() => null);
      throw new ApiError(res.status, problem?.detail ?? res.statusText);
    }
    return res.status === 204 ? (undefined as T) : res.json();
  }

  return {
    me: () => request<Me>("GET", "/me"),
    listVerbuende: () => request<Verbund[]>("GET", "/verbuende"),
    getVerbund: (id: string) => request<Verbund>("GET", `/verbuende/${id}`),
    createVerbund: (v: VerbundInput) => request<Verbund>("POST", "/verbuende", v),
    updateVerbund: (id: string, v: VerbundInput) => request<Verbund>("PUT", `/verbuende/${id}`, v),
    deleteVerbund: (id: string) => request<void>("DELETE", `/verbuende/${id}`),
  };
}

export type Api = ReturnType<typeof createApi>;

export const VORGEHENSWEISEN: { value: Vorgehensweise; label: string }[] = [
  { value: "basis", label: "Basis-Absicherung" },
  { value: "standard", label: "Standard-Absicherung" },
  { value: "kern", label: "Kern-Absicherung" },
];

export const canWrite = (me?: Me) => !!me?.roles.some((r) => ["grc-admin", "isb", "editor"].includes(r));
export const canDelete = (me?: Me) => !!me?.roles.some((r) => ["grc-admin", "isb"].includes(r));
