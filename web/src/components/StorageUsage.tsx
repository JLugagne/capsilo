import { useEffect, useState } from 'react';
import { api, MyUsage } from '../api';

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  const units = ['KiB', 'MiB', 'GiB', 'TiB'];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 ? 1 : 0)} ${units[i]}`;
}

/** Shows the signed-in user's storage use; refetches whenever refreshKey changes. */
export function StorageUsage({ refreshKey }: { refreshKey?: unknown }) {
  const [usage, setUsage] = useState<MyUsage | null>(null);
  useEffect(() => {
    let live = true;
    api
      .myUsage()
      .then((u) => {
        if (live) setUsage(u);
      })
      .catch(() => {
        if (live) setUsage(null);
      });
    return () => {
      live = false;
    };
  }, [refreshKey]);
  if (!usage) return null;
  const text =
    usage.quota_bytes > 0
      ? `Storage: ${formatBytes(usage.usage_bytes)} used of ${formatBytes(usage.quota_bytes)}`
      : `Storage: ${formatBytes(usage.usage_bytes)} used, unlimited`;
  const full = usage.quota_bytes > 0 && usage.usage_bytes >= usage.quota_bytes;
  return (
    <p
      className="dash-storage"
      style={full ? { color: 'var(--danger, #e5484d)' } : undefined}
      title={`Files and versions ${formatBytes(usage.files_bytes)} · DocumentDB ${formatBytes(usage.docdb_bytes)} · Visitor files ${formatBytes(usage.visitor_files_bytes ?? 0)}`}
      data-testid="storage-usage"
    >
      {text}
    </p>
  );
}
