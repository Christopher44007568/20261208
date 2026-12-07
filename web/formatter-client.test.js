import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';

import { Mode, RemoteFormatter, FormatterError } from './formatter-client.js';

function stubServer(handler) {
  const server = http.createServer(handler);
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve(server));
  });
}

test('offline job retains edit source and raw input', async () => {
  const server = await stubServer((req, res) => {
    res.writeHead(503).end(JSON.stringify({ error: 'offline' }));
  });
  const base = `http://127.0.0.1:${server.address().port}`;
  const formatter = new RemoteFormatter(base);
  formatter.setMode(Mode.OFFLINE);
  const job = formatter.buildJob('US', '212 555', 7, 'paste');

  await assert.rejects(
    () => formatter.submit(job),
    (err) => err instanceof FormatterError && err.kind === 'offline' && err.job.source === 'paste',
  );
  assert.equal(job.status, 'failed-offline');
  assert.equal(job.rawText, '212 555');
  assert.equal(job.error.kind, 'offline');
  server.close();
});

test('canceled job keeps provenance and is listed as canceled', async () => {
  const server = await stubServer((req, res) => {
    req.on('close', () => {
      if (!res.writableEnded) res.destroy();
    });
    setTimeout(() => res.end('{}'), 1000);
  });
  const base = `http://127.0.0.1:${server.address().port}`;
  const formatter = new RemoteFormatter(base);
  formatter.setMode(Mode.ONLINE);
  const job = formatter.buildJob('CN', '13800138000', 11, 'backspace');

  const promise = formatter.submit(job).then(
    () => assert.fail('should reject'),
    (err) => err,
  );
  setTimeout(() => formatter.cancel(job.id), 20);
  const err = await promise;
  assert.equal(err.kind, 'aborted');
  assert.equal(job.status, 'canceled');
  assert.equal(job.source, 'backspace');
  assert.equal(formatter.canceledJobs().length, 1);
  server.close();
});

test('success round trip preserves explicit caret zero', async () => {
  const server = await stubServer((req, res) => {
    let body = '';
    req.on('data', (chunk) => { body += chunk; });
    req.on('end', () => {
      const parsed = JSON.parse(body);
      assert.equal(parsed.caret, 0);
      res.writeHead(200, { 'Content-Type': 'application/json' }).end(
        JSON.stringify({ formatted: '+1 212', caret: 2, unprocessed: [] }),
      );
    });
  });
  const base = `http://127.0.0.1:${server.address().port}`;
  const formatter = new RemoteFormatter(base);
  const job = formatter.buildJob('US', '212', 0, 'type');
  assert.equal(job.caret, 0);
  const result = await formatter.submit(job);
  assert.equal(result.caret, 2);
  assert.equal(job.status, 'succeeded');
  server.close();
});

test('absent caret is omitted from the request payload', async () => {
  const server = await stubServer((req, res) => {
    let body = '';
    req.on('data', (chunk) => { body += chunk; });
    req.on('end', () => {
      assert.equal('caret' in JSON.parse(body), false);
      res.writeHead(200).end(JSON.stringify({ formatted: '' }));
    });
  });
  const base = `http://127.0.0.1:${server.address().port}`;
  const formatter = new RemoteFormatter(base);
  const job = formatter.buildJob('US', '');
  assert.equal('caret' in job, false);
  await formatter.submit(job);
  server.close();
});
