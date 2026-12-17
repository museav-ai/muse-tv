/**
 * muse-tv 内部引擎聚合导出（仅供本仓 CLI 与本地工作台测试引用；本仓是独立 CLI / 桌面应用，不作为 npm 库发布）。
 */

export { renderFrames, findChrome } from './render.mjs'
export { compose, probeDuration } from './compose.mjs'
export {
  synthesizeCaptions,
  durationsFromVoice,
  splitVoiceByChars,
  detectSilenceValleys,
  selectOptimalCutPoints,
} from './voice.mjs'
export {
  VOICE_CATALOG,
  SUPPORTED_VOICE_ENGINES,
  listVoiceLibrary,
  resolveLockedVoice,
  normalizeSpokenLine,
} from './voice-library.mjs'
export {
  resolveBgm,
  resolveBgmEntry,
  listBgm,
  addLocalBgm,
  generateGeminiBgm,
  NOT_CONFIGURED,
} from './bgm-library.mjs'
export { resolveWatermark, injectWatermarkHtml, WATERMARK_POSITIONS } from './watermark.mjs'
export { saveCleanStems, remixStems, extractCleanVideo, buildTimelineDryVoice } from './stems.mjs'
export { locateVoxcraft, voxcraftHint } from './voxcraft-locate.mjs'
export { KNOWLEDGE_STYLES, getStyle } from './knowledge-styles.mjs'
