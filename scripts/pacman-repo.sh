#!/usr/bin/env bash
# Builds a signed pacman repository from Arch packages with repo-add, run on Arch Linux:
#   scripts/pacman-repo.sh <dir with .pkg.tar.zst files> <output dir>
# Signs packages and database with the only secret key in the GPG keyring.
set -euo pipefail

pkgs=$1
out=$2
for arch in x86_64 aarch64; do
  mkdir -p "$out/$arch"
  cp "$pkgs"/*-"$arch".pkg.tar.zst "$out/$arch/"
  for pkg in "$out/$arch"/*.pkg.tar.zst; do
    gpg --batch --yes --detach-sign -o "$pkg.sig" "$pkg"
  done
  repo-add --quiet --sign "$out/$arch/mutti.db.tar.gz" "$out/$arch"/*.pkg.tar.zst
  # GitHub Pages serves no symlinks: mutti.db and mutti.files become copies.
  for link in "$out/$arch"/*; do
    if [[ -L $link ]]; then
      cp --remove-destination "$(readlink -f "$link")" "$link"
    fi
  done
done
