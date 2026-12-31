import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import {
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const pkg = JSON.parse(readFileSync(join(root, "package.json"), "utf8"));
const version = pkg.version;

const noticeName = "THIRD_PARTY_NOTICES.txt";

const TARGETS = [
  { key: "darwin-arm64", os: "darwin", cpu: "arm64", goos: "darwin", goarch: "arm64", swift: "arm64", ext: "" },
  { key: "darwin-x64", os: "darwin", cpu: "x64", goos: "darwin", goarch: "amd64", swift: "x86_64", ext: "" },
  { key: "linux-arm64", os: "linux", cpu: "arm64", goos: "linux", goarch: "arm64", swift: null, ext: "" },
  { key: "linux-x64", os: "linux", cpu: "x64", goos: "linux", goarch: "amd64", swift: null, ext: "" },
  { key: "win32-arm64", os: "win32", cpu: "arm64", goos: "windows", goarch: "arm64", swift: null, ext: ".exe" },
  { key: "win32-x64", os: "win32", cpu: "x64", goos: "windows", goarch: "amd64", swift: null, ext: ".exe" },
];

const args = new Set(process.argv.slice(2));
const checkSyncOnly = args.has("--check-sync");
const packRelease = args.has("--pack");
const skipSwift = args.has("--skip-swift");

function checkOptionalDepsSync() {
  const opt = pkg.optionalDependencies ?? {};
  const errors = [];
  for (const target of TARGETS) {
    const depName = `${pkg.name}-${target.key}`;
    if (opt[depName] !== version) {
      errors.push(`${depName}: expected ${version}, got ${opt[depName] ?? "(missing)"}`);
    }
  }
  if (errors.length > 0) {
    console.error("package.json optionalDependencies 与主包版本不一致：\n" + errors.join("\n"));
    process.exit(1);
  }
}

checkOptionalDepsSync();
if (checkSyncOnly) {
  process.exit(0);
}

if (packRelease && skipSwift) {
  throw new Error("macOS release packages require the seu-campus helper");
}

const notices = execFileSync(process.execPath, ["scripts/third-party-notices.mjs"], { cwd: root });
const buildDir = join(root, "build");
const destination = join(buildDir, "npm-packages");
mkdirSync(buildDir, { recursive: true });
const staged = mkdtempSync(join(buildDir, "npm-packages-"));

function sha256File(filePath) {
  return createHash("sha256").update(readFileSync(filePath)).digest("hex");
}

function writePlatformPackageJson(dir, target) {
  const subPkg = {
    name: `${pkg.name}-${target.key}`,
    version,
    description: `Platform binary for ${pkg.name} (${target.key})`,
    os: [target.os],
    cpu: [target.cpu],
    files: ["bin/", noticeName],
    preferUnplugged: true,
    publishConfig: { access: "public" },
    repository: pkg.repository,
  };
  writeFileSync(join(dir, "package.json"), JSON.stringify(subPkg, null, 2) + "\n", "utf8");
}

try {
  for (const target of TARGETS) {
    const pkgDir = join(staged, target.key);
    const binDir = join(pkgDir, "bin");
    mkdirSync(binDir, { recursive: true });

    const outBin = join(binDir, `seu-cli${target.ext}`);
    execFileSync(
      "go",
      [
        "build",
        "-mod=readonly",
        "-trimpath",
        "-buildvcs=false",
        "-ldflags",
        `-s -w -X github.com/xiaoan17/seu-cli/internal/cli.Version=${version}`,
        "-o",
        outBin,
        "./cmd/seu-cli",
      ],
      {
        cwd: root,
        env: { ...process.env, CGO_ENABLED: "0", GOOS: target.goos, GOARCH: target.goarch },
        stdio: "inherit",
      },
    );

    if (target.swift && !skipSwift) {
      if (process.platform === "darwin") {
        execFileSync(
          "xcrun",
          [
            "--sdk",
            "macosx",
            "swiftc",
            "-O",
            "-target",
            `${target.swift}-apple-macosx11.0`,
            "native/campus.swift",
            "-o",
            join(binDir, "seu-campus"),
          ],
          { cwd: root, stdio: "inherit" },
        );
      } else if (packRelease) {
        console.error("打包正式发布包需要 macOS 上的 Apple Command Line Tools 以编译 seu-campus。");
        process.exit(1);
      } else {
        console.warn(`跳过 ${target.key} 的 seu-campus（当前平台为 ${process.platform}，需要 macOS 编译 Swift）。`);
      }
    }

    writePlatformPackageJson(pkgDir, target);
    writeFileSync(join(pkgDir, noticeName), notices);
  }

  rmSync(destination, { recursive: true, force: true });
  renameSync(staged, destination);

  if (packRelease) {
    const releaseDir = join(root, "dist", "release");
    const npmDistDir = join(root, "dist", "npm");
    rmSync(releaseDir, { recursive: true, force: true });
    rmSync(npmDistDir, { recursive: true, force: true });
    mkdirSync(releaseDir, { recursive: true });
    mkdirSync(npmDistDir, { recursive: true });

    const checksumLines = [];
    writeFileSync(join(releaseDir, noticeName), notices);
    checksumLines.push(`${sha256File(join(releaseDir, noticeName))}  ${noticeName}`);
    for (const target of TARGETS) {
      const srcBin = join(destination, target.key, "bin", `seu-cli${target.ext}`);
      const releaseName = `seu-cli-${target.goos}-${target.goarch}${target.ext}`;
      const dstBin = join(releaseDir, releaseName);
      copyFileSync(srcBin, dstBin);
      checksumLines.push(`${sha256File(dstBin)}  ${releaseName}`);

      // Keep the installed executable name stable across updates and architectures.
      // Only archive the two approved executables and the dependency notices.
      const archive = "seu-cli-" + target.goos + "-" + target.goarch +
        (target.os === "win32" ? ".zip" : ".tar.gz");
      const output = join(releaseDir, archive);
      const bundle = join(destination, target.key);
      if (target.os === "win32") {
        execFileSync("zip", ["-q", "-j", output, srcBin, join(bundle, noticeName)]);
      } else {
        const names = target.swift ? ["seu-cli", "seu-campus"] : ["seu-cli"];
        execFileSync("tar", ["-czf", output, "-C", "bin", ...names, "-C", "..", noticeName], {
          cwd: bundle, env: { ...process.env, COPYFILE_DISABLE: "1" },
        });
      }
      checksumLines.push(`${sha256File(output)}  ${archive}`);

      execFileSync("npm", ["pack", "--pack-destination", npmDistDir], {
        cwd: join(destination, target.key),
        stdio: "inherit",
      });
    }

    writeFileSync(join(releaseDir, "SHA256SUMS"), checksumLines.join("\n") + "\n", "utf8");
    execFileSync("npm", ["pack", "--pack-destination", npmDistDir], {
      cwd: root,
      stdio: "inherit",
    });
  }
} finally {
  rmSync(staged, { recursive: true, force: true });
}
