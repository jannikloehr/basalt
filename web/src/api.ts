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

export type ChangeAction = "create" | "update" | "delete" | "restore";

export interface FieldChange {
  field: string;
  before: unknown;
  after: unknown;
}

export interface ChangeEvent {
  id: number;
  entityType: string;
  entityId: string;
  entityVersion: number | null;
  action: ChangeAction;
  actor: { sub: string; name: string };
  at: string;
  reason: string;
  changes: FieldChange[];
  snapshot?: Record<string, unknown>;
  restorable: boolean;
}

export interface AuditFilter {
  action?: string;
  actor?: string;
  entityType?: string;
  beforeId?: number;
  limit?: number;
}

export interface ChainVerification {
  events: number;
  valid: boolean;
  firstBrokenId?: number;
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
    deleteVerbund: (id: string, reason = "") =>
      request<void>("DELETE", `/verbuende/${id}${reason ? `?reason=${encodeURIComponent(reason)}` : ""}`),
    verbundHistory: (id: string) => request<ChangeEvent[]>("GET", `/verbuende/${id}/history`),
    restoreVerbund: (id: string, eventId: number, reason: string) =>
      request<Verbund>("POST", `/verbuende/${id}/restore`, { eventId, reason }),
    audit: (f: AuditFilter = {}) => {
      const qs = new URLSearchParams(
        Object.entries(f).filter(([, v]) => v !== undefined && v !== "").map(([k, v]) => [k, String(v)]),
      );
      return request<ChangeEvent[]>("GET", `/audit${qs.size ? `?${qs}` : ""}`);
    },
    verifyAudit: () => request<ChainVerification>("GET", "/audit/verify"),
  };
}

export type Api = ReturnType<typeof createApi>;

export const VORGEHENSWEISEN: { value: Vorgehensweise; label: string }[] = [
  { value: "basis", label: "Basis-Absicherung" },
  { value: "standard", label: "Standard-Absicherung" },
  { value: "kern", label: "Kern-Absicherung" },
];

export const canWrite = (me?: Me) => !!me?.roles.some((r) => ["grc-admin", "isb", "editor"].includes(r));
export const canAudit = (me?: Me) => !!me?.roles.some((r) => ["grc-admin", "isb", "auditor"].includes(r));
export const canDelete = (me?: Me) => !!me?.roles.some((r) => ["grc-admin", "isb"].includes(r));

export const ACTION_LABELS: Record<ChangeAction, { label: string; color: string }> = {
  create: { label: "Angelegt", color: "green" },
  update: { label: "Geändert", color: "blue" },
  delete: { label: "Gelöscht", color: "red" },
  restore: { label: "Wiederhergestellt", color: "violet" },
};

export const FIELD_LABELS: Record<string, string> = {
  name: "Name",
  beschreibung: "Beschreibung",
  vorgehensweise: "Vorgehensweise",
  created_by: "Angelegt von",
  created_at: "Angelegt am",
  id: "ID",
};

export const ENTITY_LABELS: Record<string, string> = {
  informationsverbund: "Informationsverbund",
};
