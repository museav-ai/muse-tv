/**
 * muse-tv 本机配置与缓存目录统一入口。
 *
 * 历史兼容：早期内部引擎用过 `~/.reel-kit`，现统一归位为 `~/.muse-tv`。
 * 读取配置时先读 `~/.muse-tv`，缺失键自动回退 `~/.reel-kit`，确保用户已有密钥、
 * 通道配置与配乐缓存零迁移成本、零丢失。
 */

import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { join } from 'node:path'

export function primaryHomeDir(base = homedir()) {
  const override = (process.env.MUSE_TV_HOME || '').trim()
  if (override) return override
  const modern = join(base, '.muse-tv')
  const legacy = join(base, '.reel-kit')
  if (existsSync(modern)) return modern
  if (existsSync(legacy)) return legacy
  return modern
}

export function candidateHomeDirs(base = homedir()) {
  const override = (process.env.MUSE_TV_HOME || '').trim()
  if (override) return [override]
  const dirs = [join(base, '.muse-tv'), join(base, '.reel-kit')]
  return [...new Set(dirs)]
}

/**
 * 读取合并后的本机配置（`~/.muse-tv/config.json` 覆盖 `~/.reel-kit/config.json`）。
 */
export function readLocalConfig(base = homedir()) {
  const merged = {}
  const dirs = candidateHomeDirs(base).slice().reverse()
  for (const dir of dirs) {
    const file = join(dir, 'config.json')
    if (!existsSync(file)) continue
    try {
      const parsed = JSON.parse(readFileSync(file, 'utf8'))
      if (parsed && typeof parsed === 'object') Object.assign(merged, parsed)
    } catch {
      /* 单份配置不存在或未初始化时跳过 */
    }
  }
  return merged
}

/**
 * 写入本机配置（默认落入主目录 `config.json`，权限 0600）。
 */
export function writeLocalConfig(patch, base = homedir()) {
  const dir = primaryHomeDir(base)
  mkdirSync(dir, { recursive: true, mode: 0o700 })
  const file = join(dir, 'config.json')
  const current = readLocalConfig(base)
  const next = { ...current, ...patch }
  writeFileSync(file, `${JSON.stringify(next, null, 2)}\n`, { mode: 0o600 })
  return file
}
