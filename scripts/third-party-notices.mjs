import { execFileSync } from "node:child_process";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const go = (args, env = {}) => execFileSync("go", args, {
  cwd: root, encoding: "utf8", env: { ...process.env, CGO_ENABLED: "0", ...env },
}).trim();

// List only linked modules. Some are imported solely on Windows or Linux.
const modules = new Map();
for (const GOOS of (process.argv.length > 2 ? process.argv.slice(2) : ["darwin", "linux", "windows"])) {
  for (const GOARCH of ["arm64", "amd64"]) {
    const rows = go(["list", "-mod=readonly", "-deps", "-f",
      "{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}@{{.Module.Version}}\t{{.Module.Dir}}{{end}}{{end}}",
      "./cmd/seu-cli"], { GOOS, GOARCH });
    for (const row of rows.split(/\r?\n/)) {
      if (!row) continue;
      const [id, dir] = row.split("\t");
      modules.set(id, dir);
    }
  }
}
console.log(readFileSync(join(root, "internal", "networkportal", "LICENSE"), "utf8"));
modules.set("Go runtime and standard library", go(["env", "GOROOT"]));
for (const [id, dir] of [...modules].sort(([a], [b]) => a < b ? -1 : 1)) {
  const files = readdirSync(dir).filter(name => /^(LICENSE|COPYING|NOTICE)(\.(txt|md))?$/i.test(name));
  if (!files.length) throw new Error("Missing notice for " + id);
  console.log("\n" + id + "\n");
  for (const file of files.sort()) console.log(readFileSync(join(dir, file), "utf8"));
}
