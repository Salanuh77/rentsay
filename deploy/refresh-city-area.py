"""Atomically install the publisher's latest DB-IP City Lite MMDB on the pilot."""
import argparse
import gzip
import hashlib
from pathlib import Path
import os
import re
import tempfile
import urllib.request


PAGE = "https://db-ip.com/db/download/ip-to-city-lite"
URL = r"https://download\.db-ip\.com/free/dbip-city-lite-(\d{4}-\d{2})\.mmdb\.gz"
CHUNK = 1024 * 1024
MARKER = b"\xab\xcd\xefMaxMind.com"


def release(html):
    link = re.search(URL, html)
    if not link:
        raise ValueError("Publisher MMDB release link is missing")
    block = html[:link.start()].rsplit("<dl", 1)[-1]
    checksum = re.search(r"SHA1SUM\s*</dt>\s*<dd[^>]*>([a-f0-9]{40})</dd>", block, re.I)
    if not checksum or not re.search(r">\s*MMDB\s*</dd>", block, re.I):
        raise ValueError("Publisher MMDB checksum is missing")
    return link[0], link[1], checksum[1].lower()


def copy_checked(source, target, limit):
    sha = hashlib.sha1()
    size = 0
    while data := source.read(CHUNK):
        size += len(data)
        if size > limit:
            raise ValueError("Release exceeds size limit")
        sha.update(data)
        target.write(data)
    return sha.hexdigest()


def refresh(directory):
    directory.mkdir(parents=True, exist_ok=True)
    headers = {"User-Agent": "RentSay/1.0 (+https://rentsay.com; City Lite release updater)"}
    with urllib.request.urlopen(urllib.request.Request(PAGE, headers=headers), timeout=45) as info:
        url, version, expected = release(info.read(2*CHUNK).decode())
    target = directory / "dbip-city-lite.mmdb"
    stamp = directory / "release"
    if target.is_file() and stamp.is_file() and stamp.read_text().strip() == f"{version} {expected}":
        return f"DB-IP City Lite {version} already installed"
    with tempfile.TemporaryDirectory(dir=directory) as temp:
        archive = Path(temp) / "data.gz"
        file = Path(temp) / "city.mmdb"
        with urllib.request.urlopen(urllib.request.Request(url, headers=headers), timeout=90) as src, archive.open("wb") as dst:
            compressed = copy_checked(src, dst, 256*CHUNK)
        with gzip.open(archive, "rb") as src, file.open("wb") as dst:
            plain = copy_checked(src, dst, 512*CHUNK)
        if expected not in {plain, compressed}:
            raise ValueError("DB-IP City Lite checksum mismatch")
        with file.open("rb") as src:
            src.seek(-min(128*1024, file.stat().st_size), os.SEEK_END)
            if MARKER not in src.read():
                raise ValueError("Invalid MMDB metadata")
        os.chmod(file, 0o644)
        os.replace(file, target)
        marker = Path(temp) / "release"
        marker.write_text(f"{version} {expected}\n")
        os.replace(marker, stamp)
    return f"Installed DB-IP City Lite {version}, {target.stat().st_size} bytes"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--directory", type=Path, default=Path("/srv/rentsay/data/geoip"))
    args = parser.parse_args()
    print(refresh(args.directory))
