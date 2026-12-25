# Hermes imaging security backport

Original module: github.com/disintegration/imaging v1.6.2
License: MIT (original LICENSE retained)

Security fix: CVE-2023-36308
Author of fix: Kovid Goyal
Commit: 68f6e7d85d4eded72af15aa66f93a74a7f4b8fcd

Reference:
https://sources.debian.org/patches/golang-github-disintegration-imaging/1.6.2-3/CVE-2023-36308.patch/

The scanner palette allocation is expanded to at least
256 entries. Existing image-processing algorithms are retained.
