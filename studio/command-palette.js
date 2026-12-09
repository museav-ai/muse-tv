// 全局命令面板 (⌘K / Ctrl+K / ?)，快速切模式、切项目、打开声音库或检查本地模型。

export function initCommandPalette({ getActions }) {
  const dialog = document.createElement('dialog')
  dialog.id = 'studio-palette'
  dialog.className = 'studio-palette'
  dialog.setAttribute('aria-label', '命令面板')

  const head = document.createElement('div')
  head.className = 'studio-palette-head'
  const input = document.createElement('input')
  input.type = 'search'
  input.autocomplete = 'off'
  input.spellcheck = false
  input.placeholder = '输入命令、创作模式或项目名… (⌘K)'
  const esc = document.createElement('kbd')
  esc.textContent = 'ESC'
  head.append(input, esc)

  const list = document.createElement('ul')
  list.className = 'studio-palette-list'
  list.setAttribute('role', 'listbox')
  dialog.append(head, list)
  document.body.append(dialog)

  let filtered = []
  let active = 0

  function render() {
    list.textContent = ''
    if (!filtered.length) {
      const empty = document.createElement('li')
      empty.className = 'studio-palette-empty'
      empty.textContent = '没有匹配的命令'
      list.append(empty)
      return
    }
    if (active >= filtered.length) active = 0
    if (active < 0) active = filtered.length - 1
    filtered.forEach((item, idx) => {
      const li = document.createElement('li')
      const btn = document.createElement('button')
      btn.type = 'button'
      btn.className = 'studio-palette-item'
      btn.setAttribute('role', 'option')
      btn.setAttribute('aria-selected', String(idx === active))
      const left = document.createElement('span')
      left.textContent = item.label
      const right = document.createElement('span')
      right.className = 'studio-palette-meta'
      if (item.group) {
        const g = document.createElement('span')
        g.className = 'studio-palette-group'
        g.textContent = item.group
        right.append(g)
      }
      if (item.shortcut) {
        const k = document.createElement('kbd')
        k.textContent = item.shortcut
        right.append(k)
      }
      btn.append(left, right)
      btn.addEventListener('click', () => runItem(item))
      li.append(btn)
      list.append(li)
    })
  }

  function filter(q) {
    const query = String(q || '').trim().toLowerCase()
    const all = getActions()
    filtered = query ? all.filter(item => `${item.label} ${item.group || ''} ${item.keywords || ''}`.toLowerCase().includes(query)) : all
    active = 0
    render()
  }

  function runItem(item) {
    dialog.close()
    item.run()
  }

  function open() {
    if (dialog.open) { dialog.close(); return }
    input.value = ''
    filter('')
    dialog.showModal()
    input.focus()
  }

  input.addEventListener('input', () => filter(input.value))
  input.addEventListener('keydown', e => {
    if (e.key === 'ArrowDown') { e.preventDefault(); active = (active + 1) % Math.max(1, filtered.length); render() }
    else if (e.key === 'ArrowUp') { e.preventDefault(); active = (active - 1 + Math.max(1, filtered.length)) % Math.max(1, filtered.length); render() }
    else if (e.key === 'Enter' && filtered[active]) { e.preventDefault(); runItem(filtered[active]) }
  })
  dialog.addEventListener('click', e => { if (e.target === dialog) dialog.close() })

  document.addEventListener('keydown', e => {
    if (e.isComposing || e.keyCode === 229) return
    if (e.metaKey !== e.ctrlKey && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 'k') {
      e.preventDefault(); open(); return
    }
    if (!e.metaKey && !e.ctrlKey && !e.altKey && e.key === '?' && !/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName || '')) {
      e.preventDefault(); open()
    }
  })

  return { open }
}
