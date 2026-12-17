/**
 * 逐句配音与全片音色一致性引擎。
 *
 * 核心原则：
 * 1) 音色锁定：无论用户是否显式传 `--voice`，启动时通过 `resolveLockedVoice`
 *    从音色库一次性锁定唯一确定的 `voiceId`，绝不让上游随机漂移音色。
 * 2) 生成式语音单轨连续合成：对于 `gemini`（`gemini-3.8-flash-tts`）这类自回归生成式语音模型，
 *    逐句独立请求会导致每句采样不同的声学隐状态（基频 F0 与明亮度跳变）。
 *    因此采用「整篇文稿单次连续合成 + 自然静音谷动态规划无损切分」，同时保留完整的纯净干声母带。
 */

import { execFile } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, writeFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { locateVoxcraft, voxcraftHint } from './voxcraft-locate.mjs'
import { ensureServer, stopServer, synthesizeViaServer } from './voxcraft-server.mjs'
import { readLocalConfig } from './paths.mjs'
import {
  SUPPORTED_VOICE_ENGINES,
  resolveLockedVoice,
  normalizeSpokenLine,
} from './voice-library.mjs'

const run = promisify(execFile)

function readReelConfig() {
  return readLocalConfig()
}

async function speakViaMinimax({ text, out, voice }) {
  const key = process.env.MINIMAX_API_KEY || readReelConfig().minimaxApiKey || ''
  if (!key) throw new Error('未配置 MINIMAX_API_KEY（用密钥工具注入，或写进 ~/.muse-tv/config.json 的 minimaxApiKey）')
  if (!voice) throw new Error('MiniMax TTS 需要 --voice <音色 ID>，例如 male-qn-qingse')
  const response = await fetch('https://api.minimaxi.com/v1/t2a_v2', {
    method: 'POST',
    headers: { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model: process.env.REEL_MINIMAX_TTS_MODEL || 'speech-02-hd',
      text,
      stream: false,
      voice_setting: { voice_id: voice, speed: 1, vol: 1, pitch: 0 },
      audio_setting: { sample_rate: 32000, bitrate: 128000, format: 'mp3', channel: 1 },
    }),
    signal: AbortSignal.timeout(120000),
  })
  const result = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(`MiniMax HTTP ${response.status}${result.base_resp?.status_msg ? `：${result.base_resp.status_msg}` : ''}`)
  if (result.base_resp?.status_code) throw new Error(`MiniMax 拒绝请求（${result.base_resp.status_code}）：${result.base_resp.status_msg || '请核对权限或额度'}`)
  const hex = result.data?.audio
  if (!hex) throw new Error('MiniMax 未返回音频数据')
  const tmp = out.replace(/\.wav$/, '.mp3')
  writeFileSync(tmp, Buffer.from(hex, 'hex'))
  try {
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-i', tmp, '-ar', '24000', '-ac', '1', out])
  } finally { rmSync(tmp, { force: true }) }
  if (!existsSync(out)) throw new Error(`MiniMax 音频转换失败: ${out}`)
  return out
}

async function resolveMimoKey() {
  const fromEnv = process.env.MIMO_API_KEY
  if (fromEnv) return fromEnv.trim()
  const fromConfig = readReelConfig().mimoApiKey
  if (fromConfig) return String(fromConfig).trim()
  try {
    const { stdout } = await run('ky', ['get', 'secret://mimo/api-key'])
    const v = String(stdout || '').trim()
    if (v && !v.includes('secret://')) return v
  } catch { /* 未配置 kyvault 跳过 */ }
  return ''
}

async function speakViaMimo({ text, out, voice }) {
  const key = await resolveMimoKey()
  if (!key) throw new Error('未配置小米 MiMo 密钥（MIMO_API_KEY / ~/.muse-tv/config.json 的 mimoApiKey / kyvault 的 secret://mimo/api-key）')
  const base = process.env.MIMO_BASE_URL || 'https://token-plan-cn.xiaomimimo.com/v1'
  const response = await fetch(`${base}/chat/completions`, {
    method: 'POST',
    headers: {
      'api-key': key,
      Authorization: `Bearer ${key}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      model: process.env.REEL_MIMO_TTS_MODEL || 'mimo-v2.5-tts',
      messages: [{ role: 'assistant', content: text }],
      audio: { format: 'mp3', voice: voice || process.env.REEL_MIMO_TTS_VOICE || 'mimo_default' },
    }),
    signal: AbortSignal.timeout(120000),
  })
  const result = await response.json().catch(() => ({}))
  if (!response.ok) {
    const msg = result?.error?.message || result?.message || ''
    throw new Error(`MiMo HTTP ${response.status}${msg ? `：${msg}` : ''}`)
  }
  const b64 = result?.choices?.[0]?.message?.audio?.data
  if (!b64) throw new Error('MiMo 未返回音频数据')
  const tmp = out.replace(/\.wav$/, '.mp3')
  writeFileSync(tmp, Buffer.from(b64, 'base64'))
  try {
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-i', tmp, '-ar', '24000', '-ac', '1', out])
  } finally { rmSync(tmp, { force: true }) }
  if (!existsSync(out)) throw new Error(`MiMo 音频转换失败: ${out}`)
  return out
}

export async function probeDuration(file) {
  const { stdout } = await run('ffprobe', [
    '-v', 'quiet', '-show_entries', 'format=duration', '-of', 'csv=p=0', file,
  ])
  const d = parseFloat(stdout.trim())
  if (!Number.isFinite(d)) throw new Error(`无法读取时长: ${file}`)
  return d
}

/**
 * 探测单轨连续配音中的所有自然停顿静音区间 `[{ start, end, mid, dur }]`。
 */
export async function detectSilenceValleys(wavFile, { noiseDb = -34, minSilence = 0.16 } = {}) {
  let stderr = ''
  try {
    const res = await run('ffmpeg', [
      '-i', wavFile,
      '-af', `silencedetect=noise=${noiseDb}dB:d=${minSilence}`,
      '-f', 'null', '-',
    ], { maxBuffer: 16 * 1024 * 1024 })
    stderr = String(res.stderr || '')
  } catch (e) {
    stderr = String(e.stderr || '')
  }
  const valleys = []
  let curStart = null
  for (const line of stderr.split('\n')) {
    const mStart = line.match(/silence_start:\s*([0-9.]+)/)
    if (mStart) {
      curStart = parseFloat(mStart[1])
      continue
    }
    const mEnd = line.match(/silence_end:\s*([0-9.]+)/)
    if (mEnd && curStart !== null) {
      const end = parseFloat(mEnd[1])
      if (end > curStart) {
        valleys.push({ start: curStart, end, mid: (curStart + end) / 2, dur: end - curStart })
      }
      curStart = null
    }
  }
  return valleys
}

/**
 * 用动态规划从自然静音谷中选出最贴合各句字数比例的 `N-1` 个无损切点。
 * 偏好较长的句间自然呼吸停顿，绝不在字词发音中间硬切。
 */
export function selectOptimalCutPoints(valleys, totalDuration, segmentChars) {
  const n = segmentChars.length
  if (n <= 1) return []
  const totalChars = segmentChars.reduce((a, b) => a + b, 0) || 1
  const targets = []
  let acc = 0
  for (let i = 0; i < n - 1; i++) {
    acc += segmentChars[i]
    targets.push((acc / totalChars) * totalDuration)
  }

  const candidates = valleys.filter(v => v.mid > 0.35 && v.mid < totalDuration - 0.35)
  const k = targets.length
  if (candidates.length < k) return null

  const m = candidates.length
  const dp = Array.from({ length: k }, () => Array(m).fill(Infinity))
  const parent = Array.from({ length: k }, () => Array(m).fill(-1))

  const scoreCandidate = (tIdx, cIdx) => {
    const dist = Math.abs(candidates[cIdx].mid - targets[tIdx])
    const pauseBonus = Math.min(candidates[cIdx].dur, 1.0) * 0.45
    return dist * dist - pauseBonus
  }

  for (let j = 0; j <= m - k; j++) {
    dp[0][j] = scoreCandidate(0, j)
  }
  for (let i = 1; i < k; i++) {
    for (let j = i; j <= m - (k - i); j++) {
      for (let prev = i - 1; prev < j; prev++) {
        if (candidates[j].mid - candidates[prev].mid < 0.6) continue
        const cost = dp[i - 1][prev] + scoreCandidate(i, j)
        if (cost < dp[i][j]) {
          dp[i][j] = cost
          parent[i][j] = prev
        }
      }
    }
  }

  let bestLast = -1
  let bestCost = Infinity
  for (let j = k - 1; j < m; j++) {
    if (dp[k - 1][j] < bestCost) {
      bestCost = dp[k - 1][j]
      bestLast = j
    }
  }
  if (bestLast === -1 || !Number.isFinite(bestCost)) return null

  const chosen = []
  let cur = bestLast
  for (let i = k - 1; i >= 0; i--) {
    chosen.unshift(candidates[cur].mid)
    cur = parent[i][cur]
  }
  return chosen
}

/**
 * Google Gemini `gemini-3.8-flash-tts` 单次连续一致性合成。
 *
 * 解决两个真实踩坑：
 * 1) 逐句独立请求会导致每句声线音高随机跳变 → 整篇台词合并为单次连续请求，再按静音谷无损切分；
 * 2) 终端残留失效 `GEMINI_API_KEY` 会覆盖系统钥匙串里的有效配额密钥 → 若首次报鉴权错误且存在环境变量，
 *    自动剥离失效环境变量走系统钥匙串重试一次。
 */
async function synthesizeViaGeminiConsistent({ captions, outDir, lockedVoice, language = 'zh-CN', onProgress }) {
  const cfg = readReelConfig()
  const bin = process.env.GEMINI_API_BIN || 'gemini-api'
  const model = process.env.REEL_GEMINI_TTS_MODEL || cfg.geminiTtsModel || 'gemini-3.8-flash-tts'
  const masterWav = join(outDir, 'voice_master_dry.wav')
  const scriptFile = join(outDir, 'spoken_script.txt')

  const spokenParagraphs = captions.map(line => normalizeSpokenLine(line))
  writeFileSync(scriptFile, `${spokenParagraphs.join('\n\n')}\n`, 'utf8')

  onProgress?.(1, captions.length, 0, { pending: true, log: `Gemini 单轨连续合成（锁定音色 ${lockedVoice} · ${model}）` })

  const cliArgs = ['tts', '-f', scriptFile, '-m', model, '--voice', lockedVoice, '--language', language, '--out', masterWav]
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
      throw new Error(`Gemini TTS 合成失败：${String(firstErr.stderr || firstErr.message || '').trim()}`)
    }
  }

  if (!existsSync(masterWav)) {
    throw new Error(`Gemini TTS 未产出音频文件：${masterWav}`)
  }

  if (captions.length === 1) {
    const out = join(outDir, 'voice_0000.wav')
    copyFileSync(masterWav, out)
    const duration = await probeDuration(out)
    onProgress?.(1, 1, duration)
    const single = [{ file: out, duration }]
    single.masterVoiceDry = masterWav
    single.lockedVoice = lockedVoice
    return single
  }

  const total = await probeDuration(masterWav)
  const charCounts = captions.map(c => [...String(c)].length || 1)
  const valleys = await detectSilenceValleys(masterWav)
  const cuts = selectOptimalCutPoints(valleys, total, charCounts)

  if (!cuts) {
    const fallback = await splitVoiceByChars(masterWav, charCounts, outDir)
    fallback.forEach((r, idx) => onProgress?.(idx + 1, captions.length, r.duration))
    fallback.masterVoiceDry = masterWav
    fallback.lockedVoice = lockedVoice
    return fallback
  }

  const boundaries = [0, ...cuts, total]
  const results = []
  for (let i = 0; i < captions.length; i++) {
    const start = boundaries[i]
    const end = boundaries[i + 1]
    const out = join(outDir, `voice_${String(i).padStart(4, '0')}.wav`)
    await run('ffmpeg', [
      '-y', '-loglevel', 'error',
      '-i', masterWav,
      '-ss', start.toFixed(3),
      '-to', end.toFixed(3),
      '-c', 'copy',
      out,
    ])
    const duration = await probeDuration(out)
    results.push({ file: out, duration })
    onProgress?.(i + 1, captions.length, duration)
  }
  results.masterVoiceDry = masterWav
  results.lockedVoice = lockedVoice
  return results
}

export async function splitVoiceByChars(voiceFile, segmentChars, outDir) {
  mkdirSync(outDir, { recursive: true })
  if (!segmentChars.length) return []
  if (segmentChars.length === 1) {
    return [{ file: voiceFile, duration: await probeDuration(voiceFile) }]
  }
  const total = await probeDuration(voiceFile)
  const totalChars = segmentChars.reduce((a, b) => a + b, 0) || 1
  const boundaries = [0]
  let acc = 0
  for (let i = 0; i < segmentChars.length - 1; i++) {
    acc += segmentChars[i]
    boundaries.push((acc / totalChars) * total)
  }
  boundaries.push(total)
  const results = []
  for (let i = 0; i < segmentChars.length; i++) {
    const start = boundaries[i]
    const end = boundaries[i + 1]
    const out = join(outDir, `voice_seg_${String(i).padStart(4, '0')}.wav`)
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-i', voiceFile, '-ss', start.toFixed(3), '-to', end.toFixed(3), '-c', 'copy', out],
      { maxBuffer: 8 * 1024 * 1024 })
    if (!existsSync(out)) throw new Error(`配音切分失败:段 ${i} 未产出文件`)
    results.push({ file: out, duration: await probeDuration(out) })
  }
  return results
}

/**
 * 为每句文案生成配音，并在启动时强制锁定全片唯一音色。
 */
export async function synthesizeCaptions({
  captions, outDir, engine = 'voxcraft', voice, design, instruction, onProgress,
}) {
  mkdirSync(outDir, { recursive: true })
  if (!SUPPORTED_VOICE_ENGINES.includes(engine)) {
    throw new Error(`未知的配音后端 "${engine}"；可用：gemini（Google 单轨一致性语音）、voxcraft（本地）、edge（微软免费）、mimo（小米限时免费）、minimax（云端 TTS）、museav`)
  }

  const cfg = readReelConfig()
  const results = []

  if (engine === 'gemini') {
    if (design || instruction) {
      throw new Error('Gemini TTS 请通过音色库（reel voices --engine gemini）选择固定音色；音色克隆/设计请用本地 voxcraft')
    }
    const lockedVoice = resolveLockedVoice('gemini', voice, { config: cfg })
    return synthesizeViaGeminiConsistent({ captions, outDir, lockedVoice, onProgress })
  }

  if (engine === 'museav') {
    const bin = process.env.MUSEA_BIN || 'museav'
    const voiceId = resolveLockedVoice('museav', voice || process.env.REEL_MUSEA_VOICE, { config: cfg })
    const key = process.env.MINIMAX_API_KEY || cfg.minimaxApiKey || ''
    const env = key ? { ...process.env, MINIMAX_API_KEY: key } : process.env
    for (let i = 0; i < captions.length; i++) {
      const text = normalizeSpokenLine(captions[i])
      const out = join(outDir, `voice_${String(i).padStart(4, '0')}.wav`)
      const args = ['speak', text, '--format', 'wav', '--overwrite', '--out', out, '--voice', voiceId]
      try {
        await run(bin, args, { env })
      } catch (e) {
        const detail = String(e.stderr || e.message || '').trim()
        throw new Error(
          `第 ${i + 1} 句配音失败（"${String(captions[i]).slice(0, 20)}"）：${detail}\n` +
          '  museav speak 需要 museav-cli 3.17.0+；用 MUSEA_BIN 指向可用的 museav 可执行文件。',
        )
      }
      if (!existsSync(out)) throw new Error(`第 ${i + 1} 句配音失败：museav speak 没有产出 ${out}`)
      const duration = await probeDuration(out)
      results.push({ file: out, duration })
      onProgress?.(i + 1, captions.length, duration)
    }
    results.lockedVoice = voiceId
    return results
  }

  if (engine === 'edge') {
    const { edgeSynthesize } = await import('./edge-tts.mjs')
    const selectedVoice = resolveLockedVoice('edge', voice, { config: cfg })
    for (let i = 0; i < captions.length; i++) {
      onProgress?.(i + 1, captions.length, 0, { pending: true })
      const out = join(outDir, `caption_${String(i).padStart(4, '0')}.mp3`)
      const { bytes } = await edgeSynthesize({
        text: normalizeSpokenLine(captions[i]),
        voice: selectedVoice,
      })
      writeFileSync(out, bytes)
      const duration = await probeDuration(out)
      results.push({ file: out, duration })
      onProgress?.(i + 1, captions.length, duration)
    }
    results.lockedVoice = selectedVoice
    return results
  }

  if (engine === 'minimax' && (design || instruction)) {
    throw new Error('MiniMax TTS 只做文字配音，不支持音色设计（--design）与指令（--instruction）；这两项请用本地 voxcraft')
  }
  if (engine === 'mimo' && (design || instruction)) {
    throw new Error('MiMo TTS 只做文字配音，不支持音色设计（--design）与指令（--instruction）；这两项请用本地 voxcraft')
  }

  if (engine === 'mimo') {
    const lockedVoice = resolveLockedVoice('mimo', voice, { config: cfg })
    for (let i = 0; i < captions.length; i++) {
      const text = normalizeSpokenLine(captions[i])
      const out = join(outDir, `voice_${String(i).padStart(4, '0')}.wav`)
      try {
        await speakViaMimo({ text, out, voice: lockedVoice })
      } catch (e) {
        throw new Error(`第 ${i + 1} 句配音失败（"${String(captions[i]).slice(0, 20)}"）: ${e.message}`)
      }
      const duration = await probeDuration(out)
      results.push({ file: out, duration })
      onProgress?.(i + 1, captions.length, duration)
    }
    results.lockedVoice = lockedVoice
    return results
  }

  if (engine === 'voxcraft') {
    const info = locateVoxcraft()
    if (!info.ok) {
      throw new Error(`voxcraft 不可用：${info.reason}\n\n${voxcraftHint(info)}`)
    }
    const lockedVoice = resolveLockedVoice('voxcraft', voice, { voxcraftPersonas: info.personas, config: cfg })
    if (lockedVoice && info.personas.length && !info.personas.includes(lockedVoice)) {
      throw new Error(
        `音色 "${lockedVoice}" 未注册。${info.home} 里已有：${info.personas.join(', ') || '（空）'}\n` +
        `  注册：cd ${info.home} && .venv/bin/voice voice add ${lockedVoice} <参考音频>`,
      )
    }
    onProgress?.(0, captions.length, 0, { home: info.home, personas: info.personas })

    let handle = null
    try {
      handle = await ensureServer({
        home: info.home, bin: info.bin,
        onLog: msg => onProgress?.(0, captions.length, 0, { log: msg }),
      })
      const files = await synthesizeViaServer({
        base: handle.base, persona: lockedVoice || undefined, texts: captions.map(normalizeSpokenLine), outDir,
        onProgress: (i, total) => onProgress?.(i, total, 0, { pending: true }),
      })
      for (const f of files) results.push({ file: f, duration: await probeDuration(f) })
      results.forEach((r, i) => onProgress?.(i + 1, captions.length, r.duration))
      results.lockedVoice = lockedVoice || 'default'
      return results
    } finally {
      stopServer(handle)
    }
  }

  const lockedMinimaxVoice = resolveLockedVoice('minimax', voice, { config: cfg })
  for (let i = 0; i < captions.length; i++) {
    const text = normalizeSpokenLine(captions[i])
    const out = join(outDir, `voice_${String(i).padStart(4, '0')}.wav`)
    try {
      await speakViaMinimax({ text, out, voice: lockedMinimaxVoice })
    } catch (e) {
      throw new Error(`第 ${i + 1} 句配音失败（"${String(captions[i]).slice(0, 20)}"）: ${e.message}`)
    }
    const duration = await probeDuration(out)
    results.push({ file: out, duration })
    onProgress?.(i + 1, captions.length, duration)
  }
  results.lockedVoice = lockedMinimaxVoice
  return results
}

export function durationsFromVoice(voiceDurations, margin = 0.45, min = 1.2) {
  return voiceDurations.map(d => Math.max(min, d + margin))
}
