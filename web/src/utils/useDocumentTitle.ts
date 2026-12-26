import { useEffect } from 'react';

const APP_NAME = 'Capsilo';

/** Keeps the browser tab title in sync with the artefact currently shown. */
export function useDocumentTitle(title?: string | null) {
  useEffect(() => {
    const name = title?.trim();
    document.title = name ? `${name} · ${APP_NAME}` : APP_NAME;
    return () => {
      document.title = APP_NAME;
    };
  }, [title]);
}
