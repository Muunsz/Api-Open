<script setup lang="ts">
import InlinePageContainer from '../InlinePageContainer.vue';
import CodeEditor from '../CodeEditor.vue';
import { computed, nextTick, ref, watch } from 'vue';
import {
  Check,
  CopyDocument,
  Delete,
  Document,
  Download,
  Key,
  Lock,
  MagicStick,
  Operation,
  Refresh,
  Right,
  Warning,
} from '@element-plus/icons-vue';
import { ElMessage } from 'element-plus';
import { downloadBlobFile } from '../../services/exportService';
import { invokeMcpHttp } from '../../api/v2Features';
import { useSettingsStore } from '../../stores/settings';
import { useTabsStore } from '../../stores/tabs';
import { useWorkspaceStore } from '../../stores/workspace';
import { aiGenerateHttpRequest, type AiProviderMode } from '../../utils/aiAssistant';
import { generateCollectionSdk, type SdkTarget } from '../../utils/sdkGenerator';

const props = defineProps<{ visible: boolean }>();
const emit = defineEmits<{ (e: 'update:visible', val: boolean): void }>();

const activeTab = ref('jwt');

// ==========================================================================
// 1. JSON Web Token (JWT) Decoder & Encoder
// ==========================================================================
const SAMPLE_JWT =
  'eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiYWRtaW4iOnRydWUsImlhdCI6MTUxNjIzOTAyMn0.KMUFsIDTnFmyG3nMiGM6H9FNFUROf3wh7SmqJp-QV30';
const SAMPLE_SECRET = 'a-string-secret-at-least-256-bits-long';

const jwtInput = ref(SAMPLE_JWT);
const jwtSecret = ref(SAMPLE_SECRET);
const secretBase64Url = ref(false);
const autoFocusJwt = ref(true);
const headerViewMode = ref<'json' | 'claims'>('json');
const payloadViewMode = ref<'json' | 'claims'>('json');
const jwtTextareaRef = ref<{ focus?: () => void } | null>(null);

watch(
  () => [props.visible, activeTab.value],
  async ([vis, tab]) => {
    if (vis && tab === 'jwt' && autoFocusJwt.value) {
      await nextTick();
      jwtTextareaRef.value?.focus?.();
    }
  },
);

function decodeBase64UrlToBytes(b64u: string): Uint8Array {
  const b64 = b64u.replace(/-/g, '+').replace(/_/g, '/');
  const pad = b64.length % 4 === 0 ? '' : '='.repeat(4 - (b64.length % 4));
  const bin = atob(b64 + pad);
  const bytes = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes;
}

function encodeBytesToBase64Url(bytes: Uint8Array): string {
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

function encodeStringToBase64Url(str: string): string {
  return encodeBytesToBase64Url(new TextEncoder().encode(str));
}

function decodeBase64UrlJson(b64u: string): Record<string, unknown> {
  const bytes = decodeBase64UrlToBytes(b64u);
  const text = new TextDecoder().decode(bytes);
  return JSON.parse(text) as Record<string, unknown>;
}

const jwtParts = computed(() => {
  const raw = jwtInput.value.trim();
  if (!raw) return null;
  const parts = raw.split('.');
  if (parts.length !== 3) return null;
  return { headerB64: parts[0], payloadB64: parts[1], sigB64: parts[2] };
});

const decodedJwt = computed(() => {
  const p = jwtParts.value;
  if (!p) return null;
  try {
    const headerObj = decodeBase64UrlJson(p.headerB64);
    const payloadObj = decodeBase64UrlJson(p.payloadB64);
    const exp = typeof payloadObj.exp === 'number' ? new Date(payloadObj.exp * 1000) : null;
    return {
      alg: String(headerObj.alg || 'HS256').toUpperCase(),
      headerObj,
      payloadObj,
      headerJson: JSON.stringify(headerObj, null, 2),
      payloadJson: JSON.stringify(payloadObj, null, 2),
      expired: exp ? exp.getTime() < Date.now() : false,
      expText: exp ? exp.toLocaleString() : 'No exp claim',
    };
  } catch {
    return null;
  }
});

const CLAIM_DESCRIPTIONS: Record<string, string> = {
  alg: 'Signing Algorithm',
  typ: 'Token Type',
  kid: 'Key ID',
  iss: 'Issuer',
  sub: 'Subject',
  aud: 'Audience',
  exp: 'Expiration Time',
  nbf: 'Not Before',
  iat: 'Issued At',
  jti: 'JWT ID',
  name: 'Full Name',
  email: 'Email Address',
  role: 'Role',
  admin: 'Admin Flag',
};

function formatClaimRows(obj: Record<string, unknown>) {
  return Object.entries(obj).map(([key, val]) => {
    let note = CLAIM_DESCRIPTIONS[key] || 'Custom Claim';
    if ((key === 'iat' || key === 'exp' || key === 'nbf') && typeof val === 'number') {
      note = `${note} (${new Date(val * 1000).toLocaleString()})`;
    }
    return {
      key,
      value: typeof val === 'object' ? JSON.stringify(val) : String(val),
      note,
    };
  });
}

const headerClaims = computed(() =>
  decodedJwt.value ? formatClaimRows(decodedJwt.value.headerObj) : [],
);
const payloadClaims = computed(() =>
  decodedJwt.value ? formatClaimRows(decodedJwt.value.payloadObj) : [],
);

// Real WebCrypto HMAC Signature Verification (HS256 / HS384 / HS512)
const sigStatus = ref<'idle' | 'verified' | 'invalid' | 'unsupported'>('idle');

async function verifyJwtSignature() {
  const parts = jwtParts.value;
  const decoded = decodedJwt.value;
  const secret = jwtSecret.value;
  if (!parts || !decoded || !secret) {
    sigStatus.value = 'idle';
    return;
  }
  const hashMap: Record<string, string> = {
    HS256: 'SHA-256',
    HS384: 'SHA-384',
    HS512: 'SHA-512',
  };
  const hashAlg = hashMap[decoded.alg];
  if (!hashAlg) {
    sigStatus.value = 'unsupported';
    return;
  }
  try {
    const keyBytes = secretBase64Url.value
      ? decodeBase64UrlToBytes(secret.trim())
      : new TextEncoder().encode(secret);
    const cryptoKey = await crypto.subtle.importKey(
      'raw',
      keyBytes.buffer as ArrayBuffer,
      { name: 'HMAC', hash: { name: hashAlg } },
      false,
      ['verify'],
    );
    const sigBytes = decodeBase64UrlToBytes(parts.sigB64);
    const dataBytes = new TextEncoder().encode(`${parts.headerB64}.${parts.payloadB64}`);
    const ok = await crypto.subtle.verify(
      'HMAC',
      cryptoKey,
      sigBytes.buffer as ArrayBuffer,
      dataBytes.buffer as ArrayBuffer,
    );
    sigStatus.value = ok ? 'verified' : 'invalid';
  } catch {
    sigStatus.value = 'invalid';
  }
}

watch([jwtInput, jwtSecret, secretBase64Url], () => {
  void verifyJwtSignature();
}, { immediate: true });

function loadJwtSample() {
  jwtInput.value = SAMPLE_JWT;
  jwtSecret.value = SAMPLE_SECRET;
  secretBase64Url.value = false;
}

function sendDecodedToEncoder() {
  if (!decodedJwt.value) return;
  const alg = decodedJwt.value.alg;
  if (alg === 'HS256' || alg === 'HS384' || alg === 'HS512') {
    encodeAlg.value = alg;
  }
  encodeHeaderJson.value = decodedJwt.value.headerJson;
  encodePayloadJson.value = decodedJwt.value.payloadJson;
  encodeSecret.value = jwtSecret.value || SAMPLE_SECRET;
  encodeSecretBase64Url.value = secretBase64Url.value;
  activeTab.value = 'jwt-encode';
}

// --- JWT Encoder ---
const encodeAlg = ref<'HS256' | 'HS384' | 'HS512'>('HS256');
const encodeHeaderJson = ref('{\n  "alg": "HS256",\n  "typ": "JWT"\n}');
const encodePayloadJson = ref(
  '{\n  "sub": "1234567890",\n  "name": "John Doe",\n  "admin": true,\n  "iat": 1516239022\n}',
);
const encodeSecret = ref(SAMPLE_SECRET);
const encodeSecretBase64Url = ref(false);
const encodedToken = ref('');
const encodeError = ref('');

watch(encodeAlg, (alg) => {
  try {
    const parsed = JSON.parse(encodeHeaderJson.value) as Record<string, unknown>;
    if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
      parsed.alg = alg;
      encodeHeaderJson.value = JSON.stringify(parsed, null, 2);
    }
  } catch {
    // Keep user's invalid JSON untouched until fixed
  }
});

const encodeHeaderValid = computed(() => {
  try {
    const parsed = JSON.parse(encodeHeaderJson.value);
    return Boolean(parsed && typeof parsed === 'object' && !Array.isArray(parsed));
  } catch {
    return false;
  }
});

const encodePayloadValid = computed(() => {
  try {
    const parsed = JSON.parse(encodePayloadJson.value);
    return Boolean(parsed && typeof parsed === 'object' && !Array.isArray(parsed));
  } catch {
    return false;
  }
});

const encodedTokenParts = computed(() => {
  const parts = encodedToken.value.split('.');
  if (parts.length !== 3) return null;
  return { headerB64: parts[0], payloadB64: parts[1], sigB64: parts[2] };
});

async function generateEncodedJwt() {
  encodeError.value = '';
  let headerObj: Record<string, unknown>;
  let payloadObj: Record<string, unknown>;
  try {
    headerObj = JSON.parse(encodeHeaderJson.value) as Record<string, unknown>;
    if (!headerObj || typeof headerObj !== 'object' || Array.isArray(headerObj)) {
      throw new Error('Header must be a JSON object');
    }
  } catch (err) {
    encodedToken.value = '';
    encodeError.value = err instanceof Error ? `Header: ${err.message}` : 'Invalid Header JSON';
    return;
  }
  try {
    payloadObj = JSON.parse(encodePayloadJson.value) as Record<string, unknown>;
    if (!payloadObj || typeof payloadObj !== 'object' || Array.isArray(payloadObj)) {
      throw new Error('Payload must be a JSON object');
    }
  } catch (err) {
    encodedToken.value = '';
    encodeError.value = err instanceof Error ? `Payload: ${err.message}` : 'Invalid Payload JSON';
    return;
  }

  const alg = String(headerObj.alg || encodeAlg.value).toUpperCase();
  const hashMap: Record<string, string> = {
    HS256: 'SHA-256',
    HS384: 'SHA-384',
    HS512: 'SHA-512',
  };
  const hashAlg = hashMap[alg];
  if (!hashAlg) {
    encodedToken.value = '';
    encodeError.value = `Unsupported algorithm "${alg}". Use HS256, HS384, or HS512.`;
    return;
  }
  if (!encodeSecret.value) {
    encodedToken.value = '';
    encodeError.value = 'Enter a signing secret to generate signature.';
    return;
  }

  try {
    const signingInput = `${encodeStringToBase64Url(JSON.stringify(headerObj))}.${encodeStringToBase64Url(JSON.stringify(payloadObj))}`;
    const keyBytes = encodeSecretBase64Url.value
      ? decodeBase64UrlToBytes(encodeSecret.value.trim())
      : new TextEncoder().encode(encodeSecret.value);
    const cryptoKey = await crypto.subtle.importKey(
      'raw',
      keyBytes.buffer as ArrayBuffer,
      { name: 'HMAC', hash: { name: hashAlg } },
      false,
      ['sign'],
    );
    const sigBuf = await crypto.subtle.sign(
      'HMAC',
      cryptoKey,
      new TextEncoder().encode(signingInput).buffer as ArrayBuffer,
    );
    encodedToken.value = `${signingInput}.${encodeBytesToBase64Url(new Uint8Array(sigBuf))}`;
  } catch (err) {
    encodedToken.value = '';
    encodeError.value = err instanceof Error ? err.message : 'Failed to sign JWT';
  }
}

watch([encodeHeaderJson, encodePayloadJson, encodeSecret, encodeSecretBase64Url], () => {
  void generateEncodedJwt();
}, { immediate: true });

function addPayloadTimestampClaim(claim: 'iat' | 'exp', offsetSeconds = 0) {
  try {
    const parsed = JSON.parse(encodePayloadJson.value) as Record<string, unknown>;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return;
    parsed[claim] = Math.floor(Date.now() / 1000) + offsetSeconds;
    encodePayloadJson.value = JSON.stringify(parsed, null, 2);
  } catch {
    ElMessage.error('Fix Payload JSON first');
  }
}

function generateRandomEncodeSecret() {
  const bytes = new Uint8Array(32);
  crypto.getRandomValues(bytes);
  encodeSecret.value = encodeBytesToBase64Url(bytes);
  encodeSecretBase64Url.value = true;
}

function resetJwtEncoder() {
  encodeAlg.value = 'HS256';
  encodeHeaderJson.value = '{\n  "alg": "HS256",\n  "typ": "JWT"\n}';
  encodePayloadJson.value =
    '{\n  "sub": "1234567890",\n  "name": "John Doe",\n  "admin": true,\n  "iat": 1516239022\n}';
  encodeSecret.value = SAMPLE_SECRET;
  encodeSecretBase64Url.value = false;
}

function sendEncodedToDecoder() {
  if (!encodedToken.value) return;
  jwtInput.value = encodedToken.value;
  jwtSecret.value = encodeSecret.value;
  secretBase64Url.value = encodeSecretBase64Url.value;
  activeTab.value = 'jwt';
}

// ==========================================================================
// 2. JSON Formatter & Validator
// ==========================================================================
const SAMPLE_JSON =
  '{"service":"Api-Open","version":2,"features":["JSON Formatter","JWT Decoder","JWT Encoder"],"active":true}';
const formatterInput = ref(SAMPLE_JSON);
const formatterIndent = ref<number | 'tab'>(2);

const formatterValidation = computed(() => {
  const raw = formatterInput.value.trim();
  if (!raw) return { valid: false, message: 'Empty input', lines: 0, bytes: 0 };
  try {
    JSON.parse(raw);
    return {
      valid: true,
      message: 'Valid JSON',
      lines: formatterInput.value.split(/\r?\n/).length,
      bytes: new Blob([formatterInput.value]).size,
    };
  } catch (err) {
    return {
      valid: false,
      message: err instanceof Error ? err.message : 'Invalid JSON',
      lines: formatterInput.value.split(/\r?\n/).length,
      bytes: new Blob([formatterInput.value]).size,
    };
  }
});

function formatJsonAction() {
  try {
    const parsed = JSON.parse(formatterInput.value);
    const space = formatterIndent.value === 'tab' ? '\t' : formatterIndent.value;
    formatterInput.value = JSON.stringify(parsed, null, space);
    ElMessage.success('JSON formatted');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Invalid JSON');
  }
}

function minifyJsonAction() {
  try {
    const parsed = JSON.parse(formatterInput.value);
    formatterInput.value = JSON.stringify(parsed);
    ElMessage.success('JSON minified');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Invalid JSON');
  }
}

function sortJsonKeysDeep(val: unknown): unknown {
  if (Array.isArray(val)) return val.map(sortJsonKeysDeep);
  if (val && typeof val === 'object') {
    return Object.keys(val as Record<string, unknown>)
      .sort()
      .reduce<Record<string, unknown>>((acc, k) => {
        acc[k] = sortJsonKeysDeep((val as Record<string, unknown>)[k]);
        return acc;
      }, {});
  }
  return val;
}

function sortKeysJsonAction() {
  try {
    const parsed = JSON.parse(formatterInput.value);
    const space = formatterIndent.value === 'tab' ? '\t' : formatterIndent.value;
    formatterInput.value = JSON.stringify(sortJsonKeysDeep(parsed), null, space);
    ElMessage.success('JSON keys sorted A–Z');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Invalid JSON');
  }
}

function unescapeJsonAction() {
  try {
    const first = JSON.parse(formatterInput.value);
    if (typeof first === 'string') {
      const inner = JSON.parse(first);
      const space = formatterIndent.value === 'tab' ? '\t' : formatterIndent.value;
      formatterInput.value = JSON.stringify(inner, null, space);
      ElMessage.success('Unescaped & formatted JSON string');
      return;
    }
    ElMessage.info('Input is already a JSON object/array');
  } catch (err) {
    ElMessage.error(err instanceof Error ? err.message : 'Cannot unescape JSON');
  }
}

function sendJsonToCodegen() {
  jsonInput.value = formatterInput.value;
  activeTab.value = 'codegen';
}

// ==========================================================================
// 3. JSON -> TypeScript / Zod
// ==========================================================================
const jsonInput = ref('{\n  "id": 1,\n  "name": "Api-Open",\n  "active": true,\n  "tags": ["api", "dev"]\n}');
const codegenTarget = ref<'ts' | 'zod'>('ts');
const codegenRootName = ref('RootResponse');

const codegenInputValid = computed(() => {
  try {
    JSON.parse(jsonInput.value);
    return true;
  } catch {
    return false;
  }
});

function formatCodegenInput() {
  try {
    jsonInput.value = JSON.stringify(JSON.parse(jsonInput.value), null, 2);
  } catch {
    ElMessage.error('Invalid JSON');
  }
}

function inferTsType(val: unknown): string {
  if (val === null) return 'null';
  if (Array.isArray(val)) return val.length ? `${inferTsType(val[0])}[]` : 'unknown[]';
  if (typeof val === 'object') {
    const entries = Object.entries(val as Record<string, unknown>);
    if (!entries.length) return 'Record<string, unknown>';
    return `{ ${entries.map(([k, v]) => `${k}: ${inferTsType(v)}`).join('; ')} }`;
  }
  return typeof val;
}

function inferZodType(val: unknown): string {
  if (val === null) return 'z.null()';
  if (Array.isArray(val)) return `z.array(${val.length ? inferZodType(val[0]) : 'z.unknown()'})`;
  if (typeof val === 'string') return 'z.string()';
  if (typeof val === 'number') return 'z.number()';
  if (typeof val === 'boolean') return 'z.boolean()';
  if (typeof val === 'object') {
    const entries = Object.entries(val as Record<string, unknown>);
    if (!entries.length) return 'z.record(z.unknown())';
    return `z.object({ ${entries.map(([k, v]) => `${k}: ${inferZodType(v)}`).join(', ')} })`;
  }
  return 'z.unknown()';
}

const generatedCode = computed(() => {
  try {
    const parsed = JSON.parse(jsonInput.value) as unknown;
    const obj = Array.isArray(parsed)
      ? (parsed[0] as Record<string, unknown>)
      : (parsed as Record<string, unknown>);
    if (!obj || typeof obj !== 'object') return '// Provide a JSON object';
    const rootName = (codegenRootName.value || 'RootResponse').replace(/[^a-zA-Z0-9_$]/g, '') || 'RootResponse';
    if (codegenTarget.value === 'ts') {
      const lines = Object.entries(obj).map(([k, v]) => `  ${k}: ${inferTsType(v)};`);
      return `export interface ${rootName} {\n${lines.join('\n')}\n}`;
    }
    const lines = Object.entries(obj).map(([k, v]) => `  ${k}: ${inferZodType(v)},`);
    return `import { z } from 'zod';\n\nexport const ${rootName}Schema = z.object({\n${lines.join('\n')}\n});\n\nexport type ${rootName} = z.infer<typeof ${rootName}Schema>;`;
  } catch {
    return '// Invalid JSON';
  }
});

// ==========================================================================
// 4. UUID / Hash / URL / Base64
// ==========================================================================
const uuidCount = ref<1 | 5 | 10>(1);
const generatedUuids = ref<string[]>([crypto.randomUUID()]);
function regenerateUuids() {
  generatedUuids.value = Array.from({ length: uuidCount.value }, () => crypto.randomUUID());
}
watch(uuidCount, regenerateUuids);

const hashInput = ref('hello-api-open');
const sha1Output = ref('');
const sha256Output = ref('');
const sha512Output = ref('');

async function digestHex(algo: 'SHA-1' | 'SHA-256' | 'SHA-512', input: string): Promise<string> {
  const buf = new TextEncoder().encode(input);
  const digest = await crypto.subtle.digest(algo, buf);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

async function computeAllHashes() {
  const val = hashInput.value;
  const [s1, s256, s512] = await Promise.all([
    digestHex('SHA-1', val),
    digestHex('SHA-256', val),
    digestHex('SHA-512', val),
  ]);
  sha1Output.value = s1;
  sha256Output.value = s256;
  sha512Output.value = s512;
}
void computeAllHashes();

const urlMode = ref<'encode' | 'decode'>('encode');
const urlText = ref('https://api.example.com/search?q=hello world&lang=id');
const urlOutput = computed(() => {
  try {
    return urlMode.value === 'encode'
      ? encodeURIComponent(urlText.value)
      : decodeURIComponent(urlText.value);
  } catch {
    return 'Invalid URL-encoded string';
  }
});

const base64Mode = ref<'encode' | 'decode'>('encode');
const base64UrlSafe = ref(false);
const base64Text = ref('{"app":"Api-Open","status":"ok"}');
const base64Output = computed(() => {
  try {
    if (base64Mode.value === 'encode') {
      const bytes = new TextEncoder().encode(base64Text.value);
      let bin = '';
      for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
      const std = btoa(bin);
      return base64UrlSafe.value ? std.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '') : std;
    }
    const bytes = decodeBase64UrlToBytes(base64Text.value.trim());
    return new TextDecoder().decode(bytes);
  } catch {
    return 'Invalid Base64 input';
  }
});

async function copyText(val: string) {
  await navigator.clipboard.writeText(val);
  ElMessage.success('Copied to clipboard');
}

// ==========================================================================
// 5. SDK Client Generator
// ==========================================================================
const ws = useWorkspaceStore();
const sdkCollectionId = ref('');
const sdkTarget = ref<SdkTarget>('ts-fetch');

watch(
  () => props.visible,
  (vis) => {
    if (vis && !sdkCollectionId.value && ws.collectionTree.length) {
      sdkCollectionId.value = ws.collectionTree[0].id;
    }
  },
  { immediate: true },
);

const generatedSdk = computed(() => {
  const node = ws.collectionTree.find((c) => c.id === sdkCollectionId.value);
  if (!node) {
    return { filename: 'api_client.ts', code: '// Select a Collection to generate its SDK client' };
  }
  return generateCollectionSdk(node, sdkTarget.value);
});

function downloadSdkFile() {
  downloadBlobFile(generatedSdk.value.code, generatedSdk.value.filename, 'text/plain');
}

// ==========================================================================
// 6. MCP Client (HTTP/SSE & Desktop Rust stdio)
// ==========================================================================
const mcpTransport = ref<'http' | 'stdio'>('http');
const mcpUrl = ref('http://localhost:3100/mcp');
const mcpStdioCmd = ref('npx');
const mcpStdioArgs = ref('-y @modelcontextprotocol/server-everything');
const mcpMethod = ref('tools/list');
const mcpParamsJson = ref('{}');
const mcpBusy = ref(false);
const mcpOutput = ref('');

async function runMcpCall() {
  mcpBusy.value = true;
  mcpOutput.value = '';
  try {
    let parsedParams: unknown = {};
    if (mcpParamsJson.value.trim()) {
      parsedParams = JSON.parse(mcpParamsJson.value);
    }
    if (mcpTransport.value === 'stdio') {
      const invokeTauri = (
        window as unknown as {
          __TAURI_INTERNALS__?: {
            invoke?: (cmd: string, args: Record<string, unknown>) => Promise<unknown>;
          };
        }
      ).__TAURI_INTERNALS__?.invoke;
      if (!invokeTauri) {
        ElMessage.warning('stdio MCP transport requires the Desktop Rust (Tauri) app. Use HTTP/SSE in Web.');
        return;
      }
      const res = await invokeTauri('mcp_stdio_call', {
        command: mcpStdioCmd.value.trim(),
        args: mcpStdioArgs.value.trim().split(/\s+/).filter(Boolean),
        method: mcpMethod.value.trim(),
        params: parsedParams,
      });
      mcpOutput.value = JSON.stringify(res, null, 2);
      ElMessage.success('MCP stdio call completed');
      return;
    }

    const res = await invokeMcpHttp({
      url: mcpUrl.value.trim(),
      method: mcpMethod.value.trim(),
      params: parsedParams,
    });
    try {
      mcpOutput.value = JSON.stringify(JSON.parse(res.body), null, 2);
    } catch {
      mcpOutput.value = res.body;
    }
    ElMessage.success(`MCP HTTP ${res.statusCode} (${res.durationMs}ms)`);
  } catch (err) {
    mcpOutput.value = err instanceof Error ? err.message : 'MCP call failed';
    ElMessage.error(mcpOutput.value);
  } finally {
    mcpBusy.value = false;
  }
}

// ==========================================================================
// 7. AI Assistant (BYOK — Bring Your Own Key)
// ==========================================================================
const settingsStore = useSettingsStore();
const tabsStore = useTabsStore();
const aiPrompt = ref('POST https://api.example.com/v1/users with name and email JSON body');
const aiGenerating = ref(false);
const aiPreviewJson = ref('');

async function handleAiBuildRequest() {
  if (!aiPrompt.value.trim()) return;
  aiGenerating.value = true;
  try {
    const spec = await aiGenerateHttpRequest(aiPrompt.value.trim(), {
      provider: (settingsStore.aiConfig.provider || 'local') as AiProviderMode,
      apiKey: settingsStore.aiConfig.apiKey,
      model: settingsStore.aiConfig.model,
      ollamaUrl: settingsStore.aiConfig.ollamaUrl,
    });
    aiPreviewJson.value = JSON.stringify(spec, null, 2);
    tabsStore.addTab({
      name: spec.name,
      method: spec.method,
      url: spec.url,
      headers: Object.entries(spec.headers || {}).map(([k, v]) => ({
        id: Math.random().toString(36).slice(2, 10),
        key: k,
        value: v,
        enabled: true,
      })),
      body: spec.body ? { mode: 'raw', raw: spec.body, rawType: 'json' } : { mode: 'none' },
    });
    emit('update:visible', false);
    ElMessage.success(`Opened AI-generated request: ${spec.method} ${spec.name}`);
  } finally {
    aiGenerating.value = false;
  }
}
</script>

<template>
  <InlinePageContainer
    :visible="visible"
    title="Developer Toolbox"
    subtitle="JWT Decoder & Encoder, JSON Formatter, TypeScript/Zod Codegen, and Crypto/Encoding Utilities"
    @update:visible="emit('update:visible', $event)"
  >
    <div class="toolbox-root">
      <el-tabs v-model="activeTab" class="toolbox-tabs">
      <!-- TAB 1: JWT Decoder -->
      <el-tab-pane name="jwt">
        <template #label>
          <span class="tab-label"><el-icon><Key /></el-icon> JWT Decoder</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">Encoded Token</span>
                <el-tag v-if="decodedJwt" size="small" type="success" effect="light">
                  <el-icon style="margin-right: 3px"><Check /></el-icon> Valid JWT
                </el-tag>
                <el-tag v-else-if="jwtInput.trim()" size="small" type="danger" effect="light">
                  <el-icon style="margin-right: 3px"><Warning /></el-icon> Invalid JWT
                </el-tag>
                <el-tag v-if="sigStatus === 'verified'" size="small" type="success">
                  Signature Verified
                </el-tag>
                <el-tag v-else-if="sigStatus === 'invalid'" size="small" type="danger">
                  Invalid Signature
                </el-tag>
                <el-tag v-else-if="sigStatus === 'unsupported'" size="small" type="warning">
                  {{ decodedJwt?.alg }} (HMAC verify only)
                </el-tag>
              </div>
              <div class="tool-head-actions">
                <el-checkbox v-model="autoFocusJwt" size="small">
                  Auto-focus
                </el-checkbox>
                <el-button size="small" plain @click="loadJwtSample">
                  Sample
                </el-button>
                <el-button
                  v-if="decodedJwt"
                  size="small"
                  plain
                  :icon="Right"
                  @click="sendDecodedToEncoder"
                >
                  Edit in Encoder
                </el-button>
                <el-button
                  size="small"
                  :icon="CopyDocument"
                  :disabled="!jwtInput"
                  @click="copyText(jwtInput)"
                >
                  Copy
                </el-button>
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!jwtInput"
                  @click="jwtInput = ''"
                >
                  Clear
                </el-button>
              </div>
            </div>

            <el-input
              ref="jwtTextareaRef"
              v-model="jwtInput"
              type="textarea"
              :rows="3"
              class="code-area"
              placeholder="Paste JSON Web Token (eyJ...) here"
            />

            <div v-if="jwtParts" class="jwt-colored-preview">
              <span class="jwt-part-header">{{ jwtParts.headerB64 }}</span>.<span class="jwt-part-payload">{{ jwtParts.payloadB64 }}</span>.<span class="jwt-part-sig">{{ jwtParts.sigB64 }}</span>
            </div>
            <div v-if="jwtParts" class="jwt-legend">
              <span class="jwt-legend-item"><i class="dot dot-header" /> Header</span>
              <span class="jwt-legend-item"><i class="dot dot-payload" /> Payload</span>
              <span class="jwt-legend-item"><i class="dot dot-sig" /> Signature</span>
            </div>
          </div>

          <div v-if="decodedJwt" class="tool-two-col tool-grow">
            <!-- Decoded Header -->
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <span class="tool-section-title jwt-part-header">Decoded Header</span>
                <div class="tool-head-actions">
                  <el-radio-group v-model="headerViewMode" size="small">
                    <el-radio-button value="json">JSON</el-radio-button>
                    <el-radio-button value="claims">Claims Breakdown</el-radio-button>
                  </el-radio-group>
                  <el-button
                    size="small"
                    :icon="CopyDocument"
                    @click="copyText(decodedJwt.headerJson)"
                  >
                    Copy
                  </el-button>
                </div>
              </div>
              <pre v-if="headerViewMode === 'json'" class="tool-code-pre">{{ decodedJwt.headerJson }}</pre>
              <el-table v-else :data="headerClaims" size="small" border>
                <el-table-column prop="key" label="Claim" width="90" />
                <el-table-column prop="value" label="Value" width="110" />
                <el-table-column prop="note" label="Meaning" />
              </el-table>
            </div>

            <!-- Decoded Payload -->
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <div class="tool-head-left">
                  <span class="tool-section-title jwt-part-payload">Decoded Payload</span>
                  <el-tag
                    v-if="decodedJwt.expText !== 'No exp claim'"
                    size="small"
                    :type="decodedJwt.expired ? 'danger' : 'success'"
                    effect="plain"
                  >
                    {{ decodedJwt.expired ? 'Expired' : 'Active' }}
                  </el-tag>
                </div>
                <div class="tool-head-actions">
                  <el-radio-group v-model="payloadViewMode" size="small">
                    <el-radio-button value="json">JSON</el-radio-button>
                    <el-radio-button value="claims">Claims Breakdown</el-radio-button>
                  </el-radio-group>
                  <el-button
                    size="small"
                    :icon="CopyDocument"
                    @click="copyText(decodedJwt.payloadJson)"
                  >
                    Copy
                  </el-button>
                </div>
              </div>
              <pre v-if="payloadViewMode === 'json'" class="tool-code-pre">{{ decodedJwt.payloadJson }}</pre>
              <el-table v-else :data="payloadClaims" size="small" border>
                <el-table-column prop="key" label="Claim" width="90" />
                <el-table-column prop="value" label="Value" width="120" />
                <el-table-column prop="note" label="Meaning" />
              </el-table>
            </div>
          </div>

          <!-- JWT Signature Verification -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title jwt-part-sig">JWT Signature Verification</span>
                <span class="tool-muted-label">(Optional · {{ decodedJwt?.alg || 'HS256' }})</span>
                <el-tag v-if="jwtSecret && sigStatus === 'verified'" size="small" type="success">
                  Valid secret
                </el-tag>
                <el-tag v-else-if="jwtSecret && sigStatus === 'invalid'" size="small" type="danger">
                  Invalid secret
                </el-tag>
              </div>
              <div class="tool-head-actions">
                <el-checkbox v-model="secretBase64Url" size="small">
                  Base64URL Encoded
                </el-checkbox>
                <el-button
                  size="small"
                  :icon="CopyDocument"
                  :disabled="!jwtSecret"
                  @click="copyText(jwtSecret)"
                >
                  Copy
                </el-button>
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!jwtSecret"
                  @click="jwtSecret = ''"
                >
                  Clear
                </el-button>
              </div>
            </div>
            <el-input
              v-model="jwtSecret"
              size="small"
              class="code-area"
              placeholder="Enter secret key used to sign the JWT (e.g. a-string-secret-at-least-256-bits-long)"
            />
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 2: JWT Encoder -->
      <el-tab-pane name="jwt-encode">
        <template #label>
          <span class="tab-label"><el-icon><Lock /></el-icon> JWT Encoder</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-two-col tool-grow">
            <!-- Encoder Header -->
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <div class="tool-head-left">
                  <span class="tool-section-title jwt-part-header">Header</span>
                  <el-tag size="small" :type="encodeHeaderValid ? 'success' : 'danger'" effect="light">
                    {{ encodeHeaderValid ? 'Valid JSON' : 'Invalid JSON' }}
                  </el-tag>
                </div>
                <div class="tool-head-actions">
                  <el-select v-model="encodeAlg" size="small" style="width: 96px">
                    <el-option label="HS256" value="HS256" />
                    <el-option label="HS384" value="HS384" />
                    <el-option label="HS512" value="HS512" />
                  </el-select>
                  <el-button size="small" :icon="CopyDocument" @click="copyText(encodeHeaderJson)">
                    Copy
                  </el-button>
                </div>
              </div>
              <div class="tool-editor-grow">
                <CodeEditor
                  v-model="encodeHeaderJson"
                  language="json"
                  :rows="7"
                  placeholder='{"alg": "HS256", "typ": "JWT"}'
                />
              </div>
            </div>

            <!-- Encoder Payload -->
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <div class="tool-head-left">
                  <span class="tool-section-title jwt-part-payload">Payload</span>
                  <el-tag size="small" :type="encodePayloadValid ? 'success' : 'danger'" effect="light">
                    {{ encodePayloadValid ? 'Valid JSON' : 'Invalid JSON' }}
                  </el-tag>
                </div>
                <div class="tool-head-actions">
                  <el-button size="small" plain @click="addPayloadTimestampClaim('iat', 0)">
                    + iat
                  </el-button>
                  <el-button size="small" plain @click="addPayloadTimestampClaim('exp', 3600)">
                    + exp (1h)
                  </el-button>
                  <el-button size="small" plain @click="addPayloadTimestampClaim('exp', 86400)">
                    + exp (24h)
                  </el-button>
                  <el-button size="small" :icon="CopyDocument" @click="copyText(encodePayloadJson)">
                    Copy
                  </el-button>
                </div>
              </div>
              <div class="tool-editor-grow">
                <CodeEditor
                  v-model="encodePayloadJson"
                  language="json"
                  :rows="7"
                  placeholder='{"sub": "1234567890", "name": "John Doe"}'
                />
              </div>
            </div>
          </div>

          <!-- Encoder Secret -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title jwt-part-sig">Sign Secret</span>
                <span class="tool-muted-label">({{ encodeAlg }})</span>
              </div>
              <div class="tool-head-actions">
                <el-checkbox v-model="encodeSecretBase64Url" size="small">
                  Base64URL Encoded
                </el-checkbox>
                <el-button size="small" plain :icon="Refresh" @click="generateRandomEncodeSecret">
                  Random 256-bit
                </el-button>
                <el-button size="small" plain @click="resetJwtEncoder">
                  Reset
                </el-button>
                <el-button
                  size="small"
                  :icon="CopyDocument"
                  :disabled="!encodeSecret"
                  @click="copyText(encodeSecret)"
                >
                  Copy
                </el-button>
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!encodeSecret"
                  @click="encodeSecret = ''"
                >
                  Clear
                </el-button>
              </div>
            </div>
            <el-input
              v-model="encodeSecret"
              size="small"
              class="code-area"
              placeholder="Enter secret key used to sign JWT"
            />
          </div>

          <!-- Generated Encoded Token Output -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">Encoded JWT Output</span>
                <el-tag v-if="encodedToken" size="small" type="success" effect="light">
                  <el-icon style="margin-right: 3px"><Check /></el-icon> Signed ({{ encodeAlg }})
                </el-tag>
                <el-tag v-else-if="encodeError" size="small" type="danger" effect="light">
                  <el-icon style="margin-right: 3px"><Warning /></el-icon> {{ encodeError }}
                </el-tag>
              </div>
              <div class="tool-head-actions">
                <el-button
                  size="small"
                  plain
                  :icon="Right"
                  :disabled="!encodedToken"
                  @click="sendEncodedToDecoder"
                >
                  Verify in Decoder
                </el-button>
                <el-button
                  size="small"
                  type="primary"
                  :icon="CopyDocument"
                  :disabled="!encodedToken"
                  @click="copyText(encodedToken)"
                >
                  Copy Token
                </el-button>
              </div>
            </div>

            <div v-if="encodedTokenParts" class="jwt-colored-preview">
              <span class="jwt-part-header">{{ encodedTokenParts.headerB64 }}</span>.<span class="jwt-part-payload">{{ encodedTokenParts.payloadB64 }}</span>.<span class="jwt-part-sig">{{ encodedTokenParts.sigB64 }}</span>
            </div>
            <el-input
              v-else
              :model-value="encodedToken"
              readonly
              type="textarea"
              :rows="2"
              class="code-area"
              placeholder="Generated JWT will appear here..."
            />
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 3: JSON Formatter -->
      <el-tab-pane name="jsonfmt">
        <template #label>
          <span class="tab-label"><el-icon><Document /></el-icon> JSON Formatter</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-card tool-fill">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <el-select v-model="formatterIndent" size="small" style="width: 108px">
                  <el-option label="2 Spaces" :value="2" />
                  <el-option label="4 Spaces" :value="4" />
                  <el-option label="Tab" value="tab" />
                </el-select>
                <el-button size="small" type="primary" :icon="MagicStick" @click="formatJsonAction">
                  Format
                </el-button>
                <el-button size="small" @click="minifyJsonAction">
                  Minify
                </el-button>
                <el-button size="small" @click="sortKeysJsonAction">
                  Sort Keys A–Z
                </el-button>
                <el-button size="small" @click="unescapeJsonAction">
                  Unescape
                </el-button>
              </div>
              <div class="tool-head-actions">
                <el-tag
                  size="small"
                  :type="formatterValidation.valid ? 'success' : 'danger'"
                  effect="light"
                >
                  {{
                    formatterValidation.valid
                      ? `Valid JSON · ${formatterValidation.lines} lines · ${formatterValidation.bytes} B`
                      : formatterValidation.message
                  }}
                </el-tag>
                <el-button size="small" plain @click="formatterInput = SAMPLE_JSON">
                  Sample
                </el-button>
                <el-button
                  size="small"
                  plain
                  :icon="Right"
                  :disabled="!formatterValidation.valid"
                  @click="sendJsonToCodegen"
                >
                  To TS / Zod
                </el-button>
                <el-button
                  size="small"
                  :icon="CopyDocument"
                  :disabled="!formatterInput"
                  @click="copyText(formatterInput)"
                >
                  Copy
                </el-button>
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!formatterInput"
                  @click="formatterInput = ''"
                >
                  Clear
                </el-button>
              </div>
            </div>
            <div class="tool-editor-grow">
              <CodeEditor
                v-model="formatterInput"
                language="json"
                :rows="16"
                placeholder="Paste raw or minified JSON here..."
              />
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 4: JSON -> TS / Zod -->
      <el-tab-pane name="codegen">
        <template #label>
          <span class="tab-label"><el-icon><MagicStick /></el-icon> JSON → TS / Zod</span>
        </template>
        <div class="tool-two-col tool-fill">
          <div class="tool-card tool-fill">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">Input JSON</span>
                <el-tag size="small" :type="codegenInputValid ? 'success' : 'danger'" effect="light">
                  {{ codegenInputValid ? 'Valid JSON' : 'Invalid JSON' }}
                </el-tag>
              </div>
              <div class="tool-head-actions">
                <el-button size="small" plain @click="formatCodegenInput">
                  Format
                </el-button>
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!jsonInput"
                  @click="jsonInput = ''"
                >
                  Clear
                </el-button>
              </div>
            </div>
            <div class="tool-editor-grow">
              <CodeEditor v-model="jsonInput" language="json" :rows="15" />
            </div>
          </div>

          <div class="tool-card tool-fill">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <el-radio-group v-model="codegenTarget" size="small">
                  <el-radio-button value="ts">TypeScript</el-radio-button>
                  <el-radio-button value="zod">Zod Schema</el-radio-button>
                </el-radio-group>
                <el-input
                  v-model="codegenRootName"
                  size="small"
                  style="width: 130px"
                  placeholder="RootResponse"
                />
              </div>
              <div class="tool-head-actions">
                <el-button
                  size="small"
                  type="primary"
                  :icon="CopyDocument"
                  @click="copyText(generatedCode)"
                >
                  Copy Code
                </el-button>
              </div>
            </div>
            <div class="tool-editor-grow">
              <CodeEditor :model-value="generatedCode" language="javascript" :rows="15" readonly />
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 5: SDK Client Generator -->
      <el-tab-pane name="sdk">
        <template #label>
          <span class="tab-label"><el-icon><Document /></el-icon> SDK Generator</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-card tool-fill">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <el-select
                  v-model="sdkCollectionId"
                  size="small"
                  placeholder="Select Collection"
                  style="width: 210px"
                >
                  <el-option
                    v-for="col in ws.collectionTree"
                    :key="col.id"
                    :label="col.label"
                    :value="col.id"
                  />
                </el-select>
                <el-radio-group v-model="sdkTarget" size="small">
                  <el-radio-button value="ts-fetch">TypeScript Fetch</el-radio-button>
                  <el-radio-button value="ts-axios">TypeScript Axios</el-radio-button>
                  <el-radio-button value="go">Go Client</el-radio-button>
                  <el-radio-button value="python">Python Requests</el-radio-button>
                </el-radio-group>
              </div>
              <div class="tool-head-actions">
                <el-tag size="small" type="info" effect="plain">
                  {{ generatedSdk.filename }}
                </el-tag>
                <el-button
                  size="small"
                  plain
                  :icon="Download"
                  @click="downloadSdkFile"
                >
                  Download
                </el-button>
                <el-button
                  size="small"
                  type="primary"
                  :icon="CopyDocument"
                  @click="copyText(generatedSdk.code)"
                >
                  Copy SDK
                </el-button>
              </div>
            </div>
            <div class="tool-editor-grow">
              <CodeEditor
                :model-value="generatedSdk.code"
                language="javascript"
                :rows="16"
                readonly
              />
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 6: MCP Client -->
      <el-tab-pane name="mcp">
        <template #label>
          <span class="tab-label"><el-icon><Operation /></el-icon> MCP Client</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <el-radio-group v-model="mcpTransport" size="small">
                  <el-radio-button value="http">HTTP / SSE</el-radio-button>
                  <el-radio-button value="stdio">stdio (Desktop Rust)</el-radio-button>
                </el-radio-group>
                <el-select v-model="mcpMethod" size="small" allow-create filterable style="width: 170px">
                  <el-option label="tools/list" value="tools/list" />
                  <el-option label="tools/call" value="tools/call" />
                  <el-option label="resources/list" value="resources/list" />
                  <el-option label="resources/read" value="resources/read" />
                  <el-option label="prompts/list" value="prompts/list" />
                </el-select>
              </div>
              <div class="tool-head-actions">
                <el-button size="small" type="primary" :loading="mcpBusy" @click="runMcpCall">
                  Send MCP Request
                </el-button>
              </div>
            </div>
            <el-input
              v-if="mcpTransport === 'http'"
              v-model="mcpUrl"
              size="small"
              placeholder="https://your-mcp-server.example.com/mcp"
            />
            <div v-else style="display: grid; grid-template-columns: 140px 1fr; gap: 8px">
              <el-input v-model="mcpStdioCmd" size="small" placeholder="npx / uvx / python" />
              <el-input v-model="mcpStdioArgs" size="small" placeholder="-y @modelcontextprotocol/server-..." />
            </div>
          </div>

          <div class="tool-two-col tool-grow">
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <span class="tool-section-title">JSON-RPC Params</span>
              </div>
              <div class="tool-editor-grow">
                <CodeEditor v-model="mcpParamsJson" language="json" :rows="10" />
              </div>
            </div>
            <div class="tool-card tool-card-stretch">
              <div class="tool-card-head">
                <span class="tool-section-title">MCP Response</span>
                <el-button size="small" :icon="CopyDocument" :disabled="!mcpOutput" @click="copyText(mcpOutput)">
                  Copy
                </el-button>
              </div>
              <div class="tool-editor-grow">
                <CodeEditor :model-value="mcpOutput" language="json" :rows="10" readonly />
              </div>
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 7: AI Assistant (BYOK) -->
      <el-tab-pane name="ai">
        <template #label>
          <span class="tab-label"><el-icon><MagicStick /></el-icon> AI Assistant</span>
        </template>
        <div class="toolbox-stack tool-fill">
          <div class="tool-card">
            <div class="tool-card-head">
              <span class="tool-section-title">AI Provider (BYOK — Bring Your Own Key)</span>
              <el-tag size="small" type="info" effect="plain">
                Stored locally in your browser
              </el-tag>
            </div>
            <div class="tool-two-col">
              <el-select v-model="settingsStore.aiConfig.provider" size="small" style="width: 100%">
                <el-option label="Local Heuristic (No API Key)" value="local" />
                <el-option label="Google Gemini" value="gemini" />
                <el-option label="OpenAI (GPT-4o-mini)" value="openai" />
                <el-option label="Groq" value="groq" />
                <el-option label="OpenRouter" value="openrouter" />
                <el-option label="Ollama (Local)" value="ollama" />
              </el-select>
              <el-input
                v-if="settingsStore.aiConfig.provider !== 'local' && settingsStore.aiConfig.provider !== 'ollama'"
                v-model="settingsStore.aiConfig.apiKey"
                size="small"
                show-password
                placeholder="Paste your Gemini / OpenAI / Groq API key..."
              />
              <el-input
                v-else-if="settingsStore.aiConfig.provider === 'ollama'"
                v-model="settingsStore.aiConfig.ollamaUrl"
                size="small"
                placeholder="http://localhost:11434"
              />
            </div>
          </div>

          <div class="tool-card tool-fill">
            <div class="tool-card-head">
              <span class="tool-section-title">Describe API Request in Natural Language</span>
              <el-button
                size="small"
                type="primary"
                :loading="aiGenerating"
                @click="handleAiBuildRequest"
              >
                Generate &amp; Open in Tab
              </el-button>
            </div>
            <el-input
              v-model="aiPrompt"
              type="textarea"
              :rows="4"
              placeholder="e.g. POST https://api.stripe.com/v1/customers with email and name"
            />
            <div v-if="aiPreviewJson" class="tool-editor-grow">
              <CodeEditor :model-value="aiPreviewJson" language="json" :rows="8" readonly />
            </div>
          </div>
        </div>
      </el-tab-pane>

      <!-- TAB 8: UUID / Hash / URL / Base64 -->
      <el-tab-pane name="utils">
        <template #label>
          <span class="tab-label"><el-icon><Operation /></el-icon> UUID / Hash / Encode</span>
        </template>
        <div class="tool-two-col tool-utils-grid">
          <!-- UUID v4 Generator -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">UUID v4 Generator</span>
                <span class="tool-muted-label">(Crypto Random)</span>
              </div>
              <div class="tool-head-actions">
                <el-radio-group v-model="uuidCount" size="small">
                  <el-radio-button :value="1">1</el-radio-button>
                  <el-radio-button :value="5">5</el-radio-button>
                  <el-radio-button :value="10">10</el-radio-button>
                </el-radio-group>
                <el-button size="small" :icon="Refresh" @click="regenerateUuids">
                  Generate
                </el-button>
                <el-button
                  size="small"
                  type="primary"
                  :icon="CopyDocument"
                  @click="copyText(generatedUuids.join('\n'))"
                >
                  Copy
                </el-button>
              </div>
            </div>
            <div class="uuid-list">
              <div v-for="(u, idx) in generatedUuids" :key="idx" class="uuid-row">
                <code class="uuid-code">{{ u }}</code>
                <el-button
                  size="small"
                  text
                  :icon="CopyDocument"
                  @click="copyText(u)"
                />
              </div>
            </div>
          </div>

          <!-- Hash Generator -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">Cryptographic Hash</span>
                <span class="tool-muted-label">(SHA-1 / 256 / 512)</span>
              </div>
              <div class="tool-head-actions">
                <el-button
                  size="small"
                  :icon="Delete"
                  :disabled="!hashInput"
                  @click="hashInput = ''; computeAllHashes()"
                >
                  Clear
                </el-button>
              </div>
            </div>
            <el-input
              v-model="hashInput"
              size="small"
              class="code-area"
              placeholder="Enter text to hash..."
              @input="computeAllHashes"
            />
            <div class="hash-outputs">
              <div class="hash-row">
                <span class="hash-label">SHA-256</span>
                <el-input :model-value="sha256Output" size="small" readonly class="code-area" />
                <el-button size="small" :icon="CopyDocument" @click="copyText(sha256Output)" />
              </div>
              <div class="hash-row">
                <span class="hash-label">SHA-512</span>
                <el-input :model-value="sha512Output" size="small" readonly class="code-area" />
                <el-button size="small" :icon="CopyDocument" @click="copyText(sha512Output)" />
              </div>
              <div class="hash-row">
                <span class="hash-label">SHA-1</span>
                <el-input :model-value="sha1Output" size="small" readonly class="code-area" />
                <el-button size="small" :icon="CopyDocument" @click="copyText(sha1Output)" />
              </div>
            </div>
          </div>

          <!-- URL Encode / Decode -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">URL Encode / Decode</span>
              </div>
              <div class="tool-head-actions">
                <el-radio-group v-model="urlMode" size="small">
                  <el-radio-button value="encode">Encode</el-radio-button>
                  <el-radio-button value="decode">Decode</el-radio-button>
                </el-radio-group>
                <el-button size="small" :icon="CopyDocument" @click="copyText(urlOutput)">
                  Copy
                </el-button>
              </div>
            </div>
            <div class="io-pair-stack">
              <el-input
                v-model="urlText"
                type="textarea"
                :rows="4"
                class="code-area io-textarea"
                placeholder="Enter URL or query string..."
              />
              <el-input
                :model-value="urlOutput"
                type="textarea"
                :rows="4"
                readonly
                class="code-area io-textarea"
              />
            </div>
          </div>

          <!-- Base64 Encode / Decode -->
          <div class="tool-card">
            <div class="tool-card-head">
              <div class="tool-head-left">
                <span class="tool-section-title">Base64 Encode / Decode</span>
              </div>
              <div class="tool-head-actions">
                <el-checkbox v-model="base64UrlSafe" size="small" :disabled="base64Mode === 'decode'">
                  URL-safe
                </el-checkbox>
                <el-radio-group v-model="base64Mode" size="small">
                  <el-radio-button value="encode">Encode</el-radio-button>
                  <el-radio-button value="decode">Decode</el-radio-button>
                </el-radio-group>
                <el-button size="small" :icon="CopyDocument" @click="copyText(base64Output)">
                  Copy
                </el-button>
              </div>
            </div>
            <div class="io-pair-stack">
              <el-input
                v-model="base64Text"
                type="textarea"
                :rows="4"
                class="code-area io-textarea"
                placeholder="Enter text or Base64 string..."
              />
              <el-input
                :model-value="base64Output"
                type="textarea"
                :rows="4"
                readonly
                class="code-area io-textarea"
              />
            </div>
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>
    </div>
  </InlinePageContainer>
</template>

<style scoped>
.toolbox-tabs {
  height: 100%;
  display: flex;
  flex-direction: column;
}
.toolbox-tabs :deep(.el-tabs__content) {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.toolbox-tabs :deep(.el-tab-pane) {
  height: 100%;
}
.tab-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 500;
}
.toolbox-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.toolbox-root {
  container-type: inline-size;
  height: 100%;
  width: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.toolbox-tabs {
  flex: 1;
  min-height: 0;
  width: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
}
.toolbox-tabs :deep(.el-tabs__content) {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
}
.toolbox-tabs :deep(.el-tab-pane) {
  min-height: 100%;
  height: auto;
}
.tab-label {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 500;
}
.toolbox-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.tool-fill {
  min-height: 100%;
  height: 100%;
}
.tool-grow {
  flex: 1;
  min-height: 220px;
}
.tool-card-stretch {
  height: 100%;
  min-height: 200px;
}
.tool-editor-grow {
  flex: 1;
  min-height: 200px;
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.tool-editor-grow :deep(.ao-code-editor) {
  flex: 1;
  height: 100%;
  min-height: 200px;
}
.tool-card {
  padding: 12px 14px;
  border-radius: 8px;
  border: 1px solid var(--ao-border);
  background: var(--ao-surface-2);
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}
.tool-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.tool-head-left,
.tool-head-actions {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  min-width: 0;
}
.tool-section-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--ao-text);
}
.tool-muted-label {
  font-size: 11.5px;
  color: var(--ao-text-muted);
}
.tool-two-col {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  min-width: 0;
}
.tool-utils-grid {
  min-height: 100%;
  grid-auto-rows: minmax(220px, 1fr);
}
@container (max-width: 740px) {
  .tool-two-col {
    grid-template-columns: minmax(0, 1fr);
  }
  .tool-utils-grid {
    grid-auto-rows: auto;
    min-height: auto;
  }
}
.tool-code-pre {
  margin: 0;
  flex: 1;
  min-height: 140px;
  padding: 10px 12px;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-code-bg);
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12px;
  line-height: 1.5;
  overflow: auto;
  color: var(--ao-text);
  word-break: break-word;
}
.jwt-colored-preview {
  padding: 10px 12px;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-code-bg);
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12px;
  line-height: 1.55;
  word-break: break-all;
}
.jwt-legend {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
  font-size: 11.5px;
  color: var(--ao-text-muted);
}
.jwt-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  display: inline-block;
}
.dot-header {
  background: #fb7185;
}
.dot-payload {
  background: #c084fc;
}
.dot-sig {
  background: #38bdf8;
}
.jwt-part-header {
  color: #fb7185;
}
.jwt-part-payload {
  color: #c084fc;
}
.jwt-part-sig {
  color: #38bdf8;
}
.uuid-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
}
.uuid-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 6px;
  border: 1px solid var(--ao-border);
  background: var(--ao-code-bg);
  min-width: 0;
}
.uuid-code {
  font-family: Consolas, Monaco, 'Courier New', monospace;
  font-size: 12px;
  color: var(--ao-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hash-outputs {
  display: flex;
  flex-direction: column;
  gap: 8px;
  flex: 1;
  justify-content: center;
}
.hash-row {
  display: grid;
  grid-template-columns: 58px minmax(0, 1fr) auto;
  align-items: center;
  gap: 8px;
}
.hash-label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ao-text-muted);
}
.io-pair-stack {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 0;
}
.io-textarea {
  flex: 1;
  display: flex;
  flex-direction: column;
}
.io-textarea :deep(.el-textarea__inner) {
  height: 100%;
  min-height: 76px !important;
  resize: none;
}
</style>
