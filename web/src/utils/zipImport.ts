import { Unzip, UnzipInflate, UnzipPassThrough } from 'fflate';
import { FileItem } from '../api';

const MAX_ENTRIES = 500;
const MAX_ZIP_BYTES = 30 * 1024 * 1024;
const MAX_TOTAL_BYTES = 20 * 1024 * 1024;
const TEXT_EXT = /\.(html?|css|m?js|json|svg|txt|md|xml|csv|map|webmanifest|ts|tsx|jsx)$/i;

function isJunk(path: string): boolean {
  const base = path.split('/').pop() ?? '';
  return path.startsWith('__MACOSX/') || base === '.DS_Store' || base === 'Thumbs.db';
}

export function toBase64(bytes: Uint8Array): string {
  let bin = '';
  for (let i = 0; i < bytes.length; i += 0x8000) {
    bin += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  }
  return btoa(bin);
}

function concatChunks(chunks: Uint8Array[], total: number): Uint8Array {
  const out = new Uint8Array(total);
  let offset = 0;
  for (const c of chunks) {
    out.set(c, offset);
    offset += c.length;
  }
  return out;
}

/**
 * Expands a zip archive into artefact files, mirroring the server-side rules: junk entries
 * are skipped, a single shared top-level folder is stripped, and both the compressed input
 * and live decompressed byte stream are strictly bounded against zip bombs (never trusting
 * the forgeable header originalSize). The server re-validates every file.
 */
export async function filesFromZip(file: File): Promise<FileItem[]> {
  if (file.size > MAX_ZIP_BYTES) {
    throw new Error('The archive file is larger than 30 MB');
  }
  const data = new Uint8Array(await file.arrayBuffer());
  const entries: Record<string, Uint8Array> = {};
  let count = 0;
  let decompressed = 0;
  let streamErr: Error | null = null;

  const uz = new Unzip((entry) => {
    if (streamErr) return;
    if (entry.name.endsWith('/') || isJunk(entry.name)) return;
    count += 1;
    if (count > MAX_ENTRIES) {
      streamErr = new Error(`The archive has more than ${MAX_ENTRIES} files`);
      return;
    }
    const chunks: Uint8Array[] = [];
    let fileBytes = 0;
    entry.ondata = (err, chunk, final) => {
      if (streamErr) return;
      if (err) {
        streamErr = err instanceof Error ? err : new Error(String(err));
        return;
      }
      decompressed += chunk.length;
      if (decompressed > MAX_TOTAL_BYTES) {
        streamErr = new Error('The archive is larger than 20 MB once extracted');
        entry.terminate();
        return;
      }
      if (chunk.length > 0) {
        chunks.push(chunk);
        fileBytes += chunk.length;
      }
      if (final) {
        entries[entry.name] = concatChunks(chunks, fileBytes);
      }
    };
    entry.start();
  });
  uz.register(UnzipPassThrough);
  uz.register(UnzipInflate);

  // Feed in bounded slices so a zip bomb aborts promptly before full inflation.
  const SLICE = 64 * 1024;
  for (let i = 0; i < data.length; i += SLICE) {
    const end = Math.min(i + SLICE, data.length);
    uz.push(data.subarray(i, end), end === data.length);
    if (streamErr) throw streamErr;
  }
  if (data.length === 0) {
    uz.push(data, true);
  }
  if (streamErr) throw streamErr;

  const paths = Object.keys(entries);
  if (paths.length === 0) throw new Error('The archive contains no files');
  for (const p of paths) {
    if (p.startsWith('/') || p.includes('\\') || p.split('/').some((s) => s === '..' || s === '.' || s === '')) {
      throw new Error(`Unsafe path in archive: ${p}`);
    }
  }
  const root = paths[0].includes('/') ? `${paths[0].split('/')[0]}/` : '';
  const strip = root !== '' && paths.every((p) => p.startsWith(root));
  const out: FileItem[] = [];
  for (const p of paths) {
    const bytes = entries[p];
    const path = strip ? p.slice(root.length) : p;
    if (TEXT_EXT.test(path)) {
      out.push({ path, content: new TextDecoder().decode(bytes) });
    } else {
      out.push({ path, content_base64: toBase64(bytes) });
    }
  }
  return out;
}
