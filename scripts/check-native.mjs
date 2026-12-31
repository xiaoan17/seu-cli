import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const root = fileURLToPath(new URL("../", import.meta.url));
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
for (const dep of Object.keys(pkg.optionalDependencies)) {
  const key = dep.slice(pkg.name.length + 1);
  const exe = key.startsWith("win32-") ? "seu-cli.exe" : "seu-cli";
  const bin = join(root, "build", "npm-packages", key, "bin", exe);
  const data = readFileSync(bin);
  for (const marker of ["ego-browser", "SEU_CLI_BROWSER", "taskSpace(", "lookupTask(", "--resume", "_space_missing", "login --auto"]) {
    assert(!data.includes(marker), key + " embeds " + marker);
  }
  assert(data.includes("seu-cli-login-v1"), key + " has no native session");
  if (key === process.platform + "-" + process.arch) {
    const run = (...args) => execFileSync(bin, args, {encoding: "utf8"});
    assert.equal(run("--version").trim(), "seu-cli " + pkg.version);
    assert.equal(JSON.parse(run("doctor")).backend, "mygo");
    assert.equal(JSON.parse(run("schema")).commands.length, 57);
    assert.equal(JSON.parse(run("list")).count, 20);
  }
  console.log("verified", key);
}

// Exercise the actual tarballs outside the source tree's module resolution.
// Use only the local platform bundle. Never contact a registry or install globally.
const staging = mkdtempSync(join(root, "build", "install-check-"));
try {
  const key = process.platform + "-" + process.arch;
  const tarball = name => join(root, "dist", "npm", name.slice(1).replace("/", "-") + "-" + pkg.version + ".tgz");
  const platformName = pkg.name + "-" + key;
  const npm = (...args) => execFileSync("npm", args, {cwd: staging, encoding: "utf8"}).trim();
  npm("install", "--offline", "--ignore-scripts", "--no-audit", "--no-fund", "--prefix", staging,
    tarball(pkg.name), tarball(platformName));
  const modules = npm("root", "--prefix", staging);
  const installed = join(modules, ".bin", "seu-cli");
  const run = (...args) => execFileSync(installed, args, {cwd: staging, encoding:"utf8"});
  assert.equal(run("--version").trim(), "seu-cli " + pkg.version);
  assert.equal(JSON.parse(run("doctor")).backend, "mygo");
  assert.equal(JSON.parse(run("schema")).commands.length, 57);
  assert.equal(JSON.parse(run("list")).count, 20);
  assert.match(readFileSync(join(modules, pkg.name, "skill", "seu-cli", "SKILL.md"), "utf8"), /seu-cli/);
  assert.match(readFileSync(join(modules, platformName, "THIRD_PARTY_NOTICES.txt"), "utf8"), /github\.com\/egoist\/mygo@/);
  console.log("verified offline npm installation", key);
} finally {
  rmSync(staging, {recursive:true, force:true});
}
