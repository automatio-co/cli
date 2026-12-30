{
  description = "Command line tool for Automatio: give tasks to an AI agent from the terminal";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      eachSystem = nixpkgs.lib.genAttrs systems;
    in
    {
      packages = eachSystem (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          version = "1.0.0";
        in
        {
          default = pkgs.buildGoModule {
            pname = "automatio";
            inherit version;
            src = self;
            vendorHash = "sha256-wei9LT1ZNnzVHw3ocWAfn/NxtlmeykfVL6cdinYMj+Q=";
            subPackages = [ "cmd/automatio" ];
            env.CGO_ENABLED = 0;
            ldflags = [
              "-s"
              "-w"
              "-X github.com/automatio-co/cli/internal/cli.Version=${version}"
            ];
            nativeBuildInputs = [ pkgs.installShellFiles ];
            postInstall = pkgs.lib.optionalString (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) ''
              installShellCompletion --cmd automatio \
                --bash <($out/bin/automatio completion bash) \
                --zsh <($out/bin/automatio completion zsh) \
                --fish <($out/bin/automatio completion fish)
            '';
            meta = {
              description = "Command line tool for Automatio: give tasks to an AI agent from the terminal";
              homepage = "https://automatio.ai";
              changelog = "https://github.com/automatio-co/cli/releases/tag/v${version}";
              license = pkgs.lib.licenses.mit;
              mainProgram = "automatio";
            };
          };
        }
      );
    };
}
