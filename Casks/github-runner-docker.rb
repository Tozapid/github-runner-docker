cask "github-runner-docker" do
  version "0.2.0"
  sha256 "c60bf61acf42f38988382f758f066b64b8bf64468fd230720c231aa4c90a74b9"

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
