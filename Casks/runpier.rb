cask "runpier" do
  arch arm: "arm64", intel: "amd64"

  version "0.5.0"
  sha256 arm:          "f063f4224f09f68189267d55ecb08322acdb42e95a1d9da26b4710f96ce3e196",
         x86_64:       "f063f4224f09f68189267d55ecb08322acdb42e95a1d9da26b4710f96ce3e196",
         arm64_linux:  "88af7ce0e299b3caf3f8c6201fe8faa0243c8a0813667dc663ec1ed1350bbd3c",
         x86_64_linux: "760226307e7ea85a55cece8d20687f503d17b262ff08885176e59acccf924d54"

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
