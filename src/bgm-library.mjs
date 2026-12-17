/**
 * 配乐库与多源纯净配乐管线（本地曲库 / Suno 导入 / Google Lyria 4 生成 / 远端清单）。
 *
 * 原材料干净性原则：
 * - 所有入库或生成的配乐均以未经裁剪、未经压限的纯净音频保存在 `~/.muse-tv/bgm/`；
 * - 循环补齐、交叉淡化与人声侧链避让只在最终合成或 `reel remix` 时非破坏性执行。
 */
import { execFile } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, createWriteStream } from 'node:fs'
import { readFile, writeFile, unlink, rename } from 'node:fs/promises'
import { createHash, randomUUID } from 'node:crypto'
import { homedir } from 'node:os'
import { isAbsolute, join, resolve, basename, extname } from 'node:path'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import { promisify } from 'node:util'
import { primaryHomeDir, readLocalConfig } from './paths.mjs'

const run = promisify(execFile)

const HOME_DIR = () => primaryHomeDir()
const CACHE_DIR = () => join(HOME_DIR(), 'bgm')
const LOCAL_LIBRARY_FILE = () => join(CACHE_DIR(), 'local-library.json')
const MANIFEST_CACHE = () => join(CACHE_DIR(), 'manifest.json')
const MANIFEST_TTL_MS = 24 * 60 * 60 * 1000

function expandHome(p) {
  return p.startsWith('~/') ? join(homedir(), p.slice(2)) : p
}

async function probeAudioDuration(file) {
  try {
    const { stdout } = await run('ffprobe', ['-v', 'quiet', '-show_entries', 'format=duration', '-of', 'csv=p=0', file])
    const d = parseFloat(String(stdout || '').trim())
    return Number.isFinite(d) ? Math.round(d) : undefined
  } catch {
    return undefined
  }
}

async function readLocalLibrary() {
  const file = LOCAL_LIBRARY_FILE()
  if (!existsSync(file)) return []
  try {
    const raw = JSON.parse(await readFile(file, 'utf8'))
    return Array.isArray(raw?.bgm) ? raw.bgm : []
  } catch {
    return []
  }
}

async function writeLocalLibrary(items) {
  const dir = CACHE_DIR()
  mkdirSync(dir, { recursive: true })
  await writeFile(LOCAL_LIBRARY_FILE(), `${JSON.stringify({ bgm: items }, null, 2)}\n`, 'utf8')
}

/**
 * 将 Suno 生成曲目或任意本地纯净配乐归档进本地配乐库（保留纯净原轨副本）。
 */
export async function addLocalBgm({ alias, file, mood = [], license = '个人原创 / Suno 授权', source = 'Suno' }) {
  if (!alias || !String(alias).trim()) throw new Error('添加配乐需要指定 --alias <别名>')
  const src = resolve(expandHome(String(file || '')))
  if (!existsSync(src)) throw new Error(`配乐文件不存在：${src}`)

  const dir = CACHE_DIR()
  mkdirSync(dir, { recursive: true })
  const ext = extname(src) || '.mp3'
  const safeAlias = String(alias).trim()
  const digest = createHash('sha1').update(`${safeAlias}:${src}:${Date.now()}`).digest('hex').slice(0, 8)
  const stored = join(dir, `local-${digest}${ext}`)
  copyFileSync(src, stored)

  const duration = await probeAudioDuration(stored)
  const items = (await readLocalLibrary()).filter(x => x.alias !== safeAlias)
  const entry = {
    alias: safeAlias,
    key: stored,
    duration,
    mood: Array.isArray(mood) ? mood : String(mood || '').split(/[,/、\s]+/).filter(Boolean),
    license: String(license || '').trim(),
    source: String(source || '本地曲库').trim(),
  }
  items.push(entry)
  await writeLocalLibrary(items)
  return { ...entry, file: stored }
}

/**
 * 使用 Google 最新音乐模型 `lyria-4` 生成纯净背景配乐并缓存进本地配乐库。
 */
export async function generateGeminiBgm({ prompt, alias, model }) {
  const cleanPrompt = String(prompt || '').trim()
  if (!cleanPrompt) throw new Error('生成配乐需要提供音乐风格描述 prompt')

  const cfg = readLocalConfig()
  const bin = process.env.GEMINI_API_BIN || 'gemini-api'
  const selectedModel = model || process.env.REEL_GEMINI_MUSIC_MODEL || cfg.geminiMusicModel || 'lyria-4'
  const dir = CACHE_DIR()
  mkdirSync(dir, { recursive: true })

  const hash = createHash('sha1').update(`${selectedModel}:${cleanPrompt}`).digest('hex').slice(0, 10)
  const outMp3 = join(dir, `lyria-${hash}.mp3`)

  if (!existsSync(outMp3)) {
    const cliArgs = ['music', cleanPrompt, '-m', selectedModel, '--out', outMp3]
    const baseEnv = { ...process.env }
    if (!baseEnv.GEMINI_API_KEY && cfg.geminiApiKey) {
      baseEnv.GEMINI_API_KEY = String(cfg.geminiApiKey).trim()
    }
    try {
      await run(bin, cliArgs, { env: baseEnv, maxBuffer: 16 * 1024 * 1024 })
    } catch (firstErr) {
      const msg = `${firstErr.stderr || ''} ${firstErr.message || ''}`
      if (process.env.GEMINI_API_KEY && /API_KEY_INVALID|auth|401|403|exit code 3/i.test(msg)) {
        const cleanEnv = { ...process.env }
        delete cleanEnv.GEMINI_API_KEY
        await run(bin, cliArgs, { env: cleanEnv, maxBuffer: 16 * 1024 * 1024 })
      } else {
        throw new Error(`Google Lyria 配乐生成失败：${String(firstErr.stderr || firstErr.message || '').trim()}`)
      }
    }
  }

  if (!existsSync(outMp3)) throw new Error(`Lyria 配乐未产出文件：${outMp3}`)
  const duration = await probeAudioDuration(outMp3)

  if (alias && String(alias).trim()) {
    const safeAlias = String(alias).trim()
    const items = (await readLocalLibrary()).filter(x => x.alias !== safeAlias)
    items.push({
      alias: safeAlias,
      key: outMp3,
      duration,
      mood: ['AI生成', 'Lyria'],
      license: 'Google Gemini Lyria 生成配乐',
      source: selectedModel,
    })
    await writeLocalLibrary(items)
  }

  return { file: outMp3, alias: alias || `lyria-${hash}`, duration, license: 'Google Gemini Lyria 生成配乐', source: selectedModel }
}

async function manifestLocation() {
  if (process.env.REEL_BGM_MANIFEST) return expandHome(process.env.REEL_BGM_MANIFEST.trim())
  const cfg = readLocalConfig()
  if (cfg.bgmManifest) return expandHome(String(cfg.bgmManifest).trim())
  return null
}

const NOT_CONFIGURED =
  '还没有配置配乐库。三种方式任选：\n' +
  '  1. 导入 Suno 或本地曲目： reel bgm add --alias 科技晶感 --file ./suno.mp3 --source Suno\n' +
  '  2. 用 Google Lyria 生成： reel bgm generate --alias 科技感 --prompt "Minimalist crystalline ambient tech electronic, 96 BPM, no vocals"\n' +
  '     或在出片时直传：       --bgm "gemini:Minimalist ambient tech electronic, no vocals"\n' +
  '  3. 直接传文件路径或配清单：--bgm ./某文件.mp3 或在 ~/.muse-tv/config.json 配置 bgmManifest'

async function loadManifest() {
  const loc = await manifestLocation()
  if (!loc) return null

  if (!/^https?:\/\//.test(loc)) {
    const path = isAbsolute(loc) ? loc : resolve(loc)
    try {
      return JSON.parse(await readFile(path, 'utf8'))
    } catch (e) {
      throw new Error(`读不到配乐清单 ${path}：${e.message}`)
    }
  }

  const cacheDir = CACHE_DIR()
  const cacheFile = MANIFEST_CACHE()
  mkdirSync(cacheDir, { recursive: true })
  let cached = null
  if (existsSync(cacheFile)) {
    try {
      const raw = JSON.parse(await readFile(cacheFile, 'utf8'))
      cached = raw
      if (raw.__source === loc && Date.now() - (raw.__fetchedAt || 0) < MANIFEST_TTL_MS) return raw
    } catch { /* 缓存失效忽略 */ }
  }

  try {
    const resp = await fetch(loc)
    if (!resp.ok) throw new Error(`HTTP ${resp.status}`)
    const data = await resp.json()
    data.__fetchedAt = Date.now()
    data.__source = loc
    await writeFile(cacheFile, JSON.stringify(data), 'utf8')
    return data
  } catch (e) {
    if (cached?.__source === loc) return cached
    throw new Error(`取配乐清单失败（${e.message}）。可以直接给本地文件路径：--bgm ./xxx.mp3`)
  }
}

export async function bgmConfigured() {
  const local = await readLocalLibrary()
  return local.length > 0 || Boolean(await manifestLocation())
}

export async function listBgm() {
  const local = (await readLocalLibrary()).filter(b => existsSync(expandHome(String(b.key || '')))).map(b => ({
    kind: 'bgm',
    alias: b.alias,
    key: b.key,
    duration: b.duration,
    mood: b.mood || [],
    license: b.license || '',
    source: b.source || '本地曲库',
    usedBy: b.usedBy || [],
  }))

  const m = await loadManifest()
  if (!m && !local.length) return null
  if (!m) return local

  const remoteItems = (m.bgm || []).map((b) => ({
    kind: 'bgm',
    alias: b.alias,
    key: b.key,
    duration: b.duration,
    mood: b.mood || [],
    license: b.license || '',
    source: b.source || '',
    usedBy: b.usedBy || [],
  }))
  const probed = await Promise.all(remoteItems.map(async item => {
    try {
      const url = trackUrl(m, item)
      if (!/^https?:\/\//.test(url)) return existsSync(url) ? item : null
      const resp = await fetch(url, { method: 'HEAD', signal: AbortSignal.timeout(10000) })
      return resp.ok ? item : null
    } catch { return null }
  }))
  const localAliases = new Set(local.map(x => x.alias))
  return [...local, ...probed.filter(x => x && !localAliases.has(x.alias))]
}

function trackUrl(manifest, hit) {
  const key = String(hit.key || '')
  if (/^https?:\/\//.test(key)) return key
  if (isAbsolute(key) || key.startsWith('~/')) return expandHome(key)
  const base = String(manifest?.cdn || '').replace(/\/+$/, '')
  if (!base) throw new Error(`清单里「${hit.alias}」的 key 是相对路径，但清单没有 cdn 字段`)
  return `${base}/${key.split('/').map(encodeURIComponent).join('/')}`
}

export async function resolveBgm(input) {
  const entry = await resolveBgmEntry(input, { allowLocalPath: true })
  return entry?.file
}

export async function resolveBgmEntry(input, { allowLocalPath = false, exact = false } = {}) {
  if (!input) return undefined
  const rawInput = String(input).trim()

  if (allowLocalPath && /^(gemini|lyria):/i.test(rawInput)) {
    const prompt = rawInput.replace(/^(gemini|lyria):/i, '').trim()
    return generateGeminiBgm({ prompt })
  }

  const asPath = expandHome(rawInput)
  if (allowLocalPath && existsSync(asPath)) {
    return { file: asPath, alias: basename(asPath), license: '', source: '本地文件' }
  }

  const localItems = await readLocalLibrary()
  const localHit = exact
    ? localItems.find(b => b.alias === rawInput)
    : localItems.find(b => b.alias === rawInput) || localItems.find(b => b.alias?.includes(rawInput))
  if (localHit && existsSync(expandHome(String(localHit.key || '')))) {
    const f = expandHome(String(localHit.key))
    announce(localHit)
    return { file: f, alias: localHit.alias, key: localHit.key || '', license: localHit.license || '', licenseUrl: '', source: localHit.source || '本地曲库', sourceUrl: '' }
  }

  const m = await loadManifest()
  if (!m) throw new Error(`配乐「${rawInput}」既不是本地文件，也无法按别名查找。\n${NOT_CONFIGURED}`)

  const list = m.bgm || []
  const hit = exact
    ? list.find((b) => b.alias === rawInput)
    : list.find((b) => b.alias === rawInput)
      || list.find((b) => b.alias?.includes(rawInput))
      || list.find((b) => b.key?.includes(rawInput))

  if (!hit) {
    if (exact) return undefined
    const allNames = [...localItems.map(b => b.alias), ...list.map(b => b.alias)].filter(Boolean)
    const names = [...new Set(allNames)].join('、') || '（配乐库为空）'
    throw new Error(
      `找不到配乐「${rawInput}」。\n` +
      `可用别名：${names}\n` +
      `也可以直接给本地文件路径（如 Suno 导出音频）：--bgm ./xxx.mp3，或 --bgm "gemini:<音乐描述>"`,
    )
  }

  const url = trackUrl(m, hit)
  if (!/^https?:\/\//.test(url)) {
    if (!existsSync(url)) throw new Error(`清单里「${hit.alias}」指向的文件不存在：${url}`)
    announce(hit)
    return { file: url, alias: hit.alias, key: hit.key || '', license: hit.license || '', licenseUrl: hit.licenseUrl || '', source: hit.source || '', sourceUrl: '' }
  }

  const cacheDir = CACHE_DIR()
  mkdirSync(cacheDir, { recursive: true })
  const local = join(cacheDir, `${cacheStamp(url)}-${cacheName(url)}`)
  if (!existsSync(local)) {
    process.stderr.write(`[muse-tv] 下载配乐「${hit.alias}」…`)
    const resp = await fetch(url, { signal: AbortSignal.timeout(120000) })
    if (!resp.ok) throw new Error(`下载配乐失败 HTTP ${resp.status}: ${url}`)
    const tmp = `${local}.${randomUUID()}.part`
    try {
      await pipeline(Readable.fromWeb(resp.body), createWriteStream(tmp))
      await rename(tmp, local)
    } catch (e) {
      await unlink(tmp).catch(() => {})
      throw e
    }
    process.stderr.write(' 完成\n')
  }
  announce(hit)
  return { file: local, alias: hit.alias, key: hit.key || '', license: hit.license || '', licenseUrl: hit.licenseUrl || '', source: hit.source || '', sourceUrl: url }
}

function cacheStamp(url) {
  return createHash('sha1').update(url).digest('hex').slice(0, 10)
}

function cacheName(url) {
  const withoutQuery = url.split(/[?#]/)[0]
  const name = withoutQuery.split('/').pop() || 'track'
  try { return decodeURIComponent(name).replace(/[^\w.@+-]+/g, '_') } catch { return 'track' }
}

function announce(hit) {
  if (hit.license) process.stderr.write(`[muse-tv] 配乐「${hit.alias}」授权：${hit.license}\n`)
}

export { NOT_CONFIGURED }
