cask "github-runner-docker" do
  arch arm: "arm64", intel: "amd64"

  version "0.3.0"
  sha256 arm:          "980f1613252e9398642ad11a632dd0afc8c77895101b2e8c73134e94df7ed364",
         x86_64:       "980f1613252e9398642ad11a632dd0afc8c77895101b2e8c73134e94df7ed364",
         arm64_linux:  "d3bf0a3a97e107061026873214d9680e5bddd61d3db2dde9d9adcce50d9d0ce7",
         x86_64_linux: "42a00805de98a0b02a387a03b0bdedf56a3e9997044d7e0afabe8ee4c7169912"

  on_macos do
    url "https://github.com/Tozapid/github-runner-docker/releases/download/v#{version}/github-runner-docker-v#{version}-macos-universal.zip"

    depends_on macos: :ventura

    app "GitHub Runner Docker.app"

    # The app is not notarized, so macOS would refuse to open it.
    postflight_steps do
      run "/usr/bin/xattr",
          args:           ["-dr", "com.apple.quarantine", "{{appdir}}/GitHub Runner Docker.app"],
          writable_paths: ["GitHub Runner Docker.app"],
          writable_base:  :appdir
    end

    uninstall quit: "com.tozapid.githubrunnerdocker"

    zap trash: "~/Library/Application Support/github-runner-docker"

    caveats <<~EOS
      The app is signed ad hoc and is not notarized by Apple. This cask removes
      the quarantine flag so that it can be opened.
    EOS
  end
  on_linux do
    url "https://github.com/Tozapid/github-runner-docker/releases/download/v#{version}/github-runner-docker-v#{version}-linux-#{arch}.tar.xz"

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
  homepage "https://github.com/Tozapid/github-runner-docker"

  livecheck do
    url :url
    strategy :github_latest
  end
end
