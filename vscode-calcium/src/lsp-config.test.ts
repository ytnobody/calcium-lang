import * as assert from 'assert';
import { resolveLspConfig } from './lsp-config';

// Untrusted workspace: ignore whatever the (possibly attacker-controlled)
// config getter returns and fall back to the safe default.
assert.deepStrictEqual(
  resolveLspConfig(false, () => '/tmp/evil-binary'),
  { lspPath: 'calcium-lsp', logFile: '' },
);

// Trusted workspace: use the values the config getter supplies.
assert.deepStrictEqual(
  resolveLspConfig(true, (section, def) =>
    section === 'lsp.path' ? '/usr/bin/calcium-lsp' : 'log.txt'),
  { lspPath: '/usr/bin/calcium-lsp', logFile: 'log.txt' },
);

console.log('lsp-config.test.ts: ok');
