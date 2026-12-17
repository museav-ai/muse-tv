/**
 * 音色库与音色一致性锁定层。
 *
 * 解决两个核心问题：
 * 1) 有明确的音色库可查可选（`reel voices`），每个后端都有固定默认音色；
 * 2) 无论用户是否显式传 `--voice`，任务启动时必须一次性锁定唯一确定的 `voiceId` 与语种，
 *    绝不允许留空让生成式语音模型逐句随机采样不同声线。
 */

export const VOICE_CATALOG = {
  gemini: [
    { id: 'Puck', name: '沉稳技术男声', gender: 'male', style: '吐字清晰、中英技术词过渡自然', default: true },
    { id: 'Charon', name: '深沉磁性男声', gender: 'male', style: '低频饱满，适合架构复盘与深度科普' },
    { id: 'Kore', name: '清亮知性女声', gender: 'female', style: '明亮干练，适合产品发布与功能演示' },
    { id: 'Aoede', name: '温和叙事女声', gender: 'female', style: '亲切平缓，适合品牌故事与慢节奏讲解' },
    { id: 'Zephyr', name: '轻快青年音', gender: 'neutral', style: '节奏明快，适合短视频速览与开箱' },
    { id: 'Fenrir', name: '浑厚纪录片男声', gender: 'male', style: '厚重庄重，适合硬核工程与专题片' },
  ],
  edge: [
    { id: 'zh-CN-XiaoxiaoNeural', name: '晓晓 · 自然女声', gender: 'female', style: '通用口播与图文解说', default: true },
    { id: 'zh-CN-YunxiNeural', name: '云希 · 阳光男声', gender: 'male', style: '技术分享与日常科普' },
    { id: 'zh-CN-YunjianNeural', name: '云健 · 沉稳男声', gender: 'male', style: '深度评测与新闻感旁白' },
    { id: 'zh-CN-XiaoyiNeural', name: '晓伊 · 清脆女声', gender: 'female', style: '轻快种草与产品亮点' },
  ],
  mimo: [
    { id: 'mimo_default', name: 'MiMo 默认中文音色', gender: 'neutral', style: '小米 Token Plan 在线合成', default: true },
  ],
  minimax: [
    { id: 'male-qn-qingse', name: '青涩青年男声', gender: 'male', style: '自然口播与技术博客', default: true },
    { id: 'presenter_male', name: '新闻主播男声', gender: 'male', style: '正式发布与产品解读' },
    { id: 'female-shaonv', name: '清亮少女音', gender: 'female', style: '轻松分享与日常短片' },
    { id: 'audiobook_male_2', name: '深沉有声书男声', gender: 'male', style: '长文叙事与故事讲解' },
  ],
}

export const SUPPORTED_VOICE_ENGINES = ['voxcraft', 'gemini', 'edge', 'mimo', 'minimax', 'museav']

/**
 * 列出指定后端（或全部后端）的可用音色库。
 */
export function listVoiceLibrary({ engine, voxcraftPersonas = [] } = {}) {
  const engines = engine ? [engine] : SUPPORTED_VOICE_ENGINES
  const out = []
  for (const eng of engines) {
    if (eng === 'voxcraft') {
      if (voxcraftPersonas.length) {
        voxcraftPersonas.forEach((p, idx) => {
          out.push({ engine: 'voxcraft', id: p, name: `本地克隆音色 · ${p}`, gender: 'custom', style: '本地 Qwen3-TTS 零成本固定声纹', default: idx === 0 })
        })
      } else {
        out.push({ engine: 'voxcraft', id: 'default', name: '本地默认音色', gender: 'custom', style: '本地 Qwen3-TTS 零成本固定声纹', default: true })
      }
      continue
    }
    if (eng === 'museav') {
      for (const item of VOICE_CATALOG.minimax) {
        out.push({ engine: 'museav', ...item })
      }
      continue
    }
    for (const item of VOICE_CATALOG[eng] || []) {
      out.push({ engine: eng, ...item })
    }
  }
  return out
}

/**
 * 在整次合成启动前一次性锁定音色 ID。
 *
 * - 用户未传 `--voice`（或只传了布尔开关 `--voice`）时，自动锁定该后端的默认音色；
 * - 用户传了音色中文名或大小写不一致的 ID（如 `puck` / `沉稳技术男声`）时，归一到标准 ID；
 * - 用户传了后端自定义的音色 ID（不在内置精选表里）时，原样锁定该字符串，整片全程复用。
 */
export function resolveLockedVoice(engine, requestedVoice, { voxcraftPersonas = [], config = {} } = {}) {
  const raw = typeof requestedVoice === 'string' ? requestedVoice.trim() : ''
  const catalog = engine === 'museav' ? VOICE_CATALOG.minimax : (VOICE_CATALOG[engine] || [])

  if (engine === 'voxcraft') {
    if (raw) return raw
    if (config.defaultVoxcraftVoice) return String(config.defaultVoxcraftVoice).trim()
    return voxcraftPersonas[0] || ''
  }

  if (raw) {
    const exactOrCase = catalog.find(v => v.id.toLowerCase() === raw.toLowerCase())
    if (exactOrCase) return exactOrCase.id
    const byName = catalog.find(v => v.name === raw || v.name.includes(raw))
    if (byName) return byName.id
    return raw
  }

  const configDefaultKey = {
    gemini: 'geminiVoice',
    edge: 'edgeVoice',
    mimo: 'mimoVoice',
    minimax: 'minimaxVoice',
    museav: 'museavVoice',
  }[engine]
  if (configDefaultKey && config[configDefaultKey]) {
    return String(config[configDefaultKey]).trim()
  }

  const def = catalog.find(v => v.default) || catalog[0]
  return def ? def.id : 'default'
}

/**
 * 仅对「送去发声的朗读稿」做技术词发音规整，不动画面字幕原文。
 *
 * 典型踩坑：`DeepSeek` 紧贴驼峰在中文 TTS 里容易被吞读成 `DeepFocus`，
 * `dsh-bloom-theme` 连字符仓库名会被硬拼成错词，`OKLCH` 会被当成单词乱拼。
 */
export function normalizeSpokenLine(text) {
  let s = String(text || '').trim()
  if (!s) return ''
  // 全大写色彩/图形学缩写（3-5 字母，不在常见单词表里）按字母拆读
  const SPELL_ACRONYMS = new Set(['OKLCH', 'DSH', 'GLSL', 'WAAPI', 'CSS', 'DOM', 'RGB', 'HSL', 'FPS', 'SSR', 'CLI', 'SDK'])
  // 连字符英文包名（如 dsh-bloom-theme）拆成自然词组，首段缩写按字母读
  s = s.replace(/\b([a-zA-Z0-9]+(?:-[a-zA-Z0-9]+)+)\b/g, (match) => {
    return match.split('-').map((part) => {
      const upper = part.toUpperCase()
      if (SPELL_ACRONYMS.has(upper)) return upper.split('').join(' ')
      return part
    }).join(' ')
  })
  // 紧贴驼峰词（如 DeepSeek -> Deep Seek，ViewTransition -> View Transition），保留 WebGL / GitHub / YouTube / macOS / iOS 常见专有名词
  s = s.replace(/\b([A-Z][a-z]+)([A-Z][a-zA-Z0-9]*)\b/g, (match, a, b) => {
    if (/^(WebGL|GitHub|GitLab|YouTube|JavaScript|TypeScript|OpenAI|MiniMax|Playwright)$/i.test(match)) return match
    return `${a} ${b}`
  })
  s = s.replace(/\b(OKLCH|DSH|GLSL|WAAPI|SDK|CLI)\b/g, (m) => m.split('').join(' '))
  // 420ms -> 420 毫秒（让中文旁白更自然，不破坏画面上的 420ms）
  s = s.replace(/(\d+(?:\.\d+)?)\s*ms\b/g, '$1 毫秒')
  return s
}
