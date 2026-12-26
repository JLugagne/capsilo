import React, { useEffect, useState } from 'react';
import { ArrowLeft, Link2Off, LogIn, Sparkles } from 'lucide-react';
import { api, User } from '../api';
import { isArtefactId } from '../utils/slug';

type SlugState =
  | { status: 'loading' }
  | { status: 'ok'; id: string }
  | { status: 'missing' }
  | { status: 'error'; message: string };

/**
 * Resolves `/a/<slug>` to the artefact id, then hands it to children, which render the
 * regular viewer for that id (the artefact still runs on its own `<uuid>` origin). An
 * unknown slug and one the caller cannot open look the same. The resolved id is used
 * only when it is a canonical UUID.
 */
export function SlugRoute({
  slug,
  currentUser,
  onRequestLogin,
  onNavigateDashboard,
  children,
}: {
  slug: string;
  currentUser: User | null;
  onRequestLogin: () => void;
  onNavigateDashboard: () => void;
  children: (artefactId: string) => React.ReactNode;
}) {
  const [state, setState] = useState<SlugState>({ status: 'loading' });
  const userId = currentUser?.id ?? '';

  useEffect(() => {
    let cancelled = false;
    setState({ status: 'loading' });
    api
      .resolveSlug(slug)
      .then((res) => {
        if (cancelled) return;
        setState(isArtefactId(res?.id) ? { status: 'ok', id: res.id } : { status: 'missing' });
      })
      .catch((e: Error & { status?: number }) => {
        if (cancelled) return;
        if (e.status === 404) setState({ status: 'missing' });
        else if (e.status === 429) setState({ status: 'error', message: 'Too many requests: retry in a minute.' });
        else setState({ status: 'error', message: 'This link could not be opened.' });
      });
    return () => {
      cancelled = true;
    };
  }, [slug, userId]);

  if (state.status === 'ok') return <>{children(state.id)}</>;

  if (state.status === 'loading') {
    return (
      <div className="login-shell">
        <div className="dash-loading"><Sparkles size={16} className="dash-empty-icon" /> Opening link…</div>
      </div>
    );
  }

  return (
    <div className="login-shell" data-testid="slug-unavailable">
      <div className="login-card col" style={{ maxWidth: 420, width: '100%', padding: 28, gap: 16, textAlign: 'center' }}>
        <div className="row" style={{ justifyContent: 'center', gap: 8 }}>
          <Link2Off size={20} color="var(--accent)" />
          <h2 style={{ margin: 0, fontSize: 18 }}>Link unavailable</h2>
        </div>
        <p className="subtle" style={{ margin: 0 }}>
          {state.status === 'error' ? state.message : 'This link does not exist, or you cannot open it.'}
        </p>
        {currentUser ? (
          <button className="btn btn-primary" style={{ width: '100%', justifyContent: 'center' }} onClick={onNavigateDashboard}>
            <ArrowLeft size={15} /> Back to dashboard
          </button>
        ) : (
          <button className="btn btn-primary" style={{ width: '100%', justifyContent: 'center' }} onClick={onRequestLogin}>
            <LogIn size={15} /> Sign in
          </button>
        )}
      </div>
    </div>
  );
}
