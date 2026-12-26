// Self-contained entry point for the Excalidraw engine served from the CDN host.
//
// React is bundled here on purpose: the platform's import map aliases `react` and
// `react-dom` to Preact compat for every other template and for the TSX build.
// Bundling the real React 19 keeps those aliases untouched while giving Excalidraw
// the peer dependency version it declares (^17 || ^18 || ^19).
//
// Everything is emitted as ESM with no bare specifiers left, so the artefact loads
// it with a single dynamic import() and no import-map entry is needed.
export { default as React } from 'react';
export { createRoot } from 'react-dom/client';
export {
  Excalidraw,
  MainMenu,
  WelcomeScreen,
  Footer,
  LiveCollaborationTrigger,
  FONT_FAMILY,
  THEME,
  CaptureUpdateAction,
  convertToExcalidrawElements,
  exportToBlob,
  exportToCanvas,
  exportToSvg,
  getSceneVersion,
  getVisibleSceneBounds,
  restore,
  restoreAppState,
  restoreElements,
  sceneCoordsToViewportCoords,
  serializeAsJSON,
  viewportCoordsToSceneCoords,
  zoomToFitBounds,
} from '@excalidraw/excalidraw';

// Replaced at build time by tools/cdnlibs/build.mjs (esbuild `define`).
export const EXCALIDRAW_VERSION = __EXCALIDRAW_VERSION__;
