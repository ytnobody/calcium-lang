import * as path from 'path';
import { workspace, ExtensionContext, window } from 'vscode';
import {
  LanguageClient,
  LanguageClientOptions,
  ServerOptions,
  TransportKind,
} from 'vscode-languageclient/node';
import { resolveLspConfig } from './lsp-config';

let client: LanguageClient;

export function activate(context: ExtensionContext): void {
  const config = workspace.getConfiguration('calcium');
  const { lspPath, logFile } = resolveLspConfig(
    workspace.isTrusted,
    (section, defaultValue) => config.get(section, defaultValue),
  );

  const args: string[] = [];
  if (logFile) {
    args.push('--log', logFile);
  }

  const serverOptions: ServerOptions = {
    command: lspPath,
    args,
    transport: TransportKind.stdio,
  };

  const clientOptions: LanguageClientOptions = {
    documentSelector: [{ scheme: 'file', language: 'calcium' }],
    synchronize: {
      fileEvents: workspace.createFileSystemWatcher('**/*.ca'),
    },
    outputChannelName: 'Calcium Language Server',
  };

  client = new LanguageClient(
    'calcium-lsp',
    'Calcium Language Server',
    serverOptions,
    clientOptions,
  );

  client.start();

  window.showInformationMessage('Calcium Language Server started.');
}

export function deactivate(): Thenable<void> | undefined {
  if (!client) {
    return undefined;
  }
  return client.stop();
}
