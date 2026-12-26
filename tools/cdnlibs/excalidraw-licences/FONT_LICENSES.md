# Font licences for `@excalidraw/excalidraw@0.18.1`

The npm package `@excalidraw/excalidraw@0.18.1` ships nine font families under `dist/prod/fonts/`: Assistant, Cascadia, ComicShanns, Excalifont, Liberation, Lilita, Nunito, Virgil and Xiaolai. The platform copies those WOFF2 binaries unchanged into `excalidraw@0.18.1/fonts/` and serves them from the CDN origin. **The font binaries are redistributed unmodified by this platform**: they are copied byte-for-byte from the npm tarball; no glyph, name table, licence record or metadata string is edited here. Any subsetting or modification was already performed upstream by Excalidraw before it published the tarball, and those upstream changes are recorded below.

The JavaScript bundle is built with esbuild `legalComments: 'none'`, which strips JavaScript comments but not the licence records embedded in font name tables. However, the `cn-font-split` WOFF2 shards for Excalifont and Xiaolai carry only a copyright name record and **no licence text at all**. This document therefore supplies the notices that must accompany the binaries under the SIL Open Font License 1.1 (OFL), the MIT licence and the Liberation Font Software agreement.

Licences below were determined from primary sources: the `name` tables of the actual WOFF2 binaries in the npm tarball, the upstream `OFL.txt` / `LICENSE` files of each font project, and the generated `index.ts` "Origin File Name Table" comments in the Excalidraw repository (`packages/excalidraw/fonts/*/index.ts`).

## Font families

| Family | Licence | Copyright holder | Source URL | Required attribution/notice |
| --- | --- | --- | --- | --- |
| Assistant | SIL OFL 1.1 | Copyright 2020 The Assistant Project Authors; Latin glyphs derived from Source Sans Pro, Copyright 2010 The Source Sans Pro Authors, with Reserved Font Name "Source" | https://github.com/hafontia/Assistant ; https://fonts.google.com/specimen/Assistant | Preserve the copyright line and the OFL notice (OFL condition 2). "Source" is a Reserved Font Name / Adobe trademark and is not used as our font name. Designer: Hebrew by Ben Nathan, Latin by Paul Hunt. |
| Cascadia (Cascadia Code) | SIL OFL 1.1 per the upstream repository licence; the WOFF2 name table additionally carries a Microsoft "supplied font" notice (reproduced below) | Upstream: Copyright (c) 2019 - Present, Microsoft Corporation, with Reserved Font Name "Cascadia Code". Name table: (c) 2020 Microsoft Corporation. Designer Aaron Bell / Saja Typeworks | https://github.com/microsoft/cascadia-code/blob/main/LICENSE | Preserve the copyright line, the OFL notice and the Microsoft notice. "Cascadia Code" is a Reserved Font Name and a Microsoft trademark; "Cascadia Code is a trademark of the Microsoft group of companies" is in the name table. |
| ComicShanns (Comic Shanns Mono) | **MIT** (not OFL) | Shannon Miwa (2018), Jesus Gonzalez (2023), Rodrigo Batista de Moraes (2023), Fini Jastrow (2024), Kyle Beechly (2024) | https://github.com/shannpersand/comic-shanns | Include the MIT copyright and permission notice verbatim (reproduced below). The shipped binary is the "Comic Shanns Mono Regular" v1.3.0 variant. |
| Excalifont | SIL OFL 1.1 | Copyright (c) 2024 by Excalidraw. All rights reserved. Manufacturer/designer: Your Own Font Foundry (Virgil); Ján Filípek / DizajnDesign (Excalifont modifications) | https://plus.excalidraw.com/excalifont ; https://github.com/excalidraw/excalidraw/tree/master/packages/excalidraw/fonts/Excalifont | Preserve the copyright line and the OFL notice. "Excalifont is a trademark of Excalidraw" is in the name table; no OFL Reserved Font Name is declared. Excalifont is a derivative of Virgil. |
| Liberation (Liberation Sans) | Liberation Font Software licence agreement — GNU GPL v2 **with font-embedding exceptions** (not OFL) | Name table: "Digitized data (c) 2007 Ascender Corporation. All rights reserved." Manufacturer Ascender Corporation, designer Steve Matteson. Agreement: Copyright (c) 2007-2011 Red Hat, Inc.; LIBERATION is a trademark of Red Hat, Inc. | https://github.com/liberationfonts/liberation-fonts ; full agreement + GPL v2 text vendored in this repository at `internal/pkg/cdnlibs/libs/pdfjs@6.5.438/standard_fonts/LICENSE_LIBERATION` | Preserve the copyright notice and the licence agreement (reproduced in part below). The name table points at `http://www.ascendercorp.com/liberation.html`, which no longer resolves — see the UNVERIFIED section. |
| Lilita (Lilita One) | SIL OFL 1.1 | Copyright (c) 2011 Juan Montoreano (juan@remolacha.biz), with Reserved Font Names "Lilita One" | https://fonts.google.com/specimen/Lilita+One ; https://github.com/google/fonts/tree/main/ofl/lilitaone | Preserve the copyright line and the OFL notice. "Lilita One" (binary) / "Lilita" (Google Fonts OFL header) is a Reserved Font Name. |
| Nunito | SIL OFL 1.1 | Copyright 2014 The Nunito Project Authors | https://github.com/googlefonts/nunito ; https://fonts.google.com/specimen/Nunito | Preserve the copyright line and the OFL notice. No Reserved Font Name is declared. |
| Virgil | SIL OFL 1.1 | Bundled binary: Copyright (c) 2011 by Your Own Font Foundry. All rights reserved. ("Virgil YOFF is a trademark of Your Own Font Foundry."). Upstream maintained repo: Copyright (c) 2021 - Present, Ellinor Rapp, with Reserved Font Name "Virgil" | https://github.com/excalidraw/virgil/blob/main/LICENSE.md ; http://www.yourownfont.com | Preserve the copyright line and the OFL notice. See the reserved-font-name section: "Virgil" is an RFN in the maintained upstream version, so a derived font must not reuse that name. |
| Xiaolai (小赖字体 / Kose Font, Xiaolai SC CJK subset) | SIL OFL 1.1 | Name table: Copyright (c) 2020 LXGW. Upstream OFL.txt: Copyright 2020-2024 LXGW and Copyright 2014 Nozomi Seto (SetoFont). Designer Nozomi Seto | https://github.com/lxgw/kose-font ; https://plus.excalidraw.com/blog/adding-hand-drawn-font-for-chinese-japanese-korean | Preserve both copyright lines and the OFL notice. No Reserved Font Name is declared upstream. Excalidraw modified the original (removed non-CJK codepoints, reduced Hangul side-bearings to 40%, re-centred CJK widths) and split it into 209 shards — a Modified Version. The platform embeds all 209 shards so CJK text works out of the box, and keeps this notice next to them. |

## SIL Open Font License 1.1 — full notice text

The full SIL Open Font License, Version 1.1 is reproduced verbatim once below for every OFL-licensed family listed above. It is also available at https://openfontlicense.org and https://scripts.sil.org/OFL. Each OFL font additionally requires its own copyright line (listed in the table) to travel with the binary under condition 2; this document and the font name records satisfy that requirement.

-----------------------------------------------------------
SIL OPEN FONT LICENSE Version 1.1 - 26 February 2007
-----------------------------------------------------------

PREAMBLE
The goals of the Open Font License (OFL) are to stimulate worldwide
development of collaborative font projects, to support the font creation
efforts of academic and linguistic communities, and to provide a free and
open framework in which fonts may be shared and improved in partnership
with others.

The OFL allows the licensed fonts to be used, studied, modified and
redistributed freely as long as they are not sold by themselves. The
fonts, including any derivative works, can be bundled, embedded, 
redistributed and/or sold with any software provided that any reserved
names are not used by derivative works. The fonts and derivatives,
however, cannot be released under any other type of license. The
requirement for fonts to remain under this license does not apply
to any document created using the fonts or their derivatives.

DEFINITIONS
"Font Software" refers to the set of files released by the Copyright
Holder(s) under this license and clearly marked as such. This may
include source files, build scripts and documentation.

"Reserved Font Name" refers to any names specified as such after the
copyright statement(s).

"Original Version" refers to the collection of Font Software components as
distributed by the Copyright Holder(s).

"Modified Version" refers to any derivative made by adding to, deleting,
or substituting -- in part or in whole -- any of the components of the
Original Version, by changing formats or by porting the Font Software to a
new environment.

"Author" refers to any designer, engineer, programmer, technical
writer or other person who contributed to the Font Software.

PERMISSION & CONDITIONS
Permission is hereby granted, free of charge, to any person obtaining
a copy of the Font Software, to use, study, copy, merge, embed, modify,
redistribute, and sell modified and unmodified copies of the Font
Software, subject to the following conditions:

1) Neither the Font Software nor any of its individual components,
in Original or Modified Versions, may be sold by itself.

2) Original or Modified Versions of the Font Software may be bundled,
redistributed and/or sold with any software, provided that each copy
contains the above copyright notice and this license. These can be
included either as stand-alone text files, human-readable headers or
in the appropriate machine-readable metadata fields within text or
binary files as long as those fields can be easily viewed by the user.

3) No Modified Version of the Font Software may use the Reserved Font
Name(s) unless explicit written permission is granted by the corresponding
Copyright Holder. This restriction only applies to the primary font name as
presented to the users.

4) The name(s) of the Copyright Holder(s) or the Author(s) of the Font
Software shall not be used to promote, endorse or advertise any
Modified Version, except to acknowledge the contribution(s) of the
Copyright Holder(s) and the Author(s) or with their explicit written
permission.

5) The Font Software, modified or unmodified, in part or in whole,
must be distributed entirely under this license, and must not be
distributed under any other license. The requirement for fonts to
remain under this license does not apply to any document created
using the Font Software.

TERMINATION
This license becomes null and void if any of the above conditions are
not met.

DISCLAIMER
THE FONT SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO ANY WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT
OF COPYRIGHT, PATENT, TRADEMARK, OR OTHER RIGHT. IN NO EVENT SHALL THE
COPYRIGHT HOLDER BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY,
INCLUDING ANY GENERAL, SPECIAL, INDIRECT, INCIDENTAL, OR CONSEQUENTIAL
DAMAGES, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
FROM, OUT OF THE USE OR INABILITY TO USE THE FONT SOFTWARE OR FROM
OTHER DEALINGS IN THE FONT SOFTWARE.

## Other licence notices

### ComicShanns — MIT licence notice (verbatim)

The ComicShanns WOFF2 name table carries the following MIT notice. It is NOT OFL-licensed.

MIT License

Copyright (c) 2018 Shannon Miwa
Copyright (c) 2023 Jesus Gonzalez
Copyright (c) 2023 Rodrigo Batista de Moraes
Copyright (c) 2024 Fini Jastrow
Copyright (c) 2024 Kyle Beechly

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

### Cascadia — Microsoft "supplied font" notice (verbatim, from the WOFF2 name table)

The Cascadia Code WOFF2 name table carries the following notice in addition to the upstream OFL 1.1 licence. It is reproduced here because it is part of the font's own metadata.

> Microsoft supplied font. You may use this font to create, display, and print content as permitted by the license terms or terms of use, of the Microsoft product, service, or content in which this font was included. You may only (i) embed this font in content as permitted by the embedding restrictions included in this font; and (ii) temporarily download this font to a printer or other output device to help print content. Any other use is prohibited.
>
> The following license, based on the SIL Open Font license (https://scripts.sil.org/OFL), applies to this font. Additional license terms may be found on the GitHub repository for this font (https://github.com/microsoft/cascadia-code/blob/master/LICENSE).
>
> Permission is hereby granted, free of charge, to any person obtaining a copy of the Font Software, to use, study, copy, merge, embed, modify, redistribute, and sell modified and unmodified copies of the Font Software, subject to the following conditions:
>
> 1) Neither the Font Software nor any of its individual components, in Original or Modified Versions, may be sold by itself.
>
> 2) Original or Modified Versions of the Font Software may be bundled, redistributed and/or sold with any software, provided that each copy contains the above copyright notice and this license. These can be included either as stand-alone text files, human-readable headers or in the appropriate machine-readable metadata fields within text or binary files as long as those fields can be easily viewed by the user.
>
> 3) No Modified Version of the Font Software may use the Reserved Font Name(s) unless explicit written permission is granted by the corresponding Copyright Holder. This restriction only applies to the primary font name as presented to the users.
>
> 4) The name(s) of the Copyright Holder(s) or the Author(s) of the Font Software shall not be used to promote, endorse or advertise any Modified Version, except to acknowledge the contribution(s) of the Copyright Holder(s) and the Author(s) or with their explicit written permission.
>
> 5) The Font Software, modified or unmodified, in part or in whole, must be distributed entirely under this license, and must not be distributed under any other license. The requirement for fonts to remain under this license does not apply to any document created using the Font Software.
>
> THE FONT SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO ANY WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT OF COPYRIGHT, PATENT, TRADEMARK, OR OTHER RIGHT. IN NO EVENT SHALL THE COPYRIGHT HOLDER BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, INCLUDING ANY GENERAL, SPECIAL, INDIRECT, INCIDENTAL, OR CONSEQUENTIAL DAMAGES, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF THE USE OR INABILITY TO USE THE FONT SOFTWARE OR FROM OTHER DEALINGS IN THE FONT SOFTWARE.

### Liberation — Liberation Font Software agreement (excerpt, verbatim)

The Liberation Sans name table does not embed the agreement text; it states "Use of this Liberation font software is subject to the license agreement under which you accepted the Liberation font software" and points at `http://www.ascendercorp.com/liberation.html`. The agreement below is the Liberation Font Software EULA (GNU GPL v2 with font exceptions), reproduced from the copy already vendored in this repository at `internal/pkg/cdnlibs/libs/pdfjs@6.5.438/standard_fonts/LICENSE_LIBERATION`, which also contains the complete GPL v2 text.

> LICENSE AGREEMENT AND LIMITED PRODUCT WARRANTY
> LIBERATION FONT SOFTWARE
>
> This agreement governs the use of the Software and any updates to the Software, regardless of the delivery mechanism. Subject to the following terms, Red Hat, Inc. ("Red Hat") grants to the user ("Client") a license to this work pursuant to the GNU General Public License v.2 with the exceptions set forth below and such other terms as are set forth in this End User License Agreement.
>
> 1. The Software and License Exception. LIBERATION font software (the "Software") consists of TrueType-OpenType formatted font software for rendering LIBERATION typefaces in sans-serif, serif, and monospaced character styles. You are licensed to use, modify, copy, and distribute the Software pursuant to the GNU General Public License v.2 with the following exceptions:
>
> (a) As a special exception, if you create a document which uses this font, and embed this font or unaltered portions of this font into the document, this font does not by itself cause the resulting document to be covered by the GNU General Public License. This exception does not however invalidate any other reasons why the document might be covered by the GNU General Public License. If you modify this font, you may extend this exception to your version of the font, but you are not obligated to do so. If you do not wish to do so, delete this exception statement from your version.
>
> (b) As a further exception, any distribution of the object code of the Software in a physical product must provide you the right to access and modify the source code for the Software and to reinstall that modified version of the Software in object code form on the same physical product on which you received it.
>
> 2. Intellectual Property Rights. The Software and each of its components, including the source code, documentation, appearance, structure and organization are owned by Red Hat and others and are protected under copyright and other laws. The "LIBERATION" trademark is a trademark of Red Hat, Inc. in the U.S. and other countries. This agreement does not permit Client to distribute modified versions of the Software using Red Hat's trademarks.
>
> Copyright (c) 2007-2011 Red Hat, Inc. All rights reserved. LIBERATION is a trademark of Red Hat, Inc.

The complete agreement (clauses 2-5, the limited warranty, and the full GNU General Public License version 2) is in that vendored file.

## Reserved Font Names (OFL) — Excalifont, Virgil, Xiaolai

OFL condition 3 forbids a **Modified Version** from using a Reserved Font Name (RFN) declared after the copyright statement without the copyright holder's written permission; condition 2 requires every copy of an Original or Modified Version to carry the copyright notice and the licence; condition 5 requires the font to remain under OFL 1.1.

- **Excalifont** (OFL 1.1, Copyright (c) 2024 by Excalidraw). Its name table and the generated `index.ts` comment carry no "with Reserved Font Name" clause, so **no OFL RFN is declared for Excalifont**. It does carry a separate trademark notice ("Excalifont is a trademark of Excalidraw") and is a derivative of Virgil with modifications by Ján Filípek / DizajnDesign. Because it does not reuse the name "Virgil", it does not collide with Virgil's upstream RFN. We redistribute the binaries unmodified, so condition 3 is not triggered by this platform. Concern: the trademark claim is independent of the OFL; the platform does not use the mark to endorse or promote anything and does not create derivative fonts.
- **Virgil** (OFL 1.1). The bundled `Virgil-Regular.woff2` (PostScript name `Virgil3YOFF`) declares "Copyright (c) 2011 by Your Own Font Foundry" and the trademark "Virgil YOFF is a trademark of Your Own Font Foundry"; it declares **no RFN in its own name table**. However, the upstream repository that Excalidraw maintains (`github.com/excalidraw/virgil`) states "Copyright (c) 2021 - Present, Ellinor Rapp, **with Reserved Font Name Virgil**". The name "Virgil" is therefore an RFN for the maintained upstream version. This platform ships the binary unmodified, so condition 3 does not apply to us; but any future derived or re-subset font must not be called "Virgil" without Ellinor Rapp's written permission, and the Virgil-derived Excalifont correctly uses a different name. Concern: the two sources name different copyright holders (see UNVERIFIED below).
- **Xiaolai** (OFL 1.1). The upstream `lxgw/kose-font` `OFL.txt` declares copyright for LXGW (2020-2024) and Nozomi Seto / SetoFont (2014) and declares **no Reserved Font Name**. Excalidraw's copy **is** a Modified Version (non-CJK codepoints removed, Hangul side-bearings reduced to 40%, CJK widths re-centred, then split into 209 WOFF2 shards by `cn-font-split`). Because no RFN is declared, condition 3 does not prevent the modified font from keeping the "Xiaolai" family name. Conditions 2 and 5 still apply: each copy must carry the copyright notices and the OFL, and the font must remain under OFL 1.1 — which is why the full OFL text is reproduced in this document. Concern: the `cn-font-split` shards carry only a "Copyright (c) 2020 LXGW" name record and **no licence record**, so they are not self-describing; this notice must travel with them. The platform embeds all 209 shards in `excalidraw@0.18.1/fonts/Xiaolai/` and ships this `FONT_LICENSES.md` in the same library directory, so the full OFL text and both copyright lines accompany the binaries.

Other families also declare RFNs that must not be reused for derivatives: Assistant's Latin is derived from Source Sans Pro (RFN "Source", Adobe), Cascadia Code (RFN "Cascadia Code", Microsoft), and Lilita One (RFN "Lilita One" in the binary / "Lilita" in the Google Fonts OFL header, Juan Montoreano). None of those fonts is modified by this platform, so those clauses are not violated.

## Verification limits — items flagged UNVERIFIED

Every statement above was derived from primary sources (WOFF2 name tables, upstream `OFL.txt` / `LICENSE` files, and the Excalidraw repository). The following points could not be fully verified and are flagged **UNVERIFIED** rather than guessed:

- **UNVERIFIED — the binding copyright statement for Virgil.** The bundled binary says "Copyright (c) 2011 by Your Own Font Foundry", while `github.com/excalidraw/virgil` `LICENSE.md` says "Copyright (c) 2021 - Present, Ellinor Rapp, with Reserved Font Name Virgil". Both are OFL 1.1, but we could not determine which statement is authoritative for this exact binary (they appear to describe different versions/forks of the font). Both are reproduced above and neither is asserted as exclusive.
- **UNVERIFIED — whether Microsoft's embedded "supplied font" notice overrides or supplements the upstream OFL 1.1 for Cascadia Code.** The WOFF2 name table carries a Microsoft EULA-style notice ("Microsoft supplied font ... Any other use is prohibited") followed by an OFL-based grant, while the upstream repository `LICENSE` is the standard OFL 1.1 with RFN "Cascadia Code". We could not determine whether the Microsoft notice adds binding restrictions; both are reproduced verbatim above and we treat the upstream OFL 1.1 as the governing licence.
- **UNVERIFIED — the live terms page for Liberation.** The Liberation Sans name table says the font is "subject to the license agreement under which you accepted the Liberation font software" and points at `http://www.ascendercorp.com/liberation.html`, which no longer resolves. The terms above come from the Liberation Font Software agreement already vendored in this repository (GPL v2 + font exceptions, Copyright (c) 2007-2011 Red Hat, Inc.) and from the Liberation Fonts project; we could not confirm from the dead URL that this exact binary was accepted under that precise revision of the agreement.
- **Partial, not UNVERIFIED — Excalifont and Xiaolai shards.** The `cn-font-split` WOFF2 shards for these two families carry no licence name record (only copyright); the licence information survives only in the generated `index.ts` comments and in the original unsplit font. This document supplies the missing notice, but the binaries themselves are not self-describing. This is a redistribution caveat rather than an unverified licence; the licence itself is confirmed as SIL OFL 1.1.
