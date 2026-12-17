import test from 'node:test'
import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'

import { readLocalConfig } from '../src/paths.mjs'
import {
  listVoiceLibrary,
  resolveLockedVoice,
  normalizeSpokenLine,
} from '../src/voice-library.mjs'
import { selectOptimalCutPoints } from '../src/voice.mjs'
import { resolveWatermark, injectWatermarkHtml } from '../src/watermark.mjs'
import { saveCleanStems, remixStems } from '../src/stems.mjs'
import { addLocalBgm, listBgm, resolveBgmEntry } from '../src/bgm-library.mjs'

const run = promisify(execFile)
const sha256 = file => createHash('sha256').update(readFileSync(file)).digest('hex')

test('音色库：无论显式选择或留空，均锁定唯一确定音色并规整中英混排朗读稿', () => {
  const geminiVoices = listVoiceLibrary({ engine: 'gemini' })
  assert.ok(geminiVoices.length >= 6)
  assert.equal(resolveLockedVoice('gemini', undefined), 'Puck')
  assert.equal(resolveLockedVoice('gemini', ''), 'Puck')
  assert.equal(resolveLockedVoice('gemini', 'kore'), 'Kore')
  assert.equal(resolveLockedVoice('gemini', '深沉磁性男声'), 'Charon')
  assert.equal(resolveLockedVoice('edge', undefined), 'zh-CN-XiaoxiaoNeural')
  assert.equal(resolveLockedVoice('minimax', undefined), 'male-qn-qingse')

  const rawCaption = '给 DeepSeek Harness 写了一套 OKLCH 皮肤 dsh-bloom-theme，前 420ms 蓄力'
  const spoken = normalizeSpokenLine(rawCaption)
  assert.match(spoken, /Deep Seek/)
  assert.match(spoken, /O K L C H/)
  assert.match(spoken, /D S H bloom theme/)
  assert.match(spoken, /420 毫秒/)
  // 原字幕字符串保持原样不被修改
  assert.ok(rawCaption.includes('dsh-bloom-theme'))
})

test('单轨连续语音切点：动态规划从自然静音谷选出不切字的最优句间边界', () => {
  const valleys = [
    { start: 1.9, end: 2.1, mid: 2.0, dur: 0.2 },
    { start: 4.6, end: 5.3, mid: 4.95, dur: 0.7 },
    { start: 7.4, end: 7.6, mid: 7.5, dur: 0.2 },
    { start: 9.8, end: 10.6, mid: 10.2, dur: 0.8 },
  ]
  const cuts = selectOptimalCutPoints(valleys, 15.0, [10, 10, 10])
  assert.deepEqual(cuts, [4.95, 10.2])
})

test('品牌水印与配置目录迁移：支持 ~/.muse-tv 覆盖并平滑兼容旧 ~/.reel-kit', () => {
  const fakeHome = mkdtempSync(join(tmpdir(), 'muse-tv-home-'))
  try {
    mkdirSync(join(fakeHome, '.reel-kit'), { recursive: true })
    mkdirSync(join(fakeHome, '.muse-tv'), { recursive: true })
    writeFileSync(join(fakeHome, '.reel-kit', 'config.json'), JSON.stringify({
      minimaxApiKey: 'legacy-key',
      watermark: { name: 'legacy', text: 'old.site' },
    }))
    writeFileSync(join(fakeHome, '.muse-tv', 'config.json'), JSON.stringify({
      watermark: { name: 'WK · webkubor', text: 'webkubor.online', pos: 'top-right' },
    }))

    const merged = readLocalConfig(fakeHome)
    assert.equal(merged.minimaxApiKey, 'legacy-key')
    assert.equal(merged.watermark.text, 'webkubor.online')

    const wm = resolveWatermark({}, fakeHome)
    assert.equal(wm.name, 'WK · webkubor')
    assert.equal(wm.text, 'webkubor.online')
    assert.equal(resolveWatermark({ noWatermark: true }, fakeHome), null)

    const html = injectWatermarkHtml('<html><body><img src="x" data-reel-shot="1" /></body></html>', wm)
    assert.match(html, /data-muse-watermark="1"/)
    assert.match(html, /webkubor\.online/)
  } finally {
    rmSync(fakeHome, { recursive: true, force: true })
  }
})

test('纯净分轨归档与秒级拆换重混：保持原材料字节级干净，灵活替换配乐与旁白', async () => {
  const tmp = mkdtempSync(join(tmpdir(), 'muse-tv-stems-'))
  const prevHome = process.env.MUSE_TV_HOME
  process.env.MUSE_TV_HOME = join(tmp, 'home')
  try {
    const srcMp4 = join(tmp, 'composed.mp4')
    const voiceA = join(tmp, 'voice-a.wav')
    const voiceB = join(tmp, 'voice-b.wav')
    const bgmLyria = join(tmp, 'bgm-lyria.wav')
    const bgmSuno = join(tmp, 'bgm-suno.wav')

    await run('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'lavfi', '-i', 'color=c=navy:s=360x480:d=2.4:r=30', '-f', 'lavfi', '-i', 'sine=frequency=440:duration=2.4', '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-c:a', 'aac', srcMp4])
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=520:duration=1.8', voiceA])
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=660:duration=1.9', voiceB])
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=220:duration=4.0', bgmLyria])
    await run('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'lavfi', '-i', 'sine=frequency=330:duration=4.0', bgmSuno])

    const bgmLyriaHash = sha256(bgmLyria)
    const bgmSunoHash = sha256(bgmSuno)

    // 入库一首 Suno 配乐并按别名解析
    const added = await addLocalBgm({ alias: 'Suno科技感', file: bgmSuno, source: 'Suno', mood: '科技,律动' })
    assert.equal(added.alias, 'Suno科技感')
    const lib = await listBgm()
    assert.ok(lib.some(x => x.alias === 'Suno科技感' && x.source === 'Suno'))
    const resolvedSuno = await resolveBgmEntry('Suno科技感')
    assert.ok(resolvedSuno.file)

    // 归档纯净原轨
    const stemsDir = join(tmp, 'stems')
    const saved = await saveCleanStems({
      stemsDir,
      composedMp4: srcMp4,
      voiceClips: [{ file: voiceA, duration: 1.8 }],
      durations: [2.4],
      captions: ['测试分轨干净性'],
      bgmFile: bgmLyria,
      voiceMeta: { engine: 'gemini', voice: 'Puck' },
      bgmMeta: { alias: 'lyria', source: 'lyria-4' },
    })

    // 1. 验证 video-clean.mp4 完全不含任何烘焙音频流
    const { stdout: audioStreams } = await run('ffprobe', [
      '-v', 'error', '-select_streams', 'a', '-show_entries', 'stream=codec_type', '-of', 'csv=p=0', saved.videoClean,
    ])
    assert.equal(audioStreams.trim(), '')

    // 2. 验证归档的 bgm-raw 与原始配乐字节级一致（零破坏、零重编码污染）
    assert.equal(sha256(saved.bgmRawPath), bgmLyriaHash)
    const videoCleanHashBefore = sha256(saved.videoClean)
    const voiceDryHashBefore = sha256(saved.voiceDryPath)

    // 3. 秒级拆换组合：换上 Suno 配乐 + 新旁白干声
    const remixedOut = join(tmp, 'remixed-suno.mp4')
    const remixed = await remixStems({
      stemsDir,
      voiceFile: voiceB,
      bgmFile: resolvedSuno.file,
      out: remixedOut,
    })
    assert.ok(remixed.duration > 2.2 && remixed.duration < 2.6)

    // 4. 验证新成片同时包含画面流与混音后的 AAC 音轨，且所有原材料哈希分毫不改
    const { stdout: streamsOut } = await run('ffprobe', [
      '-v', 'error', '-show_entries', 'stream=codec_type', '-of', 'csv=p=0', remixedOut,
    ])
    assert.match(streamsOut, /video/)
    assert.match(streamsOut, /audio/)
    assert.equal(sha256(saved.videoClean), videoCleanHashBefore)
    assert.equal(sha256(saved.voiceDryPath), voiceDryHashBefore)
    assert.equal(sha256(bgmSuno), bgmSunoHash)
  } finally {
    if (prevHome === undefined) delete process.env.MUSE_TV_HOME
    else process.env.MUSE_TV_HOME = prevHome
    rmSync(tmp, { recursive: true, force: true })
  }
})
