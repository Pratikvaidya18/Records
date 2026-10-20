# Advisory report fonts and brand mark

Embedded in the advisory print HTML (`advisory_print.go`) and pinned by SHA-256 in
`advisory_fonts.go`; a mismatch stops printing. All fonts are licensed under the SIL Open Font
License 1.1; each licence is kept beside the files. Files are unmodified.

| Face | File | Source | SHA-256 |
|---|---|---|---|
| IBM Plex Serif Regular (body, legal text) | IBMPlexSerif-Regular.ttf | IBM Plex distribution (IBM Corp., OFL) | 77cd233a2af8dc6b1022faea3bb3b01f3c75af68bcf530cb6aeb15982ff3dbb7 |
| IBM Plex Serif Bold | IBMPlexSerif-Bold.ttf | as above | b8d294e9b5c5a0940f167c3ced0f7ef2e3f57082ca3ff096ef30e86e26c1c159 |
| IBM Plex Serif Italic | IBMPlexSerif-Italic.ttf | as above | b11f1048745e715a55c9d837b3f10226ca3d78867b7db7251ddad8f98dcf0f38 |
| DM Sans 400 (tables, labels) | dm-sans-latin-400-normal.woff2 | npm @fontsource/dm-sans@5.3.0 | 4ab51eb2cd7305d177187908d6397474d4520663f6c6e572feb0a64f4fa80006 |
| DM Sans 700 | dm-sans-latin-700-normal.woff2 | as above | 35c5efa0e5daa52ee5c6500f5be354bf751fb65c4e49e1d6806c6eb5883e8fe9 |
| Manrope 700 (headings) | manrope-latin-700-normal.woff2 | npm @fontsource/manrope@5.3.0 | d2a12c85a831e4b5db341767d0347fa3d1361d22a1fcb3e361a16b6c90080f71 |
| Manrope 800 | manrope-latin-800-normal.woff2 | as above | 74c161dbcbce7c3590803cc72dc1f63313c360e13367aba5075a7b7b3818ea49 |

Kannada text uses the pinned Noto Sans Kannada faces in `backend/render/fonts`.

`karma-k-watermark.png` is a byte-for-byte copy of `backend/statutory/assets/karma-k-watermark.png`
(SHA-256 `edd824449e5892fc096842d47b62ccf4be5dce2d9dc3ad5f7c0b18dceae09fa4`, the same pin as
`statutory.WatermarkSHA256`).
