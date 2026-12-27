import dns from 'node:dns';

/** App host of the e2e stack (docker-compose.e2e.yml). IANA-reserved (RFC 2606). */
export const E2E_APP_HOST = 'app.example.com';
/** Artefact domain of the e2e stack: artefact <id> is served from <id>.u.example.net. */
export const E2E_ARTEFACT_DOMAIN = 'u.example.net';
export const E2E_GATEWAY_PORT = Number(process.env.E2E_GATEWAY_PORT || 8443);
/** The e2e stack is served over HTTPS (self-signed CA from scripts/gen-e2e-certs.sh), like production. */
export const E2E_SCHEME = process.env.E2E_SCHEME || 'https';

/** Dedicated origin of one artefact in the e2e stack. */
export function artefactOrigin(artefactId: string): string {
  return `${E2E_SCHEME}://${artefactId}.${E2E_ARTEFACT_DOMAIN}:${E2E_GATEWAY_PORT}`;
}

/** Shared static-library origin of the e2e stack (cdn.<artefact domain>): platform libraries only. */
export const E2E_CDN_ORIGIN = `${E2E_SCHEME}://cdn.${E2E_ARTEFACT_DOMAIN}:${E2E_GATEWAY_PORT}`;

function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** Matches any artefact origin of the e2e stack. */
export const ARTEFACT_ORIGIN_RE = new RegExp(
  // The hostname is spelled out with escaped dots so the regex cannot match a lookalike domain.
  `^${escapeRegExp(E2E_SCHEME)}://[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\\.u\\.example\\.net:${escapeRegExp(String(E2E_GATEWAY_PORT))}$`,
);

function isE2EName(hostname: string): boolean {
  const h = hostname.toLowerCase().replace(/\.$/, '');
  return h === E2E_APP_HOST || h === E2E_ARTEFACT_DOMAIN || h.endsWith(`.${E2E_ARTEFACT_DOMAIN}`);
}

let installed = false;

/**
 * Makes Node-side requests (Playwright APIRequestContext) resolve ONLY the e2e names to
 * 127.0.0.1, so tests never query public DNS for example.com / example.net. Every other name
 * keeps the system resolver.
 */
export function installLoopbackResolver(): void {
  if (installed) return;
  installed = true;
  const original = dns.lookup;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (dns as any).lookup = function patchedLookup(hostname: string, options: any, callback?: any) {
    const cb = typeof options === 'function' ? options : callback;
    const opts = typeof options === 'function' ? {} : typeof options === 'number' ? { family: options } : options || {};
    if (isE2EName(hostname)) {
      if (opts.all) {
        process.nextTick(cb, null, [{ address: '127.0.0.1', family: 4 }]);
      } else {
        process.nextTick(cb, null, '127.0.0.1', 4);
      }
      return;
    }
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return (original as any).call(dns, hostname, options, callback);
  };
  const originalPromise = dns.promises.lookup;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  (dns.promises as any).lookup = async function patchedPromiseLookup(hostname: string, options?: any) {
    if (isE2EName(hostname)) {
      const opts = typeof options === 'number' ? { family: options } : options || {};
      return opts.all ? [{ address: '127.0.0.1', family: 4 }] : { address: '127.0.0.1', family: 4 };
    }
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    return (originalPromise as any).call(dns.promises, hostname, options);
  };
}
