"""Regression tests for xlsx_fill.py (run by TestXLSXFillPythonRegression, or
python3 -m unittest test_xlsx_fill from this directory).

EDG-01: a Register Editor layout with the canvas title block reached the
helper with "title_lines": null and generated() raised
TypeError: 'NoneType' object is not iterable (xlsx_fill.py line 317).
"""
import json
import os
import subprocess
import sys
import tempfile
import unittest
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
HELPER = os.path.join(HERE, "xlsx_fill.py")


def run_helper(req):
    with tempfile.TemporaryDirectory() as d:
        with open(os.path.join(d, "request.json"), "w", encoding="utf-8") as f:
            json.dump(req, f)
        p = subprocess.run([sys.executable, "-I", HELPER, d], capture_output=True, text=True, cwd=d)
        out = os.path.join(d, "out.xlsx")
        data = open(out, "rb").read() if os.path.exists(out) else b""
        return p, data


def base_request():
    return {
        "mode": "generated", "prepared_at": "2026-09-30T00:00:00Z",
        "header": [{"label": "Month", "value": "September 2026"}],
        "rows": [["1", "Tony Stark"]], "totals": None,
        "columns": [{"col": 1, "numeric": True}, {"col": 2, "numeric": False}],
        "generated": {"sheet": "Form XIII", "title_lines": [{"text": "Form XIII", "bold": True}],
                      "groups": ["", ""], "labels": ["Sl. No.", "Name"], "numbers": ["(1)", "(2)"],
                      "footer_lines": ["Signature"], "widths": [8, 20], "orientation": "landscape", "paper": "a4"},
    }


def sheet_text(data):
    with zipfile.ZipFile(__import__("io").BytesIO(data)) as z:
        return "".join(z.read(n).decode("utf-8") for n in z.namelist() if n.startswith("xl/worksheets/") or n == "xl/sharedStrings.xml")


class GeneratedWorkbookTests(unittest.TestCase):
    def test_title_lines_present(self):
        p, data = run_helper(base_request())
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("Form XIII", sheet_text(data))

    def test_null_title_lines_is_an_empty_title(self):
        req = base_request()
        req["generated"]["title_lines"] = None  # canvas title block: the title is drawn in the band
        p, data = run_helper(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("Tony Stark", sheet_text(data))

    def test_every_list_may_be_null(self):
        req = base_request()
        for k in ("title_lines", "groups", "numbers", "footer_lines", "widths"):
            req["generated"][k] = None
        for k in ("header", "totals"):
            req[k] = None
        p, data = run_helper(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("Sl. No.", sheet_text(data))

    def test_missing_list_keys(self):
        req = base_request()
        for k in ("title_lines", "groups", "numbers", "footer_lines", "widths"):
            del req["generated"][k]
        del req["header"]
        p, data = run_helper(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertTrue(data)

    def test_short_groups_and_numbers_are_padded(self):
        req = base_request()
        req["generated"]["groups"] = ["Group A"]
        req["generated"]["numbers"] = ["(1)"]
        p, data = run_helper(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertIn("Group A", sheet_text(data))

    def test_cards_mode_with_null_title_lines(self):
        req = base_request()
        req["generated"]["title_lines"] = None
        req["cards"] = [[{"label": "Name", "value": "A"}]]
        req["card_names"] = ["Card 1"]
        p, data = run_helper(req)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertTrue(data)


if __name__ == "__main__":
    unittest.main()
