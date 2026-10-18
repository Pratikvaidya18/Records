# Vendored script fonts (statutory renderer)

Source: npm `@fontsource/noto-sans-<script>@5.3.0` (fetched with `npm pack`, published 2026-07-19).
Only the script subset (`files/noto-sans-<script>-<script>-{400,700}-normal.woff2`) is vendored;
Latin text uses the pinned Liberation Sans in `backend/render/fonts`, Kannada uses the pinned
Noto Sans Kannada TTFs there. Licence: SIL Open Font License 1.1 (each package's `LICENSE` is kept as
`LICENSE-OFL-noto-sans-<script>.txt`, copyright The Noto Project Authors). Files are unmodified and
pinned by SHA-256 in `fonts.go` (`scriptFonts`); a mismatch blocks rendering.

| Package (npm integrity) | File | SHA-256 |
|---|---|---|
| @fontsource/noto-sans-devanagari@5.3.0 (sha512-7khYmipS/5KAUUmrO1DKir8yL8XI00d0+ZE9BqbS8XF1jzObv6CpPOk3UeYxF+Pvi8bx9bBvprBCOcbx/eQWTQ==) | noto-sans-devanagari-devanagari-400-normal.woff2 | f86f14cbd1004f5795689ee9cc70d5d87d915f5135b30283525c1c7b8f0eb192 |
| | noto-sans-devanagari-devanagari-700-normal.woff2 | 6a68069c959d7f3c02f4062dd9be85327448b5d753e95455b1c0320f37f68fc1 |
| @fontsource/noto-sans-bengali@5.3.0 (sha512-EFBMU0UvzyFSc1ERK369zfqEu6DMRuWmCQ2+2ahhQTQAIDPEyN1UYlQdQeFkheu2DWG2hfdwrhiLlGFl2sSr/A==) | noto-sans-bengali-bengali-400-normal.woff2 | adb805ae2eb639cc5d7276ee0e3798a8092fbfe02a6e5a0e19d82587680b528c |
| | noto-sans-bengali-bengali-700-normal.woff2 | 67ffaf548d85c2022569374b5401cd8d296a2434c2df4b57399c31f9118ce8c3 |
| @fontsource/noto-sans-gurmukhi@5.3.0 (sha512-kORmHl4RCqVsPwDPgWxCHWUETSnI+6m6aPsJmGf7K3PJorPKHUZesABxhZcsnYVZkKS/4abE3QgJgjuhWpA13g==) | noto-sans-gurmukhi-gurmukhi-400-normal.woff2 | a66c5f026e9dec312d62e65328b0522efd0235e10f1b36a72e5b803f459f56d2 |
| | noto-sans-gurmukhi-gurmukhi-700-normal.woff2 | 3141c980e01b6be011bd1d56293e302a4ab2fa888bf515f46f8777e6479cefbe |
| @fontsource/noto-sans-gujarati@5.3.0 (sha512-vTIzI/j4B6FTQ8LV+0e8Ozp8eXNMHWWD8fsVvfaUjhD6w/TPDugOss88k3eMzDcR5lR+XxQCKgUd6V8qRROjtg==) | noto-sans-gujarati-gujarati-400-normal.woff2 | 6490241c73f384a2462c13ce37381aa836c59a3e5b303d21a39eb52ed4d9a1d7 |
| | noto-sans-gujarati-gujarati-700-normal.woff2 | 14e3750270cb3fcc24381dbe3f4a0dc34be37fd2027c2466cc6fdfadee115ef7 |
| @fontsource/noto-sans-oriya@5.3.0 (sha512-nl5R08M+PHfiRJNdlxy5mPDpeFzKa16p14MprNsSKJn7QyJtU3PZ2CHi3x/9vzw05ox+In9i8BmVnPRrK4R/jg==) | noto-sans-oriya-oriya-400-normal.woff2 | 7a8423c635edff22719ec5ec3e49cb2e9dfa048011b1b1f7b2295b15beac57b9 |
| | noto-sans-oriya-oriya-700-normal.woff2 | 59e0a342b281aa6d290c6cf84d5fbf17445e542391d3434c8351cbabe757db8f |
| @fontsource/noto-sans-tamil@5.3.0 (sha512-webid7fyBljiIEJ1hXuey48vCUe2Oq3/EwYjo6XBtXItO9FoUmqy0bEnXA5iE++iC324BTI8QMy80SYtDheCzA==) | noto-sans-tamil-tamil-400-normal.woff2 | 6b240e875a16a2e0c1c918f9927531c3bf27874768bdaef9f204da88270275c8 |
| | noto-sans-tamil-tamil-700-normal.woff2 | 2ec87bed050fbedcb2a3c167d8fd961d37d9aceb8db5d6ca47bbff794115b967 |
| @fontsource/noto-sans-telugu@5.3.0 (sha512-D5AD91Ok2wURk6Vf4sOe2KA3nf0M7qePboNVuvJbguOqLAplh3cGkEIX1qi9u1Jjcz9QWblQ5BbTXI/c+QjB9Q==) | noto-sans-telugu-telugu-400-normal.woff2 | 98b86e85da4f346bad6585b1e8b695696e38d002ed0e874da26c762f488f3d57 |
| | noto-sans-telugu-telugu-700-normal.woff2 | cdffe38832fb6308a2a391087845c1920462bd608c4e65d9798d1df707e7cb41 |
| @fontsource/noto-sans-malayalam@5.3.0 (sha512-JVWpPkzNkbZTLradEAu8y5dDCgDsPLzvJrY1mEtt0NGG095aPyfhpTmq+wnGBBhvNRU9WEeATGI/w/YocbjQsg==) | noto-sans-malayalam-malayalam-400-normal.woff2 | 4b0f383b9ebf2e7ecc82a06dc5e40efec4bd6d7a4f1a090652028ab856412dfe |
| | noto-sans-malayalam-malayalam-700-normal.woff2 | efa8853223b300f62694dd5bd36066742e9bb556297db983deae3e88329ea503 |

Watermark: `../assets/karma-k-watermark.png` is a byte-for-byte copy of
`formats/brand/karma-k-watermark.png`, SHA-256 `edd824449e5892fc096842d47b62ccf4be5dce2d9dc3ad5f7c0b18dceae09fa4`.

Width estimates: these WOFF2 faces are not parsed for metrics. Line breaking for these scripts uses a
conservative per-character estimate (0.88 em per base letter, 0.385 em per spacing mark, 0 for
non-spacing marks), so cells may wrap earlier than strictly needed but are not expected to overflow.
