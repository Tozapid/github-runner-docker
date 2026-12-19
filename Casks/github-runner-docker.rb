cask "github-runner-docker" do
  version "0.1.0"
  sha256 "a329547656606408501f32915474074ec28a50b8f69eac4670c446a8df38a6d8"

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
