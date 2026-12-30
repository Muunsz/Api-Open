import test from 'node:test';
import assert from 'node:assert/strict';
import { lintOpenApiAndCollection } from '../src/utils/apiGovernance.ts';
import { generateCollectionSdk } from '../src/utils/sdkGenerator.ts';

const sampleNode = {
  id: 'col-1',
  label: 'Users API',
  kind: 'collection' as const,
  children: [
    {
      id: 'req-1',
      label: 'Get Users',
      kind: 'request' as const,
      request: {
        id: 'req-1',
        collectionId: 'col-1',
        name: 'Get Users',
        method: 'GET',
        url: 'https://api.example.com/v1/users',
        headers: [],
        queryParams: [],
        pathParams: [],
        auth: { type: 'bearer' as const, bearer: { token: 'demo' } },
        body: { mode: 'none' as const },
        examples: [
          {
            id: 'ex-1',
            name: '200 OK',
            statusCode: 200,
            statusText: 'OK',
            headers: {},
            body: '[]',
          },
        ],
        order: 0,
      },
    },
  ],
};

test('lintOpenApiAndCollection scores valid collection and OpenAPI spec', () => {
  const spec = {
    openapi: '3.0.3',
    info: { title: 'Users API', version: '1.0.0', description: 'User endpoints' },
    paths: {
      '/v1/users': {
        get: {
          summary: 'List users',
          responses: { '200': { description: 'OK' } },
        },
      },
    },
  };
  const report = lintOpenApiAndCollection(spec, sampleNode as any);
  assert.ok(report.score >= 70, `Expected score >= 70, got ${report.score}`);
  assert.ok(['A', 'B'].includes(report.grade));
});

test('generateCollectionSdk generates TypeScript Fetch and Go clients', () => {
  const tsSdk = generateCollectionSdk(sampleNode as any, 'ts-fetch');
  assert.match(tsSdk.filename, /\.ts$/);
  assert.match(tsSdk.code, /class UsersApiClient/);
  assert.match(tsSdk.code, /\/v1\/users/);

  const goSdk = generateCollectionSdk(sampleNode as any, 'go');
  assert.match(goSdk.filename, /\.go$/);
  assert.match(goSdk.code, /type Client struct/);
  assert.match(goSdk.code, /func \(c \*Client\) GetUsers/);
});
