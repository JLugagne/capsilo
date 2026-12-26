import React, { useCallback, useEffect, useState } from 'react';
import { AtSign, CheckCheck, Clock, GitCommit, MessageSquare, PenLine, Share2, Webhook } from 'lucide-react';
import { api, NotificationItem, NotificationKind, WebhookSettings } from '../api';

const ICONS: Record<NotificationKind, typeof AtSign> = {
  mention: AtSign,
  comment: MessageSquare,
  version: GitCommit,
  share: Share2,
  public_write_expiring: Clock,
  'change_request.created': PenLine,
  'change_request.done': PenLine,
  'change_request.declined': PenLine,
  'change_request.claimed': PenLine,
  'change_request.reopened': PenLine,
  'change_request.withdrawn': PenLine,
};

function ago(iso: string): string {
  const s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86_400) return `${Math.floor(s / 3600)} h ago`;
  return new Date(iso).toLocaleDateString('en-US', { day: '2-digit', month: 'short' });
}

function WebhookPanel({ notify }: { notify: (msg: string, kind?: 'ok' | 'error') => void }) {
  const [settings, setSettings] = useState<WebhookSettings | null>(null);
  const [url, setUrl] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api
      .getWebhook()
      .then((s) => {
        setSettings(s);
        setUrl(s.webhook?.url ?? '');
      })
      .catch(() => setSettings(null));
  }, []);

  if (!settings) return null;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const s = await api.setWebhook(url.trim());
      setSettings(s);
      notify('Webhook saved', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    setBusy(true);
    try {
      await api.deleteWebhook();
      setSettings({ ...settings, webhook: undefined });
      setUrl('');
      notify('Webhook removed', 'ok');
    } catch (ex) {
      notify((ex as Error).message, 'error');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="panel col" style={{ gap: 10 }} data-testid="webhook-settings">
      <div className="row" style={{ gap: 8 }}>
        <Webhook size={16} />
        <strong>Personal webhook</strong>
      </div>
      {!settings.enabled ? (
        <p className="subtle" style={{ margin: 0 }}>
          Outbound webhooks are disabled on this server. An administrator can allow hosts with
          <code className="mono"> CAPSILO_NOTIFICATIONS__WEBHOOK_HOSTS</code>.
        </p>
      ) : (
        <>
          <p className="subtle" style={{ margin: 0 }}>
            Each notification batch is also posted as a Slack-compatible JSON message (<code className="mono">{'{"text": …}'}</code>). Allowed
            hosts: {settings.allowed_hosts.join(', ')}.
          </p>
          <form className="row" style={{ gap: 8 }} onSubmit={save}>
            <input
              className="input"
              style={{ flex: 1 }}
              type="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder={`https://${settings.allowed_hosts[0]?.replace(/^\*\./, 'hooks.') ?? 'hooks.example.com'}/…`}
              aria-label="Webhook URL"
              required
            />
            <button className="btn btn-sm btn-primary" type="submit" disabled={busy || !url.trim()}>
              Save
            </button>
            {settings.webhook && (
              <button className="btn btn-sm btn-ghost" type="button" disabled={busy} onClick={() => void remove()}>
                Remove
              </button>
            )}
          </form>
          {settings.webhook?.last_error && (
            <p className="subtle" style={{ margin: 0, color: 'var(--rose)' }}>
              Last delivery failed: {settings.webhook.last_error}
            </p>
          )}
          {settings.webhook?.last_delivery_at && !settings.webhook.last_error && (
            <p className="subtle" style={{ margin: 0 }}>
              Last delivered {ago(settings.webhook.last_delivery_at)}.
            </p>
          )}
        </>
      )}
    </div>
  );
}

export function NotificationsView({
  notify,
  onOpen,
  onUnreadChange,
}: {
  notify: (msg: string, kind?: 'ok' | 'error') => void;
  onOpen: (artefactId: string) => void;
  onUnreadChange: (unread: number) => void;
}) {
  const [items, setItems] = useState<NotificationItem[] | null>(null);
  const [unreadOnly, setUnreadOnly] = useState(false);

  const load = useCallback(() => {
    api
      .listNotifications(unreadOnly)
      .then((inbox) => {
        setItems(inbox.items);
        onUnreadChange(inbox.unread);
      })
      .catch((e) => notify((e as Error).message, 'error'));
  }, [notify, onUnreadChange, unreadOnly]);

  useEffect(() => {
    load();
  }, [load]);

  const markAll = async () => {
    try {
      await api.markNotificationsRead();
      load();
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  };

  const open = async (n: NotificationItem) => {
    if (!n.read) {
      await api.markNotificationsRead([n.id]).catch(() => undefined);
    }
    onOpen(n.artefact_id);
  };

  const unread = items?.filter((n) => !n.read).length ?? 0;

  return (
    <div className="page-body">
      <div className="col" style={{ maxWidth: 860, gap: 18 }}>
        <div className="row between" style={{ gap: 12, alignItems: 'flex-end' }}>
          <div>
            <h1 className="dash-title">Inbox</h1>
            <p className="muted" style={{ margin: '4px 0 0' }}>
              Mentions, comments, new versions and shares on the artefacts you watch. Events less than a minute apart are grouped.
            </p>
          </div>
          <div className="row" style={{ gap: 8, flexShrink: 0 }}>
            <button className="dash-chip" aria-pressed={unreadOnly} onClick={() => setUnreadOnly((v) => !v)}>
              Unread only
            </button>
            <button className="btn btn-sm" disabled={unread === 0} onClick={() => void markAll()}>
              <CheckCheck size={13} /> Mark all read
            </button>
          </div>
        </div>
        {items === null ? (
          <p className="subtle">Loading…</p>
        ) : items.length === 0 ? (
          <div className="panel">
            <p className="subtle" style={{ margin: 0 }}>{unreadOnly ? 'No unread notifications.' : 'Nothing yet.'}</p>
          </div>
        ) : (
          <div className="panel col" style={{ gap: 0, padding: 0 }} data-testid="inbox">
            {items.map((n, i) => {
              const Icon = ICONS[n.kind] ?? MessageSquare;
              return (
                <button
                  key={n.id}
                  type="button"
                  className={`inbox-item ${n.read ? '' : 'is-unread'}`}
                  style={{ borderTop: i === 0 ? 'none' : '1px solid var(--border)' }}
                  onClick={() => void open(n)}
                  data-testid="inbox-item"
                >
                  <Icon size={15} className="inbox-icon" />
                  <span className="col" style={{ gap: 2, minWidth: 0, flex: 1, textAlign: 'left' }}>
                    <span className="inbox-summary">{n.summary}</span>
                    {n.excerpt && n.kind === 'version' && <span className="subtle inbox-excerpt">{n.excerpt}</span>}
                  </span>
                  <span className="subtle tabular" style={{ fontSize: 12, flexShrink: 0 }}>{ago(n.updated_at)}</span>
                  {!n.read && <span className="inbox-dot" aria-label="unread" />}
                </button>
              );
            })}
          </div>
        )}
        <WebhookPanel notify={notify} />
      </div>
    </div>
  );
}
