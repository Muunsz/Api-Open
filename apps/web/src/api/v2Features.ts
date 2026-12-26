import { API_BASE, apiFetch } from '../services/httpClient';

export interface WorkspaceApiKeyDto {
  id: string;
  workspaceId: string;
  name: string;
  keyPrefix: string;
  role: string;
  createdBy: string;
  lastUsedAt?: string | null;
  createdAt: string;
}

export interface PullRequestDto {
  id: string;
  workspaceId: string;
  sourceCollectionId: string;
  targetCollectionId: string;
  title: string;
  description?: string | null;
  status: 'OPEN' | 'MERGED' | 'CLOSED';
  authorId: string;
  authorEmail: string;
  mergedAt?: string | null;
  createdAt: string;
  updatedAt: string;
}

export interface GrpcMockRuleDto {
  id: string;
  service: string;
  method: string;
  response: unknown;
  status: string;
}

export async function invokeMcpHttp(payload: {
  url: string;
  method: string;
  params?: unknown;
  headers?: Record<string, string>;
}): Promise<{
  statusCode: number;
  contentType: string;
  durationMs: number;
  body: string;
}> {
  const res = await fetch(`${API_BASE}/proxy/mcp`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const data = (await res.json()) as {
    statusCode?: number;
    contentType?: string;
    durationMs?: number;
    body?: string;
    message?: string;
  };
  if (!res.ok) {
    throw new Error(data.message || `HTTP ${res.status}`);
  }
  return {
    statusCode: data.statusCode ?? res.status,
    contentType: data.contentType ?? 'application/json',
    durationMs: data.durationMs ?? 0,
    body: data.body ?? '',
  };
}

export const v2WorkspaceApi = {
  listApiKeys: (token: string, workspaceId: string) =>
    apiFetch<WorkspaceApiKeyDto[]>(`/workspaces/${workspaceId}/api-keys`, token),

  createApiKey: (
    token: string,
    workspaceId: string,
    payload: { name: string; role?: string },
  ) =>
    apiFetch<{ apiKey: WorkspaceApiKeyDto; token: string }>(
      `/workspaces/${workspaceId}/api-keys`,
      token,
      { method: 'POST', body: JSON.stringify(payload) },
    ),

  deleteApiKey: (token: string, id: string) =>
    apiFetch<{ ok: boolean }>(`/api-keys/${id}`, token, { method: 'DELETE' }),

  forkCollection: (token: string, collectionId: string, name?: string) =>
    apiFetch<{ id: string; name: string }>(`/collections/${collectionId}/fork`, token, {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),

  listPullRequests: (token: string, workspaceId: string) =>
    apiFetch<PullRequestDto[]>(`/workspaces/${workspaceId}/pull-requests`, token),

  createPullRequest: (
    token: string,
    workspaceId: string,
    payload: {
      sourceCollectionId: string;
      targetCollectionId: string;
      title: string;
      description?: string;
    },
  ) =>
    apiFetch<PullRequestDto>(`/workspaces/${workspaceId}/pull-requests`, token, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  mergePullRequest: (token: string, id: string) =>
    apiFetch<{ pullRequest: PullRequestDto; mergedRequests: number }>(
      `/pull-requests/${id}/merge`,
      token,
      { method: 'POST' },
    ),

  closePullRequest: (token: string, id: string) =>
    apiFetch<{ ok: boolean }>(`/pull-requests/${id}/close`, token, {
      method: 'POST',
    }),

  listGrpcMockRules: (workspaceId: string) =>
    apiFetch<GrpcMockRuleDto[]>(`/proxy/grpc-mock/${workspaceId}`, ''),

  saveGrpcMockRules: (workspaceId: string, rules: GrpcMockRuleDto[]) =>
    apiFetch<{ ok: boolean; count: number }>(`/proxy/grpc-mock/${workspaceId}`, '', {
      method: 'POST',
      body: JSON.stringify({ rules }),
    }),

  invokeGrpcMock: (workspaceId: string, service: string, method: string) =>
    apiFetch<{ matched: boolean; status?: string; response?: unknown; message?: string }>(
      `/proxy/grpc-mock/${workspaceId}/invoke`,
      '',
      {
        method: 'POST',
        body: JSON.stringify({ service, method }),
      },
    ),
};
