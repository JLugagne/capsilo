# Third-party notices for the vendored `@excalidraw/excalidraw@0.18.1` bundle

This file, `LICENSE.txt` and `FONT_LICENSES.md` form the attribution package for the single self-contained ESM bundle served from `cdn.<artefact_host>/libs/excalidraw@0.18.1/` and embedded in the Go binary through `//go:embed libs` in `internal/pkg/cdnlibs/cdnlibs.go`. The bundle is built with esbuild from `@excalidraw/excalidraw@0.18.1`, `react@19.3.1` and `react-dom@19.3.1` (`bundle: true`, `format: 'esm'`, `minify: true`, `legalComments: 'none'`). Because `legalComments: 'none'` strips every licence and copyright comment from the emitted JavaScript, the attribution those notices require is collected here instead of in the bundle.

## What the bundle is

The bundle is a mechanical esbuild transformation of these MIT-, Apache-2.0-, ISC-, CC0-1.0- and (MIT AND Zlib)-licensed packages (together with BSD-3-Clause, 0BSD, Unlicense and (MPL-2.0 OR Apache-2.0) packages, and one package with no licence declared in `package.json` whose shipped licence file is MIT). No source was relicensed: each package keeps the licence it declares in its own `package.json` and `LICENSE` file. The two mechanical source modifications (neutralising the `ASSETS_FALLBACK_URL` third-party font fallback, and switching the deprecated `unload` handler to `pagehide`) are described in the `Source modification` section below. Font binaries and their licences are covered in `FONT_LICENSES.md`.

## Bundled npm packages

The table lists every package version resolved by `npm install --no-audit --no-fund @excalidraw/excalidraw@0.18.1 react@19.3.1 react-dom@19.3.1` and reported by `npm ls --all --json`: **243 package versions covering 220 distinct package names**. Pinned versions and SPDX licence identifiers are read from each installed package `package.json` `license` field (or the legacy `licenses` array where noted); the Copyright/notice column quotes the copyright line from that package `LICENSE*` file when one ships. Where more than one version of a package is installed, each is listed because each is a distinct artefact in the resolved tree.

| Package | Pinned version | Licence | Copyright/notice |
| --- | --- | --- | --- |
| @antfu/install-pkg | 2.1.0 | MIT | `LICENSE`: Copyright (c) 2021 Anthony Fu <https://github.com/antfu> |
| @babel/runtime | 7.29.17 | MIT | `LICENSE`: Copyright (c) 2014-present Sebastian McKenzie and other contributors |
| @braintree/sanitize-url | 6.0.2 | MIT | `LICENSE`: Copyright (c) 2017 Braintree |
| @braintree/sanitize-url | 7.1.2 | MIT | `LICENSE`: Copyright (c) 2017 Braintree |
| @chevrotain/cst-dts-gen | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @chevrotain/gast | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @chevrotain/regexp-to-ast | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @chevrotain/types | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @chevrotain/types | 11.1.2 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @chevrotain/utils | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| @excalidraw/excalidraw | 0.18.1 | MIT | No licence file in the npm tarball; MIT text reproduced in `LICENSE.txt` (Copyright (c) 2020 Excalidraw). |
| @excalidraw/laser-pointer | 1.3.1 | MIT | `LICENSE`: Copyright (c) 2023 Excalidraw |
| @excalidraw/markdown-to-text | 0.1.2 | MIT | `LICENSE`: Copyright (c) 2020 Daniel Esteves |
| @excalidraw/mermaid-to-excalidraw | 2.2.2 | MIT | `LICENSE`: Copyright (c) 2023 Excalidraw |
| @excalidraw/random-username | 1.1.0 | MIT | `LICENSE`: Copyright (c) 2021 dwelle |
| @floating-ui/core | 1.8.0 | MIT | `LICENSE`: Copyright (c) 2021-present Floating UI contributors |
| @floating-ui/dom | 1.8.0 | MIT | `LICENSE`: Copyright (c) 2021-present Floating UI contributors |
| @floating-ui/react-dom | 2.1.9 | MIT | `LICENSE`: Copyright (c) 2021-present Floating UI contributors |
| @floating-ui/utils | 0.2.12 | MIT | `LICENSE`: Copyright (c) 2021-present Floating UI contributors |
| @iconify/types | 2.0.0 | MIT | `license.txt`: Copyright (c) 2021 - 2022 Vjacheslav Trushkin / Iconify OÜ |
| @iconify/utils | 3.1.8 | MIT | `license.txt`: Copyright (c) 2021-PRESENT Vjacheslav Trushkin |
| @mermaid-js/parser | 0.6.3 | MIT | `LICENSE`: Copyright (c) 2023 Yokozuna59 |
| @mermaid-js/parser | 1.2.1 | MIT | `LICENSE`: Copyright (c) 2023 Yokozuna59 |
| @radix-ui/primitive | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/primitive | 1.1.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-arrow | 1.1.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-collection | 1.0.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-compose-refs | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-compose-refs | 1.1.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-context | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-context | 1.1.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-direction | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-dismissable-layer | 1.1.5 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-focus-guards | 1.1.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-focus-scope | 1.1.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-id | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-id | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-popover | 1.1.6 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-popper | 1.2.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-portal | 1.1.4 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-presence | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-presence | 1.1.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-primitive | 1.0.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-primitive | 2.0.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-roving-focus | 1.0.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-slot | 1.0.1 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-slot | 1.1.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-tabs | 1.0.2 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-callback-ref | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-callback-ref | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-controllable-state | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-controllable-state | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-escape-keydown | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-layout-effect | 1.0.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-layout-effect | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-rect | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/react-use-size | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @radix-ui/rect | 1.1.0 | MIT | No copyright notice included in the npm package. |
| @types/d3 | 7.4.3 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-array | 3.2.2 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-axis | 3.0.6 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-brush | 3.0.6 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-chord | 3.0.6 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-color | 3.1.3 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-contour | 3.0.6 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-delaunay | 6.0.4 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-dispatch | 3.0.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-drag | 3.0.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-dsv | 3.0.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-ease | 3.0.2 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-fetch | 3.0.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-force | 3.0.10 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-format | 3.0.4 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-geo | 3.1.1 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-hierarchy | 3.1.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-interpolate | 3.0.4 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-path | 3.1.1 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-polygon | 3.0.2 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-quadtree | 3.0.6 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-random | 3.0.4 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-scale | 4.0.9 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-scale-chromatic | 3.1.0 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-selection | 3.0.14 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-shape | 3.2.0 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-time | 3.0.4 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-time-format | 4.0.3 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-timer | 3.0.2 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-transition | 3.0.9 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/d3-zoom | 3.0.9 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/geojson | 7946.0.16 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @types/trusted-types | 2.0.7 | MIT | `LICENSE`: Copyright (c) Microsoft Corporation. |
| @upsetjs/venn.js | 2.0.0 | MIT | `LICENSE`: Copyright (c) 2013 Ben Frederickson |
| anymatch | 3.1.3 | ISC | `LICENSE`: Copyright (c) 2019 Elan Shanker, Paul Miller (https://paulmillr.com) |
| aria-hidden | 1.2.6 | MIT | `LICENSE`: Copyright (c) 2017 Anton Korzunov |
| binary-extensions | 2.3.0 | MIT | `license`: Copyright (c) Sindre Sorhus <sindresorhus@gmail.com> (https://sindresorhus.com) |
| braces | 3.0.3 | MIT | `LICENSE`: Copyright (c) 2014-present, Jon Schlinkert. |
| browser-fs-access | 0.29.1 | Apache-2.0 | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| canvas-roundrect-polyfill | 0.0.1 | MIT | `LICENSE`: Copyright (c) 2021 Tristan Fraipont |
| chevrotain | 11.0.3 | Apache-2.0 | `LICENSE.txt` ships boilerplate licence text with no named copyright holder. |
| chevrotain-allstar | 0.3.1 | MIT | `LICENSE`: Copyright 2022 TypeFox GmbH |
| chokidar | 3.6.0 | MIT | `LICENSE`: Copyright (c) 2012-2019 Paul Miller (https://paulmillr.com), Elan Shanker |
| clsx | 1.1.1 | MIT | `license`: Copyright (c) Luke Edwards <luke.edwards05@gmail.com> (lukeed.com) |
| commander | 7.2.0 | MIT | `LICENSE`: Copyright (c) 2011 TJ Holowaychuk <tj@vision-media.ca> |
| commander | 8.3.0 | MIT | `LICENSE`: Copyright (c) 2011 TJ Holowaychuk <tj@vision-media.ca> |
| cose-base | 1.0.3 | MIT | `LICENSE`: Copyright (c) 2019 - present, iVis@Bilkent. |
| cose-base | 2.2.0 | MIT | `LICENSE`: Copyright (c) 2019 - present, iVis@Bilkent. |
| crc-32 | 0.3.0 | Apache-2.0 | `LICENSE`: Copyright (C) 2014 SheetJS |
| cross-env | 7.0.3 | MIT | `LICENSE`: Copyright (c) 2017 Kent C. Dodds |
| cross-spawn | 7.1.2 | MIT | `LICENSE`: Copyright (c) 2018 Made With MOXY Lda <hello@moxy.studio> |
| cytoscape | 3.35.0 | MIT | `LICENSE`: Copyright (c) 2016-2026, The Cytoscape Consortium. |
| cytoscape-cose-bilkent | 4.1.0 | MIT | `LICENSE`: Copyright (c) 2016-2018, The Cytoscape Consortium. |
| cytoscape-fcose | 2.2.0 | MIT | `LICENSE`: Copyright (c) 2018 - present, iVis-at-Bilkent. |
| d3 | 7.9.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-array | 2.12.1 | BSD-3-Clause | `LICENSE`: Copyright 2010-2020 Mike Bostock |
| d3-array | 3.2.5 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-axis | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-brush | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-chord | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-color | 3.1.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-contour | 4.0.3 | ISC | `LICENSE`: Copyright 2012-2026 Mike Bostock |
| d3-delaunay | 6.0.6 | ISC | `LICENSE`: Copyright 2018-2026 Observable, Inc. |
| d3-dispatch | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-drag | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-dsv | 3.0.2 | ISC | `LICENSE`: Copyright 2013-2026 Mike Bostock |
| d3-ease | 3.0.2 | BSD-3-Clause | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-fetch | 3.0.2 | ISC | `LICENSE`: Copyright 2016-2026 Mike Bostock |
| d3-force | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-format | 3.1.3 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-geo | 3.1.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-hierarchy | 3.1.3 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-interpolate | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-path | 1.0.9 | BSD-3-Clause | `LICENSE`: Copyright 2015-2016 Mike Bostock |
| d3-path | 3.1.1 | ISC | `LICENSE`: Copyright 2015-2026 Mike Bostock |
| d3-polygon | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-quadtree | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-random | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-sankey | 0.12.3 | BSD-3-Clause | `LICENSE`: Copyright 2015, Mike Bostock |
| d3-scale | 4.0.3 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-scale-chromatic | 3.1.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-selection | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-shape | 1.3.7 | BSD-3-Clause | `LICENSE`: Copyright 2010-2015 Mike Bostock |
| d3-shape | 3.2.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-time | 3.1.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-time-format | 4.1.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-timer | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-transition | 3.0.2 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| d3-zoom | 3.0.1 | ISC | `LICENSE`: Copyright 2010-2026 Mike Bostock |
| dagre-d3-es | 7.0.14 | MIT | `LICENSE.md`: Copyright (c) 2022-2024 Thibaut Lassalle, David Newell, Alois Klink, Sidharth Vinod and dagre-es contributors |
| dayjs | 1.11.23 | MIT | `LICENSE`: Copyright (c) 2018-present, iamkun |
| delaunator | 5.1.0 | ISC | `LICENSE`: Copyright (c) 2026, Mapbox |
| detect-node-es | 1.1.0 | MIT | `LICENSE`: Copyright (c) 2017 Ilya Kantor |
| dompurify | 3.5.1 | (MPL-2.0 OR Apache-2.0) | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| es-toolkit | 1.53.2 | MIT | `LICENSE`: Copyright (c) 2024 Viva Republica, Inc. |
| es6-promise-pool | 2.5.0 | MIT | `LICENSE`: Copyright (c) 2017 Tim De Pauw <https://tmdpw.eu/> |
| fastdom | 1.0.12 | MIT | Author: Wilson Page |
| fill-range | 7.1.1 | MIT | `LICENSE`: Copyright (c) 2014-present, Jon Schlinkert. |
| fractional-indexing | 3.2.0 | CC0-1.0 | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| fuzzy | 0.1.3 | MIT (legacy `licenses` array; no singular `license` field) | `LICENSE-MIT`: Copyright (c) 2012 Matt York. |
| get-nonce | 1.0.1 | MIT | `LICENSE`: Copyright (c) 2020 Anton Korzunov |
| glob-parent | 5.1.2 | ISC | `LICENSE`: Copyright (c) 2015, 2019 Elan Shanker |
| glur | 1.1.2 | MIT | `LICENSE`: Copyright (c) 2014 Andrei Tupitcyn |
| hachure-fill | 0.5.2 | MIT | `LICENSE`: Copyright (c) 2023 Preet Shihn |
| iconv-lite | 0.6.3 | MIT | `LICENSE`: Copyright (c) 2011 Alexander Shtuchkin |
| image-blob-reduce | 3.0.1 | MIT | `LICENSE`: Copyright (C) 2020 by authors |
| immutable | 4.3.9 | MIT | `LICENSE`: Copyright (c) 2014-present, Lee Byron and other contributors. |
| import-meta-resolve | 4.2.0 | MIT | `license`: Copyright (c) Titus Wormer <mailto:tituswormer@gmail.com> |
| inherits | 2.0.4 | ISC | `LICENSE`: Copyright (c) Isaac Z. Schlueter |
| internmap | 1.0.1 | ISC | `LICENSE`: Copyright 2021 Mike Bostock |
| internmap | 2.0.3 | ISC | `LICENSE`: Copyright 2021 Mike Bostock |
| is-binary-path | 2.1.0 | MIT | `license`: Copyright (c) 2019 Sindre Sorhus <sindresorhus@gmail.com> (https://sindresorhus.com), Paul Miller (https://paulmillr.com) |
| is-extglob | 2.1.1 | MIT | `LICENSE`: Copyright (c) 2014-2016, Jon Schlinkert |
| is-glob | 4.0.3 | MIT | `LICENSE`: Copyright (c) 2014-2017, Jon Schlinkert. |
| is-number | 7.0.0 | MIT | `LICENSE`: Copyright (c) 2014-present, Jon Schlinkert. |
| isexe | 2.0.0 | ISC | `LICENSE`: Copyright (c) Isaac Z. Schlueter and Contributors |
| jotai | 2.11.0 | MIT | `LICENSE`: Copyright (c) 2020-2023 Poimandres |
| jotai-scope | 0.7.2 | MIT | `LICENSE`: Copyright (c) 2023 Daishi Kato |
| katex | 0.16.47 | MIT | `LICENSE`: Copyright (c) 2013-2020 Khan Academy and other contributors |
| khroma | 2.1.0 | UNDECLARED in package.json (MIT per shipped lowercase `license` file) | Shipped lowercase `license` file: Copyright (c) 2019-present Fabio Spampinato, Andrew Maney (MIT). |
| langium | 3.3.1 | MIT | `LICENSE`: Copyright 2021 TypeFox GmbH |
| layout-base | 1.0.2 | MIT | `LICENSE`: Copyright (c) 2019 iVis@Bilkent |
| layout-base | 2.0.1 | MIT | `LICENSE`: Copyright (c) 2019 iVis@Bilkent |
| lodash-es | 4.17.21 | MIT | `LICENSE`: Copyright OpenJS Foundation and other contributors <https://openjsf.org/> |
| lodash.debounce | 4.0.8 | MIT | `LICENSE`: Copyright jQuery Foundation and other contributors <https://jquery.org/> |
| lodash.throttle | 4.1.1 | MIT | `LICENSE`: Copyright jQuery Foundation and other contributors <https://jquery.org/> |
| marked | 16.4.2 | MIT | `LICENSE.md`: Copyright (c) 2018+, MarkedJS (https://github.com/markedjs/) |
| mermaid | 11.17.2 | MIT | `LICENSE`: Copyright (c) 2014 - 2022 Knut Sveidqvist |
| multimath | 2.0.0 | MIT | `LICENSE`: Copyright (C) 2017 by Vitaly Puzrin |
| nanoid | 3.3.3 | MIT | `LICENSE`: Copyright 2017 Andrey Sitnik <andrey@sitnik.ru> |
| nanoid | 4.0.2 | MIT | `LICENSE`: Copyright 2017 Andrey Sitnik <andrey@sitnik.ru> |
| normalize-path | 3.0.0 | MIT | `LICENSE`: Copyright (c) 2014-2018, Jon Schlinkert. |
| object-assign | 4.1.1 | MIT | `license`: Copyright (c) Sindre Sorhus <sindresorhus@gmail.com> (sindresorhus.com) |
| open-color | 1.9.1 | MIT | `LICENSE`: Copyright (c) 2016 heeyeun |
| package-manager-detector | 1.10.0 | MIT | `LICENSE`: Copyright (c) 2020-PRESENT Anthony Fu <https://github.com/antfu> |
| pako | 2.0.3 | (MIT AND Zlib) | `LICENSE`: Copyright (C) 2014-2017 by Vitaly Puzrin and Andrei Tuputcyn |
| path-data-parser | 0.1.0 | MIT | `LICENSE`: Copyright (c) 2020 Preet Shihn |
| path-key | 3.1.1 | MIT | `license`: Copyright (c) Sindre Sorhus <sindresorhus@gmail.com> (sindresorhus.com) |
| perfect-freehand | 1.2.0 | MIT | `LICENSE`: Copyright (c) 2021 Stephen Ruiz Ltd |
| pica | 7.1.1 | MIT | `LICENSE`: Copyright (C) 2014-2017 by Vitaly Puzrin |
| picomatch | 2.3.2 | MIT | `LICENSE`: Copyright (c) 2017-present, Jon Schlinkert. |
| png-chunk-text | 1.0.0 | MIT | `LICENSE.md`: Copyright (c) 2015 Hugh Kennedy |
| png-chunks-encode | 1.0.0 | MIT | `LICENSE.md`: Copyright (c) 2015 Hugh Kennedy |
| png-chunks-extract | 1.0.0 | MIT | `LICENSE.md`: Copyright (c) 2015 Hugh Kennedy |
| points-on-curve | 0.2.0 | MIT | `LICENSE`: Copyright (c) 2020 Preet Shihn |
| points-on-curve | 1.0.1 | MIT | `LICENSE`: Copyright (c) 2020 Preet Shihn |
| points-on-path | 0.2.1 | MIT | `LICENSE`: Copyright (c) 2020 Preet |
| pwacompat | 2.0.17 | Apache-2.0 | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| react | 19.3.1 | MIT | `LICENSE`: Copyright (c) Meta Platforms, Inc. and affiliates. |
| react-dom | 19.3.1 | MIT | `LICENSE`: Copyright (c) Meta Platforms, Inc. and affiliates. |
| react-remove-scroll | 2.7.2 | MIT | `LICENSE`: Copyright (c) 2017 Anton Korzunov |
| react-remove-scroll-bar | 2.3.8 | MIT | Author: Anton Korzunov |
| react-style-singleton | 2.2.3 | MIT | `LICENSE`: Copyright (c) 2017 Anton Korzunov |
| readdirp | 3.6.0 | MIT | `LICENSE`: Copyright (c) 2012-2019 Thorsten Lorenz, Paul Miller (https://paulmillr.com) |
| robust-predicates | 3.0.3 | Unlicense | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| roughjs | 4.6.4 | MIT | `LICENSE`: Copyright (c) 2019 Preet Shihn |
| roughjs | 4.6.6 | MIT | `LICENSE`: Copyright (c) 2019 Preet Shihn |
| rw | 1.3.3 | BSD-3-Clause | `LICENSE`: Copyright (c) 2014-2016, Michael Bostock |
| safer-buffer | 2.1.2 | MIT | `LICENSE`: Copyright (c) 2018 Nikita Skovoroda <chalkerx@gmail.com> |
| sass | 1.51.0 | MIT | `LICENSE`: Copyright (c) 2016, Google Inc. |
| scheduler | 0.28.0 | MIT | `LICENSE`: Copyright (c) Meta Platforms, Inc. and affiliates. |
| shebang-command | 2.0.0 | MIT | `license`: Copyright (c) Kevin Mårtensson <kevinmartensson@gmail.com> (github.com/kevva) |
| shebang-regex | 3.0.0 | MIT | `license`: Copyright (c) Sindre Sorhus <sindresorhus@gmail.com> (sindresorhus.com) |
| sliced | 1.0.1 | MIT | `LICENSE`: Copyright (c) 2012 [Aaron Heckmann](aaron.heckmann+github@gmail.com) |
| source-map-js | 1.3.0 | BSD-3-Clause | `LICENSE`: Copyright (c) 2009-2011, Mozilla Foundation and contributors |
| strictdom | 1.0.1 | MIT | Author: Wilson Page |
| stylis | 4.4.0 | MIT | `LICENSE`: Copyright (c) 2016-present Sultan Tarimo |
| tinyexec | 1.5.1 | MIT | `LICENSE`: Copyright (c) 2024 Tinylibs |
| to-regex-range | 5.0.1 | MIT | `LICENSE`: Copyright (c) 2015-present, Jon Schlinkert. |
| ts-dedent | 2.3.0 | MIT | `LICENSE`: Copyright (c) 2018 Tamino Martinius |
| tslib | 2.9.1 | 0BSD | `LICENSE.txt`: Copyright (c) Microsoft Corporation. |
| tunnel-rat | 0.1.2 | MIT | `LICENSE`: Copyright (c) 2022 Poimandres |
| use-callback-ref | 1.3.3 | MIT | `LICENSE`: Copyright (c) 2017 Anton Korzunov |
| use-sidecar | 1.1.3 | MIT | `LICENSE`: Copyright (c) 2017 Anton Korzunov |
| use-sync-external-store | 1.7.0 | MIT | `LICENSE`: Copyright (c) Meta Platforms, Inc. and affiliates. |
| uuid | 14.0.3 | MIT | `LICENSE.md`: Copyright (c) 2010-2020 Robert Kieffer and other contributors |
| vscode-jsonrpc | 8.2.0 | MIT | `License.txt`: Copyright (c) Microsoft Corporation |
| vscode-languageserver | 9.0.1 | MIT | `License.txt`: Copyright (c) Microsoft Corporation |
| vscode-languageserver-protocol | 3.17.5 | MIT | `License.txt`: Copyright (c) Microsoft Corporation |
| vscode-languageserver-textdocument | 1.0.16 | MIT | `License.txt`: Copyright (c) Microsoft Corporation |
| vscode-languageserver-types | 3.17.5 | MIT | `License.txt`: Copyright (c) Microsoft Corporation |
| vscode-uri | 3.0.8 | MIT | `LICENSE.md`: Copyright (c) Microsoft |
| webworkify | 1.5.0 | MIT | `LICENSE` ships boilerplate licence text with no named copyright holder. |
| which | 2.0.2 | ISC | `LICENSE`: Copyright (c) Isaac Z. Schlueter and Contributors |
| zustand | 4.5.7 | MIT | `LICENSE`: Copyright (c) 2019 Paul Henschel |

## Notes on individual packages

### `@excalidraw/excalidraw@0.18.1`

The published npm tarball contains **no licence file at all** (its `files` field ships `dist/*` only). Its `package.json` declares `license` = `MIT`, and the upstream repository root `LICENSE` carries the MIT text with `Copyright (c) 2020 Excalidraw` — identical on the `master` branch and at the `v0.18.1` tag. That text is reproduced verbatim in `LICENSE.txt`.

### `fuzzy@0.1.3`

`fuzzy` has **no singular `license` field** in its `package.json`. It uses the deprecated `licenses` array form instead, declaring MIT and pointing at `https://github.com/mattyork/fuzzy/blob/master/LICENSE-MIT`, and it ships a `LICENSE-MIT` file containing the MIT text with `Copyright (c) 2012 Matt York`. Its licence is therefore MIT; this is reported from those two primary sources rather than guessed.

### `khroma@2.1.0`

`khroma` declares **no `license` and no `licenses` field** in `package.json` (verified). It does ship a lowercase `license` file containing the MIT text with `Copyright (c) 2019-present Fabio Spampinato, Andrew Maney`. Its licence is therefore MIT, taken from that file; `khroma` is the only package in the tree with no licence declaration in `package.json`.

### Licence identifiers present in the tree

Across the 243 resolved package versions the declared licences are: `MIT`, `Apache-2.0`, `ISC`, `CC0-1.0` (`fractional-indexing`), `(MIT AND Zlib)` (`pako`), `(MPL-2.0 OR Apache-2.0)` (`dompurify`), `BSD-3-Clause`, `0BSD` (`tslib`), `Unlicense` (`robust-predicates`), plus the undeclared-but-MIT `khroma`. No GPL-licensed package is present in the tree.

## Source modification

The vendored distribution makes exactly two mechanical changes to upstream source, applied to the emitted `.mjs` output by `tools/cdnlibs/build.mjs`. Both are required by the platform's immutable Content-Security-Policy; neither adds code, removes a feature, changes a licence, or relicenses anything.

1. **Third-party font fallback neutralised.** Upstream Excalidraw defines `ASSETS_FALLBACK_URL` as a template literal built around `https://esm.sh/` (the package name and version plus `dist/prod/`) and appends it as a fallback `src` to every `@font-face` URL it builds in `ExcalidrawFontFace.ts`. Artefact documents are served under a Content-Security-Policy whose fetch directives are locked to the artefact's own origin (plus the shared CDN origin); a `https://esm.sh/` URL is a third-party fetch, so it would be blocked and would break font loading as well as violate the CSP-safety invariant. The build replaces that template literal with `(window.EXCALIDRAW_ASSET_PATH || window.location.href)` so the fallback resolves to the same local asset path the platform already serves.

2. **Deprecated `unload` handler switched to `pagehide`.** Upstream registers exactly one `window` `unload` listener. Chromium reports a Permissions-Policy console error for legacy `unload` handlers, which the platform's e2e suite treats as a failure. `pagehide` is the supported, behaviour-equivalent replacement and is not subject to that policy. The build asserts exactly one occurrence before replacing it.

Beyond these two substitutions, all package versions, exports and behaviour are untouched. The build fails if no `ASSETS_FALLBACK_URL` is found to patch, fails again if any `https://esm.sh/` fallback survives or if the `unload` count is not exactly one, and validates the syntax of every patched chunk. `internal/pkg/cdnlibs/attribution_test.go` asserts the same properties against the embedded bundle.

## Fonts

The font binaries under `excalidraw@0.18.1/fonts/` are covered in `FONT_LICENSES.md`, including the full SIL Open Font License 1.1 text, the per-family copyright notices and the reserved-font-name discussion. All nine families are embedded — including the 209-file Xiaolai CJK subset — so Chinese, Japanese and Korean text renders out of the box on a plain binary as well as in Docker; `FONT_LICENSES.md` sits in the same library directory so the OFL notice travels with those shards.
