"""Package two DSM executables without accessing an installed panel."""
import json
from pathlib import Path
import re
import sys
import tarfile

import manage


def package(version):
    if not re.fullmatch(r"v2\.\d+\.\d+-(?:synology(?:\.\d+)?|ci\.[0-9a-f]{12})", version):
        raise ValueError("invalid Synology version")
    build = Path("build")
    manifest = {
        "version": version,
        "sha256": {name: manage.digest(build / name) for name in manage.BINARIES},
    }
    (build / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
    manage.validate_package(build)
    dist = Path("dist")
    dist.mkdir(exist_ok=True)
    archive = dist / f"1panel-{version}-linux-amd64.tar.gz"
    with tarfile.open(archive, "w:gz", compresslevel=6) as out:
        for name in (*manage.BINARIES, "manifest.json"):
            out.add(build / name, arcname=name, recursive=False)
        for name in ("manage.py", "README.md"):
            out.add(Path(__file__).with_name(name), arcname=name, recursive=False)
    archive.with_suffix(".gz.sha256").write_text(f"{manage.digest(archive)}  {archive.name}\n")


if __name__ == "__main__":
    package(sys.argv[1])
