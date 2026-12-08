import gzip
import hashlib
import importlib.util
import io
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch


spec = importlib.util.spec_from_file_location("city_area", Path(__file__).with_name("refresh-city-area.py"))
city_area = importlib.util.module_from_spec(spec)
spec.loader.exec_module(city_area)


class CityRelease(unittest.TestCase):
    def test_publisher_refresh_and_failed_replacement(self):
        data = b"test database" + city_area.MARKER + b"test metadata"
        archive = gzip.compress(data)
        digest = hashlib.sha1(data).hexdigest()

        def page(version):
            return io.BytesIO(
                f'<dl><dt>Format</dt><dd>MMDB</dd><dt>SHA1SUM</dt><dd>{digest}</dd></dl>'
                f'<a href="https://download.db-ip.com/free/dbip-city-lite-{version}.mmdb.gz">'.encode()
            )

        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            with patch("urllib.request.urlopen", side_effect=[page("2026-12"), io.BytesIO(archive)]):
                city_area.refresh(path)
            with patch("urllib.request.urlopen", side_effect=[page("2026-12")]) as getter:
                city_area.refresh(path)
                self.assertEqual(getter.call_count, 1)
            with patch("urllib.request.urlopen", side_effect=[page("2027-01"), io.BytesIO(gzip.compress(b"corrupt"))]):
                with self.assertRaisesRegex(ValueError, "checksum mismatch"):
                    city_area.refresh(path)
            self.assertEqual((path / "dbip-city-lite.mmdb").read_bytes(), data)
            self.assertEqual((path / "release").read_text(), f"2026-12 {digest}\n")
