#!/usr/bin/env python3
"""Extract text from a PDF (or pass through a text/CSV file).

    python3 extract_text.py --file <path> [--json] [--page N]

Two backends, tried in order:

  1. pdfplumber   - pure Python (pdfminer.six), no system packages, portable.
  2. macOS PDFKit - via `osascript -l JavaScript`. Zero install, works when
                    neither pdfplumber nor poppler is present. This fallback is
                    not academic: it is how the reference documents for this
                    toolkit were actually read, on a Mac with no poppler and no
                    Python PDF libraries.

Output: {"status":"ok","backend":...,"pages":[{"page":1,"text":...}], ...}
Exits 2 (missing) when no backend can read the file, rather than returning
empty text that downstream parsers would silently treat as "no data".
"""

import json
import os
import subprocess
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from _common import (arg, emit, fail, missing, require, sha256_file,  # noqa: E402
                     EXIT_OK)

JXA = r'''
ObjC.import("PDFKit"); ObjC.import("Foundation");
function run(argv) {
  var d = $.PDFDocument.alloc.initWithURL($.NSURL.fileURLWithPath(argv[0]));
  if (!d.js) { return JSON.stringify({error: "PDFKit could not open the file"}); }
  var out = [];
  for (var i = 0; i < d.pageCount; i++) {
    var p = d.pageAtIndex(i);
    out.push({page: i + 1, text: p ? (p.string.js || "") : ""});
  }
  return JSON.stringify({pages: out});
}
'''


def via_pdfplumber(path):
    try:
        import pdfplumber  # noqa
    except ImportError:
        return None
    import pdfplumber
    pages = []
    with pdfplumber.open(path) as pdf:
        for i, page in enumerate(pdf.pages, 1):
            pages.append({"page": i, "text": page.extract_text() or ""})
    return pages


def via_pdfkit(path):
    if sys.platform != "darwin":
        return None
    try:
        r = subprocess.run(
            ["osascript", "-l", "JavaScript", "-e", JXA, os.path.abspath(path)],
            capture_output=True, text=True, timeout=120)
    except (OSError, subprocess.TimeoutExpired):
        return None
    if r.returncode != 0 or not r.stdout.strip():
        return None
    try:
        data = json.loads(r.stdout.strip())
    except json.JSONDecodeError:
        return None
    if "error" in data:
        return None
    return data.get("pages")


def main(argv):
    path = require(argv, "file", "extract_text.py --file <path> [--page N]")
    if not os.path.exists(path):
        fail("file not found: %s" % path)

    ext = os.path.splitext(path)[1].lower()
    if ext in (".csv", ".txt", ".md", ".json"):
        with open(path, "r", encoding="utf-8", errors="replace") as fh:
            text = fh.read()
        emit({"status": "ok", "backend": "plaintext", "file": os.path.basename(path),
              "sha256": sha256_file(path), "page_count": 1,
              "pages": [{"page": 1, "text": text}]}, EXIT_OK)

    if ext != ".pdf":
        fail("unsupported file type %r" % ext,
             hint="Handled: .pdf via pdfplumber/PDFKit; .csv/.txt/.md/.json read directly.")

    backend, pages = None, None
    for name, fn in (("pdfplumber", via_pdfplumber), ("macos_pdfkit", via_pdfkit)):
        pages = fn(path)
        if pages is not None:
            backend = name
            break

    if pages is None:
        missing("pdf_text", "no working PDF backend for %s" % os.path.basename(path),
                need=["pip install pdfplumber",
                      "or run on macOS where the PDFKit fallback is available"],
                tried=["pdfplumber", "macos_pdfkit" if sys.platform == "darwin"
                       else "macos_pdfkit (skipped: not darwin)"])

    if not any((p.get("text") or "").strip() for p in pages):
        missing("pdf_text",
                "%s opened but contains no extractable text layer"
                % os.path.basename(path),
                need=["a text-layer PDF, or OCR the scan first (e.g. tesseract)"],
                backend=backend, page_count=len(pages))

    want = arg(argv, "page")
    if want not in (None, True):
        pages = [p for p in pages if p["page"] == int(want)]

    emit({"status": "ok", "backend": backend, "file": os.path.basename(path),
          "sha256": sha256_file(path), "page_count": len(pages), "pages": pages}, EXIT_OK)


if __name__ == "__main__":
    main(sys.argv[1:])
