import type { CollectionTreeNode } from '../stores/workspace';

export type LintSeverity = 'error' | 'warning' | 'info';

export interface GovernanceIssue {
  id: string;
  rule: string;
  severity: LintSeverity;
  target: string;
  message: string;
  suggestion: string;
}

export interface GovernanceReport {
  score: number;
  grade: 'A' | 'B' | 'C' | 'D';
  totalChecks: number;
  passedChecks: number;
  errorCount: number;
  warningCount: number;
  infoCount: number;
  issues: GovernanceIssue[];
}

function normalizePathFromUrl(rawUrl: string): string {
  const clean = (rawUrl || '').split('?')[0].trim();
  if (!clean) return '/';
  try {
    if (/^https?:\/\//i.test(clean)) {
      return new URL(clean).pathname || '/';
    }
  } catch {
    // ignore invalid URL with {{vars}}
  }
  const idx = clean.indexOf('/');
  return idx >= 0 ? clean.slice(idx) : `/${clean}`;
}

function checkEndpointNaming(path: string): string | null {
  if (/\s/.test(path)) return 'Endpoint path contains whitespace';
  if (path.length > 1 && path.endsWith('/')) {
    return 'Avoid trailing slash in REST endpoint path';
  }
  if (/\/(get|create|update|delete)[A-Z_]/.test(path)) {
    return 'Avoid RPC-style verbs in REST paths; prefer noun resources + HTTP methods';
  }
  if (/[A-Z]/.test(path.replace(/\{[^}]+\}|\{\{[^}]+\}\}/g, ''))) {
    return 'Prefer lowercase kebab-case segments in API paths';
  }
  return null;
}

function gradeFromScore(score: number): 'A' | 'B' | 'C' | 'D' {
  if (score >= 90) return 'A';
  if (score >= 75) return 'B';
  if (score >= 55) return 'C';
  return 'D';
}

export function lintOpenApiAndCollection(
  specDoc: Record<string, unknown> | null,
  collectionNode?: CollectionTreeNode | null,
): GovernanceReport {
  const issues: GovernanceIssue[] = [];
  let totalChecks = 0;
  let passedChecks = 0;

  const recordCheck = (
    ok: boolean,
    rule: string,
    severity: LintSeverity,
    target: string,
    message: string,
    suggestion: string,
  ) => {
    totalChecks++;
    if (ok) {
      passedChecks++;
    } else {
      issues.push({
        id: `${rule}-${issues.length + 1}`,
        rule,
        severity,
        target,
        message,
        suggestion,
      });
    }
  };

  // 1. Spec metadata checks
  if (specDoc) {
    const info = (specDoc.info as Record<string, unknown> | undefined) || {};
    const title = String(info.title || '').trim();
    const desc = String(info.description || '').trim();
    const version = String(info.version || '').trim();

    recordCheck(
      Boolean(title),
      'info-title',
      'error',
      'OpenAPI Info',
      'Missing API title in info.title',
      'Add a descriptive info.title to your OpenAPI specification.',
    );
    recordCheck(
      desc.length >= 10,
      'info-description',
      'warning',
      'OpenAPI Info',
      'API description is missing or too short',
      'Add a clear info.description summarizing purpose and authentication.',
    );
    recordCheck(
      Boolean(version),
      'info-version',
      'warning',
      'OpenAPI Info',
      'Missing semantic version in info.version',
      'Set info.version (e.g. "1.0.0").',
    );

    const servers = Array.isArray(specDoc.servers) ? specDoc.servers : [];
    recordCheck(
      servers.length > 0,
      'servers-defined',
      'info',
      'OpenAPI Servers',
      'No server URLs defined in servers[]',
      'Add at least one server base URL in servers[].',
    );

    const paths = (specDoc.paths as Record<string, Record<string, unknown>> | undefined) || {};
    const httpMethods = new Set(['get', 'post', 'put', 'patch', 'delete', 'head', 'options']);

    for (const [pathKey, pathObj] of Object.entries(paths)) {
      if (!pathObj || typeof pathObj !== 'object') continue;
      const namingProblem = checkEndpointNaming(pathKey);
      recordCheck(
        !namingProblem,
        'path-naming',
        'warning',
        pathKey,
        namingProblem || '',
        'Use lowercase kebab-case noun paths without trailing slashes.',
      );

      for (const [method, opRaw] of Object.entries(pathObj)) {
        if (!httpMethods.has(method.toLowerCase())) continue;
        const op = (opRaw as Record<string, unknown>) || {};
        const opTarget = `${method.toUpperCase()} ${pathKey}`;
        const hasSummary = Boolean(String(op.summary || op.description || '').trim());
        recordCheck(
          hasSummary,
          'operation-summary',
          'info',
          opTarget,
          'Operation is missing summary or description',
          'Add summary/description for generated API documentation.',
        );

        const responses = (op.responses as Record<string, Record<string, unknown>> | undefined) || {};
        const statusKeys = Object.keys(responses);
        const has2xx = statusKeys.some((k) => k.startsWith('2'));
        const has4xx = statusKeys.some((k) => k.startsWith('4') || k === 'default');

        recordCheck(
          has2xx,
          'operation-2xx-response',
          'error',
          opTarget,
          'No 2xx success response defined',
          'Define at least one 200/201/204 response.',
        );
        recordCheck(
          has4xx,
          'operation-error-response',
          'warning',
          opTarget,
          'No 4xx/default error response defined',
          'Document 400/401/404 error responses for consumers.',
        );

        const successResp = responses['200'] || responses['201'];
        const hasSchema = Boolean(
          successResp &&
            ((successResp.content as Record<string, unknown> | undefined)?.['application/json'] ||
              successResp.schema),
        );
        if (method.toLowerCase() !== 'delete') {
          recordCheck(
            hasSchema,
            'response-schema',
            'warning',
            opTarget,
            'Success response is missing JSON schema/example',
            'Add application/json schema or example to 200/201 response.',
          );
        }
      }
    }
  }

  // 2. Collection request checks (secrets, auth, tests)
  if (collectionNode) {
    const collectRequests = (node: CollectionTreeNode): NonNullable<CollectionTreeNode['request']>[] => {
      const list: NonNullable<CollectionTreeNode['request']>[] = [];
      if (node.request) list.push(node.request);
      if (node.children) {
        for (const child of node.children) list.push(...collectRequests(child));
      }
      return list;
    };
    const requests = collectRequests(collectionNode);
    for (const req of requests) {
      const target = `${req.method} ${req.name || normalizePathFromUrl(req.url)}`;
      const authHeader = req.headers?.find((h) => h.key.toLowerCase() === 'authorization')?.value || '';
      const hasHardcodedSecret =
        /Bearer\s+[A-Za-z0-9-_]{20,}\.[A-Za-z0-9-_]+\.[A-Za-z0-9-_]+/.test(authHeader) ||
        /\bsk-[A-Za-z0-9]{20,}\b/.test(req.url + authHeader);

      recordCheck(
        !hasHardcodedSecret,
        'no-hardcoded-secrets',
        'error',
        target,
        'Hardcoded token/API key detected in request',
        'Replace hardcoded credentials with {{env_variable}} placeholders.',
      );

      const hasTests = Boolean(req.testScript?.trim());
      recordCheck(
        hasTests,
        'has-test-assertions',
        'info',
        target,
        'No test assertions configured',
        'Add pm.test(...) assertions for automated regression checks.',
      );
    }
  }

  const errorCount = issues.filter((i) => i.severity === 'error').length;
  const warningCount = issues.filter((i) => i.severity === 'warning').length;
  const infoCount = issues.filter((i) => i.severity === 'info').length;

  const rawScore =
    totalChecks === 0
      ? 100
      : Math.max(0, Math.round(100 - errorCount * 14 - warningCount * 6 - infoCount * 2));

  return {
    score: rawScore,
    grade: gradeFromScore(rawScore),
    totalChecks,
    passedChecks,
    errorCount,
    warningCount,
    infoCount,
    issues,
  };
}
