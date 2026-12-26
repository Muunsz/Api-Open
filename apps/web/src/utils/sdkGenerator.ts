import type { ApiRequestDto } from '../api/workspace';
import type { CollectionTreeNode } from '../stores/workspace';

export type SdkTarget = 'ts-fetch' | 'ts-axios' | 'go' | 'python';

function flattenCollectionRequests(node: CollectionTreeNode): ApiRequestDto[] {
  const list: ApiRequestDto[] = [];
  if (node.request) list.push(node.request);
  if (node.children) {
    for (const child of node.children) {
      list.push(...flattenCollectionRequests(child));
    }
  }
  return list;
}

function toCamelCase(raw: string): string {
  const cleaned = raw
    .replace(/[^a-zA-Z0-9]+/g, ' ')
    .trim()
    .split(/\s+/)
    .map((w, idx) =>
      idx === 0
        ? w.toLowerCase()
        : w.charAt(0).toUpperCase() + w.slice(1).toLowerCase(),
    )
    .join('');
  return cleaned && /^[a-zA-Z_]/.test(cleaned) ? cleaned : `call${cleaned || 'Endpoint'}`;
}

function toPascalCase(raw: string): string {
  const c = toCamelCase(raw);
  return c.charAt(0).toUpperCase() + c.slice(1);
}

function toSnakeCase(raw: string): string {
  const s = raw
    .replace(/[^a-zA-Z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
    .toLowerCase();
  return s && /^[a-z_]/.test(s) ? s : `call_${s || 'endpoint'}`;
}

function extractPath(rawUrl: string): string {
  const clean = (rawUrl || '').split('?')[0].trim();
  if (!clean) return '/';
  try {
    if (/^https?:\/\//i.test(clean)) {
      return new URL(clean).pathname || '/';
    }
  } catch {
    // ignore template vars
  }
  return clean.replace(/^\{\{[^}]+\}\}/, '') || '/';
}

export function generateCollectionSdk(
  node: CollectionTreeNode,
  target: SdkTarget,
): { filename: string; code: string } {
  const requests = flattenCollectionRequests(node);
  const className = toPascalCase(node.label || 'ApiClient') + 'Client';
  const safeBase = toSnakeCase(node.label || 'api_client');

  if (target === 'ts-fetch') {
    const methods = requests.map((req) => {
      const fn = toCamelCase(req.name || `${req.method}_${extractPath(req.url)}`);
      const path = extractPath(req.url);
      const hasBody = !['GET', 'HEAD'].includes(req.method.toUpperCase());
      return `  async ${fn}(${hasBody ? 'body?: unknown, ' : ''}init?: RequestInit): Promise<unknown> {
    const res = await fetch(\`\${this.baseUrl}${path}\`, {
      method: '${req.method.toUpperCase()}',
      headers: { ...this.defaultHeaders(), ...(init?.headers as Record<string, string>) },${
        hasBody ? '\n      body: body !== undefined ? JSON.stringify(body) : undefined,' : ''
      }
      ...init,
    });
    if (!res.ok) throw new Error(\`HTTP \${res.status}: \${await res.text()}\`);
    return res.json();
  }`;
    });
    return {
      filename: `${safeBase}.ts`,
      code: `export class ${className} {
  constructor(
    private readonly baseUrl: string,
    private readonly token?: string,
  ) {}

  private defaultHeaders(): Record<string, string> {
    return {
      'Content-Type': 'application/json',
      ...(this.token ? { Authorization: \`Bearer \${this.token}\` } : {}),
    };
  }

${methods.join('\n\n')}
}
`,
    };
  }

  if (target === 'ts-axios') {
    const methods = requests.map((req) => {
      const fn = toCamelCase(req.name || `${req.method}_${extractPath(req.url)}`);
      const path = extractPath(req.url);
      const m = req.method.toLowerCase();
      const hasBody = !['get', 'head', 'delete'].includes(m);
      return `  async ${fn}(${hasBody ? 'data?: unknown, ' : ''}config?: AxiosRequestConfig) {
    const res = await this.http.${m}('${path}'${hasBody ? ', data' : ''}, config);
    return res.data;
  }`;
    });
    return {
      filename: `${safeBase}.axios.ts`,
      code: `import axios, { type AxiosInstance, type AxiosRequestConfig } from 'axios';

export class ${className} {
  private http: AxiosInstance;

  constructor(baseURL: string, token?: string) {
    this.http = axios.create({
      baseURL,
      headers: token ? { Authorization: \`Bearer \${token}\` } : {},
    });
  }

${methods.join('\n\n')}
}
`,
    };
  }

  if (target === 'go') {
    const methods = requests.map((req) => {
      const fn = toPascalCase(req.name || `${req.method}_${extractPath(req.url)}`);
      const path = extractPath(req.url);
      const hasBody = !['GET', 'HEAD'].includes(req.method.toUpperCase());
      return `func (c *Client) ${fn}(ctx context.Context${hasBody ? ', payload any' : ''}) ([]byte, error) {
	return c.do(ctx, "${req.method.toUpperCase()}", "${path}", ${hasBody ? 'payload' : 'nil'})
}`;
    });
    return {
      filename: `${safeBase}.go`,
      code: `package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		Token:      token,
		HTTPClient: http.DefaultClient,
	}
}

func (c *Client) do(ctx context.Context, method, path string, payload any) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return out, fmt.Errorf("http %d: %s", resp.StatusCode, string(out))
	}
	return out, nil
}

${methods.join('\n\n')}
`,
    };
  }

  // Python requests SDK
  const methods = requests.map((req) => {
    const fn = toSnakeCase(req.name || `${req.method}_${extractPath(req.url)}`);
    const path = extractPath(req.url);
    const hasBody = !['GET', 'HEAD'].includes(req.method.toUpperCase());
    return `    def ${fn}(self${hasBody ? ', json_body=None' : ''}):
        resp = self.session.request("${req.method.toUpperCase()}", f"{self.base_url}${path}"${
          hasBody ? ', json=json_body' : ''
        })
        resp.raise_for_status()
        return resp.json()`;
  });
  return {
    filename: `${safeBase}.py`,
    code: `import requests


class ${className}:
    def __init__(self, base_url: str, token: str | None = None):
        self.base_url = base_url.rstrip("/")
        self.session = requests.Session()
        if token:
            self.session.headers.update({"Authorization": f"Bearer {token}"})

${methods.join('\n\n')}
`,
  };
}
