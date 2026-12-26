/**
 * Human labels for event log actions. Unknown actions fall back to the raw action name;
 * everything returned here is rendered as React text, never as HTML.
 */
const ACTION_LABELS: Record<string, string> = {
  'share.set': 'Shared',
  'share.remove': 'Removed a share',
  'public_access.set': 'Changed public access',
  'public_password.set': 'Set a link password',
  'public_password.remove': 'Removed the link password',
  'artefact.trash': 'Moved to the trash',
  'artefact.restore': 'Restored from the trash',
  'upload_grant.create': 'Created an upload link',
  'upload_grant.consume': 'Published through an upload link',
  'version.publish': 'Published a version',
  'version.restore': 'Restored a version',
  'version.label': 'Named a version',
  'slug.set': 'Set the vanity link',
  'slug.remove': 'Removed the vanity link',
  'template.publish': 'Published as a template',
  'template.unpublish': 'Unpublished the template',
  'template.update': 'Updated the published template',
  'template.upgrade': 'Applied a template update',
  'request.claim': 'Claimed a change request',
  'request.done': 'Completed a change request',
  'request.declined': 'Declined a change request',
  'pat.create': 'Created an access token',
  'pat.revoke': 'Revoked an access token',
  login: 'Signed in',
  'oauth.authorize': 'Authorized an MCP client',
};

function ownLabel(labels: Record<string, string>, key: string): string | undefined {
  return Object.prototype.hasOwnProperty.call(labels, key) ? labels[key] : undefined;
}

export function actionLabel(action: string): string {
  return ownLabel(ACTION_LABELS, action) ?? String(action);
}

const DETAIL_LABELS: Record<string, string> = {
  principal_type: 'Type',
  principal: 'With',
  role: 'Role',
  public_access: 'Public',
  org_access: 'Organisation',
  expires_at: 'Expires',
  version: 'Version',
  comment_id: 'Request',
  withdrawn: 'Withdrawn',
  from: 'From version',
  label: 'Name',
  mode: 'Mode',
  source: 'Source',
  template: 'Template',
  added: 'Files added',
  replaced: 'Files replaced',
  removed: 'Files removed',
  rules_added: 'Rules added',
  conflicts: 'Conflicts',
  kept: 'Kept mine',
  forked_from: 'Forked from',
  pat_id: 'Token id',
  name: 'Token',
  provider: 'Provider',
  method: 'Method',
  client_id: 'Client id',
  client_name: 'Client',
};

/** Ordered [label, value] pairs of an event's details, as plain strings. */
export function detailEntries(details: Record<string, string> | undefined): [string, string][] {
  if (!details) return [];
  return Object.keys(details)
    .sort()
    .filter((k) => typeof details[k] === 'string' && details[k] !== '')
    .map((k) => [ownLabel(DETAIL_LABELS, k) ?? k, details[k]] as [string, string]);
}

export function formatEventDate(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleString('en-US', { dateStyle: 'medium', timeStyle: 'short' });
}
