class Runpier < Formula
  desc "Runs GitHub Actions and GitLab CI runners in containers from the terminal"
  homepage "https://github.com/Tozapid/runpier"
  version "0.5.1"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.1/runpier-tui-v0.5.1-darwin-arm64.tar.gz"
      sha256 "c5f5c4b4c84b95c4e0007d9419f046276532cc3f2be8acdfdd9df5edb49e6703"
    end
    on_intel do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.1/runpier-tui-v0.5.1-darwin-amd64.tar.gz"
      sha256 "8f8d3fef3129affb17b3e9791a670a9eb0b253fc771568ae777a93ffe111ac3e"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.1/runpier-tui-v0.5.1-linux-arm64.tar.gz"
      sha256 "db5d13d274d49bf32e710dcb0962545b0181299838ac7a3072a404bd6012647a"
    end
    on_intel do
      url "https://github.com/Tozapid/runpier/releases/download/v0.5.1/runpier-tui-v0.5.1-linux-amd64.tar.gz"
      sha256 "b595b602994d2f54fe1084759de0fba64c32540bc41272c9151f155e15d5c69b"
    end
  end

  def install
    bin.install "runpier"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/runpier --version")
  end
end
