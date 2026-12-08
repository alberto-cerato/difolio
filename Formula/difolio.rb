class Difolio < Formula
  desc "Semantic, layout-aware side-by-side PDF diff CLI tool"
  homepage "https://github.com/alberto-cerato/difolio"
  version "0.2.0"
  license "MIT"

  on_macos do
    if Hardware::CPU.arm?
      url "https://github.com/alberto-cerato/difolio/releases/download/v#{version}/difolio_v#{version}_darwin_arm64.tar.gz"
      sha256 "b457bb17e10116e488e7d4b6a28a25fce025e99b44d5fba3cea6de005d9a1d85"
    else
      url "https://github.com/alberto-cerato/difolio/releases/download/v#{version}/difolio_v#{version}_darwin_amd64.tar.gz"
      sha256 "a0f98f9ee10392ff6d4e742f98454288a825cab360262db7d14fcd49ee624e0f"
    end
  end

  on_linux do
    if Hardware::CPU.arm?
      url "https://github.com/alberto-cerato/difolio/releases/download/v#{version}/difolio_v#{version}_linux_arm64.tar.gz"
      sha256 "34730acb718213efab9e82eb41bfc3c2e42ce305e46156496e1bf29c2be86aa2"
    else
      url "https://github.com/alberto-cerato/difolio/releases/download/v#{version}/difolio_v#{version}_linux_amd64.tar.gz"
      sha256 "9eeef29ef4af325c6642c8f2b3b2ac195d21112ed09e4e3536d12baef06a7e3d"
    end
  end

  def install
    bin.install "difolio"
  end

  test do
    assert_match "difolio v#{version}", shell_output("#{bin}/difolio --version")
  end
end
