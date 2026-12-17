/**
 * 个人品牌水印层（非破坏性叠加，绝不污染原始图片/视频素材）。
 *
 * 支持两种来源：
 *   1) CLI / 单次任务显式参数（`--watermark-text` / `--watermark-name` / `--watermark-logo` / `--watermark-pos` / `--no-watermark`）
 *   2) `~/.muse-tv/config.json`（兼容 `~/.reel-kit/config.json`）中的全局 `watermark` 默认配置：
 *      {
 *        "watermark": {
 *          "name": "webkubor",
 *          "text": "webkubor.online",
 *          "logo": "~/brand/mark-dark.png",
 *          "pos": "top-right",
 *          "opacity": 0.88
 *        }
 *      }
 */

import { existsSync, readFileSync } from 'node:fs'
import { homedir } from 'node:os'
import { extname, join } from 'node:path'
import { readLocalConfig } from './paths.mjs'

export const WATERMARK_POSITIONS = ['top-right', 'top-left', 'bottom-right', 'bottom-left']

function expandHome(p) {
  if (!p) return ''
  const s = String(p).trim()
  return s.startsWith('~/') ? join(homedir(), s.slice(2)) : s
}

function escapeHtml(s) {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

function logoToDataUri(file) {
  const resolved = expandHome(file)
  if (!resolved || !existsSync(resolved)) return ''
  const ext = extname(resolved).toLowerCase()
  const mime = {
    '.png': 'image/png',
    '.jpg': 'image/jpeg',
    '.jpeg': 'image/jpeg',
    '.webp': 'image/webp',
    '.svg': 'image/svg+xml',
  }[ext]
  if (!mime) return ''
  return `data:${mime};base64,${readFileSync(resolved).toString('base64')}`
}

/**
 * 解析当前任务生效的品牌水印配置。无水印或显式关闭时返回 null。
 */
export function resolveWatermark(opts = {}, baseHome = homedir()) {
  if (opts.noWatermark || opts.enabled === false) return null
  const cfg = readLocalConfig(baseHome)?.watermark || {}
  if (cfg.enabled === false && !opts.text && !opts.name && !opts.logo) return null

  const name = String(opts.name ?? cfg.name ?? '').trim()
  const text = String(opts.text ?? cfg.text ?? '').trim()
  const logo = expandHome(opts.logo ?? cfg.logo ?? '')
  if (!name && !text && !logo) return null

  const posRaw = String(opts.pos ?? cfg.pos ?? 'top-right').trim()
  const pos = WATERMARK_POSITIONS.includes(posRaw) ? posRaw : 'top-right'
  const opNum = Number(opts.opacity ?? cfg.opacity ?? 0.88)
  const opacity = Number.isFinite(opNum) ? Math.min(1, Math.max(0.15, opNum)) : 0.88

  return {
    name,
    text,
    logo: logo && existsSync(logo) ? logo : '',
    pos,
    opacity,
  }
}

/**
 * 在浏览器渲染帧 HTML 的 `</body>` 前注入独立固定品牌水印浮层。
 * 带 `data-muse-watermark="1"`，不参与 `data-reel-shot` 镜内推拉运镜，也绝不修改原素材文件。
 */
export function injectWatermarkHtml(html, watermark) {
  if (!watermark) return html
  const posCss = {
    'top-right': 'top: 44px; right: 48px;',
    'top-left': 'top: 44px; left: 48px;',
    'bottom-right': 'bottom: 44px; right: 48px;',
    'bottom-left': 'bottom: 44px; left: 48px;',
  }[watermark.pos] || 'top: 44px; right: 48px;'

  const logoUri = watermark.logo ? logoToDataUri(watermark.logo) : ''
  const logoImg = logoUri
    ? `<img src="${logoUri}" alt="" style="width:34px;height:34px;border-radius:8px;object-fit:contain;display:block;flex-shrink:0" />`
    : ''

  const textBlock = (watermark.name || watermark.text)
    ? `<div style="display:flex;flex-direction:column;line-height:1.12">` +
      (watermark.name ? `<span style="color:#f4f7ff;font-size:19px;font-weight:700;letter-spacing:0.02em">${escapeHtml(watermark.name)}</span>` : '') +
      (watermark.text ? `<span style="color:#9bb6e8;font-size:14px;font-weight:600;font-family:ui-monospace,SFMono-Regular,Menlo,monospace">${escapeHtml(watermark.text)}</span>` : '') +
      `</div>`
    : ''

  const snippet =
    `<div data-muse-watermark="1" style="position:fixed;${posCss}z-index:9999;pointer-events:none;opacity:${watermark.opacity};` +
    `display:inline-flex;align-items:center;gap:11px;padding:8px 18px 8px ${logoImg ? '12px' : '18px'};border-radius:999px;` +
    `background:rgba(14,20,34,0.78);border:1px solid rgba(255,255,255,0.2);box-shadow:0 8px 24px rgba(0,0,0,0.28);` +
    `font-family:-apple-system,BlinkMacSystemFont,'PingFang SC','Microsoft YaHei',sans-serif">` +
    `${logoImg}${textBlock}</div>`

  if (/<\/body>/i.test(html)) {
    return html.replace(/<\/body>/i, `${snippet}</body>`)
  }
  return `${html}${snippet}`
}
