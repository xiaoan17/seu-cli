import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const root = fileURLToPath(new URL("../", import.meta.url));
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
// The command surface is asserted by native/pages_test.go against its own
// manifest; a literal here went stale when wiki was added. Read the same
// manifest so this check cannot drift from it.
const manifest = readFileSync(join(root, "native", "pages_test.go"), "utf8")
  .match(/const commandManifest = `([\s\S]*?)`/)[1]
  .trim().split("\n").length;
for (const dep of Object.keys(pkg.optionalDependencies)) {
  const key = dep.slice(pkg.name.length + 1);
  const exe = key.startsWith("win32-") ? "seu-cli.exe" : "seu-cli";
  const bin = join(root, "build", "npm-packages", key, "bin", exe);
  const data = readFileSync(bin);
  for (const marker of ["cn.edu.seu.cli.native.", "cn.edu.seu.cli.diagnostics", "ego-browser", "SEU_CLI_BROWSER", "taskSpace(", "lookupTask(", "--resume", "_space_missing", "login --auto"]) {
    assert(!data.includes(marker), key + " embeds " + marker);
  }
  assert(data.includes("seu-cli-login-v1"), key + " has no native session");
  const stem = key.replace("win32-", "windows-").replace("-x64", "-amd64");
  const windows = key.startsWith("win32-");
  const archive = join(root, "dist", "release", "seu-cli-" + stem + (windows ? ".zip" : ".tar.gz"));
  const members = execFileSync(windows ? "unzip" : "tar", windows ? ["-Z1", archive] : ["-tzf", archive], {encoding: "utf8"});
  const expected = [exe, "THIRD_PARTY_NOTICES.txt"];
  if (key.startsWith("darwin-")) expected.push("seu-campus");
  assert.deepEqual(members.trim().split(/\r?\n/).sort(), expected.sort());
  for (const file of expected) {
    const bytes = execFileSync(windows ? "unzip" : "tar", windows ? ["-p", archive, file] : ["-xOzf", archive, file], {maxBuffer: 64 << 20});
    const original = file === "THIRD_PARTY_NOTICES.txt" ? join(root, "dist", "release", file) : join(bin, "..", file);
    assert(bytes.equals(readFileSync(original)), key + " archive mismatch: " + file);
  }
  if (key === process.platform + "-" + process.arch) {
    const run = (...args) => execFileSync(bin, args, {encoding: "utf8"});
    assert.equal(run("--version").trim(), "seu-cli " + pkg.version);
    assert.equal(JSON.parse(run("doctor")).backend, "mygo");
    assert.equal(JSON.parse(run("doctor")).credential_store, "not_used");
    assert.equal(JSON.parse(run("schema")).commands.length, manifest);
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
  assert.equal(JSON.parse(run("schema")).commands.length, manifest);
  assert.equal(JSON.parse(run("list")).count, 20);
  assert.match(readFileSync(join(modules, pkg.name, "skill", "seu-cli", "SKILL.md"), "utf8"), /seu-cli/);
  assert.match(readFileSync(join(modules, platformName, "THIRD_PARTY_NOTICES.txt"), "utf8"), /github\.com\/egoist\/mygo@/);
  console.log("verified offline npm installation", key);
} finally {
  rmSync(staging, {recursive:true, force:true});
}
