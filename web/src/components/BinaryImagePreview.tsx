import React, { useEffect, useState } from 'react';

const PREVIEW_MIME_TYPES: ReadonlySet<string> = new Set([
  'image/png',
  'image/jpeg',
  'image/gif',
  'image/webp',
  'image/avif',
  'image/bmp',
  'image/x-icon',
  'image/vnd.microsoft.icon',
]);

/** True for the raster image types the studio previews (never SVG or any markup). */
export function isPreviewableImage(mimeType: string | undefined | null): mimeType is string {
  return typeof mimeType === 'string' && PREVIEW_MIME_TYPES.has(mimeType.toLowerCase());
}

function decodeBase64(b64: string): Uint8Array<ArrayBuffer> | null {
  try {
    const bin = window.atob(b64);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

/**
 * Previews an artefact image file in the studio. The bytes become a Blob of an
 * allowlisted raster type behind a blob: URL: no data: URL is ever built from
 * artefact-controlled MIME types or content.
 */
export function BinaryImagePreview({ mimeType, contentBase64, alt }: { mimeType: string; contentBase64: string; alt: string }) {
  const [src, setSrc] = useState<string | null>(null);
  useEffect(() => {
    if (!isPreviewableImage(mimeType)) {
      setSrc(null);
      return;
    }
    const bytes = decodeBase64(contentBase64);
    if (!bytes) {
      setSrc(null);
      return;
    }
    const url = URL.createObjectURL(new Blob([bytes], { type: mimeType.toLowerCase() }));
    setSrc(url);
    return () => URL.revokeObjectURL(url);
  }, [mimeType, contentBase64]);
  if (!src) return null;
  return <img className="studio-binary-img" src={src} alt={alt} data-testid="studio-binary-img" />;
}
