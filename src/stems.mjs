/**
 * 纯净原轨归档（Clean Stems）与秒级拆换重混（`reel remix`）。
 *
 * 设计原则：
 * 1) 原材料必须保持 100% 干净：
 *    - `video-clean.mp4` 只存纯净画面流（`-an` 无任何烘焙音频），
 *    - `voice-dry.wav`   只存纯净干声旁白（无任何 BGM 与侧链压缩污染），
 *    - `bgm-raw.<ext>`   保留未裁剪、未压限的原始配乐，
 *    - `manifest.json`   记录每镜时长、字幕、锁定音色与混音参数。
 * 2) 灵活拆换组合：
 *    想换一首 Suno / Lyria 配乐，或换一条新的干声旁白时，直接跑 `reel remix`：
 *    画面流走 `-c:v copy` 零重编码直拷（1~2 秒出片，画质零损耗），只重新跑标准混音链。
 */

import { execFile } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, extname, join, resolve } from 'node:path'
import { promisify } from 'node:util'
import { buildMixChain } from './audio-mix.mjs'
import { DEFAULT_BGM_GAIN } from './settings.mjs'
import { probeDuration } from './compose.mjs'

const run = promisify(execFile)

/**
 * 从已有成片抽离出无音轨的纯净画面母带 `video-clean.mp4`（`-c:v copy -an`，零重编码）。
 */
export async function extractCleanVideo(sourceMp4, cleanVideoOut) {
  mkdirSync(dirname(cleanVideoOut), { recursive: true })
  await run('ffmpeg', ['-y', '-loglevel', 'error', '-i', sourceMp4, '-c:v copy'.split(' '), '-an', cleanVideoOut].flat())
  return cleanVideoOut
}

/**
 * 把逐镜干声片段按每镜时长（`apad` 对齐）无损拼成一条与画面严格同长的整轨纯净干声 `voice-timeline-dry.wav`。
 */
export async function buildTimelineDryVoice(voiceClips, durations, outWav) {
  mkdirSync(dirname(outWav), { recursive: true })
  const args = ['-y', '-loglevel', 'error']
  const filters = []
  const parts = []
  voiceClips.forEach((v, i) => {
    args.push('-i', v.file)
    filters.push(`[${i}:a]apad=whole_dur=${durations[i].toFixed(3)},asetpts=PTS-STARTPTS[v${i}]`)
    parts.push(`[v${i}]`)
  })
  filters.push(`${parts.join('')}concat=n=${voiceClips.length}:v=0:a=1[vout]`)
  args.push('-filter_complex', filters.join(';'), '-map', '[vout]', '-c:a', 'pcm_s16le', outWav)
  await run('ffmpeg', args)
  return outWav
}

/**
 * 归档一套干净、可随时拆换重组的分轨原材料包。
 */
export async function saveCleanStems({
  stemsDir,
  composedMp4,
  voiceClips,
  masterVoiceDry,
  durations,
  captions = [],
  bgmFile,
  voiceMeta = {},
  bgmMeta = {},
  watermark = null,
}) {
  const dir = resolve(stemsDir)
  mkdirSync(dir, { recursive: true })

  const videoClean = join(dir, 'video-clean.mp4')
  await run('ffmpeg', ['-y', '-loglevel', 'error', '-i', composedMp4, '-c:v', 'copy', '-an', videoClean])

  let voiceDryPath = null
  if (voiceClips?.length && durations?.length === voiceClips.length) {
    voiceDryPath = join(dir, 'voice-dry.wav')
    await buildTimelineDryVoice(voiceClips, durations, voiceDryPath)
  } else if (masterVoiceDry && existsSync(masterVoiceDry)) {
    voiceDryPath = join(dir, 'voice-dry.wav')
    copyFileSync(masterVoiceDry, voiceDryPath)
  }

  let bgmRawPath = null
  if (bgmFile && existsSync(bgmFile)) {
    const ext = extname(bgmFile) || '.mp3'
    bgmRawPath = join(dir, `bgm-raw${ext}`)
    copyFileSync(bgmFile, bgmRawPath)
  }

  const totalDuration = durations?.length
    ? durations.reduce((a, b) => a + b, 0)
    : await probeDuration(videoClean)

  const manifest = {
    schema: 'muse-tv-clean-stems/v1',
    createdAt: new Date().toISOString(),
    duration: Number(totalDuration.toFixed(3)),
    stems: {
      video: 'video-clean.mp4',
      voice: voiceDryPath ? 'voice-dry.wav' : null,
      bgm: bgmRawPath ? `bgm-raw${extname(bgmRawPath)}` : null,
    },
    shots: durations?.map((d, i) => ({
      index: i,
      duration: Number(d.toFixed(3)),
      caption: captions[i] || '',
    })) || [],
    voice: voiceMeta,
    bgm: bgmMeta,
    watermark,
  }

  const manifestFile = join(dir, 'manifest.json')
  writeFileSync(manifestFile, `${JSON.stringify(manifest, null, 2)}\n`, 'utf8')
  return { dir, videoClean, voiceDryPath, bgmRawPath, manifestFile, manifest }
}

/**
 * 秒级拆换重混：输入纯净画面轨 + 任意新干声旁白 + 任意新背景音乐 → 新成片。
 *
 * 画面流采用 `-c:v copy` 无损直拷，不重跑浏览器渲染与 H.264 编码，
 * 换 BGM / 换配音只需 1~2 秒，且原始分轨文件保持完全只读不污染。
 */
export async function remixStems({
  stemsDir,
  video,
  voiceFile,
  noVoice = false,
  bgmFile,
  noBgm = false,
  out,
  bgmGain,
  bgmCrossfade = 1.0,
  fadeOut = 1.5,
  voiceGain,
  duck = true,
  normalize = true,
  signal,
}) {
  if (!out) throw new Error('remix 需要指定 --out <输出.mp4>')
  let manifest = null
  let baseDir = stemsDir ? resolve(stemsDir) : null
  if (baseDir) {
    const mf = join(baseDir, 'manifest.json')
    if (!existsSync(mf)) throw new Error(`分轨目录缺少 manifest.json：${mf}`)
    manifest = JSON.parse(readFileSync(mf, 'utf8'))
  }

  const resolvedVideo = video
    ? resolve(video)
    : (baseDir && manifest?.stems?.video ? join(baseDir, manifest.stems.video) : '')
  if (!resolvedVideo || !existsSync(resolvedVideo)) {
    throw new Error(`找不到纯净画面轨：${resolvedVideo || '（未提供 --stems 或 --video）'}`)
  }

  const resolvedVoice = noVoice
    ? null
    : (voiceFile
        ? resolve(voiceFile)
        : (baseDir && manifest?.stems?.voice ? join(baseDir, manifest.stems.voice) : null))
  if (resolvedVoice && !existsSync(resolvedVoice)) {
    throw new Error(`找不到旁白干声文件：${resolvedVoice}`)
  }

  const resolvedBgm = noBgm
    ? null
    : (bgmFile
        ? resolve(bgmFile)
        : (baseDir && manifest?.stems?.bgm ? join(baseDir, manifest.stems.bgm) : null))
  if (resolvedBgm && !existsSync(resolvedBgm)) {
    throw new Error(`找不到背景音乐文件：${resolvedBgm}`)
  }

  const total = await probeDuration(resolvedVideo)
  mkdirSync(dirname(resolve(out)), { recursive: true })

  const args = ['-y', '-loglevel', 'error', '-i', resolvedVideo]
  const filters = []
  let nextIdx = 1

  if (resolvedVoice) {
    const vIdx = nextIdx++
    args.push('-i', resolvedVoice)
    filters.push(`[${vIdx}:a]apad=whole_dur=${total.toFixed(3)},atrim=0:${total.toFixed(3)},asetpts=PTS-STARTPTS[voice]`)
  }

  if (resolvedBgm) {
    const bIdx = nextIdx++
    args.push('-i', resolvedBgm)
    const fadeStart = Math.max(0, total - fadeOut)
    const gain = bgmGain !== undefined && !Number.isNaN(bgmGain)
      ? bgmGain
      : (resolvedVoice ? DEFAULT_BGM_GAIN : 1)
    let xfade = bgmCrossfade && bgmCrossfade > 0 ? bgmCrossfade : 0
    if (xfade > 0) {
      try {
        const bgmDur = await probeDuration(resolvedBgm)
        if (bgmDur <= xfade * 2) xfade = 0
      } catch { xfade = 0 }
    }
    const bgmFilter = xfade > 0
      ? `[${bIdx}:a]asplit=2[b1][b2];` +
        `[b1]atrim=0:${xfade},asetpts=PTS-STARTPTS[h];` +
        `[b2]atrim=start=${xfade},asetpts=PTS-STARTPTS[t];` +
        `[h][t]acrossfade=d=${xfade}:c1=tri:c2=tri[s];` +
        `[s]aloop=loop=-1:size=2e9,atrim=0:${total.toFixed(3)},volume=${gain},afade=t=out:st=${fadeStart.toFixed(3)}:d=${fadeOut}[bgm]`
      : `[${bIdx}:a]aloop=loop=-1:size=2e9,atrim=0:${total.toFixed(3)},volume=${gain},afade=t=out:st=${fadeStart.toFixed(3)}:d=${fadeOut}[bgm]`
    filters.push(bgmFilter)
  }

  if (resolvedVoice || resolvedBgm) {
    filters.push(...buildMixChain({
      voiceLabel: resolvedVoice ? '[voice]' : null,
      bgmLabel: resolvedBgm ? '[bgm]' : null,
      voiceGain,
      duck: duck !== false,
      normalize: normalize !== false,
      outLabel: '[aout]',
    }))
    args.push(
      '-filter_complex', filters.join(';'),
      '-map', '0:v:0',
      '-map', '[aout]',
      '-c:v', 'copy',
      '-c:a', 'aac',
      '-b:a', '192k',
      '-movflags', '+faststart',
      '-t', total.toFixed(3),
      resolve(out),
    )
  } else {
    args.push('-map', '0:v:0', '-c:v', 'copy', '-an', '-movflags', '+faststart', resolve(out))
  }

  await run('ffmpeg', args, signal ? { signal, maxBuffer: 32 * 1024 * 1024 } : { maxBuffer: 32 * 1024 * 1024 })
  return {
    out: resolve(out),
    duration: total,
    video: resolvedVideo,
    voice: resolvedVoice,
    bgm: resolvedBgm,
  }
}
