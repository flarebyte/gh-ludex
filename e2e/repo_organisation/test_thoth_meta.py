import re
import unittest

from . import ROOT


PIPELINES = {
    "pipeline-go-maat.thoth.cue": "shared/go/all",
    "pipeline-go-test-maat.thoth.cue": "shared/go/all",
    "pipeline-python-test-maat.thoth.cue": "shared/python/all",
}


class ThothMetaTest(unittest.TestCase):
    def test_metadata_and_pipeline_files_exist(self):
        self.assertTrue((ROOT / "thoth-meta").is_dir(), "Add the thoth-meta/ directory.")
        for filename in PIPELINES:
            with self.subTest(pipeline=filename):
                self.assertTrue((ROOT / filename).is_file(), f"Add {filename} at the repository root.")

    def test_sync_maps_pipelines_from_reserve(self):
        path = ROOT / "sync.gh-arrow.cue"
        self.assertTrue(path.is_file(), "Add sync.gh-arrow.cue at the repository root.")
        manifest = path.read_text(encoding="utf-8")
        mappings = [
            dict(re.findall(r'\b(source|destination)\s*:\s*"([^"]+)"', entry))
            for entry in re.findall(r"\{([^{}]*)\}", manifest)
        ]
        for filename, directory in PIPELINES.items():
            with self.subTest(pipeline=filename):
                source = f"github:flarebyte:baldrick-reserve:{directory}/{filename}"
                self.assertIn({"source": source, "destination": filename}, mappings,
                              f"Map {source} to {filename} in {path.name}.")
