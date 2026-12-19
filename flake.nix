{
  description = "Go + Yarn + go-mockery + make development environment";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs";

  outputs =
    { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = import nixpkgs { inherit system; };

      # gremlins (mutation testing, `make mutation-be`) isn't packaged in
      # nixpkgs; build it from source pinned to the version the Makefile expects.
      gremlins = pkgs.buildGoModule rec {
        pname = "gremlins";
        version = "0.6.0";
        src = pkgs.fetchFromGitHub {
          owner = "go-gremlins";
          repo = "gremlins";
          rev = "v${version}";
          hash = "sha256-QwMj7aA4eafMT25gBLAomZMliCbueoEsDHD/nxtnmk4=";
        };
        vendorHash = "sha256-TYbbDN2V6GLj+YRNQIKggCnNspk3M96cP1DSe8P9qlY=";
        subPackages = [ "cmd/gremlins" ];
        doCheck = false;
      };

      inherit (pkgs) lib;
      version = "local"; # mirrors the Makefile's VER (VITE_VERSION label)

      # Only the inputs each build needs, so stray dist/, node_modules/,
      # coverage output etc. never leak into (or rebuild) the derivations.
      webSrc = lib.fileset.toSource {
        root = ./web;
        fileset = lib.fileset.difference ./web (
          lib.fileset.unions (
            map lib.fileset.maybeMissing [
              ./web/node_modules
              ./web/dist
              ./web/coverage
              ./web/.env
              ./web/tsconfig.app.tsbuildinfo
              ./web/tsconfig.node.tsbuildinfo
            ]
          )
        );
      };
      backendSrc = lib.fileset.toSource {
        root = ./backend;
        fileset = lib.fileset.difference ./backend (
          lib.fileset.unions (
            map lib.fileset.maybeMissing [
              ./backend/internal/api/http/frontend
              ./backend/coverage.out
              ./backend/coverage.html
            ]
          )
        );
      };

      # `make build-fe`: VITE_VERSION=$(VER) yarn build -> web/dist.
      # `yarn build` is `tsc -b && vite build`; only the vite half runs here so
      # a type error (e.g. in a *.test.ts) can't block producing the bundle.
      # Type checking is the `web-typecheck` package (not part of `checks`).
      web = pkgs.stdenv.mkDerivation (finalAttrs: {
        pname = "phi-web";
        inherit version;
        src = webSrc;
        yarnOfflineCache = pkgs.fetchYarnDeps {
          yarnLock = "${finalAttrs.src}/yarn.lock";
          hash = "sha256-F3qu8CsQPoqKJwaA3423958l5CEfV4KNqRvBD8f0iDU=";
        };
        nativeBuildInputs = [
          pkgs.yarnConfigHook
          pkgs.nodejs
          pkgs.autoPatchelfHook
        ];
        buildInputs = [ pkgs.stdenv.cc.cc.lib ];
        # yarn v1 installs every platform's optional binary (musl, android,
        # sunos...); only the glibc x64 ones are ever executed.
        autoPatchelfIgnoreMissingDeps = [ "*" ];
        # Prebuilt native binaries from npm (sass-embedded's dart runtime,
        # @swc/core, tailwind oxide, ...) need their ELF interpreter fixed
        # before vite can run them inside the sandbox.
        preBuild = ''
          autoPatchelf node_modules
          echo "VITE_VERSION=${version}" > .env
        '';
        buildPhase = ''
          runHook preBuild
          node_modules/.bin/vite build
          runHook postBuild
        '';
        installPhase = ''
          runHook preInstall
          cp -r dist $out
          runHook postInstall
        '';
        # autoPatchelf already ran on node_modules; nothing ELF in $out.
        dontAutoPatchelf = true;
      });

      # The `tsc -b` half of `yarn build`.
      web-typecheck = web.overrideAttrs {
        pname = "phi-web-typecheck";
        buildPhase = ''
          runHook preBuild
          node_modules/.bin/tsc -b
          runHook postBuild
        '';
        installPhase = "touch $out";
      };

      # `make build-fe` + `make build-be`: copy web/dist into
      # backend/internal/api/http/frontend (//go:embed all:frontend), then
      # build ./cmd/phi with CGO_ENABLED=0.
      phi = pkgs.buildGoModule {
        pname = "phi";
        inherit version;
        src = backendSrc;
        vendorHash = "sha256-U1W6rI1tNj42gQ8RPUrO3K4JnIiHic9R+Ngd0af2sls=";
        subPackages = [ "cmd/phi" ];
        env.CGO_ENABLED = 0;
        ldflags = [
          "-s"
          "-w"
        ];
        preBuild = ''
          rm -rf internal/api/http/frontend
          mkdir -p internal/api/http/frontend
          cp -r ${web}/. internal/api/http/frontend/
        '';
        # `make test-be`: go test -tags localdev ./... (offline; vendored deps).
        checkFlags = [ "-tags=localdev" ];
        preCheck = ''
          unset subPackages
        '';
        meta = {
          description = "Phi: web UI for Flux/Kubernetes resources (Go backend with embedded React frontend)";
          mainProgram = "phi";
          license = lib.licenses.asl20;
        };
      };

      # Equivalent of docker/Dockerfile (non-root user, port 8080, /phi/phi).
      image = pkgs.dockerTools.buildLayeredImage {
        name = "ghcr.io/timp4w/phi";
        tag = "latest";
        contents = [ pkgs.cacert ];
        fakeRootCommands = ''
          mkdir -p ./phi ./tmp
          chmod 1777 ./tmp
          cp ${lib.getExe phi} ./phi/phi
        '';
        config = {
          Cmd = [ "/phi/phi" ];
          WorkingDir = "/phi";
          User = "65532:65532";
          ExposedPorts."8080/tcp" = { };
        };
      };
    in
    {
      packages.${system} = {
        inherit
          web
          web-typecheck
          phi
          image
          ;
        default = phi;
      };

      checks.${system} = {
        inherit web phi image; # phi's checkPhase runs `go test -tags localdev ./...`
      };

      devShells.${system}.default = pkgs.mkShell {
        buildInputs = [
          pkgs.go
          pkgs.yarn
          pkgs.gnumake
          pkgs.go-mockery
          gremlins
          # docs/screenshots/run.sh
          pkgs.chromium
          pkgs.nodejs
        ];
        shellHook = ''
          echo "Phi development environment is ready!"
          cat >&2 <<'EOF'
── Phi ─────────────────────────────────────────────────
  run      make run-be                      backend
           cd web && yarn dev               frontend
  test     make test                        backend + frontend
           make test-be-coverage | mutation-be
  mocks    make backend-mocks
  build    make build                       binary with embedded UI
           nix build                        same, via Nix
           nix build .#image                container image
           nix build .#web-typecheck        tsc -b
  docs     make swagger
  check    nix flake check
EOF
        '';
      };
    };
}
