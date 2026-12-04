import type { AuthConfig, BodyConfig, FormDataItem, HttpMethod, KeyValueItem } from '@api-open/shared';

export interface ParsedCurl {
  method: HttpMethod;
  url: string;
  headers: KeyValueItem[];
  auth: AuthConfig;
  body: BodyConfig;
}

function uid(): string {
  return Math.random().toString(36).slice(2, 10);
}

/**
 * Tokenizes a shell command (bash, zsh, PowerShell, Windows CMD) respecting
 * single quotes, double quotes, $'...' ANSI-C strings, and line continuations.
 */
function tokenizeShell(command: string): string[] {
  const cleaned = command
    .replace(/\\\r?\n/g, ' ')
    .replace(/\^\r?\n/g, ' ')
    .replace(/`\r?\n/g, ' ')
    .trim();
  const tokens: string[] = [];
  let current = '';
  let quote: '"' | "'" | null = null;
  let ansiC = false;

  for (let i = 0; i < cleaned.length; i++) {
    const ch = cleaned[i];

    if (quote) {
      if ((ch === '\\' && (quote === '"' || ansiC)) && i + 1 < cleaned.length) {
        const next = cleaned[++i];
        if (ansiC) {
          if (next === 'n') current += '\n';
          else if (next === 'r') current += '\r';
          else if (next === 't') current += '\t';
          else current += next;
        } else {
          current += next;
        }
      } else if (ch === '^' && cleaned[i + 1] === '"') {
        current += '"';
        i += 1;
      } else if (ch === quote) {
        quote = null;
        ansiC = false;
      } else {
        current += ch;
      }
      continue;
    }

    if (ch === '$' && cleaned[i + 1] === "'") {
      quote = "'";
      ansiC = true;
      i += 1;
      continue;
    }

    if (ch === '"' || ch === "'") {
      quote = ch;
      ansiC = false;
    } else if (/\s/.test(ch)) {
      if (current) {
        tokens.push(current);
        current = '';
      }
    } else if (ch === '\\' && i + 1 < cleaned.length) {
      current += cleaned[++i];
    } else if (ch === '^' && i + 1 < cleaned.length) {
      current += cleaned[++i];
    } else {
      current += ch;
    }
  }

  if (current) tokens.push(current);
  return tokens;
}

const VALID_METHODS = new Set<HttpMethod>([
  'GET',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
  'HEAD',
  'OPTIONS',
]);

export function isCurlCommand(raw: string): boolean {
  return /^\s*curl(?:\.exe)?(?:\s|$)/i.test(raw);
}

export function parseCurlCommand(raw: string): ParsedCurl {
  const rawTokens = tokenizeShell(raw);
  const cmdName = (rawTokens[0] || '').toLowerCase();
  if (!rawTokens.length || (cmdName !== 'curl' && cmdName !== 'curl.exe')) {
    throw new Error('Command must start with "curl"');
  }

  // Expand --flag=value and attached short flags like -XPOST
  const tokens: string[] = [rawTokens[0]];
  for (let i = 1; i < rawTokens.length; i++) {
    const t = rawTokens[i];
    if (t.startsWith('--') && t.includes('=')) {
      const eq = t.indexOf('=');
      tokens.push(t.slice(0, eq), t.slice(eq + 1));
    } else if (/^-[XHduFAeb][^\s]+$/.test(t)) {
      tokens.push(t.slice(0, 2), t.slice(2));
    } else {
      tokens.push(t);
    }
  }

  let method: HttpMethod | null = null;
  let forceGet = false;
  let url = '';
  const headers: KeyValueItem[] = [];
  let auth: AuthConfig = { type: 'none' };
  const dataParts: string[] = [];
  const formParts: FormDataItem[] = [];
  let isUrlEncoded = false;

  for (let i = 1; i < tokens.length; i++) {
    const tok = tokens[i];

    if (tok === '-X' || tok === '--request') {
      const m = (tokens[++i] || 'GET').toUpperCase() as HttpMethod;
      method = VALID_METHODS.has(m) ? m : 'GET';
    } else if (tok === '-G' || tok === '--get') {
      forceGet = true;
    } else if (tok === '-H' || tok === '--header') {
      const headerLine = tokens[++i] || '';
      const colonIdx = headerLine.indexOf(':');
      if (colonIdx > 0) {
        const key = headerLine.slice(0, colonIdx).trim();
        const value = headerLine.slice(colonIdx + 1).trim();
        if (key.toLowerCase() === 'content-type' && value.includes('application/x-www-form-urlencoded')) {
          isUrlEncoded = true;
        }
        if (key.toLowerCase() === 'authorization' && /^bearer\s+/i.test(value)) {
          auth = { type: 'bearer', token: value.replace(/^bearer\s+/i, '').trim() };
        } else {
          headers.push({ id: uid(), key, value, enabled: true });
        }
      }
    } else if (tok === '-b' || tok === '--cookie') {
      headers.push({ id: uid(), key: 'Cookie', value: tokens[++i] || '', enabled: true });
    } else if (tok === '-A' || tok === '--user-agent') {
      headers.push({ id: uid(), key: 'User-Agent', value: tokens[++i] || '', enabled: true });
    } else if (tok === '-e' || tok === '--referer') {
      headers.push({ id: uid(), key: 'Referer', value: tokens[++i] || '', enabled: true });
    } else if (
      tok === '-d' ||
      tok === '--data' ||
      tok === '--data-raw' ||
      tok === '--data-binary' ||
      tok === '--data-ascii'
    ) {
      dataParts.push(tokens[++i] || '');
    } else if (tok === '--data-urlencode') {
      isUrlEncoded = true;
      dataParts.push(tokens[++i] || '');
    } else if (tok === '-F' || tok === '--form' || tok === '--form-string') {
      const pair = tokens[++i] || '';
      const eqIdx = pair.indexOf('=');
      if (eqIdx > 0) {
        const val = pair.slice(eqIdx + 1).trim();
        const isFile = val.startsWith('@');
        formParts.push({
          id: uid(),
          key: pair.slice(0, eqIdx).trim(),
          value: isFile ? val.slice(1) : val,
          type: isFile ? 'file' : 'text',
          enabled: true,
        });
      }
    } else if (tok === '-u' || tok === '--user') {
      const creds = tokens[++i] || '';
      const sep = creds.indexOf(':');
      auth = {
        type: 'basic',
        username: sep >= 0 ? creds.slice(0, sep) : creds,
        password: sep >= 0 ? creds.slice(sep + 1) : '',
      };
    } else if (tok === '--url') {
      url = tokens[++i] || '';
    } else if (!tok.startsWith('-')) {
      if (!url || /^https?:\/\//i.test(tok)) {
        if (!url || !/^https?:\/\//i.test(url)) {
          url = tok;
        }
      }
    }
  }

  if (!url) {
    throw new Error('No URL found in cURL command');
  }

  const rawBody = dataParts.join('&');
  if (forceGet) {
    method = 'GET';
  } else if (!method) {
    method = rawBody || formParts.length ? 'POST' : 'GET';
  }

  let body: BodyConfig = { mode: 'none', raw: '', rawType: 'json' };
  if (formParts.length) {
    body = { mode: 'form-data', formData: formParts };
  } else if (rawBody) {
    if (isUrlEncoded) {
      const params = new URLSearchParams(rawBody);
      const rows: KeyValueItem[] = [];
      params.forEach((value, key) => {
        rows.push({ id: uid(), key, value, enabled: true });
      });
      body = { mode: 'urlencoded', urlencoded: rows };
    } else {
      let rawType: 'json' | 'xml' | 'html' | 'text' = 'text';
      try {
        JSON.parse(rawBody);
        rawType = 'json';
      } catch {
        if (rawBody.trim().startsWith('<')) rawType = 'xml';
      }
      body = { mode: 'raw', raw: rawBody, rawType };
    }
  }

  return { method, url, headers, auth, body };
}
