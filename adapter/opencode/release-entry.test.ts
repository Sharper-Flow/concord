import { expect, test } from "bun:test"
import { mkdtempSync, mkdirSync, readFileSync, rmSync, symlinkSync, unlinkSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import { pathToFileURL } from "node:url"

test("stable entry pins a release per process and rejects a missing current", async () => {
  const root = mkdtempSync(join(tmpdir(), "concord-entry-"))
  try {
    const entryDir = join(root, "adapter-entry")
    mkdirSync(entryDir)
    const entry = join(entryDir, "index.ts")
    writeFileSync(entry, readFileSync(join(import.meta.dir, "release-entry.ts")))
    for (const version of ["v1", "v2"]) {
      const adapter = join(root, version, "adapter", "opencode")
      mkdirSync(adapter, { recursive: true })
      writeFileSync(join(adapter, "index.ts"), `export default ${JSON.stringify(version)}\n`)
    }
    symlinkSync(join(root, "v1"), join(root, "current"))
    const url = pathToFileURL(entry).href
    expect((await import(`${url}?first`)).default).toBe("v1")
    unlinkSync(join(root, "current"))
    symlinkSync(join(root, "v2"), join(root, "current"))
    expect((await import(`${url}?second`)).default).toBe("v1")
    const fresh = Bun.spawnSync([process.execPath, "-e", `import(${JSON.stringify(url)}).then(m => console.log(m.default))`])
    expect(fresh.exitCode).toBe(0)
    expect(fresh.stdout.toString().trim()).toBe("v2")
    unlinkSync(join(root, "current"))
    const missing = Bun.spawnSync([process.execPath, "-e", `import(${JSON.stringify(url)})`])
    expect(missing.exitCode).not.toBe(0)
    symlinkSync(join(root, "missing-release"), join(root, "current"))
    const dangling = Bun.spawnSync([process.execPath, "-e", `import(${JSON.stringify(url)})`])
    expect(dangling.exitCode).not.toBe(0)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
