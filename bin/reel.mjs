#!/usr/bin/env node
/**
 * muse-tv (reel) — 个人品牌短视频流水线与合成工作台
 *
 * 三条工程契约：
 * 1) 音色库与一致性：内置音色库（`reel voices`），无论是否显式传 `--voice` 都一次性锁定唯一音色，
 *    Gemini 等生成式语音采用单轨连续合成 + 自然静音谷无损切分，杜绝跨镜声线跳变；
 * 2) 原材料干净性：画面、干声旁白、背景配乐、品牌水印四层解耦，`--save-stems` 归档纯净原轨；
 * 3) 秒级拆换组合：`reel remix` 用 `-c:v copy` 无损直拷画面，随时替换 Suno / Lyria 配乐或新旁白。
 */

import { existsSync, readFileSync, readdirSync, rmSync, statSync, mkdtempSync } from 'node:fs'
import { basename, dirname, extname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { tmpdir } from 'node:os'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
const run = promisify(execFile)

import { renderFrames, findChrome } from '../src/render.mjs'
import { compose, probeDuration } from '../src/compose.mjs'
import { synthesizeCaptions, durationsFromVoice, splitVoiceByChars } from '../src/voice.mjs'
import { listVoiceLibrary, resolveLockedVoice, SUPPORTED_VOICE_ENGINES } from '../src/voice-library.mjs'
import { resolveBgmEntry, listBgm, addLocalBgm, generateGeminiBgm, NOT_CONFIGURED } from '../src/bgm-library.mjs'
import { getStyle, KNOWLEDGE_STYLES } from '../src/knowledge-styles.mjs'
import { PRESETS } from '../src/settings.mjs'
import { resolveWatermark } from '../src/watermark.mjs'
import { saveCleanStems, remixStems } from '../src/stems.mjs'
import { locateVoxcraft } from '../src/voxcraft-locate.mjs'
import { readLocalConfig } from '../src/paths.mjs'

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const TEMPLATES = join(ROOT, 'templates')
const IMG_EXT = new Set(['.png', '.jpg', '.jpeg', '.webp', '.gif'])

function parseArgs(argv) {
  const out = { _: [] }
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i]
    if (a.startsWith('--')) {
      const key = a.slice(2)
      const next = argv[i + 1]
      if (next === undefined || next.startsWith('--')) out[key] = true
      else { out[key] = next; i++ }
    } else out._.push(a)
  }
  return out
}

function listTemplates() {
  return readdirSync(TEMPLATES).filter(f => f.endsWith('.html')).map(f => basename(f, '.html'))
}

const HELP = `
muse-tv (reel) — 个人品牌短视频流水线与合成工作台

用法:
  reel studio                 # 本地可视化工作台，默认 http://127.0.0.1:4390
  reel make [选项]            # 从纯净素材 + 文案 + 一致性配音/BGM + 品牌水印合成成片
  reel remix [选项]           # 秒级拆换组合：保持画面无损直拷，灵活更换配乐（Suno/Lyria）或干声旁白
  reel voices [--engine <名>] # 查看音色库与各引擎默认锁定音色
  reel bgm [list|add|generate]# 管理配乐库（导入 Suno/本地音频，或调用 Google Lyria 4 生成）
  reel templates              # 列出 HTML 版式模板
  reel styles                 # 列出 44 套知识短视频视觉风格
  reel channels               # 自定义模型通道管理

voices 音色库:
  reel voices                           # 列出全部后端音色库及默认锁定音色
  reel voices --engine gemini           # 仅查看 Google Gemini 3.8 Flash TTS 音色库

bgm 配乐库与生成:
  reel bgm                              # 列出已入库配乐（别名 + 来源 + 时长 + 授权）
  reel bgm add --alias <别名> --file <Suno或本地音频> [--source Suno] [--mood 科技,轻快] [--license <说明>]
  reel bgm generate --prompt "<音乐描述>" [--alias <别名>] [--model lyria-4]

remix 秒级无损拆换重混（保持原材料干净，不重渲画面）:
  reel remix --stems <分轨目录> [--bgm <新配乐|别名|gemini:描述>] [--voice-file <新干声.wav>] --out <新成片.mp4>
  reel remix --video <纯净画面.mp4> [--voice-file <干声.wav>|--no-voice] [--bgm <配乐>|--no-bgm] --out <新成片.mp4>

channels 子命令:
  reel channels list
  reel channels add --id <id> --base-url <地址> --env <环境变量名> \\
      [--label <名称>] [--kind image|video] [--protocol <协议>] [--model <模型>] \\
      [--image-path <路径>] [--task-path <路径>] [--auth bearer|api-key]
  reel channels rm <id>
  reel channels check <id>

make 选项:
  --template <名>      模板名（见 reel templates），默认 sticker-promo
  --style <名>         知识短片视觉风格（如 gufeng、darkmath、starfield、paper 等 44 套）
  --source <文本>      出处与文献标注，显示在角标
  --assets <目录|文件> 素材图目录（按文件名排序）或逗号分隔的多个文件（保持原图只读不污染）
  --caps <文件>        逐句文案，一行一句；行数决定镜头数
  --title <文本>       主标题
  --subtitle <文本>    副标题
  --footer <文本>      底部引导语
  --bgm <别名|文件|gemini:描述> 背景音乐。支持本地路径（如 Suno 音频）、配乐库别名，或 "gemini:<描述>" 现场调用 Lyria 4 生成
  --bgm-gain <0~1>     BGM 音量增益，有配音时默认 0.12，无配音时默认 1.0
  --bgm-crossfade <秒> BGM 循环接缝交叉淡化秒数，默认 1.0
  --fade-out <秒>      片尾 BGM 淡出时长，默认 1.5
  --preset <预设>      default / clear-speech / ambient / raw
  --voice-gain <倍数>  人声增益，默认 1.35
  --no-duck            关闭人声侧链压低配乐
  --no-normalize       关闭 -14 LUFS 响度归一化
  --per-shot <秒>      无配音时每镜时长，默认 2.5
  --last-shot <秒>     无配音时末镜时长
  --out <文件>         输出 mp4
  --save-stems <目录>  同时归档纯净原轨包（video-clean.mp4 + voice-dry.wav + bgm-raw + manifest.json），供 reel remix 秒级换曲/换声
  --size <WxH>         画布尺寸，默认 1080x1920
  --fps <n>            输出帧率，默认 30
  --bg <色>            背景色，默认 #ffffff
  --accent1 <色>       左上强调色，默认 #FADCE4
  --accent2 <色>       右下强调色，默认 #CFEBE0
  --keep-frames        保留临时工作目录

个人品牌水印（独立浮层合成，不污染原始素材；也可在 ~/.muse-tv/config.json 配默认 watermark）:
  --watermark-name <文本>  品牌名（如 "webkubor" 或 "WK · webkubor"）
  --watermark-text <文本>  品牌域名或副标（如 "webkubor.online"）
  --watermark-logo <文件>  品牌徽标 SVG/PNG/WebP 路径
  --watermark-pos <位置>   top-right（默认）| top-left | bottom-right | bottom-left
  --watermark-opacity <0~1> 水印不透明度，默认 0.88
  --no-watermark           显式关闭本条视频的品牌水印

转场与镜内动效:
  --transition <名>          none（默认）| fade | slide-left/right/up/down | wipe-left/right | dissolve | zoom-in
  --transition-duration <秒> 转场时长，默认 0.4
  --motion <名>              gentle（默认，轻柔运镜）| none（静态画面，最快）

配音（全片锁定唯一音色；gemini 采用整稿单轨连续合成 + 静音谷无损切分确保音色 100% 一致）:
  --voice <音色>       开启配音；传音色 ID/名称，或不传值自动锁定该后端音色库默认音色（见 reel voices）
  --voice-engine <名>  gemini（Google gemini-3.8-flash-tts 单轨一致性语音）| voxcraft（默认本地 Qwen3-TTS）| edge（微软免费）| mimo（小米限时免费）| minimax | museav
  --design <描述>      voxcraft 后端音色描述
  --instruction <文本> voxcraft 后端语气指令
  --voice-margin <秒>  每镜念白后留白秒数，默认 0.45
  --min-shot <秒>      单镜最短秒数，默认 1.2

字幕分段:
  --caps-split <文件>  长句拆成多镜的字幕分段（空行分隔对应 --caps 各行）
`

async function cmdVoices(args) {
  const engine = typeof args.engine === 'string' ? args.engine.trim() : undefined
  if (engine && !SUPPORTED_VOICE_ENGINES.includes(engine)) {
    console.error(`❌ 未知配音引擎 "${engine}"。可选：${SUPPORTED_VOICE_ENGINES.join(' / ')}`)
    process.exit(1)
  }
  const vox = locateVoxcraft()
  const cfg = readLocalConfig()
  const list = listVoiceLibrary({ engine, voxcraftPersonas: vox.ok ? vox.personas : [] })
  console.log('可用音色库（未显式传 --voice 时自动锁定带 [默认锁定] 的音色，整片全程保持一致）：')
  let currentEng = ''
  for (const item of list) {
    if (item.engine !== currentEng) {
      currentEng = item.engine
      const locked = resolveLockedVoice(currentEng, undefined, { voxcraftPersonas: vox.ok ? vox.personas : [], config: cfg })
      console.log(`\n  [${currentEng}]（当前默认锁定：${locked || 'default'}）`)
    }
    const badge = item.default ? ' [默认锁定]' : ''
    console.log(`    ${item.id.padEnd(24)} ${item.name}${badge} — ${item.style}`)
  }
}

async function cmdBgm(args) {
  const sub = args._[0] || 'list'
  if (sub === 'add') {
    if (!args.alias || !args.file) {
      console.error('❌ 用法：reel bgm add --alias <别名> --file <音频路径> [--source Suno] [--mood 科技,轻快] [--license <说明>]')
      process.exit(1)
    }
    const added = await addLocalBgm({
      alias: args.alias,
      file: args.file,
      source: args.source || 'Suno',
      mood: args.mood || '',
      license: args.license || '个人原创 / Suno 授权',
    })
    console.log(`✅ 已归档纯净配乐「${added.alias}」（${added.duration || '?'}s · ${added.source}）→ ${added.file}`)
    return
  }
  if (sub === 'generate') {
    const prompt = args.prompt || args._[1]
    if (!prompt) {
      console.error('❌ 用法：reel bgm generate --prompt "<音乐描述>" [--alias <别名>] [--model lyria-4]')
      process.exit(1)
    }
    console.log(`[muse-tv] 正在调用 Google Lyria 生成纯净背景配乐…`)
    const gen = await generateGeminiBgm({
      prompt: String(prompt),
      alias: typeof args.alias === 'string' ? args.alias : undefined,
      model: typeof args.model === 'string' ? args.model : undefined,
    })
    console.log(`✅ 已生成并缓存纯净配乐「${gen.alias}」（${gen.duration || '?'}s · ${gen.source}）→ ${gen.file}`)
    return
  }

  const list = await listBgm()
  if (list === null) { console.log(NOT_CONFIGURED); return }
  if (!list.length) { console.log('配乐库里还没有配乐。可用 reel bgm add 导入 Suno/本地曲目，或 reel bgm generate 生成。'); return }
  console.log('可用配乐（--bgm <别名>）：')
  for (const b of list) {
    const tag = b.source || (b.kind === 'track' ? '原创' : '配乐')
    console.log(`  ${b.alias.padEnd(16)} ${String(b.duration || '?').padStart(4)}s  [${tag}]  ${(b.mood || []).join('/')}`)
    if (b.license) console.log(`  ${' '.repeat(16)} ${b.license}`)
  }
}

async function cmdRemix(args) {
  if (!args.out) { console.error('❌ remix 缺少 --out <输出.mp4>'); process.exit(1) }
  if (!args.stems && !args.video) {
    console.error('❌ remix 需要指定 --stems <分轨目录> 或 --video <纯净画面.mp4>')
    process.exit(1)
  }
  const presetId = args.preset ? String(args.preset) : 'default'
  if (!PRESETS[presetId]) throw new Error(`没有这个预设：${presetId}`)
  const preset = PRESETS[presetId].settings

  let bgmFile
  if (args.bgm && !args['no-bgm']) {
    const entry = await resolveBgmEntry(String(args.bgm), { allowLocalPath: true })
    bgmFile = entry?.file
  }

  const res = await remixStems({
    stemsDir: typeof args.stems === 'string' ? args.stems : undefined,
    video: typeof args.video === 'string' ? args.video : undefined,
    voiceFile: typeof args['voice-file'] === 'string' ? args['voice-file'] : undefined,
    noVoice: Boolean(args['no-voice']),
    bgmFile,
    noBgm: Boolean(args['no-bgm']),
    bgmGain: args['bgm-gain'] !== undefined ? Number(args['bgm-gain']) : preset.bgmGain,
    bgmCrossfade: args['bgm-crossfade'] !== undefined ? Number(args['bgm-crossfade']) : 1.0,
    fadeOut: args['fade-out'] !== undefined ? Number(args['fade-out']) : 1.5,
    voiceGain: args['voice-gain'] !== undefined ? Number(args['voice-gain']) : preset.voiceGain,
    duck: args['no-duck'] ? false : preset.duck,
    normalize: args['no-normalize'] ? false : preset.normalize,
    out: String(args.out),
  })
  console.log(`✅ 秒级无损重混完成 → ${res.out}`)
  console.log(`   时长 ${res.duration.toFixed(1)}s · 画面直拷(-c:v copy)${res.voice ? ` · 旁白 ${basename(res.voice)}` : ' · 无旁白'}${res.bgm ? ` · 配乐 ${basename(res.bgm)}` : ' · 无配乐'}`)
}

async function cmdMake(args) {
  const matchedStyle = args.style ? getStyle(args.style) : null
  if (args.style && !matchedStyle) {
    console.warn(`⚠️  未匹配到风格 "${args.style}"，使用默认配置`)
  }

  const template = String(args.template || matchedStyle?.template || 'sticker-promo')
  const tplFile = join(TEMPLATES, `${template}.html`)
  if (!existsSync(tplFile)) {
    console.error(`❌ 没有模板 ${template}。可用: ${listTemplates().join(', ')}`)
    process.exit(1)
  }
  if (!args.assets) { console.error('❌ 缺 --assets'); process.exit(1) }
  if (!args.out) { console.error('❌ 缺 --out'); process.exit(1) }

  let images = []
  const assetsArg = String(args.assets)
  if (existsSync(assetsArg) && statSync(assetsArg).isDirectory()) {
    images = readdirSync(assetsArg)
      .filter(f => IMG_EXT.has(extname(f).toLowerCase()))
      .sort()
      .map(f => join(assetsArg, f))
  } else {
    images = assetsArg.split(',').map(s => resolve(s.trim())).filter(Boolean)
  }
  const missing = images.filter(f => !existsSync(f))
  if (missing.length) { console.error(`❌ 素材不存在: ${missing.join(', ')}`); process.exit(1) }
  if (!images.length) { console.error('❌ 没找到素材图'); process.exit(1) }

  let caps = []
  if (args.caps) {
    if (!existsSync(String(args.caps))) { console.error(`❌ 文案文件不存在: ${args.caps}`); process.exit(1) }
    caps = readFileSync(String(args.caps), 'utf-8').split('\n').map(s => s.trim()).filter(Boolean)
  }

  let capsSplitGroups = []
  if (args['caps-split']) {
    if (!existsSync(String(args['caps-split']))) { console.error(`❌ 字幕分段文件不存在: ${args['caps-split']}`); process.exit(1) }
    capsSplitGroups = readFileSync(String(args['caps-split']), 'utf-8')
      .split(/\n\s*\n/)
      .map(g => g.split('\n').map(s => s.trim()).filter(Boolean))
    if (capsSplitGroups.length !== caps.length) {
      console.error(`❌ --caps-split 分组数(${capsSplitGroups.length})与 --caps 行数(${caps.length})不一致`)
      process.exit(1)
    }
  }

  if (images.length === 1 && caps.length > 1) {
    images = Array(caps.length).fill(images[0])
  }

  const n = caps.length ? Math.min(images.length, caps.length) : images.length
  if (caps.length && images.length !== caps.length) {
    console.log(`⚠️  素材 ${images.length} 张、文案 ${caps.length} 句，按较少的取 ${n} 镜`)
    const dropped = images.length > caps.length
      ? images.slice(n).map(f => basename(f)).join(', ')
      : caps.slice(n).join(' / ')
    console.log(`   未使用: ${dropped}`)
  }

  const shots = []
  for (let i = 0; i < n; i++) {
    if (capsSplitGroups.length) {
      for (const sub of capsSplitGroups[i]) {
        shots.push({ image: images[i], caption: sub })
      }
    } else {
      shots.push({ image: images[i], caption: caps[i] || '' })
    }
  }

  const workDir = mkdtempSync(join(tmpdir(), 'muse-tv-'))
  const perShot = Number(args['per-shot'] || 2.5)
  const lastShot = Number(args['last-shot'] || perShot)
  let durations = shots.map((_, i) => (i === shots.length - 1 ? lastShot : perShot))
  let voiceClips = null
  let lockedVoice = null
  let masterVoiceDry = null
  let engineUsed = null

  if (args.voice || args['voice-engine']) {
    if (!caps.length) { console.error('❌ --voice 需要配合 --caps（配音内容来自逐句文案）'); process.exit(1) }
    engineUsed = String(args['voice-engine'] || 'voxcraft')
    const cfg = readLocalConfig()
    const vox = engineUsed === 'voxcraft' ? locateVoxcraft() : { ok: false, personas: [] }
    lockedVoice = resolveLockedVoice(engineUsed, typeof args.voice === 'string' ? args.voice : undefined, {
      voxcraftPersonas: vox.ok ? vox.personas : [],
      config: cfg,
    })
    console.log(`[muse-tv] 配音后端 ${engineUsed} · 锁定唯一音色 ${lockedVoice || 'default'}`)
    const voiceDir = join(workDir, 'voice')
    const synthTexts = capsSplitGroups.length ? caps.slice(0, n) : shots.map(s => s.caption)
    voiceClips = await synthesizeCaptions({
      captions: synthTexts,
      outDir: voiceDir,
      engine: engineUsed,
      voice: lockedVoice || undefined,
      design: args.design ? String(args.design) : undefined,
      instruction: args.instruction ? String(args.instruction) : undefined,
      onProgress: (i, total, d, meta) => {
        if (meta?.log) { console.log(`[muse-tv] ${meta.log}`); return }
        if (meta?.home) { console.log(`[muse-tv] voxcraft: ${meta.home}  音色库: ${meta.personas.join(', ') || '（空）'}`); return }
        if (meta?.pending) { process.stdout.write(`\r[muse-tv] 配音 ${i}/${total}   `); return }
        process.stdout.write(`\r[muse-tv] 配音 ${i}/${total}（本句 ${d.toFixed(1)}s）   `)
      },
    })
    masterVoiceDry = voiceClips.masterVoiceDry || null
    lockedVoice = voiceClips.lockedVoice || lockedVoice
    console.log('')

    if (capsSplitGroups.length) {
      const flat = []
      for (let i = 0; i < voiceClips.length; i++) {
        const chars = capsSplitGroups[i].map(c => [...c].length)
        const segDir = join(workDir, 'voice', `seg_${i}`)
        const segs = await splitVoiceByChars(voiceClips[i].file, chars, segDir)
        flat.push(...segs)
      }
      voiceClips = flat
    }

    durations = durationsFromVoice(
      voiceClips.map(v => v.duration),
      Number(args['voice-margin'] || 0.45),
      Number(args['min-shot'] || 1.2),
    )
  }

  const [w, h] = String(args.size || '1080x1920').split('x').map(Number)
  const vars = {
    title: args.title || '',
    subtitle: args.subtitle || '',
    footer: args.footer || '',
    source: args.source || '',
    bg: args.bg || matchedStyle?.bg || '#ffffff',
    accent1: args.accent1 || matchedStyle?.accent1 || '#FADCE4',
    accent2: args.accent2 || matchedStyle?.accent2 || '#CFEBE0',
  }

  const watermark = resolveWatermark({
    noWatermark: Boolean(args['no-watermark']),
    name: typeof args['watermark-name'] === 'string' ? args['watermark-name'] : undefined,
    text: typeof args['watermark-text'] === 'string' ? args['watermark-text'] : undefined,
    logo: typeof args['watermark-logo'] === 'string' ? args['watermark-logo'] : undefined,
    pos: typeof args['watermark-pos'] === 'string' ? args['watermark-pos'] : undefined,
    opacity: args['watermark-opacity'] !== undefined ? Number(args['watermark-opacity']) : undefined,
  })

  const totalDur = durations.reduce((a, b) => a + b, 0)
  const shotDesc = voiceClips
    ? `念白驱动 ${Math.min(...durations).toFixed(1)}~${Math.max(...durations).toFixed(1)}s`
    : `每镜 ${perShot}s(末镜 ${lastShot}s)`
  const transition = String(args.transition || 'none')
  const xdur = Number(args['transition-duration'] || 0.4)
  const motion = String(args.motion || 'gentle')
  const shotDescFull = transition !== 'none' ? `${shotDesc} · 转场 ${transition} ${xdur}s` : shotDesc
  console.log(`[muse-tv] 模板 ${template} · ${shots.length} 镜 · ${shotDescFull}${watermark ? ` · 水印 ${watermark.name || watermark.text || 'logo'}` : ''} · 合计 ${totalDur.toFixed(1)}s`)

  const frameDir = join(workDir, 'frames')
  try {
    process.stdout.write('[muse-tv] 渲染帧… ')
    const frames = await renderFrames({
      template: tplFile,
      shots,
      vars,
      outDir: frameDir,
      width: w,
      height: h,
      motion,
      durations,
      fps: Number(args.fps || 30),
      watermark,
    })
    console.log(motion === 'none' ? `${frames.length} 帧` : `${frames.length} 段动画`)

    const bgmEntry = args.bgm ? await resolveBgmEntry(String(args.bgm), { allowLocalPath: true }) : undefined
    const bgmFile = bgmEntry?.file
    if (bgmFile) {
      try {
        const bgmDur = await probeDuration(bgmFile)
        if (bgmDur < totalDur * 0.7) {
          const loops = Math.ceil(totalDur / bgmDur)
          console.log(`⚠️  配乐 ${bgmDur.toFixed(1)}s · 片子 ${totalDur.toFixed(1)}s · 需循环 ${loops} 次，已启用 --bgm-crossfade 平滑接缝`)
        }
      } catch { /* 探测失败不阻塞 */ }
    }

    process.stdout.write('[muse-tv] 合成中… ')
    const presetId = args.preset ? String(args.preset) : 'default'
    if (!PRESETS[presetId]) {
      throw new Error(`没有这个预设：${presetId}。可选：${Object.keys(PRESETS).join(' / ')}`)
    }
    const preset = PRESETS[presetId].settings
    const { out, duration } = await compose({
      frames,
      durations,
      bgm: bgmFile,
      voiceClips: voiceClips || undefined,
      bgmGain: args['bgm-gain'] !== undefined ? Number(args['bgm-gain']) : preset.bgmGain,
      bgmCrossfade: args['bgm-crossfade'] !== undefined ? Number(args['bgm-crossfade']) : 1.0,
      transition,
      transitionDuration: xdur,
      fadeOut: args['fade-out'] !== undefined ? Number(args['fade-out']) : undefined,
      voiceGain: args['voice-gain'] !== undefined ? Number(args['voice-gain']) : preset.voiceGain,
      duck: args['no-duck'] ? false : preset.duck,
      normalize: args['no-normalize'] ? false : preset.normalize,
      out: resolve(String(args.out)),
      fps: Number(args.fps || 30),
    })

    if (typeof args['save-stems'] === 'string') {
      const saved = await saveCleanStems({
        stemsDir: args['save-stems'],
        composedMp4: out,
        voiceClips: voiceClips || undefined,
        masterVoiceDry,
        durations,
        captions: shots.map(s => s.caption),
        bgmFile,
        voiceMeta: engineUsed ? { engine: engineUsed, voice: lockedVoice } : null,
        bgmMeta: bgmEntry ? { alias: bgmEntry.alias, source: bgmEntry.source, license: bgmEntry.license } : null,
        watermark,
      })
      console.log(`\n📦 纯净分轨原材料已归档 → ${saved.dir}（可用 reel remix 秒级换曲/换旁白）`)
    }

    const real = await probeDuration(out)
    const { stdout: dim } = await run('ffprobe', ['-v', 'error', '-select_streams', 'v:0',
      '-show_entries', 'stream=width,height', '-of', 'csv=p=0', out])
    const [outW, outH] = dim.trim().split(',').map(Number)
    console.log('完成')
    console.log(`\n✅ ${out}`)
    console.log(`   ${outW}×${outH} · 期望 ${duration.toFixed(1)}s · 实际 ${real.toFixed(1)}s${voiceClips ? ` · 含配音(${lockedVoice})` : ''}${bgmFile ? ' · 含 BGM' : ''}${watermark ? ' · 含品牌水印' : ''}${!voiceClips && !bgmFile ? ' · 无音轨' : ''}`)
    if (args['keep-frames']) console.log(`   中间产物保留在 ${workDir}`)
  } finally {
    if (!args['keep-frames']) rmSync(workDir, { recursive: true, force: true })
  }
}

async function cmdChannels(args) {
  const {
    loadCustomChannels, customChannelIssues, upsertChannel, removeChannel, probeChannel, IMAGE_PROTOCOLS, VIDEO_PROTOCOLS,
  } = await import('../src/studio/channels.mjs')
  const action = args._[0] || 'list'

  if (action === 'list') {
    const { file, problems } = customChannelIssues()
    const channels = loadCustomChannels()
    console.log(`通道配置文件：${file}`)
    if (!channels.length) {
      console.log('还没有自定义通道。用 reel channels add 新增一条。')
    }
    for (const c of channels) {
      const keyState = c.key
        ? (c.keySource === 'env' ? `密钥来自环境变量 ${c.env}` : '密钥已存在设置页')
        : `还没填密钥（环境变量 ${c.env} 或设置页）`
      console.log(`  ${c.id.padEnd(14)} ${c.kind.padEnd(5)} ${c.protocol.padEnd(13)} ${c.label} · ${keyState}`)
    }
    if (problems.length) {
      console.log('\n⚠️  配置问题：')
      for (const p of problems) console.log(`  - ${p}`)
    }
    return
  }

  if (action === 'add') {
    const id = String(args.id || '').trim()
    const kind = String(args.kind || 'image').trim()
    const protocol = String(args.protocol || (kind === 'video' ? 'ark-task' : 'openai')).trim()
    if (!id) { console.error('❌ 缺 --id'); process.exit(1) }
    if (!args['base-url']) { console.error('❌ 缺 --base-url'); process.exit(1) }
    if (!args.env) { console.error('❌ 缺 --env（环境变量名，密钥本身不要写进文件）'); process.exit(1) }
    if (kind === 'image' && !IMAGE_PROTOCOLS.includes(protocol)) { console.error(`❌ 生图协议只支持 ${IMAGE_PROTOCOLS.join(' / ')}`); process.exit(1) }
    if (kind === 'video' && !VIDEO_PROTOCOLS.includes(protocol)) { console.error(`❌ 视频协议只支持 ${VIDEO_PROTOCOLS.join(' / ')}`); process.exit(1) }
    const { file } = upsertChannel({
      id, label: String(args.label || id), kind, protocol,
      baseUrl: String(args['base-url']), model: String(args.model || ''), env: String(args.env),
      ...(args['image-path'] ? { imagePath: String(args['image-path']) } : {}),
      ...(args['task-path'] ? { taskPath: String(args['task-path']) } : {}),
      ...(args.auth ? { auth: String(args.auth) } : {}),
    })
    console.log(`✅ 已写入 ${file}`)
    if (!process.env[String(args.env)]) console.log(`⚠️  环境变量 ${args.env} 当前没注入，调用会被拒绝`)
    console.log('   接着跑：reel channels check ' + id)
    return
  }

  if (action === 'rm' || action === 'remove' || action === 'delete') {
    const id = args._[1] || String(args.id || '')
    if (!id) { console.error('❌ 缺通道 id'); process.exit(1) }
    const { file } = removeChannel(id)
    console.log(`✅ 已从 ${file} 删掉 ${id}`)
    return
  }

  if (action === 'check') {
    const id = args._[1] || String(args.id || '')
    const channels = loadCustomChannels()
    const target = id ? channels.find(c => c.id === id) : channels[0]
    if (!target) { console.error(`❌ 没有可检查的通道${id ? `（${id}）` : ''}`); process.exit(1) }
    console.log(`检查通道「${target.label}」（${target.protocol} · ${target.baseUrl}）…`)
    const result = await probeChannel(target)
    for (const c of result.checks) {
      const mark = c.ok === true ? '✅' : c.ok === false ? '❌' : '⚠️'
      console.log(`  ${mark} ${c.name}：${c.detail}`)
    }
    const failed = result.checks.some(c => c.ok === false)
    const unknown = result.checks.some(c => c.ok === null)
    if (failed) {
      console.log('\n❌ 这条通道还用不了，先按上面几行改')
      process.exit(1)
    }
    if (unknown) {
      console.log('\n⚠️  地址与密钥都通，但还有没验过的项 —— 真跑一次任务才算数')
      return
    }
    console.log('\n✅ 这条通道可以用')
    return
  }

  console.error(`未知子命令 ${action}。可用：list / add / rm / check`)
  process.exit(1)
}

async function main() {
  const argv = process.argv.slice(2)
  const cmd = argv[0]
  const args = parseArgs(argv.slice(1))

  if (!cmd || cmd === 'help' || args.help || args.h) { console.log(HELP); return }
  if (cmd === 'studio') {
    const { startStudio } = await import('../src/studio/server.mjs')
    const port = Number(args.port || process.env.REEL_STUDIO_PORT || 4390)
    if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new Error('工作台端口须为 1024–65535')
    startStudio({ port })
    return
  }
  if (cmd === 'templates') {
    console.log('可用模板:')
    for (const t of listTemplates()) console.log(`  ${t}`)
    return
  }
  if (cmd === 'styles') {
    console.log('知识短视频 44 套视觉风格库（可配合 --style <名> 一键应用配色与模板）:')
    for (const s of KNOWLEDGE_STYLES) {
      console.log(`  ${s.key.padEnd(16)} 底色: ${s.bg}  强调: ${s.accent1} / ${s.accent2}  (推荐模板: ${s.template})`)
    }
    return
  }
  if (cmd === 'voices') return cmdVoices(args)
  if (cmd === 'bgm') return cmdBgm(args)
  if (cmd === 'remix') return cmdRemix(args)
  if (cmd === 'channels') return cmdChannels(args)
  if (cmd === 'make') {
    if (!findChrome()) { console.error('❌ 找不到本机 Chrome，设 CHROME_PATH'); process.exit(1) }
    return cmdMake(args)
  }
  console.error(`未知命令 ${cmd}`); console.log(HELP); process.exit(1)
}

main().catch(e => { console.error(`❌ ${e.message}`); process.exit(1) })
