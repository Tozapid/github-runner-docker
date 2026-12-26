cask "runpier" do
  arch arm: "arm64", intel: "amd64"

  version "0.5.1"
  sha256 arm:          "a1e52f814322879b8c0b09294815c206de79b48c9cb0a0c089be1a1300e58de2",
         x86_64:       "a1e52f814322879b8c0b09294815c206de79b48c9cb0a0c089be1a1300e58de2",
         arm64_linux:  "add08350e92387e6d52f390e14e9ebe45cdcaaa2995d7e8f82564fb13e720569",
         x86_64_linux: "5144bc12eb12e7f350d58c985a8af409d838e9021ea50d01c911ee1f6c12ca0e"

  on_macos do
    url "https://github.com/Tozapid/runpier/releases/download/v#{version}/runpier-v#{version}-macos-universal.zip"

    depends_on macos: :ventura

    app "Runpier.app"

    # The app is not notarized, so macOS would refuse to open it.
    postflight_steps do
      run "/usr/bin/xattr",
          args:           ["-dr", "com.apple.quarantine", "{{appdir}}/Runpier.app"],
          writable_paths: ["Runpier.app"],
          writable_base:  :appdir
    end

    uninstall quit: "com.tozapid.runpier"

    zap trash: "~/Library/Application Support/runpier"

    caveats <<~EOS
      The app is signed ad hoc and is not notarized by Apple. This cask removes
      the quarantine flag so that it can be opened.
    EOS
  end
  on_linux do
    url "https://github.com/Tozapid/runpier/releases/download/v#{version}/runpier-v#{version}-linux-#{arch}.tar.xz"

    binary "runpier/usr/local/bin/runpier"
    artifact "runpier/usr/local/share/applications/com.tozapid.runpier.desktop",
             target: "#{Dir.home}/.local/share/applications/com.tozapid.runpier.desktop"
    artifact "runpier/usr/local/share/pixmaps/com.tozapid.runpier.png",
             target: "#{Dir.home}/.local/share/icons/hicolor/512x512/apps/com.tozapid.runpier.png"

    # The desktop may not have the directory of Homebrew in its PATH.
    preflight_steps do
      inreplace "runpier/usr/local/share/applications/com.tozapid.runpier.desktop",
                "Exec=runpier", "Exec={{HOMEBREW_PREFIX}}/bin/runpier"
    end

    zap trash: "~/.config/runpier"
  end

  name "Runpier"
  desc "Runs GitHub Actions and GitLab CI runners in containers from the menu bar"
  homepage "https://github.com/Tozapid/runpier"

  livecheck do
    url :url
    strategy :github_latest
  end
end
