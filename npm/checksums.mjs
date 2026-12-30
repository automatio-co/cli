// Writes checksums.json for the release with this package's version.
import { readFileSync, writeFileSync } from "node:fs";

const { version } = JSON.parse(readFileSync(new URL("package.json", import.meta.url), "utf8"));
const link = `https://github.com/automatio-co/cli/releases/download/v${version}/checksums.txt`;
const response = await fetch(link);
if (!response.ok) throw new Error(`${link}: status ${response.status}`);
const checksums = {};
for (const line of (await response.text()).trim().split("\n")) {
  const [sum, name] = line.split(/\s+/);
  if (/\.(tar\.gz|zip)$/.test(name)) checksums[name] = sum;
}
writeFileSync(new URL("checksums.json", import.meta.url), `${JSON.stringify({ version, checksums }, null, 2)}\n`);
