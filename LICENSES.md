# Licences · formsocial

FormSocial is GPL-3.0-only (LICENSE, NOTICE). Everything it carries must be compatible with GPL-3.0. Nothing is added to the tree before it is entered here.

## Server (Go)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| modernc.org/sqlite | 1.60.1 | BSD-3-Clause | internal/store, the database driver |
| modernc.org/libc, mathutil, memory | as in go.sum | BSD-3-Clause | brought by the driver |
| github.com/dustin/go-humanize | 1.0.1 | MIT | brought by the driver |
| github.com/google/uuid | 1.6.0 | BSD-3-Clause | brought by the driver |
| github.com/mattn/go-isatty | 0.0.24 | MIT | brought by the driver |
| github.com/ncruces/go-strftime | 1.0.0 | MIT | brought by the driver |
| github.com/remyoudompheng/bigfft | as in go.sum | BSD-3-Clause | brought by the driver |
| golang.org/x/sys | 0.48.0 | BSD-3-Clause | brought by the driver |

## Web client (build tools only, nothing shipped to the browser from them)

| Component | Version | Licence | Where |
| --- | --- | --- | --- |
| vite | ^8.3.3 | MIT | web, the build |
| typescript | ^7.0.2 | Apache-2.0 | web, the type check |
| @types/node | ^22.20.5 | MIT | web, types for the build config |

## Programs FormSocial calls but does not ship

| Program | Licence | Note |
| --- | --- | --- |
| ffmpeg, ffprobe | LGPL or GPL, by the build the person installs | Found on PATH or through FORMSOCIAL_FFMPEG and FORMSOCIAL_FFPROBE. A separate program, never bundled. |

## Patterns followed, with no file copied in this version

- nodemode-dev/form.md (Apache-2.0): the module seam, the settings table, numbered embedded migrations, the embedded web client, the Vite proxy with the Origin rewrite. Written fresh here.
