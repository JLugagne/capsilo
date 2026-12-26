import '../styles/studio.css';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Activity,
  ArrowLeft,
  Building2,
  ChevronDown,
  Crosshair,
  Database,
  ExternalLink,
  FileCode2,
  Files,
  Fingerprint,
  Globe,
  History,
  Image as ImageIcon,
  Pencil,
  Search,
  Wand2,
  Lock,
  MapPin,
  MessageSquare,
  PanelRight,
  Plus,
  Quote,
  RefreshCw,
  Save,
  Settings,
  Share2,
  Terminal,
  Trash2,
  Upload,
} from 'lucide-react';
import {
  api,
  ArtefactDetail,
  ArtefactSummary,
  CommentAnchor,
  CommentItem,
  DocDBStats,
  DocumentItem,
  FileItem,
  Folder,
  Page,
  Share,
  User,
  Version,
} from '../api';
import { CodeEditor } from './CodeEditor';
import { DocDBRulesPanel } from './DocDBRulesPanel';
import { VisitorFilesPanel } from './VisitorFilesPanel';
import { CommentsPanel } from './CommentsPanel';
import { SandboxedArtefactFrame } from './SandboxedArtefactFrame';
import { VersionsPanel } from './VersionsPanel';
import { ActivityPanel } from './ActivityPanel';
import { SharingPanel } from './SharingPanel';
import { ConsolePanel } from './ConsolePanel';
import { HeaderMenu } from './HeaderMenu';
import { FindInFiles } from './FindInFiles';
import { validateFilePath } from '../utils/filePath';
import { formatParserFor, formatSource } from '../utils/formatCode';
import { appendConsoleEntries, ConsoleEntry } from '../utils/consoleRelay';
import { BinaryImagePreview, isPreviewableImage } from './BinaryImagePreview';
import { PageTabs } from './PageTabs';
import { PagesPanel } from './PagesPanel';
import { ProvenancePanel } from './ProvenancePanel';
import { TemplateUpdateBanner } from './TemplateUpdateBanner';
import { commentPageSlug, commentsOfPage, defaultPage, pageOfPath, usablePages } from '../utils/pages';
import { useDocumentTitle } from '../utils/useDocumentTitle';

type StudioLayout = 'code' | 'split' | 'preview';
type InspectorTab = 'comments' | 'pages' | 'shares' | 'db' | 'files' | 'history' | 'activity' | 'console' | 'provenance' | 'settings';

const MAX_IMAGE_UPLOAD_BYTES = 5 * 1024 * 1024;
const SPLIT_STORAGE_KEY = 'capsilo_studio_split_pct';
const INSPECTOR_WIDTH_KEY = 'capsilo_studio_inspector_width';
const INSPECTOR_DEFAULT_WIDTH = 360;
const INSPECTOR_WIDE_DEFAULT_WIDTH = 440;
const INSPECTOR_MIN_WIDTH = 260;
const INSPECTOR_MAX_WIDTH = 720;
const INSPECTOR_MIN_MAIN_WIDTH = 360;
const INSPECTOR_KEY_STEP = 16;
const WIDE_INSPECTOR_TABS: readonly InspectorTab[] = ['shares', 'db', 'files', 'console'];

function isWideInspectorTab(tab: InspectorTab): boolean {
  return WIDE_INSPECTOR_TABS.includes(tab);
}

function defaultInspectorWidth(tab: InspectorTab): number {
  return isWideInspectorTab(tab) ? INSPECTOR_WIDE_DEFAULT_WIDTH : INSPECTOR_DEFAULT_WIDTH;
}

function loadInitialInspectorWidth(): { width: number; custom: boolean } {
  try {
    const raw = parseFloat(localStorage.getItem(INSPECTOR_WIDTH_KEY) || '');
    if (!Number.isNaN(raw) && raw >= INSPECTOR_MIN_WIDTH && raw <= INSPECTOR_MAX_WIDTH) {
      return { width: raw, custom: true };
    }
  } catch {
    // ignore storage errors
  }
  return { width: INSPECTOR_DEFAULT_WIDTH, custom: false };
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

function loadInitialSplit(): number {
  try {
    const raw = parseFloat(localStorage.getItem(SPLIT_STORAGE_KEY) || '');
    if (!Number.isNaN(raw) && raw >= 22 && raw <= 78) return raw;
  } catch {
    // ignore storage errors
  }
  return 52;
}

function languageLabel(path: string): string {
  const lower = path.toLowerCase();
  if (/\.(html?|svg|xml)$/.test(lower)) return 'HTML';
  if (lower.endsWith('.css')) return 'CSS';
  if (/\.(m?js|jsx)$/.test(lower)) return 'JavaScript';
  if (/\.(tsx?)$/.test(lower)) return 'TypeScript';
  if (/\.(json|webmanifest|map)$/.test(lower)) return 'JSON';
  if (lower.endsWith('.md')) return 'Markdown';
  return 'Text';
}

export function ArtefactStudio({
  detail,
  currentUser,
  folders,
  onBack,
  onReload,
  onDeleted,
  onOpenVersion,
  page,
  onPageChange,
  onProjectSelect,
  notify,
}: {
  detail: ArtefactDetail;
  currentUser: User;
  folders: Folder[];
  onBack: () => void;
  onReload: () => Promise<void>;
  onDeleted: () => void;
  /** Opens the read-only pinned view of a version (`/a/<id>?v=<n>`). */
  onOpenVersion: (version: number) => void;
  /** Page slug from the route (`/edit/a/<id>/p/<slug>`); undefined: the default page. */
  page?: string;
  /** Selects the previewed page: undefined is the default page. */
  onPageChange?: (slug: string | undefined) => void;
  /** Opens the dashboard filtered on a project. */
  onProjectSelect?: (name: string) => void;
  notify: (msg: string, kind?: 'ok' | 'error') => void;
}) {
  const { artefact } = detail;
  useDocumentTitle(artefact.title);
  const pages = useMemo(() => usablePages(detail.pages), [detail.pages]);
  const fallbackPage = defaultPage(pages);
  const currentPage = pages.find((p) => p.slug === page) ?? fallbackPage;
  const currentSlug = currentPage?.slug ?? '';
  const multiPage = pages.length > 1;
  const canEdit = artefact.role === 'editor' || artefact.role === 'owner';
  const canContribute = artefact.role !== 'read';
  const isOwner = artefact.role === 'owner';
  const folderName = artefact.folder_id ? folders.find((f) => f.id === artefact.folder_id)?.name : undefined;

  const [layoutState, setLayout] = useState<StudioLayout>(canEdit ? 'split' : 'preview');
  // Viewers never get the Code / Split layouts: only the sandboxed preview.
  const layout: StudioLayout = canEdit ? layoutState : 'preview';
  const [inspectorOpen, setInspectorOpen] = useState(true);
  const [inspectorTab, setInspectorTab] = useState<InspectorTab>('comments');
  const [{ width: initialInspectorWidth, custom: initialInspectorCustom }] = useState(loadInitialInspectorWidth);
  const [inspectorWidth, setInspectorWidth] = useState<number>(initialInspectorWidth);
  const [resizingInspector, setResizingInspector] = useState(false);
  const inspectorWidthRef = useRef(initialInspectorWidth);
  const inspectorWidthCustom = useRef(initialInspectorCustom);
  const studioMainRef = useRef<HTMLDivElement>(null);
  const [fileDownload, setFileDownload] = useState<{ id: string; name: string; tick: number } | null>(null);
  const [comments, setComments] = useState<CommentItem[]>([]);
  const [annotateMode, setAnnotateMode] = useState<'off' | 'pin' | 'text' | 'element'>('off');
  const [draftAnchor, setDraftAnchor] = useState<CommentAnchor | null>(null);
  const [activeCommentId, setActiveCommentId] = useState<string | null>(null);
  const [focusComment, setFocusComment] = useState<{ id: string; tick: number } | null>(null);
  const [previewReloadTick, setPreviewReloadTick] = useState(0);
  const [consoleEntries, setConsoleEntries] = useState<ConsoleEntry[]>([]);
  const [files, setFiles] = useState<FileItem[]>(detail.files);
  const [activeFile, setActiveFile] = useState<string>(detail.files[0]?.path || 'index.html');
  const [addingFile, setAddingFile] = useState(false);
  const [newFilePath, setNewFilePath] = useState('');
  const [newFileError, setNewFileError] = useState('');
  const [findOpen, setFindOpen] = useState(false);
  const [jumpTo, setJumpTo] = useState<{ line: number; tick: number } | null>(null);
  const [renaming, setRenaming] = useState<string | null>(null);
  const [renameValue, setRenameValue] = useState('');
  const [renameError, setRenameError] = useState('');
  const [formatting, setFormatting] = useState(false);
  const [commitMsg, setCommitMsg] = useState('');
  const [publishing, setPublishing] = useState(false);
  const [hasUnsavedEdits, setHasUnsavedEdits] = useState(false);

  const [splitPct, setSplitPct] = useState<number>(loadInitialSplit);
  const [dragging, setDragging] = useState(false);
  const studioBodyRef = useRef<HTMLDivElement>(null);

  const [versions, setVersions] = useState<Version[]>([]);
  const [shares, setShares] = useState<Share[]>([]);
  const [stats, setStats] = useState<DocDBStats | null>(null);
  const [activeCol, setActiveCol] = useState('notes');
  const [docs, setDocs] = useState<DocumentItem[]>([]);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const prevArtefactId = useRef<string>(artefact.id);

  const selectPage = useCallback(
    (slug: string, list: Page[] = pages) => {
      onPageChange?.(slug === defaultPage(list)?.slug ? undefined : slug);
      setDraftAnchor(null);
      setActiveCommentId(null);
    },
    [onPageChange, pages],
  );

  const pageComments = useMemo(() => commentsOfPage(comments, pages, currentSlug), [comments, pages, currentSlug]);
  const unresolvedComments = pageComments.filter((c) => !c.parent_id && !c.resolved).length;

  const applyInspectorWidth = useCallback((width: number) => {
    const rect = studioMainRef.current?.getBoundingClientRect();
    const available = rect && rect.width > 0 ? rect.width - INSPECTOR_MIN_MAIN_WIDTH : INSPECTOR_MAX_WIDTH;
    const max = Math.max(INSPECTOR_MIN_WIDTH, Math.min(INSPECTOR_MAX_WIDTH, available));
    const next = Math.min(max, Math.max(INSPECTOR_MIN_WIDTH, width));
    inspectorWidthRef.current = next;
    setInspectorWidth(next);
  }, []);

  const persistInspectorWidth = useCallback(() => {
    if (!inspectorWidthCustom.current) return;
    try {
      localStorage.setItem(INSPECTOR_WIDTH_KEY, String(Math.round(inspectorWidthRef.current)));
    } catch {
      // ignore storage errors
    }
  }, []);

  const openInspector = useCallback((t: InspectorTab) => {
    setInspectorTab(t);
    setInspectorOpen(true);
    if (!inspectorWidthCustom.current) applyInspectorWidth(defaultInspectorWidth(t));
  }, [applyInspectorWidth]);

  const selectInspectorTab = useCallback((tab: InspectorTab) => {
    setInspectorTab(tab);
    if (!inspectorWidthCustom.current) applyInspectorWidth(defaultInspectorWidth(tab));
  }, [applyInspectorWidth]);

  const resetInspectorWidth = useCallback(() => {
    inspectorWidthCustom.current = false;
    try {
      localStorage.removeItem(INSPECTOR_WIDTH_KEY);
    } catch {
      // ignore storage errors
    }
    applyInspectorWidth(defaultInspectorWidth(inspectorTab));
  }, [applyInspectorWidth, inspectorTab]);

  const onResizeKeyDown = useCallback((e: React.KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' && e.key !== 'Home' && e.key !== 'End') return;
    e.preventDefault();
    const step = e.shiftKey ? 48 : INSPECTOR_KEY_STEP;
    if (e.key === 'Home') applyInspectorWidth(INSPECTOR_MIN_WIDTH);
    else if (e.key === 'End') applyInspectorWidth(INSPECTOR_MAX_WIDTH);
    else applyInspectorWidth(inspectorWidthRef.current + (e.key === 'ArrowLeft' ? step : -step));
    inspectorWidthCustom.current = true;
    persistInspectorWidth();
  }, [applyInspectorWidth, persistInspectorWidth]);

  useEffect(() => {
    if (!resizingInspector) return;
    const onMove = (e: MouseEvent) => {
      const rect = studioMainRef.current?.getBoundingClientRect();
      if (!rect || rect.width <= 0) return;
      inspectorWidthCustom.current = true;
      applyInspectorWidth(rect.right - e.clientX);
    };
    const onUp = () => {
      setResizingInspector(false);
      persistInspectorWidth();
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
    };
  }, [resizingInspector, applyInspectorWidth, persistInspectorWidth]);

  // The localized-comments drawer of the old UI is now the "comments" inspector tab.
  const commentsDrawerOpen = inspectorOpen && inspectorTab === 'comments';

  useEffect(() => {
    setFiles(detail.files);
    setHasUnsavedEdits(false);
    if (!detail.files.some((f) => f.path === activeFile)) {
      setActiveFile(detail.files[0]?.path || 'index.html');
    }
    if (prevArtefactId.current !== artefact.id) {
      prevArtefactId.current = artefact.id;
      setDraftAnchor(null);
      setActiveCommentId(null);
      setFocusComment(null);
      setAnnotateMode('off');
      setLayout(canEdit ? 'split' : 'preview');
      setInspectorTab('comments');
      if (!inspectorWidthCustom.current) applyInspectorWidth(INSPECTOR_DEFAULT_WIDTH);
    }
  }, [detail, artefact.id, canEdit, applyInspectorWidth]);

  const loadComments = useCallback(async () => {
    try {
      setComments(await api.listComments(artefact.id));
    } catch {
      // ignore
    }
  }, [artefact.id]);

  useEffect(() => {
    loadComments();
  }, [loadComments]);

  const handleFocusComment = useCallback(
    (c: CommentItem) => {
      const target = commentPageSlug(c, pages);
      if (multiPage && target && target !== currentSlug) {
        selectPage(target);
        if (layout === 'code') setLayout('preview');
        setActiveCommentId(c.id);
        return;
      }
      setActiveCommentId(c.id);
      if (c.anchor_data) {
        if (layout === 'code') {
          setLayout('preview');
        }
        openInspector('comments');
        setFocusComment({ id: c.id, tick: Date.now() });
      }
    },
    [layout, openInspector, pages, multiPage, currentSlug, selectPage],
  );

  const refreshPreview = useCallback(() => {
    setPreviewReloadTick((n) => n + 1);
  }, []);

  const showsPreview = layout === 'split' || layout === 'preview';

  useEffect(() => {
    if (layout === 'code' || layout === 'split' || (inspectorOpen && inspectorTab === 'history')) {
      api.listVersions(artefact.id).then(setVersions).catch(() => {});
    }
    if (inspectorOpen && inspectorTab === 'shares' && isOwner) {
      api.listShares(artefact.id).then(setShares).catch(() => {});
    }
    if (inspectorOpen && inspectorTab === 'db' && artefact.db_enabled) {
      api.docDBStats(artefact.id).then((st) => {
        setStats(st);
        const col = st.collections.some((c) => c.name === activeCol)
          ? activeCol
          : (st.collections[0]?.name || activeCol);
        setActiveCol(col);
        return api.listDocs(artefact.id, col).then(setDocs);
      }).catch(() => {});
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [layout, inspectorOpen, inspectorTab, artefact.id, artefact.db_enabled, isOwner]);

  // Draggable resizable splitter between Code and Preview
  useEffect(() => {
    if (!dragging) return;
    const onMove = (e: MouseEvent) => {
      const rect = studioBodyRef.current?.getBoundingClientRect();
      if (!rect || rect.width <= 0) return;
      const pct = ((e.clientX - rect.left) / rect.width) * 100;
      const clamped = Math.min(78, Math.max(22, pct));
      setSplitPct(clamped);
    };
    const onUp = () => {
      setDragging(false);
      try {
        localStorage.setItem(SPLIT_STORAGE_KEY, String(Math.round(splitPct)));
      } catch {
        // ignore
      }
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
      document.body.style.cursor = '';
      document.body.style.userSelect = '';
    };
  }, [dragging, splitPct]);

  const publish = useCallback(async () => {
    if (!canEdit || publishing) return;
    setPublishing(true);
    try {
      await api.publishVersion(artefact.id, {
        mode: 'replace',
        message: commitMsg.trim() || `Version v${artefact.current_version + 1}`,
        files: files.filter((f) => !f.generated_from),
      });
      setCommitMsg('');
      setHasUnsavedEdits(false);
      await onReload();
      setVersions(await api.listVersions(artefact.id));
      notify(`Version v${artefact.current_version + 1} published (live-reload WebSocket sent)`, 'ok');
    } catch (e) {
      notify((e as Error).message, 'error');
    } finally {
      setPublishing(false);
    }
  }, [canEdit, publishing, artefact.id, artefact.current_version, commitMsg, files, onReload, notify]);

  const openIsolatedTab = () => {
    const suffix = currentPage && currentPage.slug !== fallbackPage?.slug ? `/p/${currentPage.slug}` : '';
    window.open(`/a/${artefact.id}${suffix}`, '_blank', 'noopener,noreferrer');
  };

  const pageDirPrefix = currentPage && currentPage.dir !== '' ? `${currentPage.dir}/` : '';

  const fileGroups = useMemo(() => {
    const grouped = pages.length > 1 || pages.some((p) => p.dir !== '');
    if (!grouped) return [{ page: undefined as Page | undefined, prefix: '', files }];
    const out = pages.map((p) => ({ page: p as Page | undefined, prefix: p.dir === '' ? '' : `${p.dir}/`, files: [] as FileItem[] }));
    const other = { page: undefined as Page | undefined, prefix: '', files: [] as FileItem[] };
    for (const f of files) {
      const owner = pageOfPath(f.path, pages);
      const g = owner ? out.find((x) => x.page?.slug === owner.slug) : undefined;
      (g ?? other).files.push(f);
    }
    return other.files.length > 0 ? [...out, other] : out;
  }, [files, pages]);

  const handleImageUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    if (file.size > MAX_IMAGE_UPLOAD_BYTES) {
      notify('Image too large (5 MB max).', 'error');
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      const res = String(reader.result || '');
      const b64 = res.includes(',') ? res.split(',')[1] : res;
      const p = `${pageDirPrefix}assets/${file.name.replace(/[^a-zA-Z0-9._-]/g, '_')}`;
      setFiles((prev) => [...prev.filter((x) => x.path !== p), { path: p, mime_type: file.type, is_binary: true, content_base64: b64 }]);
      setActiveFile(p);
      setHasUnsavedEdits(true);
      notify(`Asset ${p} added (publish to save)`, 'ok');
    };
    reader.readAsDataURL(file);
  };

  const curFile = files.find((f) => f.path === activeFile);

  const startRename = (path: string) => {
    setRenaming(path);
    setRenameValue(path);
    setRenameError('');
  };

  const applyRename = () => {
    if (!renaming) return;
    const res = validateFilePath(renameValue, files.map((f) => f.path), renaming);
    if ('error' in res) {
      setRenameError(res.error);
      return;
    }
    if (res.path !== renaming) {
      setFiles((prev) => prev.map((f) => (f.path === renaming ? { ...f, path: res.path, ...(f.is_binary ? {} : { mime_type: undefined }) } : f)));
      if (activeFile === renaming) setActiveFile(res.path);
      setHasUnsavedEdits(true);
    }
    setRenaming(null);
  };

  const formatCurrent = async () => {
    if (!curFile || curFile.is_binary || curFile.generated_from || formatting) return;
    setFormatting(true);
    try {
      const out = await formatSource(curFile.path, curFile.content || '');
      if (out !== (curFile.content || '')) {
        setFiles((prev) => prev.map((x) => (x.path === curFile.path ? { ...x, content: out } : x)));
        setHasUnsavedEdits(true);
      }
    } catch (e) {
      notify(`Format failed: ${(e as Error).message}`, 'error');
    } finally {
      setFormatting(false);
    }
  };

  const openMatch = (path: string, line: number) => {
    setActiveFile(path);
    setJumpTo({ line, tick: Date.now() });
  };

  const renderCodeEditor = () => (
    <div
      className="studio-code"
      onKeyDown={(e) => {
        if ((e.ctrlKey || e.metaKey) && e.shiftKey && e.key.toLowerCase() === 'f') {
          e.preventDefault();
          setFindOpen(true);
        }
      }}
    >
      <div className="studio-ftabs">
        <div className="studio-ftabs-list">
          {fileGroups.map((g) => (
            <React.Fragment key={g.page?.slug ?? '__other'}>
          {fileGroups.length > 1 && (
            g.page ? (
              <button
                type="button"
                className={`studio-fgroup ${g.page.slug === currentSlug ? 'is-current' : ''}`}
                title={`${g.page.title}: ${g.page.dir === '' ? 'root page' : `${g.page.dir}/`} (preview this page)`}
                onClick={() => selectPage(g.page!.slug)}
                data-testid="file-group"
              >
                {g.page.title || g.page.slug}
              </button>
            ) : (
              <span className="studio-fgroup" title="Files outside every page directory">other</span>
            )
          )}
          {g.files.map((f) => (
            <span key={f.path} className={`studio-ftab ${activeFile === f.path ? 'active' : ''}`}>
              <button type="button" className="studio-ftab-btn" onClick={() => setActiveFile(f.path)} title={f.path}>
                {f.is_binary ? <ImageIcon size={13} /> : <FileCode2 size={13} />}
                <span className="studio-ftab-label">{g.prefix && f.path.startsWith(g.prefix) ? f.path.slice(g.prefix.length) : f.path}</span>
                {f.generated_from && (
                  <span className="studio-ftab-generated" title={`Built from ${f.generated_from} on publish`}>
                    built
                  </span>
                )}
              </button>
              {canEdit && !f.generated_from && (
                <button
                  type="button"
                  className="studio-ftab-x"
                  title="Rename or move file"
                  aria-label={`Rename ${f.path}`}
                  data-testid="rename-file"
                  onClick={() => startRename(f.path)}
                >
                  <Pencil size={12} />
                </button>
              )}
              {canEdit && files.length > 1 && !f.generated_from && (
                <button
                  type="button"
                  className="studio-ftab-x"
                  title="Delete file"
                  aria-label="Delete file"
                  onClick={() => {
                    const idx = files.findIndex((x) => x.path === f.path);
                    const next = files.filter((x) => x.path !== f.path);
                    setFiles(next);
                    if (activeFile === f.path) {
                      setActiveFile(next[Math.min(idx, next.length - 1)]?.path || 'index.html');
                    }
                    setHasUnsavedEdits(true);
                  }}
                >
                  <Trash2 size={12} />
                </button>
              )}
            </span>
          ))}
            </React.Fragment>
          ))}
        </div>
        <div className="studio-ftabs-actions">
          <button type="button" className="studio-code-btn" title="Find in files (Ctrl+Shift+F)" aria-label="Find in files" data-testid="find-toggle" onClick={() => setFindOpen((v) => !v)}>
            <Search size={14} />
          </button>
          {canEdit && curFile && !curFile.is_binary && !curFile.generated_from && formatParserFor(curFile.path) && (
            <button type="button" className="studio-code-btn" title="Format with Prettier" aria-label="Format" data-testid="format-file" disabled={formatting} onClick={formatCurrent}>
              <Wand2 size={14} />
            </button>
          )}
        </div>
        {canEdit && (
          <div className="studio-ftabs-actions">
            <button
              type="button"
              className="studio-code-btn"
              title={pageDirPrefix ? `New file in ${pageDirPrefix}` : 'New file'}
              aria-label="New file"
              onClick={() => {
                setAddingFile((v) => !v);
                setNewFilePath(pageDirPrefix);
                setNewFileError('');
              }}
            >
              <Plus size={14} />
            </button>
            <label className="studio-code-btn" title="Import an image">
              <Upload size={14} />
              <input type="file" accept="image/*" hidden onChange={handleImageUpload} aria-label="Import an image" />
            </label>
          </div>
        )}
      </div>

      {findOpen && <FindInFiles files={files} onOpen={openMatch} onClose={() => setFindOpen(false)} />}

      {renaming && (
        <form
          className="studio-rename"
          data-testid="rename-form"
          onSubmit={(e) => {
            e.preventDefault();
            applyRename();
          }}
        >
          <input
            className="studio-code-input mono"
            value={renameValue}
            onChange={(e) => {
              setRenameValue(e.target.value);
              setRenameError('');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setRenaming(null);
            }}
            aria-label="New file path"
            data-testid="rename-input"
            autoFocus
          />
          {renameError && (
            <span className="studio-rename-error" role="alert">
              {renameError}
            </span>
          )}
        </form>
      )}

      {addingFile && (
        <form
          className="studio-newfile"
          onSubmit={(e) => {
            e.preventDefault();
            const res = validateFilePath(newFilePath, files.map((f) => f.path), '');
            if ('error' in res) {
              setNewFileError(res.error);
              return;
            }
            setFiles((prev) => [...prev, { path: res.path, content: '' }]);
            setHasUnsavedEdits(true);
            setActiveFile(res.path);
            setNewFilePath('');
            setNewFileError('');
            setAddingFile(false);
          }}
        >
          <input
            className="studio-code-input mono"
            value={newFilePath}
            onChange={(e) => {
              setNewFilePath(e.target.value);
              setNewFileError('');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                setAddingFile(false);
                setNewFileError('');
              }
            }}
            placeholder={`${pageDirPrefix}utils.js`}
            autoFocus
          />
          {newFileError && (
            <span className="studio-rename-error" role="alert">
              {newFileError}
            </span>
          )}
        </form>
      )}

      {curFile?.generated_from && (
        <div className="studio-generated-note" role="note" data-testid="generated-note">
          Generated from {curFile.generated_from} when you publish. This file is read-only: edit the source instead.
        </div>
      )}

      <div className="studio-editor">
        {curFile ? (
          curFile.is_binary ? (
            <div className="studio-binary">
              <span className="studio-binary-mime mono">{curFile.mime_type}</span>
              {curFile.content_base64 && isPreviewableImage(curFile.mime_type) && (
                <BinaryImagePreview mimeType={curFile.mime_type} contentBase64={curFile.content_base64} alt={curFile.path} />
              )}
            </div>
          ) : (
            <CodeEditor
              filePath={curFile.path}
              value={curFile.content || ''}
              readOnly={!canEdit || Boolean(curFile.generated_from)}
              onChange={(val) => {
                setFiles((prev) => prev.map((x) => (x.path === curFile.path ? { ...x, content: val } : x)));
                setHasUnsavedEdits(true);
              }}
              onSave={canEdit ? publish : undefined}
              jumpTo={jumpTo}
            />
          )
        ) : null}
      </div>

      {canEdit && (
        <div className="studio-commit">
          <input
            className="studio-code-input"
            value={commitMsg}
            onChange={(e) => setCommitMsg(e.target.value)}
            placeholder="Version message (⌘S / Ctrl+S to publish & live-reload)…"
          />
          <button type="button" className="studio-publish" onClick={publish} disabled={publishing}>
            <Save size={13} /> {publishing ? 'Publishing…' : `Publish v${artefact.current_version + 1}`}
            {hasUnsavedEdits && <span className="studio-dirty-dot" aria-hidden="true" />}
          </button>
        </div>
      )}

      <div className="studio-statusline mono">
        <span>{curFile ? (curFile.is_binary ? curFile.mime_type : `${languageLabel(curFile.path)} · UTF-8`) : ''}</span>
        <span>{canEdit ? '⌘S publish' : 'Read-only'}</span>
      </div>
    </div>
  );

  const annotateToggle = (mode: 'pin' | 'text' | 'element') => {
    const next = annotateMode === mode ? 'off' : mode;
    setAnnotateMode(next);
    if (next !== 'off') openInspector('comments');
  };

  const inspectorTabs: { id: InspectorTab; label: string; icon: React.ReactNode; badge?: number; show: boolean }[] = [
    { id: 'comments', label: 'Comments', icon: <MessageSquare size={13} />, badge: comments.filter((c) => !c.parent_id).length, show: true },
    { id: 'pages', label: 'Pages', icon: <Files size={13} />, badge: multiPage ? pages.length : undefined, show: canEdit || multiPage },
    { id: 'shares', label: 'Sharing', icon: <Share2 size={13} />, show: isOwner },
    { id: 'db', label: 'DocumentDB', icon: <Database size={13} />, show: true },
    { id: 'files', label: 'Visitor files', icon: <Upload size={13} />, show: canEdit },
    { id: 'history', label: 'History', icon: <History size={13} />, show: true },
    { id: 'activity', label: 'Activity', icon: <Activity size={13} />, show: isOwner },
    {
      id: 'console',
      label: 'Console',
      icon: <Terminal size={13} />,
      badge: consoleEntries.filter((e) => e.level === 'error' || e.level === 'csp').length,
      show: canEdit,
    },
    { id: 'provenance', label: 'Provenance', icon: <Fingerprint size={13} />, show: Boolean(artefact.origin) },
    { id: 'settings', label: 'Settings', icon: <Settings size={13} />, show: isOwner },
  ];

  return (
    <div className="studio-root">
      <header className="studio-topbar">
        <button type="button" className="studio-iconbtn" aria-label="Back" title="Back" onClick={onBack}>
          <ArrowLeft size={16} />
        </button>

        <div className="studio-crumb">
          {folderName && (
            <>
              <span className="studio-crumb-folder">{folderName}</span>
              <span className="studio-crumb-sep" aria-hidden="true">/</span>
            </>
          )}
          <strong className="studio-title">{artefact.title}</strong>
          <button
            type="button"
            className="studio-version mono"
            onClick={() => openInspector('history')}
            title="Version history"
          >
            v{artefact.current_version}
            <ChevronDown size={12} aria-hidden="true" />
          </button>
          {canEdit && (
            <span className={`studio-save ${hasUnsavedEdits ? 'is-dirty' : ''}`}>
              <span className="studio-save-dot" aria-hidden="true" />
              {hasUnsavedEdits ? 'Unsaved changes' : 'Saved'}
            </span>
          )}
          <span className="studio-role mono">{artefact.role}</span>
          {artefact.public_access !== 'none' && (
            <span className="studio-vis studio-vis-public" title="Anonymous public link active">
              <Globe size={12} /> Public · {artefact.public_access}
            </span>
          )}
          {artefact.org_access !== 'none' && (
            <span className="studio-vis studio-vis-org" title="Accessible to the whole SSO organization">
              <Building2 size={12} /> Org · {artefact.org_access}
            </span>
          )}
        </div>

        {canEdit && (
          <div className="studio-layout" role="group" aria-label="Layout">
            <button type="button" className={`studio-layout-btn ${layout === 'code' ? 'active' : ''}`} aria-pressed={layout === 'code'} onClick={() => setLayout('code')}>
              Code
            </button>
            <button type="button" className={`studio-layout-btn ${layout === 'split' ? 'active' : ''}`} aria-pressed={layout === 'split'} onClick={() => setLayout('split')}>
              Split
            </button>
            <button type="button" className={`studio-layout-btn ${layout === 'preview' ? 'active' : ''}`} aria-pressed={layout === 'preview'} onClick={() => setLayout('preview')}>
              Preview
            </button>
          </div>
        )}

        <div className="studio-actions">
          <button
            type="button"
            className={`studio-iconbtn ${inspectorOpen ? 'active' : ''}`}
            aria-label="Toggle inspector"
            title="Toggle inspector"
            aria-pressed={inspectorOpen}
            onClick={() => setInspectorOpen((v) => !v)}
          >
            <PanelRight size={16} />
          </button>
          <button type="button" className="studio-primary" onClick={openIsolatedTab}>
            <ExternalLink size={14} /> Open isolated
          </button>
        </div>
      </header>

      <TemplateUpdateBanner
        artefactId={artefact.id}
        version={artefact.current_version}
        canEdit={canEdit}
        blocked={hasUnsavedEdits}
        onApplied={async () => {
          await onReload();
          setVersions(await api.listVersions(artefact.id));
        }}
        notify={notify}
      />

      <div className={`studio-main${resizingInspector ? ' is-resizing' : ''}`} ref={studioMainRef}>
        {/* Single persistent preview tree for both Split & Preview (zero ticket replay on toggle!) */}
        <div className="studio-body" ref={studioBodyRef}>
          {layout === 'split' && (
            <>
              <div className="studio-pane studio-pane-code" style={{ flex: 'none', width: `${splitPct}%` }}>
                {renderCodeEditor()}
              </div>
              <div
                className={`split-handle ${dragging ? 'dragging' : ''}`}
                title="Drag to resize · Double-click for 50/50"
                onMouseDown={() => setDragging(true)}
                onDoubleClick={() => {
                  setSplitPct(50);
                  try { localStorage.setItem(SPLIT_STORAGE_KEY, '50'); } catch { /* ignore */ }
                }}
              />
            </>
          )}
          {layout === 'code' && <div className="studio-pane studio-pane-code">{renderCodeEditor()}</div>}
          {showsPreview && (
            <div className="studio-pane studio-pane-preview" style={{ flex: 1 }}>
              <div className="studio-toolbar">
                <div className="studio-toolbar-group">
                  <button
                    type="button"
                    className={`studio-tool ${commentsDrawerOpen ? 'active' : ''}`}
                    data-testid="studio-comments-toggle"
                    onClick={() => {
                      const next = !commentsDrawerOpen;
                      if (next) {
                        openInspector('comments');
                        if (annotateMode === 'off') setAnnotateMode('pin');
                      } else {
                        setInspectorOpen(false);
                        setAnnotateMode('off');
                      }
                    }}
                    title="Show / hide located comments"
                  >
                    <MessageSquare size={13} /> Comments
                    {unresolvedComments > 0 && <span className="studio-tool-count">{unresolvedComments}</span>}
                  </button>
                  <HeaderMenu
                    trigger={
                      <>
                        <Crosshair size={13} /> Annotate
                      </>
                    }
                    triggerClassName="studio-tool"
                    testId="studio-annotate-button"
                    title="Add a comment by pinning the page, selecting text or picking an HTML tag"
                    active={annotateMode !== 'off'}
                    align="left"
                  >
                    {(close) => (
                      <>
                        <button
                          type="button"
                          role="menuitemradio"
                          aria-checked={annotateMode === 'pin'}
                          className={`header-menu-item${annotateMode === 'pin' ? ' is-active' : ''}`}
                          data-testid="annotate-pin"
                          title="Click anywhere on the page to pin a comment"
                          onClick={() => {
                            close();
                            annotateToggle('pin');
                          }}
                        >
                          <MapPin size={13} /> Pin to page
                        </button>
                        <button
                          type="button"
                          role="menuitemradio"
                          aria-checked={annotateMode === 'text'}
                          className={`header-menu-item${annotateMode === 'text' ? ' is-active' : ''}`}
                          data-testid="annotate-text"
                          title="Select a word or phrase on the page to comment on it"
                          onClick={() => {
                            close();
                            annotateToggle('text');
                          }}
                        >
                          <Quote size={13} /> Select text
                        </button>
                        <button
                          type="button"
                          role="menuitemradio"
                          aria-checked={annotateMode === 'element'}
                          className={`header-menu-item${annotateMode === 'element' ? ' is-active' : ''}`}
                          data-testid="annotate-element"
                          title="Point and click any HTML tag to comment on it"
                          onClick={() => {
                            close();
                            annotateToggle('element');
                          }}
                        >
                          <Crosshair size={13} /> Pick HTML tag
                        </button>
                      </>
                    )}
                  </HeaderMenu>
                </div>

                <span
                  className="studio-sandbox-label"
                  title="Runs on this artefact's dedicated cross-site origin"
                >
                  <Lock size={12} aria-hidden="true" />
                  Isolated sandbox
                </span>

                <div className="studio-toolbar-group studio-toolbar-end">
                  <div className="url-pill studio-url" title={artefact.render_url}>
                    <span>{artefact.render_url}</span>
                  </div>
                  <button type="button" className="studio-tool studio-tool-icon" onClick={refreshPreview} title="New sandbox session" aria-label="Reload">
                    <RefreshCw size={14} />
                  </button>
                </div>
              </div>
              {multiPage && (
                <PageTabs
                  pages={pages}
                  current={currentSlug}
                  onSelect={(slug) => selectPage(slug)}
                  onAdd={canEdit ? () => openInspector('pages') : undefined}
                  label="Previewed page"
                />
              )}
              <div className="studio-frame" role={multiPage ? 'tabpanel' : undefined} aria-label={multiPage ? currentPage?.title : undefined}>
                <SandboxedArtefactFrame
                  artefactId={artefact.id}
                  title={multiPage && currentPage ? `${artefact.title} · ${currentPage.title}` : artefact.title}
                  authenticated={true}
                  reloadTick={previewReloadTick}
                  pageDir={currentPage && currentPage.slug !== fallbackPage?.slug ? currentPage.dir : ''}
                  onPageLoaded={(slug) => {
                    const target = slug === '' ? fallbackPage : pages.find((p) => p.slug === slug);
                    if (!target) return null;
                    if (target.slug !== currentSlug) selectPage(target.slug);
                    return target.slug === fallbackPage?.slug ? '' : target.dir;
                  }}
                  comments={pageComments}
                  activeCommentId={activeCommentId}
                  hasDraftAnchor={Boolean(draftAnchor)}
                  annotateMode={annotateMode}
                  focusComment={focusComment}
                  onDraftAnchor={(a) => {
                    setDraftAnchor(a);
                    openInspector('comments');
                    if (annotateMode === 'element' || annotateMode === 'pin') {
                      setAnnotateMode('off');
                    }
                  }}
                  onSelectComment={(id) => {
                    setActiveCommentId(id);
                    openInspector('comments');
                  }}
                  onSessionError={(_status, msg) => notify(msg, 'error')}
                  softReload={canEdit}
                  onConsole={canEdit ? (batch) => setConsoleEntries((prev) => appendConsoleEntries(prev, batch)) : undefined}
                  downloadRequest={fileDownload}
                  className="preview-iframe"
                  style={{ pointerEvents: dragging || resizingInspector ? 'none' : 'auto' }}
                />
              </div>
            </div>
          )}
        </div>

        {inspectorOpen && (
          <>
            <div
              className={`inspector-resize-handle${resizingInspector ? ' is-resizing' : ''}`}
              role="separator"
              aria-orientation="vertical"
              aria-label="Resize inspector"
              aria-valuemin={INSPECTOR_MIN_WIDTH}
              aria-valuemax={INSPECTOR_MAX_WIDTH}
              aria-valuenow={Math.round(inspectorWidth)}
              tabIndex={0}
              title="Drag to resize · Double-click to reset"
              onMouseDown={(e) => {
                e.preventDefault();
                setResizingInspector(true);
              }}
              onDoubleClick={resetInspectorWidth}
              onKeyDown={onResizeKeyDown}
            />
            <aside
              className="studio-inspector"
              style={{ '--inspector-width': `${inspectorWidth}px` } as React.CSSProperties}
              aria-label="Inspector"
            >
            <div className="studio-itabs" role="group" aria-label="Inspector panels">
              {inspectorTabs.filter((t) => t.show).map((t) => (
                <button
                  key={t.id}
                  type="button"
                  className={`studio-itab ${inspectorTab === t.id ? 'active' : ''}`}
                  aria-pressed={inspectorTab === t.id}
                  aria-label={t.badge ? `${t.label} (${t.badge})` : t.label}
                  title={t.badge ? `${t.label} (${t.badge})` : t.label}
                  data-testid={`inspector-tab-${t.id}`}
                  onClick={() => selectInspectorTab(t.id)}
                >
                  {t.icon} <span className="studio-itab-label">{t.label}</span>
                  {t.badge ? <span className="studio-itab-badge tabular">{t.badge}</span> : null}
                </button>
              ))}
            </div>
            <div className="studio-ibody">
              {inspectorTab === 'comments' && (
                <CommentsPanel
                  compact
                  artefactId={artefact.id}
                  currentUser={currentUser}
                  role={artefact.role}
                  currentVersion={artefact.current_version}
                  comments={comments}
                  activeCommentId={activeCommentId}
                  draftAnchor={draftAnchor}
                  onClearDraftAnchor={() => setDraftAnchor(null)}
                  onFocusComment={handleFocusComment}
                  suggestedAnchor={`file:${activeFile}`}
                  onChanged={loadComments}
                  notify={notify}
                  pages={pages}
                  currentPage={currentSlug}
                />
              )}

              {inspectorTab === 'pages' && (canEdit || multiPage) && (
                <PagesPanel
                  artefactId={artefact.id}
                  pages={pages}
                  current={currentSlug}
                  canEdit={canEdit}
                  hasUnsavedEdits={hasUnsavedEdits}
                  onSelect={(slug) => selectPage(slug)}
                  onChanged={async (d, select) => {
                    await onReload();
                    if (select) selectPage(select, usablePages(d.pages));
                  }}
                  notify={notify}
                />
              )}

              {inspectorTab === 'provenance' && artefact.origin && (
                <div className="col" style={{ gap: 12 }}>
                  <ProvenancePanel origin={artefact.origin} />
                  {artefact.origin.project && onProjectSelect && (
                    <button type="button" className="btn btn-ghost btn-sm" style={{ alignSelf: 'flex-start' }} onClick={() => onProjectSelect(artefact.origin!.project!)}>
                      Show the artefacts of this project
                    </button>
                  )}
                </div>
              )}

              {inspectorTab === 'history' && (
                <VersionsPanel
                  artefactId={artefact.id}
                  role={artefact.role}
                  currentVersion={artefact.current_version}
                  refreshKey={versions.length}
                  notify={notify}
                  onOpenVersion={onOpenVersion}
                  onRestored={async () => {
                    await onReload();
                    setVersions(await api.listVersions(artefact.id));
                  }}
                />
              )}

              {inspectorTab === 'activity' && isOwner && <ActivityPanel artefactId={artefact.id} notify={notify} />}

              {inspectorTab === 'console' && canEdit && (
                <ConsolePanel entries={consoleEntries} onClear={() => setConsoleEntries([])} />
              )}

              {inspectorTab === 'shares' && isOwner && (
                <SharingPanel
                  artefact={artefact}
                  shares={shares}
                  myGroups={currentUser.groups}
                  onChanged={async () => setShares(await api.listShares(artefact.id))}
                  onAccessChanged={onReload}
                  notify={notify}
                />
              )}

              {inspectorTab === 'db' && (
                <DocDBSection
                  artefact={artefact}
                  isOwner={isOwner}
                  canContribute={canContribute}
                  stats={stats}
                  activeCol={activeCol}
                  docs={docs}
                  onSelectCol={async (c) => {
                    setActiveCol(c);
                    setDocs(await api.listDocs(artefact.id, c));
                  }}
                  onRefresh={async () => {
                    await onReload();
                    const st = await api.docDBStats(artefact.id);
                    setStats(st);
                    setDocs(await api.listDocs(artefact.id, activeCol));
                  }}
                  notify={notify}
                />
              )}

              {inspectorTab === 'files' && canEdit && (
                <VisitorFilesPanel
                  artefactId={artefact.id}
                  uploadsEnabled={Boolean(artefact.uploads_enabled)}
                  canEdit={canEdit}
                  isOwner={isOwner}
                  onChanged={onReload}
                  onDownload={
                    layout === 'code'
                      ? undefined
                      : (f) => setFileDownload((prev) => ({ id: f.id, name: f.name, tick: (prev?.tick ?? 0) + 1 }))
                  }
                  notify={notify}
                />
              )}

              {inspectorTab === 'settings' && isOwner && (
                <SettingsSection
                  key={`${artefact.id}:${artefact.updated_at}`}
                  artefact={artefact}
                  folders={folders}
                  confirmDelete={confirmDelete}
                  setConfirmDelete={setConfirmDelete}
                  onSaved={async () => { await onReload(); notify('Settings saved', 'ok'); }}
                  onDeleted={onDeleted}
                  notify={notify}
                />
              )}
            </div>
          </aside>
          </>
        )}
      </div>
    </div>
  );
}

function DocDBSection({
  artefact,
  isOwner,
  canContribute,
  stats,
  activeCol,
  docs,
  onSelectCol,
  onRefresh,
  notify,
}: {
  artefact: ArtefactDetail['artefact'];
  isOwner: boolean;
  canContribute: boolean;
  stats: DocDBStats | null;
  activeCol: string;
  docs: DocumentItem[];
  onSelectCol: (c: string) => Promise<void>;
  onRefresh: () => Promise<void>;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [colInput, setColInput] = useState(activeCol);
  const [docId, setDocId] = useState('');
  const [docJSON, setDocJSON] = useState('{\n  "title": "New item"\n}');

  useEffect(() => {
    setColInput(activeCol);
  }, [activeCol]);

  if (!artefact.db_enabled) {
    return (
      <div className="empty-state">
        <Database size={28} className="studio-ic-accent" />
        <h3>PostgreSQL DocumentDB not enabled</h3>
        <p className="subtle" style={{ maxWidth: 400, margin: 0 }}>
          Provision an isolated PostgreSQL schema and a role dedicated exclusively to this artefact, with a size quota enforced by an SQL trigger.
        </p>
        {isOwner && (
          <button
            className="btn btn-primary"
            onClick={async () => {
              try {
                await api.enableDocDB(artefact.id);
                await onRefresh();
                notify('PostgreSQL DocumentDB provisioned', 'ok');
              } catch (e) {
                notify((e as Error).message, 'error');
              }
            }}
          >
            <Database size={14} /> Enable DocumentDB
          </button>
        )}
      </div>
    );
  }

  const pct = stats && stats.max_size_bytes > 0 ? Math.min(100, Math.round((stats.used_bytes / stats.max_size_bytes) * 100)) : 0;
  const barColor = pct > 85 ? 'var(--rose)' : pct > 65 ? 'var(--amber)' : 'var(--accent)';

  const saveDoc = async () => {
    try {
      const targetCol = colInput.trim();
      const parsed = JSON.parse(docJSON);
      await api.putDoc(artefact.id, targetCol, docId.trim() || `doc-${Date.now()}`, parsed);
      setDocId('');
      await onSelectCol(targetCol);
      await onRefresh();
      notify('Document saved', 'ok');
    } catch (e) {
      notify((e as Error).message, 'error');
    }
  };

  return (
    <div className="col" style={{ gap: 16 }}>
      {stats && (
        <div className="panel col" style={{ gap: 12 }}>
          <div className="row between">
            <div className="row">
              <Database size={16} className="studio-ic-accent" />
              <strong>Isolated schema: <code className="studio-code-accent">{stats.schema_name}</code></strong>
            </div>
            <span className="pill tabular">
              {formatBytes(stats.used_bytes)} / {formatBytes(stats.max_size_bytes)} ({pct}%)
            </span>
          </div>
          <div className="progress-track">
            <div className="progress-fill" style={{ width: `${Math.max(2, pct)}%`, background: barColor }} />
          </div>
          <div className="row" style={{ flexWrap: 'wrap' }}>
            {stats.collections.length === 0 ? (
              <span className="subtle">No collections — create your first document below.</span>
            ) : (
              stats.collections.map((c) => (
                <button
                  key={c.name}
                  className={`btn btn-sm ${activeCol === c.name ? 'btn-primary' : ''}`}
                  onClick={() => { setColInput(c.name); onSelectCol(c.name); }}
                >
                  {c.name} <span className="tabular" style={{ opacity: 0.75 }}>({c.count})</span>
                </button>
              ))
            )}
          </div>
        </div>
      )}

      <DocDBRulesPanel
        artefactId={artefact.id}
        isOwner={isOwner}
        knownCollections={stats?.collections.map((c) => c.name) ?? []}
        notify={notify}
      />

      {canContribute && (
        <div className="panel col" style={{ gap: 10 }}>
          <strong>Upsert document JSONB</strong>
          <div className="row">
            <input className="input mono" value={colInput} onChange={(e) => setColInput(e.target.value)} placeholder="collection" style={{ width: 180 }} />
            <input className="input mono" value={docId} onChange={(e) => setDocId(e.target.value)} placeholder="id (auto if empty)" style={{ flex: 1 }} />
            <button className="btn btn-primary" onClick={saveDoc}>
              <Save size={14} /> Save
            </button>
          </div>
          <div style={{ border: '1px solid var(--border)', borderRadius: 8, overflow: 'hidden', height: 180 }}>
            <CodeEditor filePath="document.json" value={docJSON} onChange={setDocJSON} onSave={saveDoc} />
          </div>
        </div>
      )}

      <div className="panel col" style={{ gap: 10 }}>
        <strong>Collection <code className="studio-code-accent">{activeCol}</code> ({docs.length})</strong>
        {docs.length === 0 ? (
          <span className="subtle">No documents in this collection.</span>
        ) : (
          docs.map((d) => (
            <div key={d.id} className="col" style={{ paddingTop: 10, borderTop: '1px solid var(--border)', gap: 6 }}>
              <div className="row between">
                <div className="row">
                  <code className="studio-doc-id">{d.id}</code>
                  <span className="pill tabular">v{d.version}</span>
                </div>
                {canContribute && (
                  <div className="row">
                    <button
                      className="btn btn-ghost btn-sm"
                      onClick={() => {
                        setColInput(d.collection);
                        setDocId(d.id);
                        setDocJSON(JSON.stringify(d.data, null, 2));
                      }}
                    >
                      Edit
                    </button>
                    <button
                      className="btn btn-danger btn-sm"
                      onClick={async () => {
                        try {
                          await api.deleteDoc(artefact.id, d.collection, d.id);
                          await onRefresh();
                          notify('Document deleted', 'ok');
                        } catch (e) {
                          notify((e as Error).message, 'error');
                        }
                      }}
                    >
                      Delete
                    </button>
                  </div>
                )}
              </div>
              <pre className="mono" style={{ margin: 0, padding: 10, borderRadius: 8, background: 'var(--surface-2)', fontSize: 12, overflowX: 'auto', color: 'var(--text-secondary)' }}>
                {JSON.stringify(d.data, null, 2)}
              </pre>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

function SettingsSection({
  artefact,
  folders,
  confirmDelete,
  setConfirmDelete,
  onSaved,
  onDeleted,
  notify,
}: {
  artefact: ArtefactDetail['artefact'];
  folders: Folder[];
  confirmDelete: boolean;
  setConfirmDelete: (v: boolean) => void;
  onSaved: () => Promise<void>;
  onDeleted: () => void;
  notify: (m: string, k?: 'ok' | 'error') => void;
}) {
  const [title, setTitle] = useState(artefact.title);
  const [desc, setDesc] = useState(artefact.description);
  const [folderId, setFolderId] = useState(artefact.folder_id || '');
  const [allowRemix, setAllowRemix] = useState(artefact.allow_remix);
  const [project, setProject] = useState(artefact.origin?.project ?? '');
  const initialQuotaMB = artefact.db_max_size_bytes > 0 ? String(Math.round(artefact.db_max_size_bytes / (1024 * 1024))) : '10';
  const [quotaMB, setQuotaMB] = useState(initialQuotaMB);

  return (
    <div className="col" style={{ gap: 18 }}>
      <form
        className="panel col"
        style={{ gap: 12 }}
        onSubmit={async (e) => {
          e.preventDefault();
          try {
            await api.updateMetadata(artefact.id, {
              title: title.trim(),
              description: desc.trim(),
              folder_id: folderId || null,
              db_max_size_bytes: quotaMB !== initialQuotaMB ? Math.round(parseFloat(quotaMB || '10') * 1024 * 1024) : undefined,
              allow_remix: allowRemix,
              ...(project.trim() !== (artefact.origin?.project ?? '') ? { project: project.trim() } : {}),
            });
            await onSaved();
          } catch (ex) {
            notify((ex as Error).message, 'error');
          }
        }}
      >
        <h3>Metadata &amp; Organization</h3>
        {artefact.forked_from && (
          <p className="subtle" style={{ margin: 0, fontSize: 12 }}>
            Forked from <a href={`/a/${artefact.forked_from}`}>another artefact</a>
          </p>
        )}
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Title</span>
          <input className="input" value={title} onChange={(e) => setTitle(e.target.value)} required />
        </label>
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Description</span>
          <input className="input" value={desc} onChange={(e) => setDesc(e.target.value)} />
        </label>
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Folder</span>
          <select className="select" value={folderId} onChange={(e) => setFolderId(e.target.value)}>
            <option value="">Root</option>
            {folders.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
          </select>
        </label>
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Project</span>
          <input
            className="input"
            value={project}
            maxLength={100}
            onChange={(e) => setProject(e.target.value)}
            placeholder="None (groups artefacts across folders)"
            data-testid="settings-project"
          />
        </label>
        <label className="col" style={{ gap: 4 }}>
          <span className="subtle">Data quota (MB)</span>
          <input
            className="input tabular"
            type="number"
            min={1}
            max={100}
            value={quotaMB}
            onChange={(e) => setQuotaMB(e.target.value)}
            style={{ width: 120 }}
            data-testid="settings-data-quota"
          />
          <span className="subtle" style={{ fontSize: 12 }}>
            One budget for the DocumentDB documents and the visitor files together, whether or not the DocumentDB is on.
            Raising it needs room in your storage quota.
          </span>
        </label>
        <label className="row" style={{ gap: 8, alignItems: 'flex-start' }}>
          <input type="checkbox" checked={allowRemix} onChange={(e) => setAllowRemix(e.target.checked)} style={{ marginTop: 3 }} />
          <span className="col" style={{ gap: 2 }}>
            <span>Allow remix</span>
            <span className="subtle" style={{ fontSize: 12 }}>
              Anyone who can view this artefact can fork it into their own space, which gives them its source files.
              Editors can always fork. DocumentDB data, shares and comments are never copied.
            </span>
          </span>
        </label>
        <div className="row" style={{ justifyContent: 'flex-end' }}>
          <button type="submit" className="btn btn-primary"><Save size={14} /> Save</button>
        </div>
      </form>

      <div className="panel col" style={{ borderColor: 'var(--rose)' }}>
        <strong style={{ color: 'var(--rose)' }}>Danger zone</strong>
        <p className="subtle" style={{ margin: 0 }}>
          Moves the artefact to your trash: it disappears for everyone and loses its public link at once. Restore it
          from Trash before it is purged (30 days by default); purging destroys its versions, shares and isolated
          PostgreSQL schema/role.
        </p>
        {!confirmDelete ? (
          <div>
            <button className="btn btn-danger" onClick={() => setConfirmDelete(true)}>
              <Trash2 size={14} /> Delete this artefact
            </button>
          </div>
        ) : (
          <div className="row">
            <button
              className="btn btn-danger"
              onClick={async () => {
                try {
                  await api.deleteArtefact(artefact.id);
                  notify('Artefact moved to the trash', 'ok');
                  onDeleted();
                } catch (ex) {
                  notify((ex as Error).message, 'error');
                }
              }}
            >
              Confirm deletion
            </button>
            <button className="btn btn-ghost" onClick={() => setConfirmDelete(false)}>Cancel</button>
          </div>
        )}
      </div>
    </div>
  );
}
