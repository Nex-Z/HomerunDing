import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import backup


class Daily(unittest.TestCase):
    def test_rotation_and_failed_restore(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            daily = root / "daily"
            daily.mkdir(mode=0o700)
            def sample(parent, number):
                folder = parent / f"daily-20260101T000000Z-{number:06x}"
                folder.mkdir()
                for ext in ("dump", "sha256"):
                    (folder / ("homerunding." + ext)).touch()
                os.utime(folder, (number, number))
                return folder

            manual = sample(root, 0)
            extra = sample(daily, 0)
            (extra / "notes").touch()
            external = sample(root, 99)
            link = daily / "daily-20260101T000000Z-ffffff"
            link.symlink_to(external, target_is_directory=True)
            old = [sample(daily, i) for i in range(1, 15)]
            argv = ["backup", "--daily", "--binary", "panel", "--output", tmp]
            with patch("sys.argv", argv), patch.object(backup, "dump", lambda p, c: p.touch()), \
                    patch.object(backup, "verify") as check:
                check.side_effect = RuntimeError("restore failed")
                with self.assertRaises(RuntimeError):
                    backup.main()
                self.assertTrue(all(p.exists() for p in old))
                check.side_effect = None
                backup.main()
            self.assertFalse(old[0].exists())
            self.assertTrue(all(p.exists() for p in old[1:] + [manual, extra, link]))
            self.assertTrue((external / "homerunding.dump").exists())
            self.assertEqual(len(list(daily.glob("daily-*"))), 16)


if __name__ == "__main__":
    unittest.main()
