# Third-party notices

The kit includes or links these components of other authors. Each keeps its own license.

## Built-in TUI themes

The colour values and names of the built-in themes in `tui/themes_builtin_gen.go` come from the
[iTerm2-Color-Schemes](https://github.com/mbadolato/iTerm2-Color-Schemes) collection (MIT, Copyright (c) 2011
to Present Mark Badolato). Each scheme is licensed by its creators under the MIT licence; the licence text of
the collection and the credit and copyright notice of every scheme are in `tui/themes_builtin_licenses.txt`.

## Embedded SQLite driver

The `sqlite` package links the pure Go SQLite driver and the components it compiles in. Each keeps its own
license; the license texts ship with the respective module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) | Copyright (c) 2017 The Sqlite Authors | BSD-3-Clause | Go driver for `database/sql` |
| SQLite (translated into Go by the driver) | The authors of SQLite | Public domain | Database engine |
| sqlite-vec (part of the driver) | Copyright (c) 2024 Alex Garcia | MIT | Vector search extension compiled into the driver |
| [`modernc.org/libc`](https://pkg.go.dev/modernc.org/libc) | Copyright (c) 2017 The Libc Authors | BSD-3-Clause | C runtime for the translated engine; its `LICENSE-3RD-PARTY.md` lists further notices |
| [`modernc.org/mathutil`](https://pkg.go.dev/modernc.org/mathutil) | Copyright (c) 2014 The mathutil Authors | BSD-3-Clause | Integer and math helpers |
| [`modernc.org/memory`](https://pkg.go.dev/modernc.org/memory) | Copyright (c) 2017 The Memory Authors | BSD-3-Clause | Memory allocator |
| [`github.com/remyoudompheng/bigfft`](https://pkg.go.dev/github.com/remyoudompheng/bigfft) | Copyright (c) 2012 The Go Authors | BSD-3-Clause | Large integer multiplication |
| [`github.com/google/uuid`](https://pkg.go.dev/github.com/google/uuid) | Copyright (c) 2009,2014 Google Inc. | BSD-3-Clause | UUID generation |
| [`github.com/dustin/go-humanize`](https://pkg.go.dev/github.com/dustin/go-humanize) | Copyright (c) 2005-2008 Dustin Sallings | MIT | Size formatting |
| [`github.com/mattn/go-isatty`](https://pkg.go.dev/github.com/mattn/go-isatty) | Copyright (c) Yasuhiro MATSUMOTO | MIT | Terminal detection (macOS and Windows builds) |
| [`github.com/ncruces/go-strftime`](https://pkg.go.dev/github.com/ncruces/go-strftime) | Copyright (c) 2022 Nuno Cruces | MIT | Time formatting (macOS and Windows builds) |

## WebSocket

The `web` package links a WebSocket library. It keeps its own license; the license text ships with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/coder/websocket`](https://pkg.go.dev/github.com/coder/websocket) | Copyright (c) 2025 Coder | ISC | WebSocket handshake and framing (RFC 6455) |

## SFTP

The `fsys/sftp` package links an SFTP client and the file walker it uses. Each keeps its own license; the license
texts ship with the modules.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/pkg/sftp`](https://pkg.go.dev/github.com/pkg/sftp) | Copyright (c) 2013, Dave Cheney | BSD-2-Clause | SFTP client |
| [`github.com/kr/fs`](https://pkg.go.dev/github.com/kr/fs) | Copyright (c) 2012 The Go Authors | BSD-3-Clause | File walker of the SFTP client |

## Directory walk

The `projectpath` package links a parallel directory walker. It keeps its own license; the license text ships
with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/charlievieth/fastwalk`](https://pkg.go.dev/github.com/charlievieth/fastwalk) | Copyright (c) 2022 Charlie Vieth | MIT | Parallel directory walk of a search |

## PDF

The `pdf` package links a PDFium binding and the WebAssembly runtime that executes it. Only an application that
imports this package contains them. Each keeps its own license; the license texts of the Go modules ship with them.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/klippa-app/go-pdfium`](https://pkg.go.dev/github.com/klippa-app/go-pdfium) | Copyright (c) 2022 Klippa App BV | MIT | PDFium binding that embeds PDFium as a WebAssembly module |
| [`github.com/tetratelabs/wazero`](https://pkg.go.dev/github.com/tetratelabs/wazero) | Copyright 2020-2023 wazero authors | Apache-2.0 | WebAssembly runtime; its `NOTICE` applies |
| [`github.com/jolestar/go-commons-pool/v2`](https://pkg.go.dev/github.com/jolestar/go-commons-pool/v2) | The go-commons-pool authors | Apache-2.0 | Instance pool of the binding |
| [`github.com/google/uuid`](https://pkg.go.dev/github.com/google/uuid) | Copyright (c) 2009,2014 Google Inc. | BSD-3-Clause | References of the binding |
| [`golang.org/x/text`](https://pkg.go.dev/golang.org/x/text) | Copyright 2009 The Go Authors | BSD-3-Clause | Text encodings of the binding |
| [`golang.org/x/sys`](https://pkg.go.dev/golang.org/x/sys) | Copyright 2009 The Go Authors | BSD-3-Clause | System calls of the runtime |

The WebAssembly module is a build of [PDFium](https://pdfium.googlesource.com/pdfium/) with the components below
compiled into it. `go-pdfium` ships no license texts for them, so the kit does:
[`pdf/PDFIUM_LICENSES.txt`](pdf/PDFIUM_LICENSES.txt) holds the unchanged text of each component. An application that
imports `pdf` passes this file on with its program.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| PDFium | Copyright 2014 The PDFium Authors | BSD-3-Clause and Apache-2.0 | PDF engine |
| Anti-Grain Geometry 2.3 | Copyright (C) 2002-2005 Maxim Shemanarev | AGG 2.3 permissive licence | Rasterizer |
| Abseil | Copyright The Abseil Authors | Apache-2.0 | C++ support library |
| Brotli | Copyright (c) 2009, 2010, 2013-2016 by the Brotli Authors | MIT | Compression |
| dragonbox | Copyright The dragonbox authors | BSL-1.0, by choice instead of Apache-2.0 with LLVM exceptions | Numbers as text |
| fast_float | Copyright (c) 2021 The fast_float authors | MIT, by choice instead of Apache-2.0 or BSL-1.0 | Numbers from text |
| FreeType | Copyright The FreeType Project | FTL | Fonts. Portions of this software are copyright The FreeType Project (www.freetype.org). All rights reserved. |
| HarfBuzz | Copyright The HarfBuzz authors, in full in the license text | Old MIT license | Subsets of fonts |
| Highway | Copyright (c) The Highway Project Authors | Apache-2.0 or BSD-3-Clause | SIMD support library |
| ICU | Copyright Unicode, Inc. | Unicode-3.0 | Unicode support |
| libjpeg-turbo | Copyright (C) 1991-2024 The libjpeg-turbo Project and many others | IJG, BSD-3-Clause and Zlib | JPEG. This software is based in part on the work of the Independent JPEG Group. |
| OpenJPEG | Copyright The OpenJPEG authors | BSD-2-Clause | JPEG 2000 |
| Little CMS | Copyright Marti Maria Saguer | MIT | Colour profiles |
| zlib | Copyright Jean-loup Gailly and Mark Adler | Zlib | Compression |
| Emscripten, musl, libc++, libc++abi and compiler-rt | The Emscripten, musl and LLVM authors | MIT, and Apache-2.0 with LLVM exceptions | C and C++ runtime of the module |

## Markdown

The `markdown` package links a Markdown parser. It keeps its own license; the license text ships with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/yuin/goldmark`](https://pkg.go.dev/github.com/yuin/goldmark) | Copyright (c) 2019 Yusuke Inuzuka | MIT | Parser of CommonMark with tables, strikethrough and task check boxes |

## Shell syntax

The `snippets` package links a parser of shell commands. It keeps its own license; the license text ships with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`mvdan.cc/sh/v3`](https://pkg.go.dev/mvdan.cc/sh/v3) | Copyright (c) 2016, Daniel Martí | BSD-3-Clause | Parser of sh, bash and zsh |

## WebP

The `picture` package links a WebP decoder. It keeps its own license; the license text ships with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`golang.org/x/image`](https://pkg.go.dev/golang.org/x/image) | Copyright 2009 The Go Authors | BSD-3-Clause | Decoder of WebP images |

## Syntax highlighting

The `highlight/code` package links the lexers of chroma and the regular expression engine they use. Only an
application that imports this package contains them. Each keeps its own license; the license texts ship with
the modules.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/alecthomas/chroma/v2`](https://pkg.go.dev/github.com/alecthomas/chroma/v2) | Copyright (C) 2017 Alec Thomas | MIT | Lexers of the programming languages |
| [`github.com/dlclark/regexp2/v2`](https://pkg.go.dev/github.com/dlclark/regexp2/v2) | Copyright (c) Doug Clark | MIT | Regular expressions of the lexers |

## Icon set of the TUI

`tui/icons` embeds pictures made from SVG files of [Tabler Icons](https://github.com/tabler/tabler-icons) `v3.59.0`,
variant `filled`, and variant `outline` for `arrow-back-up`, `arrow-bar-to-right`, `arrow-forward-up`,
`arrows-horizontal`, `braces`, `git-branch`, `maximize` and `refresh`, which have no filled variant, Copyright (c)
2020-2026 Paweł Kuna, under the MIT License. The unchanged originals and the license are in `tui/icons/svg`; the PNG
files in `tui/icons/png` are scaled from them and reduced to their opacity. The
Nerd Font glyphs of the icons are code points of Nerd Fonts `v3.4.0` (`glyphnames.json`); no font data is included.

## Logos of services

`tui/logos` embeds pictures of 128 pixels made from SVG files of three collections. The unchanged originals and the
license of each collection are in `tui/logos/svg`. The PNG files in `tui/logos/png` are scaled from them. Infomaniak
is reduced to its opacity, so it takes the color of the text. Make is drawn in black and in white from its opacity.
Lexware and SeaTable are rendered from the SVG files unchanged in color.

| Collection | Version | Copyright | License |
| --- | --- | --- | --- |
| [Simple Icons](https://github.com/simple-icons/simple-icons) | `16.41.0` | Simple Icons contributors | CC0-1.0 |
| [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons) | commit `a3b1928ca23eb004d33577c7473474aeb0d58bef` | Copyright (c) 2024 Bjorn Lammers, Meier Lukas, Thomas Camlong and Homarr Labs | Apache-2.0 |
| [selfh.st Icons](https://github.com/selfhst/icons) | commit `2d67cb84b54ff8282ff4914a0599b57a71c2009a` | none stated in the collection | CC BY 4.0 |

The Lexware logo is from selfh.st Icons, file `svg/lexware.svg`, available at https://github.com/selfhst/icons under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). It was scaled to a PNG of 128 pixels, which is a change.
The collection comes without a warranty.

The names and logos are trademarks of their owners. The logos only name the service. They imply no connection with
the owners and no endorsement by them. The license of a collection does not include the trademark right, which is
checked for each logo. The result of the check, with the policy of the owner where the owner has published one:

| Logo | Source | License | Result of the trademark check |
| --- | --- | --- | --- |
| GitHub, dark form on a light ground and light form on a dark ground | Dashboard Icons, `github`, `github-light` | Apache-2.0 | [Logo policy](https://brand.github.com/foundations/logo) allows a permitted logo to show that a project integrates with GitHub, in black or white, unaltered, with no suggestion of being GitHub. |
| Telegram | Dashboard Icons, `telegram` | Apache-2.0 | [Telegram](https://telegram.org/tour/screenshots) allows its logos for illustrations and buttons, if people understand the use is not an official representation of Telegram. |
| Todoist | Dashboard Icons, `todoist` | Apache-2.0 | no published guideline found |
| n8n | Dashboard Icons, `n8n` | Apache-2.0 | no published guideline for third parties found; the [logo guidelines](https://guidelines.n8n.design/logo) cover the own use of the logo only |
| BookStack | Dashboard Icons, `bookstack` | Apache-2.0 | no published guideline found; [BookStack](https://www.bookstackapp.com/about/) is a registered trademark |
| Matomo | Dashboard Icons, `matomo` | Apache-2.0 | [Trademark policy](https://matomo.org/trademark/) allows the mark for software meant for use with Matomo, in its official colors and proportions, with no suggestion of approval, sponsoring or affiliation. |
| Infomaniak, one color | Simple Icons, `infomaniak` | CC0-1.0 | no published guideline found |
| Make, black on a light and white on a dark ground | Simple Icons, `make` | CC0-1.0 | [Brand guidelines](https://www.make.com/brand-guidelines.pdf) ask for black or white with the most contrast outside the own context, at least 96 pixels wide, with clear space, and not recolored or redrawn. The picture is the one of Simple Icons, not the file Make provides. |
| Lexware | selfh.st Icons, `lexware` | CC BY 4.0 | no brand guideline found; the [press page](https://www.lexware.de/presse/news-pressemitteilungen/pressematerialien) offers the logo for work and reporting about Lexware |
| SeaTable | Dashboard Icons, `seatable` | Apache-2.0 | no published guideline found |

The logos of AWS and Google Analytics are not included. The trademark guidelines of AWS allow third parties its name
in plain text only, and those of Google Analytics allow only the logos Google provides, in a minimum size and with a
link to the service.
