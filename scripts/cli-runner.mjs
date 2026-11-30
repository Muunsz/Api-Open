#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';

function printUsage() {
  console.log('Usage: node scripts/cli-runner.mjs <collection.json> [--env env.json]');
}

const args = process.argv.slice(2);
if (!args.length || args.includes('--help') || args.includes('-h')) {
  printUsage();
  process.exit(0);
}

const collectionPath = path.resolve(args[0]);
const envFlagIdx = args.indexOf('--env');
const envPath = envFlagIdx >= 0 && args[envFlagIdx + 1] ? path.resolve(args[envFlagIdx + 1]) : null;

const col = JSON.parse(fs.readFileSync(collectionPath, 'utf8'));
const envVars = new Map();

if (envPath && fs.existsSync(envPath)) {
  const envJson = JSON.parse(fs.readFileSync(envPath, 'utf8'));
  const list = Array.isArray(envJson.values) ? envJson.values : Array.isArray(envJson.variables) ? envJson.variables : [];
  for (const v of list) {
    if (v?.key && v.enabled !== false) {
      envVars.set(String(v.key), String(v.value ?? ''));
    }
  }
}

function interpolate(str) {
  return String(str || '').replace(/\{\{([^}]+)\}\}/g, (_, k) => envVars.get(k.trim()) ?? '');
}

function flattenItems(items, list = []) {
  for (const item of items || []) {
    if (Array.isArray(item.item)) {
      flattenItems(item.item, list);
    } else if (item.request) {
      list.push(item);
    }
  }
  return list;
}

const requests = flattenItems(col.item || []);
let passed = 0;
let failed = 0;

for (const entry of requests) {
  const method = String(entry.request.method || 'GET').toUpperCase();
  const rawUrl = typeof entry.request.url === 'string' ? entry.request.url : entry.request.url?.raw || '';
  const url = interpolate(rawUrl);
  const headers = {};
  for (const h of entry.request.header || []) {
    if (h?.key && !h.disabled) headers[interpolate(h.key)] = interpolate(h.value);
  }
  const body = entry.request.body?.raw ? interpolate(entry.request.body.raw) : undefined;

  const start = Date.now();
  try {
    const res = await fetch(url, {
      method,
      headers,
      body: method === 'GET' || method === 'HEAD' ? undefined : body,
    });
    const ms = Date.now() - start;
    if (res.ok) {
      passed++;
      console.log(`PASS [${method}] ${url} -> ${res.status} (${ms}ms)`);
    } else {
      failed++;
      console.error(`FAIL [${method}] ${url} -> ${res.status} (${ms}ms)`);
    }
  } catch (err) {
    failed++;
    console.error(`ERROR [${method}] ${url} -> ${err instanceof Error ? err.message : String(err)}`);
  }
}

console.log(`\nSummary: ${passed} passed, ${failed} failed (total ${requests.length})`);
process.exit(failed > 0 ? 1 : 0);
