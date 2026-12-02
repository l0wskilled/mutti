#!/usr/bin/env bash
# Builds a signed apt repository from .deb files with apt-ftparchive:
#   scripts/apt-repo.sh <dir with .deb files> <output dir>
# Signs with the only secret key in the GPG keyring.
set -euo pipefail

debs=$1
out=$2
mkdir -p "$out/pool/main/m/mutti"
cp "$debs"/*.deb "$out/pool/main/m/mutti/"
cd "$out"
for arch in amd64 arm64; do
  mkdir -p "dists/stable/main/binary-$arch"
  apt-ftparchive --arch "$arch" packages pool >"dists/stable/main/binary-$arch/Packages"
  gzip -9kf "dists/stable/main/binary-$arch/Packages"
done
apt-ftparchive \
  -o APT::FTPArchive::Release::Origin=mutti \
  -o APT::FTPArchive::Release::Label=mutti \
  -o APT::FTPArchive::Release::Suite=stable \
  -o APT::FTPArchive::Release::Codename=stable \
  -o APT::FTPArchive::Release::Components=main \
  -o "APT::FTPArchive::Release::Architectures=amd64 arm64" \
  release dists/stable >dists/stable/Release.tmp
mv dists/stable/Release.tmp dists/stable/Release
gpg --batch --yes --clearsign -o dists/stable/InRelease dists/stable/Release
gpg --batch --yes --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
gpg --batch --yes --export -o mutti.gpg
