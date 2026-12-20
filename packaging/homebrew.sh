#!/usr/bin/env bash
# Writes the Homebrew cask (the window) and the formula (the terminal) of a
# release into Casks and Formula of the current directory.
#   packaging/homebrew.sh 1.2.3 SHA256SUMS [true if notarized by Apple]
set -euo pipefail

version="${1:?version without v}"
sums="${2:?file with the SHA-256 sums of the release}"
notarized="${3:-}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "bad version: $version" >&2; exit 1; }

repo="https://github.com/Tozapid/github-runner-docker"

# sum prints the checksum of github-runner-docker-<argument>.
sum() {
  local value
  value="$(awk -v f="github-runner-docker-$1" '$2 == f { print $1 }' "$sums")"
  [[ "$value" =~ ^[0-9a-f]{64}$ ]] || { echo "no checksum of github-runner-docker-$1" >&2; return 1; }
  echo "$value"
}

mac="$(sum "v$version-macos-universal.zip")"
linux_arm="$(sum "v$version-linux-arm64.tar.xz")"
linux_intel="$(sum "v$version-linux-amd64.tar.xz")"
tui_mac_arm="$(sum "tui-v$version-darwin-arm64.tar.gz")"
tui_mac_intel="$(sum "tui-v$version-darwin-amd64.tar.gz")"
tui_linux_arm="$(sum "tui-v$version-linux-arm64.tar.gz")"
tui_linux_intel="$(sum "tui-v$version-linux-amd64.tar.gz")"

quarantine="" caveats=""
if [[ "$notarized" != true ]]; then
  quarantine="$(cat <<'PART'


    # The app is not notarized, so macOS would refuse to open it.
    postflight_steps do
      run "/usr/bin/xattr",
          args:           ["-dr", "com.apple.quarantine", "{{appdir}}/GitHub Runner Docker.app"],
          writable_paths: ["GitHub Runner Docker.app"],
          writable_base:  :appdir
    end
PART
)"
  caveats="$(cat <<'PART'


    caveats <<~EOS
      The app is signed ad hoc and is not notarized by Apple. This cask removes
      the quarantine flag so that it can be opened.
    EOS
PART
)"
fi

mkdir -p Casks Formula

cat > Casks/github-runner-docker.rb <<CASK
cask "github-runner-docker" do
  arch arm: "arm64", intel: "amd64"

  version "$version"
  sha256 arm:          "$mac",
         x86_64:       "$mac",
         arm64_linux:  "$linux_arm",
         x86_64_linux: "$linux_intel"

  on_macos do
    url "$repo/releases/download/v#{version}/github-runner-docker-v#{version}-macos-universal.zip"

    depends_on macos: :ventura

    app "GitHub Runner Docker.app"$quarantine

    uninstall quit: "com.tozapid.githubrunnerdocker"

    zap trash: "~/Library/Application Support/github-runner-docker"$caveats
  end
  on_linux do
    url "$repo/releases/download/v#{version}/github-runner-docker-v#{version}-linux-#{arch}.tar.xz"

    binary "github-runner-docker/usr/local/bin/github-runner-docker"
    artifact "github-runner-docker/usr/local/share/applications/com.tozapid.githubrunnerdocker.desktop",
             target: "#{Dir.home}/.local/share/applications/com.tozapid.githubrunnerdocker.desktop"
    artifact "github-runner-docker/usr/local/share/pixmaps/com.tozapid.githubrunnerdocker.png",
             target: "#{Dir.home}/.local/share/icons/hicolor/512x512/apps/com.tozapid.githubrunnerdocker.png"

    # The desktop may not have the directory of Homebrew in its PATH.
    preflight_steps do
      inreplace "github-runner-docker/usr/local/share/applications/com.tozapid.githubrunnerdocker.desktop",
                "Exec=github-runner-docker", "Exec={{HOMEBREW_PREFIX}}/bin/github-runner-docker"
    end

    zap trash: "~/.config/github-runner-docker"
  end

  name "GitHub Runner Docker"
  desc "Runs GitHub Actions runners in containers from the menu bar"
  homepage "$repo"

  livecheck do
    url :url
    strategy :github_latest
  end
end
CASK

cat > Formula/github-runner-docker.rb <<FORMULA
class GithubRunnerDocker < Formula
  desc "Runs GitHub Actions runners in containers from the terminal"
  homepage "$repo"
  version "$version"
  license "MIT"

  on_macos do
    on_arm do
      url "$repo/releases/download/v$version/github-runner-docker-tui-v$version-darwin-arm64.tar.gz"
      sha256 "$tui_mac_arm"
    end
    on_intel do
      url "$repo/releases/download/v$version/github-runner-docker-tui-v$version-darwin-amd64.tar.gz"
      sha256 "$tui_mac_intel"
    end
  end

  on_linux do
    on_arm do
      url "$repo/releases/download/v$version/github-runner-docker-tui-v$version-linux-arm64.tar.gz"
      sha256 "$tui_linux_arm"
    end
    on_intel do
      url "$repo/releases/download/v$version/github-runner-docker-tui-v$version-linux-amd64.tar.gz"
      sha256 "$tui_linux_intel"
    end
  end

  def install
    bin.install "github-runner-docker"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/github-runner-docker --version")
  end
end
FORMULA
