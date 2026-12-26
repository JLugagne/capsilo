import './styles/dashboard.css';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Bell,
  ShieldHalf,
  Building2,
  Copy,
  Database,
  Folder as FolderIcon,
  FolderPlus,
  Globe,
  KeyRound,
  LayoutGrid,
  Layers,
  List,
  Lock,
  LogOut,
  Moon,
  Package,
  Pencil,
  Plus,
  Search,
  Sparkles,
  Sun,
  Trash2,
  Users,
  X,
} from 'lucide-react';
import { api, ArtefactDetail, ArtefactSummary, AuthProviders, Folder, Project, SEARCH_MIN_CHARS, SearchResult, User } from './api';
import { SearchSnippet } from './components/SearchSnippet';
import { LoginView } from './components/LoginView';
import { CapsiloLogo } from './components/CapsiloLogo';
import { CreateModal } from './components/CreateModal';
import { DeleteFolderModal } from './components/DeleteFolderModal';
import { ArtefactStudio } from './components/ArtefactStudio';
import { ArtefactViewer } from './components/ArtefactViewer';
import { PATsView } from './components/PATsView';
import { StorageUsage } from './components/StorageUsage';
import { TrashView } from './components/TrashView';
import { NotificationsView } from './components/NotificationsView';
import { AdminView } from './components/AdminView';
import { SlugRoute } from './components/SlugRoute';
import { normalizeSlug, SLUG_ROUTE_RE } from './utils/slug';
import { useTheme } from './theme';
import './styles/pages.css';

type NavMode = 'mine' | 'public' | 'shared' | 'trash' | 'pats' | 'inbox' | 'admin';
type ViewMode = 'grid' | 'list';

const REDIRECT_KEY = 'capsilo_redirect_after_login';

type AppRoute =
  | { mode: 'dashboard' }
  | { mode: 'view'; artefactId: string; version?: number; page?: string }
  | { mode: 'slug'; slug: string; version?: number; page?: string }
  | { mode: 'edit'; artefactId: string; page?: string };

/** `/p/<page slug>` suffix of viewer and studio routes (the slug shape of the server). */
const PAGE_SUFFIX_RE = /^(.*)\/p\/([a-z0-9](?:[a-z0-9]|-[a-z0-9]){0,31})\/?$/;

function pageSuffix(page?: string): string {
  return page ? `/p/${page}` : '';
}

function editPath(id: string, page?: string): string {
  return `/edit/a/${id}${pageSuffix(page)}`;
}

function slugPath(slug: string, version?: number, page?: string): string {
  return `/a/${encodeURIComponent(slug)}${pageSuffix(page)}${version ? `?v=${version}` : ''}`;
}

/** `?v=<n>` of a pinned viewer link: a positive integer, anything else is ignored. */
function pinnedVersionParam(search: string): number | undefined {
  const raw = new URLSearchParams(search).get('v');
  if (!raw || !/^[1-9][0-9]{0,8}$/.test(raw)) return undefined;
  return Number(raw);
}

function viewerPath(id: string, version?: number, page?: string): string {
  return `/a/${id}${pageSuffix(page)}${version ? `?v=${version}` : ''}`;
}

function currentPath(): string {
  return window.location.pathname + window.location.search;
}

const UUID_ROUTE_STR = '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';
const VIEW_UUID_RE = new RegExp(`^\\/a\\/(${UUID_ROUTE_STR})\\/?$`);
const EDIT_UUID_RE = new RegExp(`^\\/(?:edit\\/a|artefacts)\\/(${UUID_ROUTE_STR})\\/?$`);
const LEGACY_UUID_RE = new RegExp(`^\\/artefacts\\/(${UUID_ROUTE_STR})\\/?$`);

/** Parses an app path, optionally with its query string (`/a/<id>?v=3`). */
function parseRoute(path: string): AppRoute {
  const q = path.indexOf('?');
  let pathname = q >= 0 ? path.slice(0, q) : path;
  const search = q >= 0 ? path.slice(q) : '';
  let page: string | undefined;
  const pageMatch = pathname.match(PAGE_SUFFIX_RE);
  if (pageMatch) {
    pathname = pageMatch[1];
    page = pageMatch[2];
  }
  const withPage = <T extends AppRoute>(r: T): T => (page ? { ...r, page } : r);
  const viewMatch = pathname.match(VIEW_UUID_RE);
  if (viewMatch) {
    const artefactId = viewMatch[1].toLowerCase();
    const version = pinnedVersionParam(search);
    return withPage(version ? { mode: 'view', artefactId, version } : { mode: 'view', artefactId });
  }
  const editMatch = pathname.match(EDIT_UUID_RE);
  if (editMatch) return withPage({ mode: 'edit', artefactId: editMatch[1].toLowerCase() });
  const slugMatch = pathname.match(SLUG_ROUTE_RE);
  if (slugMatch) {
    const slug = normalizeSlug(slugMatch[1]);
    const version = pinnedVersionParam(search);
    return withPage(version ? { mode: 'slug', slug, version } : { mode: 'slug', slug });
  }
  return { mode: 'dashboard' };
}

interface Toast {
  id: number;
  message: string;
  kind: 'ok' | 'error';
}

function relativeTime(iso: string): string {
  const diff = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000));
  if (diff < 60) return 'just now';
  if (diff < 3600) return `${Math.floor(diff / 60)} min ago`;
  if (diff < 86400) return `${Math.floor(diff / 3600)} h ago`;
  return new Date(iso).toLocaleDateString('en-US');
}

type VisFilter = 'all' | 'private' | 'org' | 'public';
type SortKey = 'updated' | 'name' | 'created';
const SORT_KEY = 'capsilo_sort';
const RECENT_KEY = 'capsilo_recent';

function readSort(): SortKey {
  try {
    const v = window.localStorage.getItem(SORT_KEY);
    if (v === 'updated' || v === 'name' || v === 'created') return v;
  } catch { /* ignore */ }
  return 'updated';
}

function readRecent(): string[] {
  try {
    const v = JSON.parse(window.localStorage.getItem(RECENT_KEY) || '[]');
    if (Array.isArray(v)) return v.filter((x): x is string => typeof x === 'string').slice(0, 6);
  } catch { /* ignore */ }
  return [];
}

function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() || '')
    .join('') || '?';
}

const THUMB_TINTS = ['--thumb-chart', '--thumb-kanban', '--thumb-form', '--thumb-board'];
type ThumbLayoutKind = 'chart' | 'doc' | 'slides';

function hashId(id: string): number {
  let h = 0;
  for (let i = 0; i < id.length; i++) h = (h * 31 + id.charCodeAt(i)) >>> 0;
  return h;
}

function thumbFor(a: ArtefactSummary): { tint: string; layout: ThumbLayoutKind } {
  if (a.kind === 'document') return { tint: '--thumb-doc', layout: 'doc' };
  if (a.kind === 'presentation') return { tint: '--thumb-slides', layout: 'slides' };
  return { tint: THUMB_TINTS[hashId(a.id) % THUMB_TINTS.length], layout: 'chart' };
}

const BAR_HEIGHTS = ['40%', '55%', '48%', '70%', '62%', '90%'];

function ThumbLayout({ layout }: { layout: ThumbLayoutKind }) {
  if (layout === 'doc') {
    return (
      <div className="dash-thumb-doc" aria-hidden="true">
        <b /><i /><i /><i style={{ width: '80%' }} /><i style={{ marginTop: 6 }} /><i style={{ width: '60%' }} />
      </div>
    );
  }
  if (layout === 'slides') {
    return (
      <div className="dash-thumb-slide" aria-hidden="true"><b /><i /></div>
    );
  }
  return (
    <div className="dash-thumb-sheet" aria-hidden="true">
      <div className="dash-thumb-lines">
        <span className="dash-thumb-line" style={{ width: 40 }} />
        <span className="dash-thumb-line" style={{ width: 24, opacity: 0.6 }} />
      </div>
      <div className="dash-thumb-bars">
        {BAR_HEIGHTS.map((h, i) => (
          <i key={i} className={i === BAR_HEIGHTS.length - 1 ? 'hl' : undefined} style={{ height: h }} />
        ))}
      </div>
    </div>
  );
}

function VisibilityLabel({ a }: { a: ArtefactSummary }) {
  if (a.public_access !== 'none') {
    return (
      <span className="dash-vis is-public" title="Anonymous public link active">
        <Globe size={12} /> Public
      </span>
    );
  }
  if (a.org_access !== 'none') {
    return (
      <span className="dash-vis is-org" title="Accessible to the whole SSO organisation">
        <Building2 size={12} /> Organisation
      </span>
    );
  }
  if (a.role === 'owner') {
    return <span className="dash-vis"><Lock size={12} /> Private</span>;
  }
  return <span className="dash-vis"><Users size={12} /> {a.role}</span>;
}

function ProjectChip({ name, onSelect }: { name: string; onSelect: (name: string) => void }) {
  return (
    <button
      type="button"
      className="project-chip"
      style={{ border: 0, cursor: 'pointer', font: 'inherit', fontSize: 11.5 }}
      title={`Project ${name}: show its artefacts`}
      data-testid="project-chip"
      onClick={(e) => {
        e.stopPropagation();
        onSelect(name);
      }}
    >
      <Package size={10} aria-hidden="true" /> {name}
    </button>
  );
}

export function App() {
  const { resolved: resolvedTheme, toggle: toggleTheme } = useTheme();
  const [user, setUser] = useState<User | null>(null);
  const [providers, setProviders] = useState<AuthProviders | null>(null);
  const [loading, setLoading] = useState(true);
  const [forceLoginView, setForceLoginView] = useState(false);
  const [route, setRoute] = useState<AppRoute>(() => parseRoute(currentPath()));
  const [toasts, setToasts] = useState<Toast[]>([]);

  const [nav, setNav] = useState<NavMode>('mine');
  const [unread, setUnread] = useState(0);
  const [viewMode, setViewMode] = useState<ViewMode>('grid');
  const [search, setSearch] = useState('');
  const [serverSearch, setServerSearch] = useState<{ query: string; results: SearchResult[]; next?: string } | null>(null);
  const [searchBusy, setSearchBusy] = useState(false);
  const [searchFailed, setSearchFailed] = useState(false);
  const [dbOnly, setDbOnly] = useState(false);
  const [visFilter, setVisFilter] = useState<VisFilter>('all');
  const [sortKey, setSortKey] = useState<SortKey>(readSort);
  const [recentIds, setRecentIds] = useState<string[]>(readRecent);

  const [selectedFolder, setSelectedFolder] = useState<string | null>(null);
  const [projects, setProjects] = useState<Project[]>([]);
  const [selectedProject, setSelectedProject] = useState<string | null>(null);
  const [folders, setFolders] = useState<Folder[]>([]);
  const [addingFolder, setAddingFolder] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');

  const [artefacts, setArtefacts] = useState<ArtefactSummary[]>([]);
  const [publicCount, setPublicCount] = useState<number>(0);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [detail, setDetail] = useState<ArtefactDetail | null>(null);
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [deletingFolder, setDeletingFolder] = useState<Folder | null>(null);
  const [workspaceRev, setWorkspaceRev] = useState(0);
  const [addingExamples, setAddingExamples] = useState(false);
  const [ensuringExamples, setEnsuringExamples] = useState(false);
  const examplesEnsuredFor = useRef<string | null>(null);

  const searchRef = useRef<HTMLInputElement>(null);
  const loadSeqRef = useRef(0);
  const openSeqRef = useRef(0);

  const notify = useCallback((message: string, kind: 'ok' | 'error' = 'ok') => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev, { id, message, kind }]);
    setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 4200);
  }, []);

  const loadWorkspace = useCallback(async () => {
    const seq = ++loadSeqRef.current;
    try {
      const [fl, list, pubList, projectList] = await Promise.all([
        api.listFolders(),
        nav === 'shared'
          ? api.listSharedWithMe()
          : nav === 'public'
            ? api.listPublicArtefacts()
            : selectedProject !== null
              ? api.listArtefactsByProject(selectedProject)
              : api.listMyArtefacts(selectedFolder),
        api.listPublicArtefacts(),
        api.listProjects().then((r) => (Array.isArray(r?.projects) ? r.projects : [])).catch(() => [] as Project[]),
      ]);
      if (seq !== loadSeqRef.current) return;
      setFolders(fl);
      setArtefacts(list);
      setPublicCount(pubList.length);
      setProjects(projectList);
    } catch (e) {
      if (seq !== loadSeqRef.current) return;
      notify((e as Error).message, 'error');
    }
  }, [nav, selectedFolder, selectedProject, notify]);

  const loadWorkspaceRef = useRef(loadWorkspace);
  loadWorkspaceRef.current = loadWorkspace;

  const openArtefact = useCallback(async (id: string, pushUrl = true, page?: string) => {
    const seq = ++openSeqRef.current;
    try {
      const d = await api.getArtefact(id);
      if (seq !== openSeqRef.current) return;
      setRecentIds((prev) => {
        const next = [id, ...prev.filter((x) => x !== id)].slice(0, 6);
        try { window.localStorage.setItem(RECENT_KEY, JSON.stringify(next)); } catch { /* ignore */ }
        return next;
      });
      setSelectedId(id);
      setDetail(d);
      setRoute(page ? { mode: 'edit', artefactId: id, page } : { mode: 'edit', artefactId: id });
      if (pushUrl && window.location.pathname !== editPath(id, page)) {
        window.history.pushState({ mode: 'edit', artefactId: id }, '', editPath(id, page));
      }
    } catch (e) {
      if (seq !== openSeqRef.current) return;
      notify((e as Error).message, 'error');
    }
  }, [notify]);

  const openViewer = useCallback((id: string, pushUrl = true, version?: number, page?: string, replace = false) => {
    openSeqRef.current++;
    setSelectedId(null);
    setDetail(null);
    setRoute({ mode: 'view', artefactId: id, ...(version ? { version } : {}), ...(page ? { page } : {}) });
    const target = viewerPath(id, version, page);
    if (pushUrl && currentPath() !== target) {
      if (replace) window.history.replaceState({ mode: 'view', artefactId: id }, '', target);
      else window.history.pushState({ mode: 'view', artefactId: id }, '', target);
    }
  }, []);

  const openSlug = useCallback((slug: string, version?: number, page?: string, replace = false) => {
    openSeqRef.current++;
    setSelectedId(null);
    setDetail(null);
    setRoute({ mode: 'slug', slug, ...(version ? { version } : {}), ...(page ? { page } : {}) });
    const target = slugPath(slug, version, page);
    if (currentPath() !== target) {
      if (replace) window.history.replaceState({ mode: 'slug', slug }, '', target);
      else window.history.pushState({ mode: 'slug', slug }, '', target);
    }
  }, []);

  const closeArtefact = useCallback((pushUrl = true) => {
    openSeqRef.current++;
    setSelectedId(null);
    setDetail(null);
    setRoute({ mode: 'dashboard' });
    if (pushUrl && window.location.pathname !== '/') {
      window.history.pushState({}, '', '/');
    }
  }, []);

  useEffect(() => {
    // Normalize legacy /artefacts/<uuid> URLs to /edit/a/<uuid>
    const legacyMatch = window.location.pathname.match(LEGACY_UUID_RE);
    if (legacyMatch) {
      window.history.replaceState({}, '', `/edit/a/${legacyMatch[1].toLowerCase()}`);
    }
    (async () => {
      try {
        const prov = await api.providers();
        setProviders(prov);
        const me = await api.me();
        setUser(me);
      } catch {
        setUser(null);
        // Preserve deep link (/edit/a/<uuid> or /a/<uuid>) across SSO login redirect.
        const initial = parseRoute(currentPath());
        if (initial.mode === 'edit') {
          try { sessionStorage.setItem(REDIRECT_KEY, editPath(initial.artefactId, initial.page)); } catch { /* ignore */ }
        }
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  // Handle deep-linking (/edit/a/<uuid> and /a/<uuid>) after authentication.
  useEffect(() => {
    if (!user) return;
    setForceLoginView(false);
    let current = parseRoute(currentPath());
    if (current.mode === 'dashboard') {
      try {
        const saved = sessionStorage.getItem(REDIRECT_KEY);
        if (saved) {
          sessionStorage.removeItem(REDIRECT_KEY);
          current = parseRoute(saved);
        }
      } catch { /* ignore */ }
    } else {
      try { sessionStorage.removeItem(REDIRECT_KEY); } catch { /* ignore */ }
    }
    if (current.mode === 'edit') {
      void openArtefact(current.artefactId, true, current.page);
    } else if (current.mode === 'view') {
      openViewer(current.artefactId, true, current.version, current.page);
    } else if (current.mode === 'slug') {
      openSlug(current.slug, current.version, current.page);
    }
  }, [user, openArtefact, openViewer, openSlug]);

  useEffect(() => {
    const onPop = () => {
      const next = parseRoute(currentPath());
      setRoute(next);
      if (next.mode === 'edit') {
        void openArtefact(next.artefactId, false, next.page);
      } else if (next.mode === 'view' || next.mode === 'slug') {
        setSelectedId(null);
        setDetail(null);
      } else {
        closeArtefact(false);
      }
    };
    window.addEventListener('popstate', onPop);
    return () => window.removeEventListener('popstate', onPop);
  }, [openArtefact, closeArtefact]);

  useEffect(() => {
    if (user && nav !== 'pats' && nav !== 'trash' && nav !== 'inbox' && nav !== 'admin') {
      loadWorkspace();
    }
  }, [user, nav, selectedFolder, selectedProject, loadWorkspace, workspaceRev]);

  useEffect(() => {
    if (!user || route.mode !== 'dashboard' || examplesEnsuredFor.current === user.id) return;
    examplesEnsuredFor.current = user.id;
    setEnsuringExamples(true);
    api
      .ensureExamples()
      .then((res) => {
        if (!res.seeded) return;
        setWorkspaceRev((n) => n + 1);
        if (res.added > 0) {
          notify(`${res.added} example${res.added > 1 ? 's' : ''} added to your Examples folder`, 'ok');
        }
        if (res.failed.length > 0) {
          notify(`${res.failed.length} example${res.failed.length > 1 ? 's' : ''} could not be created`, 'error');
        }
      })
      .catch(() => undefined)
      .finally(() => setEnsuringExamples(false));
  }, [user, route.mode, notify]);

  const addExamples = useCallback(async () => {
    setAddingExamples(true);
    try {
      const res = await api.addExamples();
      if (res.added > 0 || res.restored > 0) {
        setWorkspaceRev((n) => n + 1);
      }
      if (res.added > 0) {
        notify(`${res.added} example${res.added > 1 ? 's' : ''} added to your Examples folder`, 'ok');
      }
      if (res.restored > 0) {
        notify(`${res.restored} example${res.restored > 1 ? 's' : ''} moved back to your Examples folder`, 'ok');
      }
      if (res.added === 0 && res.restored === 0 && res.failed.length === 0) {
        notify('Every example is already in your workspace', 'ok');
      }
      if (res.failed.length > 0) {
        notify(`${res.failed.length} example${res.failed.length > 1 ? 's' : ''} could not be created`, 'error');
      }
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setAddingExamples(false);
    }
  }, [notify]);

  useEffect(() => {
    if (!user) return;
    let stopped = false;
    const poll = () => {
      if (document.visibilityState !== 'visible') return;
      api
        .listNotifications(true, 1)
        .then((inbox) => !stopped && setUnread(inbox.unread))
        .catch(() => undefined);
    };
    poll();
    const timer = window.setInterval(poll, 60_000);
    window.addEventListener('focus', poll);
    return () => {
      stopped = true;
      window.clearInterval(timer);
      window.removeEventListener('focus', poll);
    };
  }, [user]);

  // Server-sent artefact-list invalidations: refresh the visible list (and folders)
  // without a manual reload, coalescing bursts of changes.
  const isWorkspaceList = route.mode === 'dashboard' && (nav === 'mine' || nav === 'public' || nav === 'shared');
  useEffect(() => {
    if (!user || !isWorkspaceList || typeof EventSource === 'undefined') return;
    let pending: number | null = null;
    let cancelled = false;
    let connectedBefore = false;
    let hadError = false;
    const reload = () => {
      if (pending !== null) return;
      pending = window.setTimeout(() => {
        pending = null;
        if (!cancelled) void loadWorkspaceRef.current();
      }, 150);
    };
    const source = new EventSource('/api/v1/events');
    source.onopen = () => {
      // Reconnected after an error: catch up on invalidations missed meanwhile.
      if (connectedBefore || hadError) reload();
      connectedBefore = true;
      hadError = false;
    };
    source.onerror = () => {
      hadError = true;
    };
    source.onmessage = (event) => {
      try {
        const payload = JSON.parse(event.data) as { kind?: string };
        if (payload.kind === 'artefacts') reload();
      } catch {
        // Ignore malformed events; the next invalidation or reconnect refreshes.
      }
    };
    return () => {
      cancelled = true;
      if (pending !== null) window.clearTimeout(pending);
      source.close();
    };
  }, [user, isWorkspaceList]);

  // ⌘K / Ctrl+K focuses search bar
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        searchRef.current?.focus();
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const copyShareLink = async (e: React.MouseEvent, a: ArtefactSummary) => {
    e.stopPropagation();
    const url = `${window.location.origin}/a/${a.id}`;
    const label = a.public_access !== 'none' ? 'Public link copied' : 'Organisation (SSO) link copied';
    try {
      await navigator.clipboard.writeText(url);
      notify(label, 'ok');
    } catch {
      notify('Could not copy automatically', 'error');
    }
  };

  // Default dashboard action: open the artefact viewer in its own isolated tab.
  const openIsolatedTab = useCallback((id: string) => {
    window.open(`/a/${id}`, '_blank', 'noopener,noreferrer');
  }, []);

  // Explicit secondary action (rarely used): open the editing studio in place.
  const openInStudio = (e: React.MouseEvent, id: string) => {
    e.stopPropagation();
    void openArtefact(id);
  };

  const selectProject = useCallback((name: string) => {
    setNav('mine');
    setSelectedFolder(null);
    setSelectedProject(name);
  }, []);

  // Build ordered nested folder tree with depth
  const folderRows = useMemo(() => {
    const byParent = new Map<string, Folder[]>();
    for (const f of folders) {
      const key = f.parent_id || '';
      const arr = byParent.get(key) || [];
      arr.push(f);
      byParent.set(key, arr);
    }
    const out: { folder: Folder; depth: number }[] = [];
    const walk = (parent: string, depth: number) => {
      for (const f of byParent.get(parent) || []) {
        out.push({ folder: f, depth });
        walk(f.id, depth + 1);
      }
    };
    walk('', 0);
    return out;
  }, [folders]);

  const matchesFilters = useCallback((a: ArtefactSummary) => {
    if (dbOnly && !a.db_enabled) return false;
    if (visFilter === 'private' && (a.public_access !== 'none' || a.org_access !== 'none')) return false;
    if (visFilter === 'org' && a.org_access === 'none') return false;
    if (visFilter === 'public' && a.public_access === 'none') return false;
    return true;
  }, [dbOnly, visFilter]);

  // Queries of SEARCH_MIN_CHARS or more go to the server (debounced); shorter ones, and
  // any query while the server search is unavailable, filter the loaded list.
  const searchQuery = search.trim();
  const useServerSearch = searchQuery.length >= SEARCH_MIN_CHARS && !searchFailed;
  useEffect(() => {
    setSearchFailed(false);
    if (searchQuery.length < SEARCH_MIN_CHARS) {
      setServerSearch(null);
      setSearchBusy(false);
      return;
    }
    const ctrl = new AbortController();
    setSearchBusy(true);
    const timer = window.setTimeout(() => {
      api.searchArtefacts(searchQuery, { signal: ctrl.signal })
        .then((res) => setServerSearch({ query: searchQuery, results: res.results, next: res.next_cursor }))
        .catch(() => {
          if (!ctrl.signal.aborted) {
            setServerSearch(null);
            setSearchFailed(true);
          }
        })
        .finally(() => {
          if (!ctrl.signal.aborted) setSearchBusy(false);
        });
    }, 300);
    return () => {
      window.clearTimeout(timer);
      ctrl.abort();
    };
  }, [searchQuery]);

  const loadMoreResults = useCallback(async () => {
    const cur = serverSearch;
    if (!cur?.next) return;
    try {
      const res = await api.searchArtefacts(cur.query, { cursor: cur.next });
      setServerSearch((prev) => (prev && prev.query === cur.query && prev.next === cur.next
        ? { query: cur.query, results: [...prev.results, ...res.results.filter((r) => !prev.results.some((p) => p.artefact.id === r.artefact.id))], next: res.next_cursor }
        : prev));
    } catch (e) {
      notify(e instanceof Error ? e.message : 'Search failed', 'error');
    }
  }, [serverSearch, notify]);

  const searchResults = useMemo(
    () => (serverSearch ? serverSearch.results.filter((r) => matchesFilters(r.artefact)) : []),
    [serverSearch, matchesFilters],
  );

  const filteredArtefacts = useMemo(() => {
    const q = search.trim().toLowerCase();
    const filtered = artefacts.filter((a) => {
      if (!matchesFilters(a)) return false;
      if (!q) return true;
      return a.title.toLowerCase().includes(q) || a.description.toLowerCase().includes(q);
    });
    const sorted = [...filtered];
    if (sortKey === 'name') sorted.sort((x, y) => x.title.localeCompare(y.title, 'en', { sensitivity: 'base' }));
    else if (sortKey === 'created') sorted.sort((x, y) => y.created_at.localeCompare(x.created_at));
    else sorted.sort((x, y) => y.updated_at.localeCompare(x.updated_at));
    return sorted;
  }, [artefacts, search, matchesFilters, sortKey]);

  const recentItems = useMemo(() => {
    const byId = new Map(artefacts.map((a) => [a.id, a]));
    const picked: ArtefactSummary[] = [];
    for (const id of recentIds) {
      const a = byId.get(id);
      if (a && picked.length < 3) picked.push(a);
    }
    if (picked.length < 3) {
      const rest = [...artefacts]
        .filter((a) => !picked.some((p) => p.id === a.id))
        .sort((x, y) => y.updated_at.localeCompare(x.updated_at));
      picked.push(...rest.slice(0, 3 - picked.length));
    }
    return picked;
  }, [artefacts, recentIds]);
  const showRecent = nav === 'mine' && selectedProject === null && !search.trim() && !dbOnly && visFilter === 'all' && recentItems.length > 0;

  const toastStack = (
    <div className="toast-stack">
      {toasts.map((t) => (
        <div key={t.id} className={`toast dash-toast ${t.kind === 'error' ? 'toast-error' : 'toast-ok'}`}>
          <span className="dash-toast-text">{t.message}</span>
          <button
            className="dash-toast-close"
            aria-label="Close"
            onClick={() => setToasts((prev) => prev.filter((x) => x.id !== t.id))}
          >
            <X size={12} />
          </button>
        </div>
      ))}
    </div>
  );

  if (loading) {
    return (
      <div className="login-shell">
        <div className="dash-loading"><Sparkles size={16} className="dash-empty-icon" /> Loading workspace…</div>
      </div>
    );
  }

  // Full-screen same-domain Artefact Viewer at /a/<uuid> (works for both authenticated AND anonymous public links!)
  if (route.mode === 'view' && !forceLoginView) {
    return (
      <>
        <ArtefactViewer
          key={`${route.artefactId}:${route.version ?? 0}`}
          artefactId={route.artefactId}
          pinnedVersion={route.version}
          page={route.page}
          onNavigatePage={(page, replace) => openViewer(route.artefactId, true, route.version, page, replace)}
          currentUser={user}
          onNavigateDashboard={() => closeArtefact(true)}
          onNavigateEdit={(id, page) => void openArtefact(id, true, page)}
          onNavigateVersion={(version) => openViewer(route.artefactId, true, version)}
          onRequestLogin={() => {
            try { sessionStorage.setItem(REDIRECT_KEY, viewerPath(route.artefactId, route.version, route.page)); } catch { /* ignore */ }
            setForceLoginView(true);
          }}
          notify={notify}
        />
        {toastStack}
      </>
    );
  }

  // Vanity link /a/<slug>: resolved to the artefact id, then the same viewer as /a/<uuid>.
  if (route.mode === 'slug' && !forceLoginView) {
    const requestLogin = () => {
      try { sessionStorage.setItem(REDIRECT_KEY, slugPath(route.slug, route.version, route.page)); } catch { /* ignore */ }
      setForceLoginView(true);
    };
    return (
      <>
        <SlugRoute
          key={`${route.slug}:${route.version ?? 0}`}
          slug={route.slug}
          currentUser={user}
          onRequestLogin={requestLogin}
          onNavigateDashboard={() => closeArtefact(true)}
        >
          {(artefactId) => (
            <ArtefactViewer
              key={`${artefactId}:${route.version ?? 0}`}
              artefactId={artefactId}
              pinnedVersion={route.version}
              page={route.page}
              onNavigatePage={(page, replace) => openSlug(route.slug, route.version, page, replace)}
              currentUser={user}
              onNavigateDashboard={() => closeArtefact(true)}
              onNavigateEdit={(id, page) => void openArtefact(id, true, page)}
              onNavigateVersion={(version) => openViewer(artefactId, true, version)}
              onRequestLogin={requestLogin}
              notify={notify}
            />
          )}
        </SlugRoute>
        {toastStack}
      </>
    );
  }

  if (!user) {
    return <LoginView providers={providers} onLoggedIn={setUser} />;
  }

  const pageTitle =
    nav === 'shared'
      ? 'Shared with me'
      : nav === 'public'
        ? 'Public links & Organisation'
        : selectedProject !== null
          ? `Project: ${selectedProject}`
          : selectedFolder
          ? folders.find((f) => f.id === selectedFolder)?.name || 'Folder'
          : 'My artefacts';

  return (
    <div className="shell dash-shell">
      <aside className="sidebar dash-sidebar">
        <div className="dash-brand">
          <div className="dash-brand-mark" aria-hidden="true"><CapsiloLogo size={30} /></div>
          <span className="dash-brand-name">Capsilo</span>
        </div>

        <button className="dash-new" onClick={() => setShowCreateModal(true)}>
          <Plus size={16} /> New artefact
        </button>

        <nav className="dash-nav" aria-label="Library">
          <button
            className={`dash-nav-item ${nav === 'mine' && !selectedFolder && !selectedProject && !selectedId ? 'active' : ''}`}
            onClick={() => { setNav('mine'); setSelectedFolder(null); setSelectedProject(null); closeArtefact(); }}
          >
            <Layers size={16} />
            <span className="dash-nav-label">My artefacts</span>
            {nav === 'mine' && !selectedFolder && !selectedProject && <span className="dash-count">{artefacts.length}</span>}
          </button>
          <button
            className={`dash-nav-item ${nav === 'public' && !selectedId ? 'active' : ''}`}
            onClick={() => { setNav('public'); setSelectedFolder(null); setSelectedProject(null); closeArtefact(); }}
          >
            <Globe size={16} className={publicCount > 0 ? 'dash-public-icon' : undefined} />
            <span className="dash-nav-label">Public links</span>
            {publicCount > 0 && <span className="dash-count">{publicCount}</span>}
          </button>
          <button
            className={`dash-nav-item ${nav === 'shared' && !selectedId ? 'active' : ''}`}
            onClick={() => { setNav('shared'); setSelectedFolder(null); setSelectedProject(null); closeArtefact(); }}
          >
            <Users size={16} />
            <span className="dash-nav-label">Shared with me</span>
            {nav === 'shared' && <span className="dash-count">{artefacts.length}</span>}
          </button>
          <button
            className={`dash-nav-item ${nav === 'inbox' ? 'active' : ''}`}
            onClick={() => { setNav('inbox'); setSelectedFolder(null); setSelectedProject(null); closeArtefact(); }}
            data-testid="nav-inbox"
          >
            <Bell size={16} />
            <span className="dash-nav-label">Inbox</span>
            {unread > 0 && <span className="dash-count dash-count-unread" data-testid="unread-count">{unread > 99 ? '99+' : unread}</span>}
          </button>
          <button
            className={`dash-nav-item ${nav === 'trash' ? 'active' : ''}`}
            onClick={() => { setNav('trash'); setSelectedFolder(null); setSelectedProject(null); closeArtefact(); }}
          >
            <Trash2 size={16} />
            <span className="dash-nav-label">Trash</span>
          </button>
          <button
            className={`dash-nav-item ${nav === 'pats' ? 'active' : ''}`}
            onClick={() => { setNav('pats'); closeArtefact(); }}
            data-testid="nav-pats"
          >
            <KeyRound size={16} />
            <span className="dash-nav-label">Access tokens &amp; MCP</span>
          </button>
          {user.is_admin && (
            <button
              className={`dash-nav-item ${nav === 'admin' ? 'active' : ''}`}
              onClick={() => { setNav('admin'); closeArtefact(); }}
              data-testid="nav-admin"
            >
              <ShieldHalf size={16} />
              <span className="dash-nav-label">Administration</span>
            </button>
          )}
        </nav>

        <div className="dash-section">
          <div className="dash-section-head">
            <span>Folders</span>
            <button
              className="dash-icon-btn"
              title={selectedFolder ? 'New subfolder' : 'New folder'}
              aria-label={selectedFolder ? 'New subfolder' : 'New folder'}
              onClick={() => setAddingFolder((v) => !v)}
            >
              <FolderPlus size={14} />
            </button>
          </div>

          {addingFolder && (
            <form
              className="dash-folder-form"
              onSubmit={async (e) => {
                e.preventDefault();
                if (!newFolderName.trim()) return;
                try {
                  await api.createFolder(newFolderName.trim(), selectedFolder);
                  setNewFolderName('');
                  setAddingFolder(false);
                  await loadWorkspace();
                  notify('Folder created', 'ok');
                } catch (ex) {
                  notify((ex as Error).message, 'error');
                }
              }}
            >
              <input
                className="dash-folder-input"
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder={selectedFolder ? 'Subfolder name…' : 'Folder name…'}
                autoFocus
              />
            </form>
          )}

          <div className="dash-folder-list">
            {folderRows.length === 0 ? (
              <div className="dash-folder-empty">No folders</div>
            ) : (
              folderRows.map(({ folder: f, depth }) => (
                <div key={f.id} className="dash-folder-row" style={{ paddingLeft: depth * 14 }}>
                  <button
                    className={`nav-item dash-nav-item ${nav === 'mine' && selectedFolder === f.id && !selectedProject && !selectedId ? 'active' : ''}`}
                    onClick={() => { setNav('mine'); setSelectedFolder(f.id); setSelectedProject(null); closeArtefact(); }}
                  >
                    <FolderIcon size={15} className={`dash-folder-icon ${selectedFolder === f.id ? 'is-selected' : ''}`} />
                    <span className="dash-nav-label">{f.name}</span>
                  </button>
                  <button
                    className="dash-icon-btn dash-folder-del"
                    title="Delete folder"
                    aria-label="Delete folder"
                    onClick={() => setDeletingFolder(f)}
                  >
                    <Trash2 size={13} />
                  </button>
                </div>
              ))
            )}
          </div>
        </div>

        <div className="dash-user">
          <div className="dash-user-row">
            <div className="dash-avatar" aria-hidden="true">{initials(user.display_name)}</div>
            <div className="dash-user-text" title={user.groups.length > 0 ? `Groups: ${user.groups.join(', ')}` : undefined}>
              <div className="dash-user-name">{user.display_name}</div>
              <div className="dash-user-email">{user.email}</div>
            </div>
            <button
              className="dash-icon-btn"
              onClick={toggleTheme}
              aria-label={resolvedTheme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
              title={resolvedTheme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            >
              {resolvedTheme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
            </button>
            <button
              className="dash-icon-btn"
              title="Sign out"
              aria-label="Sign out"
              onClick={async () => { await api.logout(); setUser(null); }}
            >
              <LogOut size={15} />
            </button>
          </div>
        </div>
      </aside>

      <main className="main dash-main">
        {nav === 'pats' ? (
          <PATsView notify={notify} />
        ) : nav === 'admin' && user.is_admin ? (
          <AdminView notify={notify} />
        ) : nav === 'inbox' ? (
          <NotificationsView notify={notify} onOpen={(id) => openViewer(id)} onUnreadChange={setUnread} />
        ) : nav === 'trash' ? (
          <TrashView notify={notify} onRestored={(id) => { setNav('mine'); openArtefact(id); }} />
        ) : selectedId && detail ? (
          <ArtefactStudio
            detail={detail}
            currentUser={user}
            folders={folders}
            onBack={() => { closeArtefact(); loadWorkspace(); }}
            onReload={async () => { const d = await api.getArtefact(detail.artefact.id); setDetail(d); loadWorkspace(); }}
            onDeleted={() => { closeArtefact(); loadWorkspace(); }}
            onOpenVersion={(v) => openViewer(detail.artefact.id, true, v)}
            page={route.mode === 'edit' ? route.page : undefined}
            onPageChange={(page) => {
              const id = detail.artefact.id;
              setRoute(page ? { mode: 'edit', artefactId: id, page } : { mode: 'edit', artefactId: id });
              if (window.location.pathname !== editPath(id, page)) {
                window.history.replaceState({ mode: 'edit', artefactId: id }, '', editPath(id, page));
              }
            }}
            onProjectSelect={(name) => {
              closeArtefact();
              setNav('mine');
              setSelectedFolder(null);
              setSelectedProject(name);
            }}
            notify={notify}
          />
        ) : (
          <>
            <header className="dash-header">
              <div className="dash-header-top">
                <div>
                  <h1 className="dash-title">{pageTitle}</h1>
                  <p className="dash-subtitle" aria-live="polite">
                    {useServerSearch
                      ? (searchBusy && !serverSearch
                        ? 'Searching…'
                        : `${searchResults.length} result${searchResults.length > 1 ? 's' : ''} across all artefacts you can read`)
                      : `${filteredArtefacts.length} artefact${filteredArtefacts.length > 1 ? 's' : ''}`}
                    {searchFailed && searchQuery.length >= SEARCH_MIN_CHARS && ' · server search unavailable, filtering loaded artefacts'}
                  </p>
                  <StorageUsage refreshKey={artefacts.length} />
                </div>
                <label className="dash-search">
                  <Search size={16} />
                  <input
                    ref={searchRef}
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                    placeholder="Search artefacts…"
                    aria-label="Search artefacts…"
                  />
                  <span className="dash-kbd">⌘K</span>
                </label>
              </div>

              <div className="dash-filters">
                <div className="dash-chips" role="group" aria-label="Filters">
                  {([['all', 'All'], ['private', 'Private'], ['org', 'Organisation'], ['public', 'Public link']] as [VisFilter, string][]).map(([k, label]) => (
                    <button key={k} className="dash-chip" aria-pressed={visFilter === k} onClick={() => setVisFilter(k)}>
                      {label}
                    </button>
                  ))}
                  <button
                    className="dash-chip"
                    aria-pressed={dbOnly}
                    onClick={() => setDbOnly((v) => !v)}
                    title="Only artefacts with a PostgreSQL DocumentDB database"
                  >
                    <Database size={13} /> Has database
                  </button>
                  {nav === 'mine' && (projects.length > 0 || selectedProject !== null) && (
                    <label className="dash-projects" title="Artefacts you own or edit, across folders">
                      <Package size={13} aria-hidden="true" />
                      <select
                        className="dash-projects-select"
                        aria-label="Project"
                        value={selectedProject ?? ''}
                        data-testid="project-filter"
                        onChange={(e) => {
                          const v = e.target.value;
                          setSelectedProject(v === '' ? null : v);
                          if (v !== '') setSelectedFolder(null);
                        }}
                      >
                        <option value="">All projects</option>
                        {selectedProject !== null && !projects.some((p) => p.name === selectedProject) && (
                          <option value={selectedProject}>{selectedProject}</option>
                        )}
                        {projects.map((p) => (
                          <option key={p.name} value={p.name}>
                            {p.name} ({p.count})
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                </div>

                <div className="dash-filters-right">
                  {nav === 'mine' && (
                    <button
                      className="dash-chip"
                      onClick={() => void addExamples()}
                      disabled={addingExamples || ensuringExamples}
                      title="Add one example artefact per available template to your Examples folder"
                      data-testid="add-examples"
                    >
                      <Sparkles size={13} /> {addingExamples ? 'Adding examples…' : 'Add examples'}
                    </button>
                  )}
                  <label className="dash-sort">
                    <span>Sort:</span>
                    <select
                      value={sortKey}
                      aria-label="Sort by"
                      onChange={(e) => {
                        const v = e.target.value as SortKey;
                        setSortKey(v);
                        try { window.localStorage.setItem(SORT_KEY, v); } catch { /* ignore */ }
                      }}
                    >
                      <option value="updated">Last edited</option>
                      <option value="name">Name A–Z</option>
                      <option value="created">Created</option>
                    </select>
                  </label>

                <div className="segmented dash-seg">
                  <button className={`seg-btn ${viewMode === 'grid' ? 'active' : ''}`} onClick={() => setViewMode('grid')} title="Grid view" aria-label="Grid view">
                    <LayoutGrid size={14} />
                  </button>
                  <button className={`seg-btn ${viewMode === 'list' ? 'active' : ''}`} onClick={() => setViewMode('list')} title="List view" aria-label="List view">
                    <List size={14} />
                  </button>
                </div>
                </div>
              </div>
            </header>

            <div className="dash-body">
              {showRecent && (
                <section className="dash-recent" aria-labelledby="dash-recent-h">
                  <h2 id="dash-recent-h" className="dash-recent-title">Continue where you left off</h2>
                  <div className="dash-recent-grid">
                    {recentItems.map((a) => (
                      <button key={a.id} className="dash-recent-item" onClick={() => openIsolatedTab(a.id)}>
                        <span className="dash-recent-thumb" style={{ background: `var(${thumbFor(a).tint})` }} aria-hidden="true" />
                        <span className="dash-recent-text">
                          <span className="dash-recent-name">{a.title}</span>
                          <span className="dash-recent-meta">Edited {relativeTime(a.updated_at)} · v{a.current_version}</span>
                        </span>
                      </button>
                    ))}
                  </div>
                </section>
              )}
              {useServerSearch ? (
                <section className="dash-results" aria-label="Search results" aria-busy={searchBusy}>
                  {searchResults.length === 0 ? (
                    searchBusy ? (
                      <div className="dash-loading">Searching…</div>
                    ) : (
                      <div className="dash-empty">
                        <Search size={26} className="dash-empty-icon" />
                        <h3>No results</h3>
                        <p>Nothing you can read matches “{searchQuery}”. Search covers titles, descriptions and the text of the current version.</p>
                      </div>
                    )
                  ) : (
                    <ul className="dash-result-list">
                      {searchResults.map((r) => (
                        <li key={r.artefact.id}>
                          <article
                            className="dash-result"
                            data-testid="search-result"
                            tabIndex={0}
                            onClick={() => openIsolatedTab(r.artefact.id)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') openIsolatedTab(r.artefact.id);
                            }}
                          >
                            <div className="dash-result-head">
                              <span className="dash-result-title">{r.artefact.title}</span>
                              <VisibilityLabel a={r.artefact} />
                              <span className="dash-time">{relativeTime(r.artefact.updated_at)}</span>
                              <span className="dash-ver">v{r.artefact.current_version}</span>
                            </div>
                            {r.artefact.description && <div className="dash-result-desc">{r.artefact.description}</div>}
                            <SearchSnippet segments={r.snippet} />
                          </article>
                        </li>
                      ))}
                    </ul>
                  )}
                  {serverSearch?.next && (
                    <button className="dash-chip dash-more" onClick={loadMoreResults}>Load more results</button>
                  )}
                </section>
              ) : filteredArtefacts.length === 0 ? (
                <div className="dash-empty">
                  <Sparkles size={26} className="dash-empty-icon" />
                  <h3>No artefacts found</h3>
                  <p>
                    {search
                      ? 'No results match your filters.'
                      : nav === 'public'
                        ? 'None of your artefacts has anonymous public or organisation access enabled. Enable one from the Sharing tab of an artefact.'
                        : nav === 'shared'
                          ? 'Artefacts explicitly shared with you or your SSO/SAML groups will appear here.'
                          : 'Create an HTML/JS/CSS/SPA artefact or generate one through the MCP server.'}
                  </p>
                  {nav === 'mine' && !search && (
                    <div className="dash-empty-actions">
                      <button className="dash-new" onClick={() => setShowCreateModal(true)}>
                        <Plus size={16} /> Create an artefact
                      </button>
                      <button
                        className="dash-chip"
                        onClick={() => void addExamples()}
                        disabled={addingExamples || ensuringExamples}
                        data-testid="empty-add-examples"
                      >
                        <Sparkles size={13} /> Add examples
                      </button>
                    </div>
                  )}
                </div>
              ) : viewMode === 'grid' ? (
                <div className="dash-grid">
                  {filteredArtefacts.map((a) => {
                    const hasBroadAccess = a.public_access !== 'none' || a.org_access !== 'none';
                    const canEdit = a.role === 'editor' || a.role === 'owner';
                    const thumb = thumbFor(a);
                    return (
                      <article key={a.id} className="dash-card" onClick={() => openIsolatedTab(a.id)}>
                        <div className="dash-thumb" style={{ '--thumb-tint': `var(${thumb.tint})` } as React.CSSProperties}>
                          <ThumbLayout layout={thumb.layout} />
                          {a.db_enabled && (
                            <span className="dash-db-badge"><Database size={11} /> DB</span>
                          )}
                          <div className="dash-thumb-actions">
                            {hasBroadAccess && (
                              <button
                                className="dash-thumb-btn"
                                onClick={(e) => copyShareLink(e, a)}
                                title={a.public_access !== 'none' ? 'Copy public link' : 'Copy organisation (SSO) link'}
                                aria-label={a.public_access !== 'none' ? 'Copy public link' : 'Copy organisation (SSO) link'}
                              >
                                <Copy size={14} />
                              </button>
                            )}
                            <button
                              className="dash-thumb-btn"
                              onClick={(e) => openInStudio(e, a.id)}
                              title="Open in the editing studio"
                              aria-label={canEdit ? 'Edit' : 'Studio'}
                            >
                              <Pencil size={14} />
                            </button>
                          </div>
                        </div>
                        <div className="dash-card-info">
                          <div className="dash-card-title">{a.title}</div>
                          <div className="dash-card-meta">
                            {a.origin?.project && <ProjectChip name={a.origin.project} onSelect={selectProject} />}
                            <VisibilityLabel a={a} />
                            <span aria-hidden="true">·</span>
                            <span className="dash-time">{relativeTime(a.updated_at)}</span>
                            <span className="dash-ver">v{a.current_version}</span>
                          </div>
                        </div>
                      </article>
                    );
                  })}
                </div>
              ) : (
                <div className="dash-table-wrap">
                  <table className="list-table dash-table">
                    <thead>
                      <tr>
                        <th>Title</th>
                        <th>Visibility</th>
                        <th>Role</th>
                        <th>Version</th>
                        <th>Database</th>
                        <th>Updated</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      {filteredArtefacts.map((a) => {
                        const hasBroadAccess = a.public_access !== 'none' || a.org_access !== 'none';
                        const canEdit = a.role === 'editor' || a.role === 'owner';
                        return (
                          <tr key={a.id} onClick={() => openIsolatedTab(a.id)}>
                            <td>
                              <div className="dash-row-title">
                                {a.title}
                                {a.origin?.project && (
                                  <>
                                    {' '}
                                    <ProjectChip name={a.origin.project} onSelect={selectProject} />
                                  </>
                                )}
                              </div>
                              {a.description && <div className="dash-row-desc">{a.description}</div>}
                            </td>
                            <td><VisibilityLabel a={a} /></td>
                            <td className="dash-muted">{a.role}</td>
                            <td className="dash-mono">v{a.current_version}</td>
                            <td>
                              {a.db_enabled
                                ? <span className="dash-vis"><Database size={12} /> Active</span>
                                : <span className="dash-muted">—</span>}
                            </td>
                            <td className="dash-muted">{relativeTime(a.updated_at)}</td>
                            <td>
                              <div className="dash-row-actions">
                                {hasBroadAccess && (
                                  <button className="dash-row-btn" onClick={(e) => copyShareLink(e, a)} title="Copy link">
                                    <Copy size={13} /> Link
                                  </button>
                                )}
                                <button
                                  className="dash-row-btn"
                                  onClick={(e) => openInStudio(e, a.id)}
                                  title="Open in the editing studio"
                                >
                                  <Pencil size={13} /> {canEdit ? 'Edit' : 'Studio'}
                                </button>
                              </div>
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          </>
        )}
      </main>

      {showCreateModal && (
        <CreateModal
          folders={folders}
          defaultFolder={selectedFolder}
          onClose={() => setShowCreateModal(false)}
          onCreated={async (created) => {
            setShowCreateModal(false);
            await loadWorkspace();
            setSelectedId(created.artefact.id);
            setDetail(created);
            setRoute({ mode: 'edit', artefactId: created.artefact.id });
            window.history.pushState({ mode: 'edit', artefactId: created.artefact.id }, '', `/edit/a/${created.artefact.id}`);
            notify(`Artefact "${created.artefact.title}" created`, 'ok');
          }}
        />
      )}

      {deletingFolder && (
        <DeleteFolderModal
          folder={deletingFolder}
          folders={folders}
          onClose={() => setDeletingFolder(null)}
          onDeleted={async (withContents, count) => {
            const f = deletingFolder;
            setDeletingFolder(null);
            if (selectedFolder === f.id) setSelectedFolder(null);
            await loadWorkspace();
            notify(
              withContents && count > 0
                ? `Folder "${f.name}" deleted, ${count} artefact${count > 1 ? 's' : ''} moved to the trash`
                : `Folder "${f.name}" deleted`,
              'ok',
            );
          }}
        />
      )}

      {toastStack}
    </div>
  );
}
