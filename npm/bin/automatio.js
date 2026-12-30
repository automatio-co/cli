#!/usr/bin/env node
// Runs the automatio binary. The first run loads it from the GitHub release and
// checks it against the checksum that is part of this package. There is no
// install script, so the package also works with `--ignore-scripts`.
"use strict";
const { spawn, spawnSync } = require("node:child_process");
const { createHash, randomBytes } = require("node:crypto");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");

const { version, checksums } = require("../checksums.json");
const windows = process.platform === "win32";

function archiveName(platform = process.platform, arch = process.arch) {
  const system = { linux: "linux", darwin: "darwin", win32: "windows" }[platform];
  const cpu = { x64: "amd64", arm64: "arm64" }[arch];
  const name = `automatio_${system}_${cpu}.${system === "windows" ? "zip" : "tar.gz"}`;
  if (!checksums[name]) throw new Error(`there is no build for ${platform} ${arch}`);
  return name;
}

function cacheDir() {
  if (process.env.XDG_CACHE_HOME) return path.join(process.env.XDG_CACHE_HOME, "automatio-cli");
  if (windows && process.env.LOCALAPPDATA) return path.join(process.env.LOCALAPPDATA, "automatio-cli", "cache");
  return path.join(os.homedir(), process.platform === "darwin" ? "Library/Caches" : ".cache", "automatio-cli");
}

function check(content, wanted, name) {
  if (createHash("sha256").update(content).digest("hex") !== wanted) {
    throw new Error(`the checksum of ${name} is wrong; nothing was installed`);
  }
}

async function binary() {
  const target = path.join(cacheDir(), version, windows ? "automatio.exe" : "automatio");
  if (fs.existsSync(target)) return target;
  const name = archiveName();
  process.stderr.write(`Loading automatio ${version}...\n`);
  const link = `https://github.com/automatio-co/cli/releases/download/v${version}/${name}`;
  const response = await fetch(link);
  if (!response.ok) throw new Error(`could not load ${link}: status ${response.status}`);
  const content = Buffer.from(await response.arrayBuffer());
  check(content, checksums[name], name);
  fs.mkdirSync(path.dirname(target), { recursive: true });
  const work = path.join(path.dirname(target), `.new-${randomBytes(6).toString("hex")}`);
  fs.mkdirSync(work);
  try {
    fs.writeFileSync(path.join(work, name), content);
    // Windows has had bsdtar, which reads zip files, since 2018.
    const tar = windows ? path.join(process.env.SystemRoot || "C:\\Windows", "System32", "tar.exe") : "tar";
    const unpacked = spawnSync(tar, ["-xf", name, path.basename(target)], { cwd: work, encoding: "utf8" });
    if (unpacked.status !== 0) throw new Error(`could not unpack ${name}: ${unpacked.error?.message ?? unpacked.stderr}`);
    // A rename, so that two first runs at the same time do not disturb each other.
    try {
      fs.renameSync(path.join(work, path.basename(target)), target);
    } catch (error) {
      if (!fs.existsSync(target)) throw error;
    }
  } finally {
    fs.rmSync(work, { recursive: true, force: true });
  }
  return target;
}

async function main() {
  const child = spawn(await binary(), process.argv.slice(2), { stdio: "inherit" });
  // The program itself decides what Ctrl+C means and says how to pick the task up.
  for (const signal of ["SIGINT", "SIGTERM", "SIGHUP"]) process.on(signal, () => child.kill(signal));
  child.on("error", fail);
  child.on("exit", (code, signal) => {
    process.exitCode = code ?? 128 + (os.constants.signals[signal] ?? 0);
  });
}

function fail(error) {
  process.stderr.write(`automatio: ${error.message}\n`);
  process.exitCode = 1;
}

module.exports = { archiveName, check };
if (require.main === module) main().catch(fail);
