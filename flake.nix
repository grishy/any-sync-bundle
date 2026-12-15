{
  description = "Anytype Bundle: Prepackaged All-in-One Self-Hosting";

  inputs = {
    flake-parts.url = "github:hercules-ci/flake-parts";
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    inputs@{
      self,
      flake-parts,
      nixpkgs,
      ...
    }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      imports = [ ];
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];

      perSystem =
        {
          config,
          self',
          inputs',
          pkgs,
          system,
          lib,
          ...
        }:
        let
          # Drop this override once nixos-unstable includes nixpkgs#599489.
          goPackage = pkgs.go_1_27.overrideAttrs (_: rec {
            version = "1.27.5";
            src = pkgs.fetchurl {
              url = "https://go.dev/dl/go${version}.src.tar.gz";
              hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
            };
          });

          commit = self.rev or "dirty";
          date = self.lastModifiedDate or "1970-01-01T00:00:00Z";

          # Format the date for build info
          buildDate = builtins.substring 0 10 date;
        in
        {
          packages.default = (pkgs.buildGoModule.override { go = goPackage; }) rec {
            pname = "any-sync-bundle";
            version = "v1.7.1-2026-12-11";

            src = ./.;

            vendorHash = "sha256-odjmEWPTAk6O18N9nq2bGgkW9hvim6XNCbru1puxbsk=";

            env.CGO_ENABLED = 0;

            ldflags = [
              "-w"
              "-s"
              "-X github.com/grishy/any-sync-bundle/cmd.version=${version}"
              "-X github.com/grishy/any-sync-bundle/cmd.commit=${commit}"
              "-X github.com/grishy/any-sync-bundle/cmd.date=${buildDate}"
            ];

            # Integration tests require Docker and run in their own CI job.
            excludedPackages = [ "integration" ];
            doCheck = true;

            meta = with lib; {
              description = "Anytype Bundle: All-in-one self-hosted Anytype server";
              homepage = "https://github.com/grishy/any-sync-bundle";
              license = licenses.mit;
              maintainers = [ ];
              platforms = platforms.unix;
              mainProgram = "any-sync-bundle";
            };
          };

          # Development shell with all necessary tools
          devShells.default = pkgs.mkShell {
            name = "any-sync-bundle-dev";

            packages = with pkgs; [
              git
              goPackage

              # Development tools
              golangci-lint
              goreleaser

              # Container tools (optional, for testing)
              docker
              docker-compose
            ];

            shellHook = ''
              echo "any-sync-bundle development environment"
              echo ""
              echo "Available commands:"
              echo "  go build          - Build the binary"
              echo "  go test ./...     - Run tests"
              echo "  golangci-lint run - Run linter"
              echo "  goreleaser build  - Build with goreleaser"
              echo "  nix build         - Build with Nix"
              echo ""
              echo "Go version: $(go version)"
            '';
          };

          # Format check
          formatter = pkgs.nixpkgs-fmt;
        };

      flake = { };
    };
}
