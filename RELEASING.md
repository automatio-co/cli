# Releasing

1. Set `version` in `flake.nix`. After a change of `go.sum`, `nix build` prints the new `vendorHash`.
2. `git tag v1.2.3 && git push origin v1.2.3`. GitHub Actions builds the release, the container image, the Homebrew cask and the Scoop manifest.
3. The workflow `npm` publishes the npm package after the release. By hand: `cd npm && npm version 1.2.3 && npm publish --access public`.
4. WinGet: the workflow keeps the manifests as the artifact `winget`; open a pull request with them at microsoft/winget-pkgs.

The public images `registry.gitlab.com/automatio-ai/cli` and `…/ci-plugin` and the dev container feature are built at https://gitlab.com/automatio-ai/cli from the newest GitHub release: a schedule runs the pipeline `ci/images.gitlab-ci.yml` every week, or press "New pipeline" there after a release.
