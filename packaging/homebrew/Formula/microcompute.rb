class Microcompute < Formula
  desc "Cost-aware workload offloading across your own devices over SSH and SFTP"
  homepage "https://willcolsonrx.github.io/microcompute/"
  version "0.1.2"
  license "MIT"

  on_macos do
    on_arm do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.2/microcompute_0.1.2_darwin_arm64.tar.gz"
      sha256 "ff1c163f458ae3e1c3fa57ad9931a36d04e4b219a85dad8d3e52415ec078fc97"
    end
    on_intel do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.2/microcompute_0.1.2_darwin_amd64.tar.gz"
      sha256 "39c03e8d574ce94851143dd76f877acba9f622efb62fd711dcde555d8f0749f1"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.2/microcompute_0.1.2_linux_arm64.tar.gz"
      sha256 "b3e8dbec1a238ca9e7234843d75556bf731dfa8dd95306b976bad9b5b3947ff2"
    end
    on_intel do
      url "https://github.com/WillcolsonRx/microcompute/releases/download/v0.1.2/microcompute_0.1.2_linux_amd64.tar.gz"
      sha256 "36c980e91b18c487d7c9b502fe17d3e328a0d71de7a37ce5a52a28d5bcd94a90"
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
