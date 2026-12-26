import React from 'react';
import { Bot, FolderGit2, GitBranch, GitCommitHorizontal, Globe, HardDrive, MessageSquareText, Package, Sparkles, Upload } from 'lucide-react';
import '../styles/pages.css';
import { Origin } from '../api';

const SOURCE_LABEL: Record<string, string> = { web: 'Web', mcp: 'MCP', upload: 'Upload', example: 'Example', 'template-upgrade': 'Template update' };

function sourceIcon(source: string) {
  switch (source) {
    case 'mcp':
      return <Bot size={11} />;
    case 'upload':
      return <Upload size={11} />;
    case 'example':
      return <Sparkles size={11} />;
    case 'template-upgrade':
      return <Package size={11} />;
    default:
      return <Globe size={11} />;
  }
}

/** Short commit hash for display (the full value stays in the title). */
export function shortCommit(commit: string): string {
  return /^[0-9a-f]{12,64}$/i.test(commit) ? commit.slice(0, 10) : commit;
}

/** An https URL to link to, or null: any other scheme is shown as text only. */
export function httpsLink(raw: string | undefined): string | null {
  if (!raw) return null;
  try {
    const u = new URL(raw);
    return u.protocol === 'https:' && !u.username && !u.password ? u.href : null;
  } catch {
    return null;
  }
}

export function SourceBadge({ source }: { source?: string }) {
  if (!source) return null;
  const label = SOURCE_LABEL[source] ?? source;
  return (
    <span className={`origin-badge origin-${SOURCE_LABEL[source] ? source : 'other'}`} data-testid="origin-source" title={`Created through ${label}`}>
      {sourceIcon(source)} {label}
    </span>
  );
}

function Row({ icon, label, children }: { icon: React.ReactNode; label: string; children: React.ReactNode }) {
  return (
    <div className="origin-row">
      <dt>
        {icon} {label}
      </dt>
      <dd>{children}</dd>
    </div>
  );
}

/**
 * Where an artefact (or version) came from. Every field but source is declared by the
 * client that published it: untrusted text rendered as React text, repositories linked
 * only when they are https URLs.
 */
export function ProvenancePanel({ origin, title = 'Provenance' }: { origin: Origin; title?: string }) {
  const repoLink = httpsLink(origin.repository);
  return (
    <section className="panel col origin-panel" style={{ gap: 10 }} data-testid="provenance-panel">
      <div className="row between">
        <h3 style={{ margin: 0 }}>{title}</h3>
        <SourceBadge source={origin.source} />
      </div>
      <dl className="origin-list">
        {origin.project && (
          <Row icon={<Package size={12} />} label="Project">
            <span className="origin-chip">{origin.project}</span>
          </Row>
        )}
        {origin.repository && (
          <Row icon={<FolderGit2 size={12} />} label="Repository">
            {repoLink ? (
              <a href={repoLink} target="_blank" rel="noopener noreferrer" className="mono">
                {origin.repository}
              </a>
            ) : (
              <span className="mono">{origin.repository}</span>
            )}
          </Row>
        )}
        {origin.branch && (
          <Row icon={<GitBranch size={12} />} label="Branch">
            <span className="mono">{origin.branch}</span>
          </Row>
        )}
        {origin.commit && (
          <Row icon={<GitCommitHorizontal size={12} />} label="Commit">
            <span className="mono" title={origin.commit}>
              {shortCommit(origin.commit)}
            </span>
          </Row>
        )}
        {origin.request && (
          <Row icon={<MessageSquareText size={12} />} label="Request">
            <span className="origin-request">{origin.request}</span>
          </Row>
        )}
        {origin.local_path && (
          <Row icon={<HardDrive size={12} />} label="Local path">
            <span className="mono">{origin.local_path}</span>
          </Row>
        )}
      </dl>
      {!origin.project && !origin.repository && !origin.branch && !origin.commit && !origin.request && !origin.local_path && (
        <p className="subtle" style={{ margin: 0, fontSize: 12 }}>No details were declared by the publisher.</p>
      )}
    </section>
  );
}

/** One-line provenance of a version (history entries). */
export function VersionOrigin({ origin }: { origin?: Origin }) {
  if (!origin || (!origin.source && !origin.commit && !origin.request && !origin.branch)) return null;
  return (
    <div className="origin-inline" data-testid="version-origin">
      <SourceBadge source={origin.source} />
      {origin.branch && (
        <span className="mono" title="Branch">
          <GitBranch size={11} /> {origin.branch}
        </span>
      )}
      {origin.commit && (
        <span className="mono" title={origin.commit}>
          <GitCommitHorizontal size={11} /> {shortCommit(origin.commit)}
        </span>
      )}
      {origin.request && (
        <span className="origin-inline-request" title={origin.request}>
          <MessageSquareText size={11} /> {origin.request}
        </span>
      )}
    </div>
  );
}
