class GithubRunnerDocker < Formula
  desc "Runs GitHub Actions runners in containers from the terminal"
  homepage "https://github.com/Tozapid/github-runner-docker"
  version "0.3.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/Tozapid/github-runner-docker/releases/download/v0.3.0/github-runner-docker-tui-v0.3.0-darwin-arm64.tar.gz"
      sha256 "14f8205329647fe71876b74231aa8992438518ca17a7c2a27d7814597cdff341"
    end
    on_intel do
      url "https://github.com/Tozapid/github-runner-docker/releases/download/v0.3.0/github-runner-docker-tui-v0.3.0-darwin-amd64.tar.gz"
      sha256 "559ad6f9a2cd08783cf0379627200ca3955ad43902b9bbb01c19dfda7b407c91"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/Tozapid/github-runner-docker/releases/download/v0.3.0/github-runner-docker-tui-v0.3.0-linux-arm64.tar.gz"
      sha256 "eb5910f304ece7be895726006fd57a309209cbf953360ae90f42bdb715dbd83f"
    end
    on_intel do
      url "https://github.com/Tozapid/github-runner-docker/releases/download/v0.3.0/github-runner-docker-tui-v0.3.0-linux-amd64.tar.gz"
      sha256 "265f1208fdb9002dad0f3c0fe7980180a4bb412353060ce2a40b4e0a2a2c6564"
    end
  end

  def install
    bin.install "github-runner-docker"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/github-runner-docker --version")
  end
end
