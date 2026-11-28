#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if [ -z "${VERSION:-}" ]; then
  echo "VERSION must be set" >&2
  exit 1
fi

OUTDIR="${OUTDIR:-dist}"
mkdir -p "${OUTDIR}"

if ! command -v nfpm >/dev/null 2>&1; then
  go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.47.0
  export PATH="$(go env GOPATH)/bin:${PATH}"
fi

if [ "$#" -gt 0 ]; then
  arches=("$@")
else
  arches=(amd64 arm64)
fi

package_deb() {
  local arch="$1"
  local binary="$2"
  local staged="$3"
  local config="$4"
  local dest="$5"

  if [ ! -f "${binary}" ]; then
    echo "Missing ${binary}" >&2
    exit 1
  fi

  mkdir -p dist/nfpm-staging
  cp "${binary}" "dist/nfpm-staging/${staged}"

  NFPM_VERSION="${VERSION}" NFPM_ARCH="${arch}" nfpm package \
    -f "${config}" \
    -t "${dest}"

  NFPM_VERSION="${VERSION}" NFPM_ARCH="${arch}" nfpm package \
    --packager archlinux \
    -f "${config}" \
    -t "${OUTDIR}/"

  rm -rf dist/nfpm-staging
}

packaged=0
for arch in "${arches[@]}"; do
  package_deb "${arch}" \
    "${OUTDIR}/icetray-linux-${arch}" \
    icetray \
    build/linux/nfpm/icetray-ci.yaml \
    "${OUTDIR}/icetray_${VERSION}_${arch}.deb"

  package_deb "${arch}" \
    "${OUTDIR}/icetray-headless-linux-${arch}" \
    icetray-headless \
    build/linux/nfpm/icetray-headless.yaml \
    "${OUTDIR}/icetray-headless_${VERSION}_${arch}.deb"

  packaged=$((packaged + 2))
done

if [ "${packaged}" -eq 0 ]; then
  echo "No Debian packages were produced" >&2
  exit 1
fi

echo "==> Debian and Arch packages:"
ls -lh "${OUTDIR}"/icetray_"${VERSION}"_*.deb "${OUTDIR}"/icetray-headless_"${VERSION}"_*.deb \
  "${OUTDIR}"/icetray-*.pkg.tar.zst
