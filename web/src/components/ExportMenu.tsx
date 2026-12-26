import React from 'react';
import { FileDown, Loader2 } from 'lucide-react';
import { ExportFormat } from '../api';
import { HeaderMenu } from './HeaderMenu';
import '../styles/versions.css';

interface ExportMenuProps {
  /** PowerPoint is offered only for decks (presentation pages or pages with section.slide). */
  canPPTX: boolean;
  /** Format being exported, or null when idle. */
  busy: ExportFormat | null;
  onExport: (format: ExportFormat) => void;
}

/** ExportMenu is the viewer toolbar's PDF/PPTX menu, shown to signed-in viewers only. */
export function ExportMenu({ canPPTX, busy, onExport }: ExportMenuProps) {
  return (
    <HeaderMenu
      trigger={
        <>
          {busy ? <Loader2 size={12} className="viewer-export-spin" /> : <FileDown size={12} />}{' '}
          {busy ? <span data-testid="viewer-export-status">Exporting {busy.toUpperCase()}…</span> : 'Export'}
        </>
      }
      title="Export this page as PDF or PowerPoint"
      testId="viewer-export-button"
      disabled={busy !== null}
    >
      {(close) => (
        <>
          <button
            type="button"
            role="menuitem"
            className="header-menu-item"
            data-testid="viewer-export-pdf"
            onClick={() => {
              close();
              onExport('pdf');
            }}
          >
            PDF
            <span className="header-menu-hint">{canPPTX ? 'One page per slide' : 'This page, A4'}</span>
          </button>
          {canPPTX && (
            <button
              type="button"
              role="menuitem"
              className="header-menu-item"
              data-testid="viewer-export-pptx"
              onClick={() => {
                close();
                onExport('pptx');
              }}
            >
              PowerPoint
              <span className="header-menu-hint">.pptx</span>
            </button>
          )}
        </>
      )}
    </HeaderMenu>
  );
}
