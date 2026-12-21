class Runpier < Formula
  desc "Runs GitHub Actions and GitLab CI runners in containers from the terminal"
  homepage "https://github.com/Tozapid/runpier"
  version "0.5.0"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.0/runpier-tui-v0.5.0-darwin-arm64.tar.gz"
      sha256 "88c38fd57fc44a40890e42f99355650750c801917ddffbd6c212af9e4d9fd753"
    end
    on_intel do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.0/runpier-tui-v0.5.0-darwin-amd64.tar.gz"
      sha256 "e943aafed8bfefccd4f9cb2cbbe5a15ad203470a70fd16a77b9c5657e630890c"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.0/runpier-tui-v0.5.0-linux-arm64.tar.gz"
      sha256 "2fe591c7939cac4248af7aca95ddc4ae261ec8ee65f0f755019d18e6512b41ef"
    end
    on_intel do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.0/runpier-tui-v0.5.0-linux-amd64.tar.gz"
      sha256 "3000caf6eab9534e1fc86482329f289d785f6156884f21caf4236feb4d3a8405"
    end
  end

  def install
    bin.install "runpier"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/runpier --version")
  end
end
