# Experimental draft renderer

This package contains the earlier direct-PDF Form XVII and data-quality summary renderer. It is separate from source-driven Form T generation.

The experimental source uses Python 3, openpyxl and PyMuPDF for controlled draft geometry from the saved workbook. The PyMuPDF dependency remains unqualified. An approved version and security/licensing review are required before provisioning or running this path. Required workbook and font assets are included, and original font licence notices are retained. The code uses Unix process control and Python Unix modules.

Template IDs and renderer/dependency hashes remain pinned. Exact decimal validation and numeric width checks can block generation. No silent rounding, shrinking or fabricated output is introduced by this handoff.

The supplied specimen workbook includes labelled dummy examples and illustrative rule text. It is not an approved legal source. Draft pagination, language support, source Arial substitution and Kannada search/copy remain bounded limitations. This package does not resolve the exact bilingual Form T requirement.

See the root [STATUS.md](../../STATUS.md), [DEPENDENCIES.md](../../DEPENDENCIES.md) and [VERIFICATION.md](../../VERIFICATION.md). Earlier test receipts outside this package are not current handoff verification.
