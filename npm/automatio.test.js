"use strict";
const assert = require("node:assert/strict");
const { execFileSync, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { test } = require("node:test");
const { archiveName, check } = require("./bin/automatio.js");
const { version } = require("./checksums.json");
const program = path.join(__dirname, "bin", "automatio.js");

test("the package and the checksums are of the same release", () => assert.equal(require("./package.json").version, version));

test("each system gets its archive, and an unknown one a clear refusal", () => {
  assert.equal(archiveName("linux", "x64"), "automatio_linux_amd64.tar.gz");
  assert.equal(archiveName("darwin", "arm64"), "automatio_darwin_arm64.tar.gz");
  assert.equal(archiveName("win32", "x64"), "automatio_windows_amd64.zip");
  assert.throws(() => archiveName("freebsd", "x64"), /no build for freebsd/);
});

test("a changed download is refused", () => assert.throws(() => check(Buffer.from("x"), "00", "a.zip"), /checksum of a.zip is wrong/));

test("the first run loads the release, and exit codes come through", () => {
  const cache = fs.mkdtempSync(path.join(os.tmpdir(), "automatio-npm-"));
  const env = { ...process.env, XDG_CACHE_HOME: cache, AUTOMATIO_API_KEY: "" };
  try {
    assert.match(execFileSync(process.execPath, [program, "--version"], { env, encoding: "utf8" }), new RegExp(`^automatio ${version}`));
    const wrong = spawnSync(process.execPath, [program, "nonsense"], { env, encoding: "utf8" });
    assert.equal(wrong.status, 2);
    assert.doesNotMatch(wrong.stderr, /Loading/);
  } finally {
    fs.rmSync(cache, { recursive: true, force: true });
  }
});
