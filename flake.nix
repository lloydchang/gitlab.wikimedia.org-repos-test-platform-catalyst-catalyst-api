{
  description = "skaffold for catalyst";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in
      {
        packages.default = pkgs.stdenv.mkDerivation {
          name = "catalyst";
          buildInputs = [
            pkgs.skaffold
            pkgs.kubernetes-helm
            pkgs.kubectl
            pkgs.k9s
            pkgs.go
          ];
        };
      });
}

