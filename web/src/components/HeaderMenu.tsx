import React, { useEffect, useRef, useState } from 'react';
import { ChevronDown } from 'lucide-react';
import '../styles/menu.css';

interface HeaderMenuProps {
  /** Button content shown before the chevron. */
  trigger: React.ReactNode;
  /** Accessible name when the trigger has no visible text. */
  ariaLabel?: string;
  title?: string;
  testId?: string;
  active?: boolean;
  disabled?: boolean;
  hideChevron?: boolean;
  iconOnly?: boolean;
  /** Replaces the default button classes, e.g. for the studio toolbar. */
  triggerClassName?: string;
  align?: 'left' | 'right';
  children: (close: () => void) => React.ReactNode;
}

const MENU_ITEM_SELECTOR = '[role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]';

function enabledMenuItems(root: HTMLElement | null): HTMLElement[] {
  if (!root) return [];
  return Array.from(root.querySelectorAll<HTMLElement>(MENU_ITEM_SELECTOR)).filter(
    (el) => !el.hasAttribute('disabled') && el.getAttribute('aria-disabled') !== 'true',
  );
}

/**
 * Small dropdown menu for toolbars. Supports outside click, Escape, arrow/Home/End
 * keyboard navigation and returns focus to its trigger when closed by keyboard or item
 * selection.
 */
export function HeaderMenu({
  trigger,
  ariaLabel,
  title,
  testId,
  active = false,
  disabled = false,
  hideChevron = false,
  iconOnly = false,
  triggerClassName,
  align = 'right',
  children,
}: HeaderMenuProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    enabledMenuItems(menuRef.current)[0]?.focus();
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        setOpen(false);
        triggerRef.current?.focus();
        return;
      }
      if (e.key === 'Tab') {
        setOpen(false);
        return;
      }
      const items = enabledMenuItems(menuRef.current);
      if (items.length === 0) return;
      const current = items.indexOf(document.activeElement as HTMLElement);
      if (e.key === 'ArrowDown') {
        e.preventDefault();
        items[current < 0 ? 0 : (current + 1) % items.length]?.focus();
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        items[current < 0 ? items.length - 1 : (current - 1 + items.length) % items.length]?.focus();
      } else if (e.key === 'Home') {
        e.preventDefault();
        items[0]?.focus();
      } else if (e.key === 'End') {
        e.preventDefault();
        items[items.length - 1]?.focus();
      }
    };
    window.addEventListener('mousedown', onDown);
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('mousedown', onDown);
      window.removeEventListener('keydown', onKey);
    };
  }, [open]);

  const close = () => {
    setOpen(false);
    triggerRef.current?.focus();
  };

  const triggerClass = triggerClassName
    ? `${triggerClassName} header-menu-trigger${active ? ' active' : ''}`
    : `btn btn-sm header-menu-trigger ${active ? 'btn-primary' : 'btn-ghost'}${iconOnly ? ' is-icon' : ''}`;

  return (
    <div className="header-menu" ref={rootRef}>
      <button
        ref={triggerRef}
        type="button"
        className={triggerClass}
        aria-label={ariaLabel}
        aria-haspopup="menu"
        aria-expanded={open}
        title={title}
        data-testid={testId}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
      >
        {trigger}
        {!hideChevron && <ChevronDown size={11} className="header-menu-chevron" aria-hidden="true" />}
      </button>
      {open && (
        <div
          ref={menuRef}
          className={`header-menu-list${align === 'left' ? ' is-left' : ''}`}
          role="menu"
        >
          {children(close)}
        </div>
      )}
    </div>
  );
}
