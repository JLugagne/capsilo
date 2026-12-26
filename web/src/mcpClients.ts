export type McpSnippet = {
  label: string;
  text: string;
};

export type McpClient = {
  key: string;
  name: string;
  note?: string;
  snippets: McpSnippet[];
};

export const PAT_ENV = 'CAPSILO_PAT';
const SERVER = 'capsilo';

const json = (v: unknown) => JSON.stringify(v, null, 2);

// Formats checked against each harness documentation (December 2026).
export function mcpClients(url: string, token: string | null): McpClient[] {
  const pat = token || '<YOUR_PAT>';
  const exportPat: McpSnippet = {
    label: 'Shell profile (~/.bashrc, ~/.zshrc)',
    text: `export ${PAT_ENV}="${pat}"`,
  };

  return [
    {
      key: 'claude-code',
      name: 'Claude Code',
      snippets: [
        {
          label: 'CLI command',
          text: `claude mcp add --transport http ${SERVER} ${url} --header "Authorization: Bearer ${pat}"`,
        },
      ],
    },
    {
      key: 'codex',
      name: 'Codex',
      note: `Codex reads the token from the ${PAT_ENV} environment variable.`,
      snippets: [
        exportPat,
        {
          label: '~/.codex/config.toml',
          text: `[mcp_servers.${SERVER}]\nurl = "${url}"\nbearer_token_env_var = "${PAT_ENV}"`,
        },
      ],
    },
    {
      key: 'opencode',
      name: 'OpenCode',
      note: `OpenCode expands {env:${PAT_ENV}} when it loads the configuration.`,
      snippets: [
        exportPat,
        {
          label: '~/.config/opencode/opencode.json (or opencode.json in the project)',
          text: json({
            $schema: 'https://opencode.ai/config.json',
            mcp: {
              servers: {
                [SERVER]: {
                  type: 'remote',
                  url,
                  oauth: false,
                  headers: { Authorization: `Bearer {env:${PAT_ENV}}` },
                },
              },
            },
          }),
        },
      ],
    },
    {
      key: 'antigravity',
      name: 'Antigravity',
      snippets: [
        {
          label: 'CLI command (agy)',
          text: `agy mcp add --type http -H "Authorization: Bearer ${pat}" ${SERVER} ${url}`,
        },
        {
          label: '~/.gemini/config/mcp_config.json',
          text: json({
            mcpServers: {
              [SERVER]: {
                serverUrl: url,
                headers: { Authorization: `Bearer ${pat}` },
              },
            },
          }),
        },
      ],
    },
    {
      key: 'cursor',
      name: 'Cursor',
      snippets: [
        {
          label: '~/.cursor/mcp.json',
          text: json({
            mcpServers: {
              [SERVER]: {
                url,
                headers: { Authorization: `Bearer ${pat}` },
              },
            },
          }),
        },
      ],
    },
    {
      key: 'vscode',
      name: 'VS Code / Copilot',
      note: `Copilot expands \${${PAT_ENV}} from the environment of the machine that connects.`,
      snippets: [
        exportPat,
        {
          label: '~/.copilot/mcp-config.json',
          text: json({
            mcpServers: {
              [SERVER]: {
                type: 'http',
                url,
                headers: { Authorization: `Bearer \${${PAT_ENV}}` },
                tools: ['*'],
              },
            },
          }),
        },
      ],
    },
    {
      key: 'claude-desktop',
      name: 'Claude Desktop / claude.ai',
      note: 'No PAT needed: add a custom connector in Settings > Connectors with this URL, then sign in through OAuth.',
      snippets: [{ label: 'Connector URL', text: url }],
    },
  ];
}
