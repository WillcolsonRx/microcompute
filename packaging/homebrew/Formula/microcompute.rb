class Microcompute < Formula
  desc "Cost-aware workload offloading across your own devices over SSH and SFTP"
  homepage "https://willcolsonrx.github.io/microcompute/"
  version "0.1.3"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.3/microcompute_0.1.3_darwin_arm64.tar.gz"
      sha256 "a8ccc42a54ddce87296a67ebcbee8d0f2ee51c2ca455cc9f6870ac4fe7dde17f"
    end
    on_intel do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.3/microcompute_0.1.3_darwin_amd64.tar.gz"
      sha256 "c8e2b3fc5565c99ca011e4cc6d0f8ed88d3a800cf61ce3c8b5a0a34ba0ab288e"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.3/microcompute_0.1.3_linux_arm64.tar.gz"
      sha256 "9b6ad7830d18fcca9e5b30b61770b183b9f5f179035f1be32e9a38feb83498ef"
    end
    on_intel do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.3/microcompute_0.1.3_linux_amd64.tar.gz"
      sha256 "8578fe8acab17b4ca4cdf9c485510108b88080fe270d306e62e16533a1170954"
    end
  end

  def install
    bin.install "microcompute"
    generate_completions_from_executable(bin/"microcompute", "completion")
  end

  test do
    assert_match "microcompute", shell_output("#{bin}/microcompute version")
  end
end
