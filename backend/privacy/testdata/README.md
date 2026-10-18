> Development reference. Historical test counts and external evidence links below are not verification of this handoff. See the root STATUS.md for current scope and checks.

# Original-Python privacy parity oracle

`python_vectors.json` is generated, not hand-authored:

```sh
python3 privacy-next/export_go_vectors.py
python3 privacy-next/export_go_vectors.py --check
```

Run from the repository's `interim_registers` directory (the script itself works from any directory). The script imports the original `privacy-next/privacy.py` and original test fixture factory. It makes no network calls and uses synthetic data only.

The 111 vectors include 15 allow and 96 deny decisions. Every entry records:

- `policy`: exact input object, including intentionally malformed policies
- `context`: request privacy context
- `inventory`: trusted default fixture inventory, or null for missing classification
- `resources`: explicit resource IDs, tenant/organization bindings, privacy contexts, and per-resource trusted inventories
- `actor_binding`, `action`, and RFC3339 `clock`
- `approved`, `evidence_ok`, `grant`: current trusted callback results; initial adoption uses an approving callback
- `revoked`, `superseded`: post-adoption registry changes
- `evidence_denied`: individual evidence references rejected by the trusted fixture verifier
- `expected`: Python decision, SHA-256 of Python canonical JSON, phase statuses, and diagnostic denial reason

Go compares decisions and digests for every vector. Diagnostic reason text is not a cross-language API contract. Phase metadata is compared for valid typed phases; Python's standalone helper treats malformed boolean values truthily even though policy validation rejects those policies.

Coverage includes start/end/review/retention/vendor boundaries; unknown, revoked and superseded references; current approval, grant and evidence; unapproved categories, fields, ages, flows and compartments; malformed policy shapes; current/future/unconfirmed phase metadata; partition and request-context mismatches; and Unicode ASCII-escaped canonical hashing (combining characters, astral characters, controls, U+2028/U+2029 and HTML punctuation).

Dependency cases deliberately supply the complete trusted closure, including historical resources. They verify that the evaluator checks every supplied resource. They do not prove graph discovery, database durability, concurrent transaction fencing, real inventory classification, legal adoption, or production release readiness.

`TestPythonFixtureReproducible` checks the original script when Python and its source are available; the frozen vectors remain executable Go tests without Python.
