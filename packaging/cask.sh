#!/bin/bash
# Prints the Homebrew cask of a release. The third argument is "true" if the
# application is notarized by Apple:
#   packaging/cask.sh 1.2.3 <sha256 of the macOS archive> [true] > Casks/github-runner-docker.rb
set -euo pipefail

version="${1:?version without v}"
sha256="${2:?sha256}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "bad version: $version" >&2; exit 1; }
[[ "$sha256" =~ ^[0-9a-f]{64}$ ]] || { echo "bad sha256: $sha256" >&2; exit 1; }

quarantine="" caveats=""
if [[ "${3:-}" != true ]]; then
  quarantine="$(cat <<'PART'
  # The app is not notarized, so macOS would refuse to open it.
  postflight_steps do
    run "/usr/bin/xattr",
        args:           ["-dr", "com.apple.quarantine", "{{appdir}}/GitHub Runner Docker.app"],
        writable_paths: ["GitHub Runner Docker.app"],
        writable_base:  :appdir
  end
PART
)"$'\n\n'
  caveats="$(cat <<'PART'

  caveats <<~EOS
    The app is signed ad hoc and is not notarized by Apple. This cask removes
    the quarantine flag so that it can be opened.
  EOS
PART
)"$'\n'
fi

cat <<CASK
cask "github-runner-docker" do
  version "$version"
  sha256 "$sha256"

  url "https://github.com/Tozapid/github-runner-docker/releases/download/v#{version}/github-runner-docker-v#{version}-macos-universal.zip"
  name "GitHub Runner Docker"
  desc "Runs GitHub Actions runners in containers from the menu bar"
  homepage "https://github.com/Tozapid/github-runner-docker"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on macos: :ventura

  app "GitHub Runner Docker.app"

${quarantine}  uninstall quit: "com.tozapid.githubrunnerdocker"

  zap trash: "~/Library/Application Support/github-runner-docker"
${caveats}end
CASK
