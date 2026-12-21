#!/usr/bin/env python3
"""Publish a comic catalog for Settings -> Databases as the GitHub release "catalog".

    python publish-catalog.py hermes-metadata.db [owner/repository]

Needs the GitHub CLI (gh) with access to the repository.
"""
import gzip
import hashlib
import json
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

NOTES = """Comic catalog for Hermes, downloaded under Settings, Databases.

Data: [Grand Comics Database](https://www.comics.org/), licensed
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/), snapshot {snapshot}. Changes: English
and German comics only, converted with `tools/gcd-to-hermes.py`. The same license applies."""


def main():
    if len(sys.argv) not in (2, 3):
        sys.exit(__doc__)
    catalog = Path(sys.argv[1]).resolve(strict=True)
    repository = sys.argv[2] if len(sys.argv) == 3 else "supaeasy/Hermes"
    db = sqlite3.connect(catalog.as_uri() + "?mode=ro", uri=True)
    info = dict(db.execute("SELECT key, value FROM metadata_info"))
    if not db.execute("SELECT 1 FROM issue_details LIMIT 1").fetchone():
        sys.exit("The catalog contains no issue details, please build it again.")
    db.close()

    def gh(*args, check=True):
        return subprocess.run(["gh", *args, "-R", repository], check=check).returncode

    with tempfile.TemporaryDirectory() as folder:
        packed = Path(folder, "hermes-metadata.db.gz")
        with open(catalog, "rb") as source, gzip.open(packed, "wb", 6) as target:
            shutil.copyfileobj(source, target, 1 << 20)
        with open(packed, "rb") as file:
            checksum = hashlib.file_digest(file, "sha256").hexdigest()
        manifest = Path(folder, "catalog.json")
        manifest.write_text(json.dumps({
            "version": f"{info['snapshot_date']}.{info['revision']}",
            "size": packed.stat().st_size, "bytes": catalog.stat().st_size, "sha256": checksum}))
        notes = NOTES.format(snapshot=info["snapshot_date"])
        if gh("release", "view", "catalog", check=False):
            gh("release", "create", "catalog", "--latest=false", "--title", "Comic catalog", "--notes", notes)
        else:
            gh("release", "edit", "catalog", "--notes", notes)
        # The manifest comes last, so nobody downloads an incomplete catalog.
        gh("release", "upload", "catalog", str(packed), "--clobber")
        gh("release", "upload", "catalog", str(manifest), "--clobber")
    print(f"Published {info['snapshot_date']}.{info['revision']}")


if __name__ == "__main__":
    main()
