"""Verify exactly the six supported archives and the notices shipped inside each."""

import hashlib
import sys
import tarfile
import zipfile
from pathlib import Path


def verify(dist):
    root = Path(__file__).resolve().parents[1]
    documents = {name: (root / name).read_bytes() for name in
                 ("README.md", "LICENSE", "THIRD_PARTY_NOTICES.txt")}
    sums = {}
    for line in (dist / "checksums.txt").read_text().splitlines():
        digest, name = line.split()
        if name in sums:
            raise ValueError(f"duplicate checksum for {name}")
        sums[name] = digest

    expected = set()
    for system in ("darwin", "linux", "windows"):
        for arch in ("amd64", "arm64"):
            windows = system == "windows"
            binary = "agent-notifier.exe" if windows else "agent-notifier"
            archive = dist / (f"agent-notifier_{system}_{arch}." + ("zip" if windows else "tar.gz"))
            expected.add(archive.name)
            if hashlib.sha256(archive.read_bytes()).hexdigest() != sums.get(archive.name):
                raise ValueError(f"incorrect checksum for {archive.name}")
            if windows:
                with zipfile.ZipFile(archive) as package:
                    names = package.namelist()
                    contents = {name: package.read(name) for name in names}
            else:
                with tarfile.open(archive, "r:gz") as package:
                    names = package.getnames()
                    if not all(item.isfile() for item in package) or not package.getmember(binary).mode & 0o111:
                        raise ValueError(f"invalid member type or executable mode in {archive.name}")
                    contents = {name: package.extractfile(name).read() for name in names}
            if sorted(names) != sorted([binary, *documents]) or not contents.pop(binary):
                raise ValueError(f"incorrect archive layout in {archive.name}")
            if contents != documents:
                raise ValueError(f"incorrect documentation in {archive.name}")
            print(f"Verified {archive.name}")
    if sums.keys() != expected:
        raise ValueError("unexpected files in checksum manifest")
    # These are the glob patterns uploaded by CI.
    published = {p.name for pattern in ("agent-notifier_*.tar.gz", "agent-notifier_*.zip") for p in dist.glob(pattern)}
    if published != expected:
        raise ValueError("unexpected release archives")


if __name__ == "__main__":
    verify(Path(sys.argv[1]))
