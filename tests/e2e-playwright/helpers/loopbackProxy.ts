import http from 'node:http';
import net from 'node:net';
import { E2E_APP_HOST, E2E_ARTEFACT_DOMAIN, E2E_GATEWAY_PORT } from './domains';

const DEFAULT_PROXY_PORT = 18443;

function resolveProxyPort(): number {
  const raw = process.env.E2E_LOOPBACK_PROXY_PORT;
  if (!raw) return DEFAULT_PROXY_PORT;
  const parsed = Number(raw);
  if (!Number.isInteger(parsed) || parsed < 1 || parsed > 65535) {
    throw new Error(`Invalid E2E_LOOPBACK_PROXY_PORT: ${raw}`);
  }
  return parsed;
}

export const E2E_LOOPBACK_PROXY_PORT = resolveProxyPort();
export const E2E_LOOPBACK_PROXY_URL = `http://127.0.0.1:${E2E_LOOPBACK_PROXY_PORT}`;

const SUBDOMAIN_RE = /^[a-z0-9-]+(?:\.[a-z0-9-]+)*$/;

/**
 * Allows ONLY HTTPS CONNECT tunnels to app.example.com and *.u.example.net
 * on the local e2e gateway port (default 8443). Every other host or port is refused.
 */
function isAllowedTarget(hostname: string, port: number): boolean {
  if (port !== E2E_GATEWAY_PORT) return false;
  const h = hostname.toLowerCase().replace(/\.$/, '');
  if (h === E2E_APP_HOST || h === E2E_ARTEFACT_DOMAIN) return true;
  if (h.endsWith(`.${E2E_ARTEFACT_DOMAIN}`)) {
    const sub = h.slice(0, -(E2E_ARTEFACT_DOMAIN.length + 1));
    return SUBDOMAIN_RE.test(sub);
  }
  return false;
}

function parseConnectAuthority(authority: string): { host: string; port: number } | null {
  const idx = authority.lastIndexOf(':');
  if (idx <= 0 || idx === authority.length - 1) return null;
  const host = authority.slice(0, idx);
  if (host.includes('[') || host.includes(']')) return null;
  const portStr = authority.slice(idx + 1);
  if (!/^\d+$/.test(portStr)) return null;
  const port = Number(portStr);
  if (!Number.isInteger(port) || port < 1 || port > 65535) return null;
  return { host, port };
}

/**
 * Starts a local loopback-only HTTP CONNECT proxy bound to 127.0.0.1 so Firefox and
 * WebKit can resolve app.example.com and *.u.example.net (including wildcard artefact
 * origins) to the local e2e gateway without editing /etc/hosts or querying public DNS.
 */
export async function startLoopbackProxy(port: number = E2E_LOOPBACK_PROXY_PORT): Promise<() => Promise<void>> {
  const sockets = new Set<net.Socket>();
  const server = http.createServer((_req, res) => {
    res.writeHead(405, { 'Content-Type': 'text/plain', Connection: 'close' });
    res.end('only CONNECT is supported by the e2e loopback proxy\n');
  });

  server.on('connection', (socket) => {
    sockets.add(socket);
    socket.on('close', () => sockets.delete(socket));
  });

  server.on('connect', (req, clientSocket, head) => {
    const target = req.url ? parseConnectAuthority(req.url) : null;
    if (!target || !isAllowedTarget(target.host, target.port)) {
      clientSocket.write('HTTP/1.1 403 Forbidden\r\nContent-Type: text/plain\r\nConnection: close\r\n\r\nblocked by e2e loopback proxy\r\n');
      clientSocket.destroy();
      return;
    }

    const upstream = net.connect({ host: '127.0.0.1', port: E2E_GATEWAY_PORT });
    sockets.add(upstream);
    upstream.on('close', () => sockets.delete(upstream));

    const destroyBoth = () => {
      clientSocket.destroy();
      upstream.destroy();
    };

    upstream.once('connect', () => {
      if (clientSocket.destroyed) {
        upstream.destroy();
        return;
      }
      clientSocket.write('HTTP/1.1 200 Connection Established\r\n\r\n');
      if (head && head.length > 0) {
        upstream.write(head);
      }
      upstream.pipe(clientSocket);
      clientSocket.pipe(upstream);
    });

    upstream.once('error', () => {
      if (!clientSocket.destroyed) {
        clientSocket.write('HTTP/1.1 502 Bad Gateway\r\nContent-Type: text/plain\r\nConnection: close\r\n\r\ne2e gateway unreachable\r\n');
      }
      destroyBoth();
    });

    clientSocket.once('error', destroyBoth);
  });

  await new Promise<void>((resolve, reject) => {
    server.once('error', reject);
    server.listen(port, '127.0.0.1', () => {
      server.removeListener('error', reject);
      resolve();
    });
  });

  return async () => {
    for (const socket of sockets) {
      socket.destroy();
    }
    sockets.clear();
    await new Promise<void>((resolve, reject) => {
      server.close((err) => (err ? reject(err) : resolve()));
    });
  };
}

export default async function globalSetup(): Promise<() => Promise<void>> {
  return startLoopbackProxy(E2E_LOOPBACK_PROXY_PORT);
}
