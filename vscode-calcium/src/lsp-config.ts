// Defense in depth: even though package.json marks these settings
// "scope": "machine" (so VS Code itself should refuse to apply a
// workspace-level override from an untrusted repo), don't read the
// workspace config at all when the workspace isn't trusted. Falls back to
// the hardcoded, PATH-resolved default and no log file.
export function resolveLspConfig(
  isTrusted: boolean,
  get: (section: string, defaultValue: string) => string,
): { lspPath: string; logFile: string } {
  if (!isTrusted) {
    return { lspPath: 'calcium-lsp', logFile: '' };
  }
  return {
    lspPath: get('lsp.path', 'calcium-lsp'),
    logFile: get('lsp.logFile', ''),
  };
}
