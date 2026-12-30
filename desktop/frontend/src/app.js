/**
 * muse-tv 本地控制台。
 *
 * 业务操作通过 Go 绑定（window.go.main.Engine / .App），无本地 HTTP 业务服务。
 * 本地媒体由 Wails AssetServer 提供；显式 AI 请求由 Go 连接用户配置的服务。
 *
 * 布局：左边「写什么」，右边「出来什么样」。
 * 右边那块深色画面台按成片尺寸排版再缩放，比例和成片完全一致。
 */
;(function () {
  'use strict'

  // ── 状态 ──────────────────────────────────────────────
  var state = {
    projects: [],
    projectId: '',
    drafts: Object.create(null),
    assets: [],
    videos: [],
    videoId: '',
    selectedAsset: '',
    // 短视频项目可以按顺序选多张图；短剧仍是单选
    pickedImages: [],
    clipMode: 'image',
    talkStyle: 'paper',
    hasGemini: false,
    // 主流程的画面来源：ai 配图 / stock 实拍 / shot AI 视频 / own 自己的图
    visual: '',
    visualChosen: false,
    visualIds: [],
    acceptedCopy: '',
    hasPexels: false,
    bgmId: '',
    audios: [],
    filmClips: [],
    filmLines: {},
    running: false,
    layouts: [],
    voiceChannels: [],
    ratio: '9:16',
    voiceBackend: 'sherpa',
    job: null,
    jobs: [],
    inspectedJob: null,
    mode: 'form',
    motion: 'gentle',
    transition: 'none',
    planId: '',
    pollTimer: null,
    stageScale: 1,
    characters: [],
    subjects: [],
    episodes: [],
    shots: [],
    episodeId: '',
    view: 'make',
    castQuery: '',
    characterFace: '',
    characterBusy: false,
  }

  // 五视图的固定顺序：正面 → 背面。
  // 跟 Go 侧 CharacterViews 一致 —— 顺序固定，界面每次刷新都一样，
  // 不按生成顺序排（生成顺序是随机的，会让人以为出问题了）。
  var CHARACTER_VIEWS = [
    { key: 'front', label: '正面' },
    { key: 'left45', label: '左45°' },
    { key: 'side', label: '正侧面' },
    { key: 'right45', label: '右45°' },
    { key: 'back', label: '背面' },
  ]

  // 下拉组件只建一次，之后用 setItems 换内容 ——
  // 重建会在同一个节点上叠事件监听，点一次触发多次。
  var selects = {}

  // ── 小工具 ────────────────────────────────────────────
  function $(id) {
    return document.getElementById(id)
  }
  function el(tag, className, text) {
    var node = document.createElement(tag)
    if (className) node.className = className
    if (text !== undefined && text !== null) node.textContent = text
    return node
  }
  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild)
  }

  // Wails 的绑定按 Go 的「包名.结构体名」挂到 window.go 上。App 和 Engine
  // 都在 package main，所以是 go.main.App / go.main.Engine。没有绑定时
  // （比如在浏览器里打开这个页面）要给出明确提示，而不是报一堆 undefined。
  function engine() {
    if (!window.go || !window.go.main || !window.go.main.Engine) {
      document.body.innerHTML =
        '<div style="padding:40px;font:14px sans-serif;color:#868d95">' +
        '这个页面需要通过 muse-tv 桌面应用打开。</div>'
      throw new Error('no engine binding')
    }
    return window.go.main.Engine
  }
  function app() {
    return window.go.main.App
  }

  // ── 启动 ──────────────────────────────────────────────
  function mountCast() {
    if (!window.ReelCast || !window.ReelCast.mount) return false
    window.ReelCast.mount($('cast-root'), {
      onCreate: openCharacterDialog,
      onTemplate: function () { openTemplateDialog('person') },
    })
    return true
  }

  function paintCast() {
    // 角色库是 Vue 岛；旧的手写 DOM 网格只留作兜底，正常路径不显示。
    if (window.ReelCast && window.ReelCast.setData) {
      window.ReelCast.setData({
        subjects: state.subjects || [],
        portraits: state.portraits || [],
        error: state.subjectsError || '',
        projectId: state.projectId || '',
      })
      return
    }
    var grid = $('cast-grid')
    if (!grid) return
    var empty = $('cast-empty')
    clear(grid)
  }

  function boot() {
    mountCast()
    wire()
    selects.motion = window.ReelSelect.create($('select-motion'), {
      items: [{ value: 'none', label: '静态画面' }, { value: 'gentle', label: '轻柔运镜' }],
      value: state.motion,
      onChange: function (value) { state.motion = value },
    })
    selects.transition = window.ReelSelect.create($('select-transition'), {
      items: [{ value: 'none', label: '硬切' }, { value: 'fade', label: '淡入淡出' }],
      value: state.transition,
      onChange: function (value) { state.transition = value },
    })
    selects.bgm = window.ReelSelect.create($('select-bgm'), { items: bgmItems(), value: '', onChange: setBGM })
    selects.filmBgm = window.ReelSelect.create($('select-film-bgm'), { items: bgmItems(), value: '', onChange: setBGM })
    engine().GetKnowledgeStyles().then(function (styles) {
      selects.style = window.ReelSelect.create($('select-style'), {
        items: (styles || []).map(function (s) { return { value: s.key, label: s.name } }),
        value: state.talkStyle,
        onChange: function (value) { state.talkStyle = value },
      })
    }).catch(fail)
    state.characterPersona = 'real'
    selects.persona = window.ReelSelect.create($('select-persona'), {
      items: [
        { value: 'real', label: '真人', note: '来自真实人物照片' },
        { value: 'virtual', label: '虚拟人', note: '完全虚构的形象' },
      ],
      value: state.characterPersona,
      onChange: function (value) { state.characterPersona = value },
    })
    engine()
      .Status()
      .then(function (status) {
        paintStatus(status)
      })
      .catch(fail)

    if (app() && app().DriveStatus) {
      app().DriveStatus().then(paintDriveStatus).catch(function () {})
    }

    engine()
      .ProductLayoutsInfo()
      .then(function (layouts) {
        state.layouts = layouts || []
        selects.ratio = window.ReelSelect.create($('select-ratio'), {
          items: layoutItems(),
          value: state.ratio,
          onChange: function (value) {
            setRatio(value)
          },
        })
        selects.pvRatio = window.ReelSelect.create($('select-pv-ratio'), {
          items: layoutItems(),
          value: state.ratio,
          onChange: setRatio,
        })
        paintLayout()
        paintStage()
      })
      .catch(fail)

    engine()
      .VoiceChannels()
      .then(function (channels) {
        state.voiceChannels = channels || []
        // 默认语音通道不能写死：写死 sherpa，而它常缺模型资源，
        // 用户一进短视频就被「未就绪」堵住。改成选第一个就绪的通道。
        var picked = state.voiceChannels.filter(function (c) { return c.id === state.voiceBackend })[0]
        if (!picked || !picked.ready) {
          var first = state.voiceChannels.filter(function (c) { return c.ready })[0]
          if (first) state.voiceBackend = first.id
        }
        selects.voice = window.ReelSelect.create($('select-voice'), {
          items: voiceItems(),
          value: state.voiceBackend,
          onChange: setVoice,
        })
        selects.filmVoice = window.ReelSelect.create($('select-film-voice'), {
          items: voiceItems(),
          value: state.voiceBackend,
          onChange: setVoice,
        })
        paintVoiceHint()
      })
      .catch(fail)

    refreshProjects()
    refreshCharacters()
    refreshSubjects()
    // 首次进入（没有项目）先给准备清单；有项目直接进工作台
    app().GetSetupState().then(function (state) {
      showSetup(state.projectCount === 0)
    }).catch(function () { showSetup(false) })
  }

  function layoutItems() {
    return state.layouts.map(function (l) {
      return {
        value: l.ratio,
        label: l.label || l.ratio,
        note: l.width + '×' + l.height,
      }
    })
  }

  function voiceItems() {
    // 就绪的通道都可选：只挑 sherpa 会把 VoxFlow、MiniMax 挡在门外，
    // 而 sherpa 自己常缺模型资源，最后没有任何通道能用。
    return state.voiceChannels.map(function (c) {
      return {
        value: c.id,
        label: c.label,
        note: c.ready ? (c.note || c.origin) : (c.note || '未就绪'),
      }
    })
  }

  function wire() {
    $('btn-new-project').addEventListener('click', openProjectDialog)
    $('btn-new-project-icon').addEventListener('click', openProjectDialog)
    $('btn-new-character').addEventListener('click', openCharacterDialog)
    $('btn-pick-face').addEventListener('click', pickFace)
    $('btn-cancel-character').addEventListener('click', closeCharacterDialog)
    $('character-form').addEventListener('submit', createCharacter)
    $('btn-cancel-project').addEventListener('click', function () {
      $('project-dialog').close()
    })
    $('project-form').addEventListener('submit', function (event) {
      var name = ($('new-name').value || '').trim()
      if (!name) return
      event.preventDefault()
      $('project-dialog').close()
      engine()
        .CreateProject(name, state.projectKind || 'series')
        .then(function (project) {
          $('new-name').value = ''
          return refreshProjects(project ? project.id : '')
        })
        .catch(fail)
    })

    $('btn-ai-settings').addEventListener('click', openAISettings)
    $('btn-drive-settings').addEventListener('click', openDriveSettings)
    $('drive-close').addEventListener('click', function () {
      $('drive-client-secret').value = ''
      $('drive-dialog').close()
    })
    $('drive-dialog').addEventListener('close', function () {
      $('drive-client-secret').value = ''
    })
    $('drive-config-form').addEventListener('submit', saveDriveConfig)
    $('drive-btn-login').addEventListener('click', beginDriveLogin)
    $('drive-btn-logout').addEventListener('click', logoutDrive)
    $('drive-btn-backup').addEventListener('click', startDriveBackup)
    $('drive-btn-retry').addEventListener('click', retryDriveBackup)
    $('drive-btn-stop').addEventListener('click', stopDriveBackup)
    $('drive-btn-sync').addEventListener('click', syncDriveProgress)
    $('drive-btn-open-folder').addEventListener('click', openDriveFolder)
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('drive:progress', function (status) {
        paintDriveStatus(status)
      })
    }
    $('btn-scene-template').addEventListener('click', function () { openTemplateDialog('scene') })
    $('setup-skip').addEventListener('click', function () { showSetup(false) })
    $('setup-new-project').addEventListener('click', function () {
      if (!state.projectKind) state.projectKind = 'series'
      openProjectDialog(true)
    })
    $('setup-kind-series').addEventListener('click', function () {
      state.projectKind = 'series'
      updateProjectKindButtons()
    })
    $('setup-kind-clip').addEventListener('click', function () {
      state.projectKind = 'clip'
      updateProjectKindButtons()
    })
    $('btn-close-template').addEventListener('click', function () { $('template-dialog').close() })
    $('ai-provider-museav').addEventListener('click', function () { applyProvider('museav') })
    $('ai-provider-direct').addEventListener('click', function () { applyProvider('direct') })
    $('project-kind-series').addEventListener('click', function () {
      state.projectKind = 'series'
      updateProjectKindButtons()
    })
    $('project-kind-clip').addEventListener('click', function () {
      state.projectKind = 'clip'
      updateProjectKindButtons()
    })
    $('ai-cancel').addEventListener('click', function () { $('ai-key').value = ''; $('ai-dialog').close() })
    $('ai-dialog').addEventListener('close', function () { $('ai-key').value = '' })
    $('ai-settings-form').addEventListener('submit', saveAISettings)
    $('ai-test').addEventListener('click', testAISettings)
    $('ai-clear-key').addEventListener('click', clearAIKey)
    $('btn-generate-plan').addEventListener('click', generatePlan)
    $('mode-form').addEventListener('click', function () { setMode('form') })
    $('mode-code').addEventListener('click', function () { setMode('code') })
    $('btn-view-image').addEventListener('click', showImage)
    $('btn-pick-images').addEventListener('click', pickImages)
    $('btn-rebuild-assets').addEventListener('click', rebuildAssets)
    $('btn-pick-images-2').addEventListener('click', pickImages)
    $('btn-export').addEventListener('click', function () {
      if (!state.projectId || !state.videoId) return
      app().ExportVideo(state.projectId, state.videoId).then(function (path) {
        if (path) $('stage-note').textContent = '成片已导出'
      }).catch(fail)
    })
    // Go 端 bridge 一直在发 character:progress，前端此前从没订阅过，
    // 所以建角色时的「正在出第 3 张」这类进度提示根本没显示过。
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('character:progress', function (text) {
        if (!state.characterBusy) return
        characterHint(String(text || ''), false)
      })
    }

    $('episode-form').addEventListener('submit', submitEpisode)
    $('btn-cancel-episode').addEventListener('click', function () { $('episode-dialog').close() })
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('episode:progress', function (text) {
        if (state.episodeBusy) $('episode-hint').textContent = String(text || '')
      })
    }
    $('btn-bind-workspace').addEventListener('click', openBindDialog)
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('shot:progress', function (text) {
        if (!state.shotBusy) return
        state.shotNote = String(text || '')
        paintShots()
      })
    }
    $('bind-workspace-form').addEventListener('submit', submitBind)
    $('bind-workspace-cancel').addEventListener('click', function () { $('bind-workspace-dialog').close() })
    // 工作区标签由 renderWorkspaceTabs 按项目类型动态生成并自行绑定
    $('btn-new-episode').addEventListener('click', openEpisodeDialog2)
    $('btn-import-episode').addEventListener('click', openImportDialog)
    $('import-episode-form').addEventListener('submit', submitImportEpisodes)
    $('btn-cancel-import-episode').addEventListener('click', function () { $('import-episode-dialog').close() })
    $('new-episode-form').addEventListener('submit', submitNewEpisode)
    $('btn-cancel-new-episode').addEventListener('click', function () { $('new-episode-dialog').close() })
    $('new-shot-form').addEventListener('submit', submitNewShot)
    $('shot-action').addEventListener('input', applyShotMention)
    $('shot-character').addEventListener('change', function (event) { loadLooksFor(event.target.value) })
    $('btn-cancel-new-shot').addEventListener('click', function () { $('new-shot-dialog').close() })
    $('new-scene-form').addEventListener('submit', submitNewScene)
    $('btn-cancel-new-scene').addEventListener('click', function () { $('new-scene-dialog').close() })
    $('btn-new-shot').addEventListener('click', openShotDialog)
    $('btn-new-scene').addEventListener('click', openSceneDialog)
    $('shoot-form').addEventListener('submit', submitShoot)
    $('btn-cancel-shoot').addEventListener('click', function () { $('shoot-dialog').close() })
    $('btn-run').addEventListener('click', submit)
    $('btn-cancel').addEventListener('click', cancel)
    wireProductVideo()

    $('f-title').addEventListener('input', paintStage)
    $('f-subtitle').addEventListener('input', paintStage)
    $('f-lines').addEventListener('input', function () {
      refreshVisualsSoon()
      paintLineCount()
      paintStage()
    })

    window.addEventListener('resize', layoutStage)
  }

  function openAISettings() {
    $('ai-settings-status').textContent = '读取设置中…'
    $('ai-dialog').showModal()
    app().GetAIProviderStatus().then(function (status) {
      updateProviderButtons(status.provider)
      var hint = $('ai-provider-status')
      if (hint) hint.textContent = status.notice || ''
    }).catch(function () {})
    engine().GetAISettings().then(function (settings) {
      $('ai-url').value = settings.baseUrl || ''
      $('ai-model').value = settings.model || ''
      $('ai-key').value = ''
      $('ai-key-status').textContent = settings.hasKey ? '此地址已有钥匙串密钥；留空保持不变。' : '密钥保存在系统钥匙串，不写入项目或日志。'
      $('ai-settings-status').textContent = ''
    }).catch(function (err) { $('ai-settings-status').textContent = '读取失败：' + err })
  }

  function saveAISettings(event) {
    event.preventDefault()
    var settings = { baseUrl: $('ai-url').value.trim(), model: $('ai-model').value.trim(), hasKey: false }
    var key = $('ai-key').value
    $('ai-settings-status').textContent = '保存中…'
    engine().SaveAISettings(settings, key).then(function (saved) {
      $('ai-key').value = ''
      $('ai-key-status').textContent = saved.hasKey ? '此地址已有钥匙串密钥；留空保持不变。' : '此地址没有已保存的密钥。'
      $('ai-settings-status').textContent = '已保存。可检查连接；检查不会提交生成请求。'
    }).catch(function (err) { $('ai-settings-status').textContent = '保存失败：' + err })
  }

  function testAISettings() {
    $('ai-settings-status').textContent = '检查中…'
    engine().GetAISettings().then(function (saved) {
      if (saved.baseUrl !== $('ai-url').value.trim().replace(/\/+$/, '') || saved.model !== $('ai-model').value.trim() || $('ai-key').value) {
        throw new Error('请先保存当前填写的设置，再检查连接。')
      }
      return engine().CheckAIConnection()
    }).then(function (message) { $('ai-settings-status').textContent = message })
      .catch(function (err) { $('ai-settings-status').textContent = '检查失败：' + err })
  }

  function clearAIKey() {
    engine().GetAISettings().then(function (saved) {
      if (saved.baseUrl !== $('ai-url').value.trim().replace(/\/+$/, '')) {
        throw new Error('地址尚未保存，请先保存或重新打开设置，再移除该地址的密钥。')
      }
      return engine().ClearAIKey()
    }).then(function () {
      $('ai-key').value = ''
      $('ai-key-status').textContent = '已移除已保存地址的钥匙串密钥。'
    }).catch(function (err) { $('ai-settings-status').textContent = '移除失败：' + err })
  }

  var driveBusy = false
  var driveFolderUrl = ''
  var lastDriveStatus = null

  function formatDriveBytes(bytes) {
    if (!bytes || bytes <= 0) return '0 B'
    if (bytes < 1024) return bytes + ' B'
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
    return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
  }

  function formatDriveDuration(ms) {
    if (!ms || ms < 0) return '0ms'
    if (ms < 1000) return ms + 'ms'
    return (ms / 1000).toFixed(1) + 's'
  }

  function formatDriveTime(iso) {
    if (!iso) return ''
    return String(iso).replace('T', ' ').slice(0, 19)
  }

  function drivePhaseLabel(phase) {
    switch (phase) {
      case 'scanning': return '正在扫描本地视频与封面…'
      case 'uploading': return '正在断点续传…'
      case 'syncing': return '正在同步项目进度…'
      case 'done': return '最近一次备份已完成'
      case 'stopped': return '备份已停止'
      case 'error': return '备份出错'
      default: return '等待操作'
    }
  }

  function setDriveBanner(msg, tone) {
    var box = $('drive-status-msg')
    if (!box) return
    if (!msg) {
      box.textContent = ''
      box.classList.add('hidden')
      return
    }
    box.textContent = msg
    box.classList.remove('hidden', 'border-line', 'bg-paper', 'text-ink-mid', 'border-ok/30', 'bg-ok/10', 'text-ok', 'border-err/30', 'bg-err/10', 'text-err', 'border-accent/30', 'bg-accent/10', 'text-accent')
    if (tone === 'ok') {
      box.classList.add('border-ok/30', 'bg-ok/10', 'text-ok')
    } else if (tone === 'err') {
      box.classList.add('border-err/30', 'bg-err/10', 'text-err')
    } else if (tone === 'info') {
      box.classList.add('border-accent/30', 'bg-accent/10', 'text-accent')
    } else {
      box.classList.add('border-line', 'bg-paper', 'text-ink-mid')
    }
  }

  function setDriveBusy(busy) {
    driveBusy = !!busy
    if (lastDriveStatus) paintDriveStatus(lastDriveStatus)
  }

  function computeDrivePct(st) {
    if (!st) return 0
    if (st.bytesTotal > 0) {
      return Math.min(100, Math.round((st.bytesUploaded * 100) / st.bytesTotal))
    }
    if (st.totalFiles > 0) {
      var processed = st.processedFiles || ((st.uploadedFiles || 0) + (st.skippedFiles || 0) + (st.failedFiles || 0))
      return Math.min(100, Math.round((processed * 100) / st.totalFiles))
    }
    return st.phase === 'done' ? 100 : 0
  }

  function paintDriveTopBar(st, pct) {
    var dot = $('drive-top-dot')
    var badge = $('drive-top-badge')
    var btn = $('btn-drive-settings')
    var hasErr = !!(st.failedFiles > 0 || st.phase === 'error' || (st.lastError && !st.running))
    if (dot) {
      dot.classList.remove('bg-ink-dim', 'bg-ok', 'bg-accent', 'bg-err', 'animate-pulse')
      if (st.running || st.loginPending) {
        dot.classList.add('bg-accent', 'animate-pulse')
      } else if (hasErr) {
        dot.classList.add('bg-err')
      } else if (st.authorized) {
        dot.classList.add('bg-ok')
      } else {
        dot.classList.add('bg-ink-dim')
      }
    }
    if (badge) {
      if (st.running) {
        badge.textContent = pct + '%'
        badge.classList.remove('hidden')
      } else if (st.notBackedUpCount > 0) {
        badge.textContent = String(st.notBackedUpCount)
        badge.classList.remove('hidden')
      } else {
        badge.textContent = ''
        badge.classList.add('hidden')
      }
    }
    if (btn) {
      if (st.running) {
        btn.title = 'Google Drive 云备份进行中（' + pct + '%）'
      } else if (hasErr) {
        btn.title = 'Google Drive 云备份异常：' + (st.lastError || ('失败 ' + st.failedFiles + ' 项'))
      } else if (st.authorized) {
        btn.title = st.notBackedUpCount > 0
          ? ('Google Drive 已连接 · 有 ' + st.notBackedUpCount + ' 个文件待备份')
          : 'Google Drive 已连接 · 已全部备份'
      } else {
        btn.title = 'Google Drive 未连接，点击配置与授权'
      }
    }
  }

  function paintDriveFailures(st) {
    var box = $('drive-failures-box')
    var summary = $('drive-failures-summary')
    var list = $('drive-failures-list')
    if (!box || !summary || !list) return
    var items = Array.isArray(st.failures) ? st.failures : []
    if (!items.length) {
      box.classList.add('hidden')
      list.textContent = ''
      return
    }
    box.classList.remove('hidden')
    summary.textContent = '失败明细（' + items.length + ' 项）'
    list.textContent = ''
    items.forEach(function (item) {
      var li = document.createElement('li')
      li.className = 'flex items-start justify-between gap-2 border-t border-err/15 pt-1 first:border-t-0 first:pt-0'
      var nameEl = document.createElement('span')
      nameEl.className = 'shrink-0 font-medium text-ink'
      nameEl.textContent = item.file || '未知文件'
      var reasonEl = document.createElement('span')
      reasonEl.className = 'min-w-0 truncate text-right text-err'
      reasonEl.title = item.reason || ''
      reasonEl.textContent = item.reason || '上传失败'
      li.appendChild(nameEl)
      li.appendChild(reasonEl)
      list.appendChild(li)
    })
  }

  function paintDriveHistory(st) {
    var box = $('drive-history-box')
    var summary = $('drive-history-summary')
    var list = $('drive-history-list')
    if (!box || !summary || !list) return
    var items = Array.isArray(st.history) ? st.history.slice(0, 5) : []
    if (!items.length) {
      box.classList.add('hidden')
      list.textContent = ''
      return
    }
    box.classList.remove('hidden')
    summary.textContent = '最近同步记录（' + items.length + ' 条）'
    list.textContent = ''
    var actionLabels = { backup: '云备份', retry: '重试备份', sync: '进度同步' }
    items.forEach(function (rec) {
      var li = document.createElement('li')
      li.className = 'flex items-center justify-between gap-2 border-t border-line/60 pt-1.5 first:border-t-0 first:pt-0'
      var left = document.createElement('div')
      left.className = 'flex min-w-0 items-center gap-1.5'
      var mark = document.createElement('span')
      mark.className = 'shrink-0 font-semibold ' + (rec.status === 'ok' ? 'text-ok' : (rec.status === 'partial' || rec.status === 'stopped' ? 'text-warn' : 'text-err'))
      mark.textContent = rec.status === 'ok' ? '✓' : (rec.status === 'stopped' ? '■' : '!')
      var label = document.createElement('span')
      label.className = 'shrink-0 text-ink'
      label.textContent = actionLabels[rec.action] || rec.action || '同步'
      var detail = document.createElement('span')
      detail.className = 'truncate text-ink-lo'
      var parts = []
      if (rec.uploaded > 0) parts.push('上传 ' + rec.uploaded)
      if (rec.skipped > 0) parts.push('跳过 ' + rec.skipped)
      if (rec.failed > 0) parts.push('失败 ' + rec.failed)
      if (rec.merged > 0) parts.push('合并 ' + rec.merged)
      if (rec.error) parts.push(rec.error)
      detail.textContent = parts.join(' · ') || '无变更'
      detail.title = detail.textContent
      left.appendChild(mark)
      left.appendChild(label)
      left.appendChild(detail)

      var right = document.createElement('span')
      right.className = 'shrink-0 font-mono text-[10px] text-ink-dim'
      var t = formatDriveTime(rec.timestamp).slice(5, 16)
      right.textContent = (t ? t + ' · ' : '') + formatDriveDuration(rec.duration_ms)

      li.appendChild(left)
      li.appendChild(right)
      list.appendChild(li)
    })
  }

  function paintDriveStatus(st) {
    if (!st) return
    lastDriveStatus = st
    var pct = computeDrivePct(st)
    paintDriveTopBar(st, pct)

    var authDot = $('drive-auth-dot')
    var authText = $('drive-auth-text')
    var hasErr = !!(st.failedFiles > 0 || st.phase === 'error' || (st.lastError && !st.running))
    if (authDot && authText) {
      authDot.classList.remove('bg-ink-dim', 'bg-ok', 'bg-accent', 'bg-err', 'animate-pulse')
      if (st.running) {
        authDot.classList.add('bg-accent', 'animate-pulse')
        authText.textContent = '同步中'
      } else if (st.loginPending) {
        authDot.classList.add('bg-accent', 'animate-pulse')
        authText.textContent = '等待浏览器授权…'
      } else if (st.authorized && hasErr) {
        authDot.classList.add('bg-err')
        authText.textContent = '已连接（有失败）'
      } else if (st.authorized) {
        authDot.classList.add('bg-ok')
        authText.textContent = '已连接'
      } else if (st.configured) {
        authDot.classList.add('bg-ink-dim')
        authText.textContent = '未登录'
      } else {
        authDot.classList.add('bg-ink-dim')
        authText.textContent = '未配置'
      }
    }

    var secretHint = $('drive-secret-hint')
    if (secretHint) {
      secretHint.textContent = st.hasClientSecret
        ? '钥匙串中已有 Client Secret；留空保持不变。'
        : '密钥保存在系统钥匙串，不写入配置文件或日志。'
    }

    var disabled = driveBusy || !!st.running
    $('drive-btn-save').disabled = disabled
    $('drive-btn-login').classList.toggle('hidden', !!st.authorized)
    $('drive-btn-login').disabled = driveBusy || !st.configured || !!st.loginPending
    $('drive-btn-logout').classList.toggle('hidden', !st.authorized)
    $('drive-btn-logout').disabled = driveBusy
    $('drive-btn-backup').disabled = !st.authorized || disabled
    $('drive-btn-sync').disabled = !st.authorized || disabled
    $('drive-btn-stop').classList.toggle('hidden', !st.running)

    var hasFailures = (st.failedFiles > 0) || (Array.isArray(st.failures) && st.failures.length > 0)
    var retryBtn = $('drive-btn-retry')
    if (retryBtn) {
      retryBtn.classList.toggle('hidden', !hasFailures || !st.authorized || !!st.running)
      retryBtn.disabled = disabled
    }

    driveFolderUrl = st.folderUrl || ''
    var openFolderBtn = $('drive-btn-open-folder')
    if (openFolderBtn) {
      openFolderBtn.classList.toggle('hidden', !driveFolderUrl)
    }

    var phaseIcon = $('drive-phase-icon')
    if (phaseIcon) {
      phaseIcon.classList.remove('text-ink-lo', 'text-ok', 'text-accent', 'text-err', 'text-warn', 'animate-pulse')
      if (st.running) {
        phaseIcon.textContent = '↻'
        phaseIcon.classList.add('text-accent', 'animate-pulse')
      } else if (st.phase === 'error' || hasFailures) {
        phaseIcon.textContent = '!'
        phaseIcon.classList.add('text-err')
      } else if (st.phase === 'done') {
        phaseIcon.textContent = '✓'
        phaseIcon.classList.add('text-ok')
      } else if (st.phase === 'stopped') {
        phaseIcon.textContent = '■'
        phaseIcon.classList.add('text-warn')
      } else {
        phaseIcon.textContent = '●'
        phaseIcon.classList.add('text-ink-lo')
      }
    }

    $('drive-phase-text').textContent = drivePhaseLabel(st.phase)
    var pctEl = $('drive-pct-text')
    if (pctEl) pctEl.textContent = pct + '%'
    $('drive-progress-bar').style.width = pct + '%'
    $('drive-progress-bar').classList.toggle('bg-err', st.phase === 'error' || (!st.running && hasFailures))
    $('drive-progress-bar').classList.toggle('bg-ok', !st.running && st.phase === 'done' && !hasFailures)
    $('drive-progress-bar').classList.toggle('bg-accent', !!st.running || (st.phase !== 'done' && st.phase !== 'error' && !hasFailures))

    var counts = []
    if (st.totalFiles > 0) {
      var processed = st.processedFiles || ((st.uploadedFiles || 0) + (st.skippedFiles || 0) + (st.failedFiles || 0))
      counts.push('已处理 ' + processed + '/' + st.totalFiles)
      if (st.uploadedFiles > 0) counts.push('上传 ' + st.uploadedFiles)
      if (st.skippedFiles > 0) counts.push('跳过 ' + st.skippedFiles)
      if (st.failedFiles > 0) counts.push('失败 ' + st.failedFiles)
    } else if (st.backedUpCount > 0 || st.notBackedUpCount > 0) {
      counts.push('已备份 ' + st.backedUpCount + ' · 待备份 ' + st.notBackedUpCount)
    }
    if (st.bytesTotal > 0) {
      counts.push(formatDriveBytes(st.bytesUploaded) + ' / ' + formatDriveBytes(st.bytesTotal))
    }
    $('drive-count-text').textContent = counts.join(' · ')

    var fileLine = ''
    if (st.currentFile) {
      fileLine = '当前文件：' + st.currentFile
      if (st.currentFileSize > 0) {
        fileLine += '（' + formatDriveBytes(st.currentFileSent) + ' / ' + formatDriveBytes(st.currentFileSize) + '）'
      }
    }
    $('drive-current-file').textContent = fileLine

    var ts = []
    if (st.lastBackupAt) ts.push('上次备份：' + formatDriveTime(st.lastBackupAt))
    if (st.lastSyncAt) ts.push('上次同步：' + formatDriveTime(st.lastSyncAt))
    if (st.lastSyncSummary) ts.push(st.lastSyncSummary)
    $('drive-timestamps').textContent = ts.join(' · ')

    paintDriveFailures(st)
    paintDriveHistory(st)

    if (st.lastError && !driveBusy) {
      setDriveBanner(st.lastError, 'err')
    }
  }

  function openDriveSettings() {
    setDriveBanner('读取状态中…', 'info')
    $('drive-dialog').showModal()
    app().DriveStatus().then(function (st) {
      $('drive-client-id').value = st.clientId || ''
      $('drive-client-secret').value = ''
      $('drive-folder-name').value = st.folderName || 'MuseTV'
      setDriveBanner('', '')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('读取失败：' + err, 'err')
    })
  }

  function saveDriveConfig(event) {
    event.preventDefault()
    if (driveBusy) return
    setDriveBusy(true)
    setDriveBanner('保存配置中…', 'info')
    app().DriveConfigure({
      clientId: $('drive-client-id').value.trim(),
      clientSecret: $('drive-client-secret').value,
      folderName: $('drive-folder-name').value.trim() || 'MuseTV',
    }).then(function (st) {
      $('drive-client-secret').value = ''
      setDriveBanner('配置已保存。', 'ok')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('保存失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function beginDriveLogin() {
    if (driveBusy) return
    setDriveBusy(true)
    setDriveBanner('正在打开 Google 授权页…', 'info')
    app().DriveBeginLogin().then(function (res) {
      setDriveBanner((res && res.status) || '请在浏览器中完成授权。', 'info')
      return app().DriveStatus()
    }).then(paintDriveStatus).catch(function (err) {
      setDriveBanner('发起授权失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function logoutDrive() {
    if (driveBusy) return
    setDriveBusy(true)
    app().DriveLogout().then(function (st) {
      setDriveBanner('已退出 Google Drive 授权。', 'ok')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('退出失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function startDriveBackup() {
    if (driveBusy) return
    setDriveBusy(true)
    setDriveBanner('开始云备份…', 'info')
    app().DriveStartBackup().then(function (st) {
      setDriveBanner('', '')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('启动备份失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function retryDriveBackup() {
    if (driveBusy) return
    setDriveBusy(true)
    setDriveBanner('正在重试失败项…', 'info')
    var fn = app().DriveRetryFailed || app().DriveStartBackup
    fn().then(function (st) {
      setDriveBanner('', '')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('重试失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function stopDriveBackup() {
    app().DriveStopBackup().then(function (st) {
      setDriveBanner('已请求停止备份。', 'info')
      paintDriveStatus(st)
    }).catch(function (err) {
      setDriveBanner('停止失败：' + err, 'err')
    })
  }

  function syncDriveProgress() {
    if (driveBusy) return
    setDriveBusy(true)
    setDriveBanner('同步进度中…', 'info')
    app().DriveSyncProgress().then(function (res) {
      setDriveBanner(
        '已同步 ' + res.projectCount + ' 个项目、' + res.episodeCount + ' 集、' + res.manifestCount + ' 条媒体清单' +
        (res.updatedEpisodes > 0 ? '（更新本地 ' + res.updatedEpisodes + ' 集）' : ''),
        'ok'
      )
      return app().DriveStatus()
    }).then(paintDriveStatus).catch(function (err) {
      setDriveBanner('同步失败：' + err, 'err')
    }).finally(function () {
      setDriveBusy(false)
    })
  }

  function openDriveFolder() {
    if (!driveFolderUrl) return
    if (window.runtime && window.runtime.BrowserOpenURL) {
      window.runtime.BrowserOpenURL(driveFolderUrl)
    } else {
      window.open(driveFolderUrl, '_blank', 'noopener,noreferrer')
    }
  }

  function planFromForm() {
    return { title: $('f-title').value.trim(), subtitle: $('f-subtitle').value.trim(), ratio: state.ratio, lines: splitLines($('f-lines').value) }
  }

  function validatePlan(plan) {
    if (!plan || typeof plan.title !== 'string' || typeof plan.subtitle !== 'string' || !Array.isArray(plan.lines) || ['9:16', '16:9'].indexOf(plan.ratio) < 0 ||
        Array.from(plan.title).length > 40 || Array.from(plan.subtitle).length > 40 || plan.lines.length < 1 || plan.lines.length > 8 ||
        plan.lines.some(function (line) { return typeof line !== 'string' || !line.trim() || Array.from(line).length > 80 })) {
      throw new Error('分镜需包含 title、subtitle、ratio（9:16 或 16:9）和 1–8 条不超过 80 字的 lines。')
    }
    return plan
  }

  function applyPlan(plan) {
    validatePlan(plan)
    $('f-title').value = plan.title
    $('f-subtitle').value = plan.subtitle
    $('f-lines').value = plan.lines.join('\n')
    // 让依赖文案的部分（字数、自动配图）一起更新
    $('f-lines').dispatchEvent(new Event('input'))
    state.ratio = plan.ratio
    syncRatioSelects()
    paintLineCount()
    paintLayout()
    paintStage()
  }

  // 稿子附带的东西：换开头、要核实的说法。跟着稿子走，换项目就清掉
  function renderScriptExtras(plan) {
    var openings = (plan && plan.openings) || []
    var facts = (plan && plan.facts) || []
    $('script-extras').classList.toggle('hidden', !openings.length && !facts.length)
    var box = $('script-openings')
    clear(box)
    if (openings.length) box.appendChild(el('p', 'text-ink-lo', '换个开头：'))
    if (openings.length) [plan.lines[0]].concat(openings).forEach(function (text) {
      var button = el('button', 'btn btn-secondary btn-sm h-auto whitespace-normal py-1.5 text-left', text)
      button.type = 'button'
      button.addEventListener('click', function () {
        if (state.mode === 'code' && !setMode('form')) return
        var lines = splitLines($('f-lines').value)
        lines[0] = text
        $('f-lines').value = lines.join('\n')
        $('f-lines').dispatchEvent(new Event('input'))
      })
      box.appendChild(button)
    })
    var list = $('script-facts')
    clear(list)
    if (facts.length) list.appendChild(el('p', 'text-ink-lo', '发布前请核实，AI 可能写错：'))
    facts.forEach(function (fact) { list.appendChild(el('p', 'mt-1', '· ' + fact)) })
  }

  function setMode(mode) {
    if (mode === state.mode) return true
    try {
      if (mode === 'code') $('f-code').value = JSON.stringify(planFromForm(), null, 2)
      else applyPlan(validatePlan(JSON.parse($('f-code').value)))
    } catch (err) { fail(err); return false }
    state.mode = mode
    $('form-editor').classList.toggle('hidden', mode !== 'form')
    $('code-editor').classList.toggle('hidden', mode !== 'code')
    $('mode-form').setAttribute('aria-pressed', mode === 'form' ? 'true' : 'false')
    $('mode-code').setAttribute('aria-pressed', mode === 'code' ? 'true' : 'false')
    return true
  }

  function generatePlan() {
    var prompt = $('ai-prompt').value.trim()
    if (!state.projectId || !prompt) { fail('请先选择项目并填写生成要求。'); return }
    var projectID = state.projectId
    setRunning(true)
    state.inspectedJob = null
    engine().SubmitJob(projectID, { kind: 'storyboard', prompt: prompt }).then(function (job) {
      if (projectID !== state.projectId) return
      state.job = job
      renderSteps()
      startPolling()
    }).catch(function (err) { if (projectID === state.projectId) { setRunning(false); fail(err) } })
  }

  // keepKind：从引导页进来时保留用户在引导页上选的类型
  function openProjectDialog(keepKind) {
    if (keepKind !== true) state.projectKind = 'series'
    updateProjectKindButtons()
    var dialog = $('project-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('new-name').focus()
  }

  // ── 角色素材库 ──────────────────────────────────────────
  //
  // 角色资产在中台，这里只管「看完成度」和「从一张脸建一个角色」。
  // 完成度必须显示缺了什么 —— 只给「未完成」用户不知道下一步做什么。
  function paintCharacters() {
    var list = $('character-list')
    var empty = $('character-empty')
    clear(list)
    if (!state.characters.length) {
      empty.classList.remove('hidden')
      return
    }
    empty.classList.add('hidden')
    state.characters.forEach(function (character) {
      list.appendChild(characterCard(character))
    })
  }

  function characterCard(character) {
    var card = el('div', 'character-card' + (character.complete ? ' is-complete' : ''))

    var head = el('div', 'character-head')
    var left = el('div', 'min-w-0')
    left.appendChild(el('div', 'character-name', character.name || '未命名角色'))
    var persona = character.persona === 'virtual' ? '虚拟人' : character.persona === 'real' ? '真人' : ''
    left.appendChild(el('div', 'text-2xs text-ink-lo', persona))
    head.appendChild(left)
    head.appendChild(el('span', 'badge' + (character.complete ? ' badge-accent' : ''), character.complete ? '已建好' : '未建好'))
    card.appendChild(head)

    // 定妆组合稿是独立的参考素材，不冒充已经完成的五视图。
    var sheets = (character.references || []).filter(function (asset) {
      return asset.url && /三视图|定妆|turnaround/i.test(asset.name || '')
    })
    if (sheets.length) {
      var gallery = el('div', 'character-sheets')
      sheets.forEach(function (asset) {
        var figure = el('figure', 'character-sheet')
        var image = el('img')
        image.src = asset.url
        image.alt = (character.name || '角色') + '：' + (asset.name || '定妆参考')
        image.loading = 'lazy'
        figure.appendChild(image)
        figure.appendChild(el('figcaption', 'character-sheet-label', asset.name || '定妆参考'))
        gallery.appendChild(figure)
      })
      card.appendChild(gallery)
    }

    // 五视图格子。
    var views = el('div', 'character-views')
    var byView = {}
    ;(character.assets || []).forEach(function (asset) {
      byView[asset.view] = asset
    })
    CHARACTER_VIEWS.forEach(function (view) {
      var asset = byView[view.key]
      var cell = el('div', 'character-view' + (asset ? '' : ' is-missing'))
      if (asset && asset.url) {
        var img = el('img')
        img.src = asset.url
        img.alt = character.name + ' ' + view.label
        img.loading = 'lazy'
        cell.appendChild(img)
      }
      cell.appendChild(el('span', 'character-view-label', asset ? view.label : '缺 ' + view.label))
      views.appendChild(cell)
    })
    card.appendChild(views)

    if (character.missing && character.missing.length) {
      card.appendChild(el('p', 'character-missing', '还差：' + character.missing.join('、')))
    }
    // 风险提示不拦出片，但要说出来 —— 「无法确认五视图同源」这种，
    // 悄悄藏起来等于骗用户说样貌锁住了。
    if (character.warnings && character.warnings.length) {
      card.appendChild(el('p', 'character-missing', '注意：' + character.warnings.join('、')))
    }

    var actions = el('div', 'flex justify-end gap-2 mt-3')
    var shoot = el('button', 'btn btn-secondary btn-sm', '出镜')
    shoot.type = 'button'
    // 能不能出镜看 references（含三视图组合稿），不看五视图格子：
    // 导入的定妆稿多是一张拼好的三视图，归不进格子，但它就是最稳的参考。
    var refs = (character.references && character.references.length) ? character.references : (character.assets || [])
    shoot.disabled = !refs.length
    if (shoot.disabled) {
      shoot.title = '角色名下还没有定妆稿，先补图才能出镜'
    } else {
      shoot.addEventListener('click', function () { openShootDialog(character) })
    }
    actions.appendChild(shoot)
    card.appendChild(actions)
    return card
  }

  // 出镜：选角色 → 让 ta 出一段镜头。中台出无声素材，配音合成是下一步的事。
  function openShootDialog(character) {
    state.shootCharacter = character
    $('shoot-dialog-title').textContent = '让「' + (character.name || '未命名角色') + '」出镜'
    $('shoot-hint').textContent = ''
    $('shoot-action').value = ''
    var looks = character.looks || []
    state.shootLook = looks[0] || ''
    var lookRoot = $('select-shoot-look')
    clear(lookRoot)
    $('shoot-look-field').classList.toggle('hidden', looks.length < 2)
    if (looks.length >= 2) {
      window.ReelSelect.create(lookRoot, {
        items: looks.map(function (l) { return { value: l, label: l } }),
        value: state.shootLook,
        onChange: function (value) { state.shootLook = value },
      })
    }
    var dialog = $('shoot-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('shoot-action').focus()
  }

  function submitShoot(event) {
    event.preventDefault()
    if (state.characterBusy || !state.shootCharacter) return
    var action = ($('shoot-action').value || '').trim()
    if (!action) {
      $('shoot-hint').textContent = '先写清角色在镜头里做什么'
      $('shoot-hint').classList.add('help-error')
      return
    }
    state.characterBusy = true
    $('btn-submit-shoot').disabled = true
    $('shoot-hint').classList.remove('help-error')
    $('shoot-hint').textContent = '正在提交出镜任务（联网计费）…'
    app()
      .MakeCharacterVideo({
        projectId: state.projectId || '',
        subjectId: state.shootCharacter.id,
        action: action,
        look: state.shootLook || '',
      })
      .then(function (asset) {
        state.characterBusy = false
        $('btn-submit-shoot').disabled = false
        $('shoot-dialog').close()
        $('shoot-hint').textContent = ''
        if (asset && asset.id) {
          $('stage-note').textContent = '出镜素材已入库：' + (asset.name || '出镜.mp4')
          loadAssets()
        }
      })
      .catch(function (err) {
        state.characterBusy = false
        $('btn-submit-shoot').disabled = false
        $('shoot-hint').classList.add('help-error')
        $('shoot-hint').textContent = String(err && err.message ? err.message : err)
      })
  }

  // 三个工作区：制作 / 角色库 / 场景库。
  // 角色和场景有几十个，塞在制作表单里根本没法用 —— 各给一个整屏。
  // 工作区标签按项目类型生成：
  //   短剧 → 剧集 / 角色 / 场景
  //   短视频 → 素材 / 制作
  // 不同类型的流程不能混在一起，一个短剧项目里不该出现「产品短片」。
  var WORKSPACES = {
    series: [
      { key: 'make', label: '剧集', panel: 'view-make' },
      { key: 'cast', label: '角色', panel: 'view-cast' },
      { key: 'scene', label: '场景', panel: 'view-scene' },
    ],
    clip: [
      { key: 'product', label: '素材与制作', panel: 'view-product' },
    ],
  }

  function projectKind() {
    var project = currentProject()
    return project && project.kind === 'series' ? 'series' : 'clip'
  }

  function workspaces() {
    return WORKSPACES[projectKind()] || WORKSPACES.clip
  }

  function renderWorkspaceTabs() {
    // 剧集只属于短剧：短视频项目的侧栏不出现「剧集」区
    var series = projectKind() === 'series'
    ;['episode-head', 'episode-list'].forEach(function (id) {
      var node = $(id)
      if (node) node.classList.toggle('hidden', !series)
    })
    var box = $('workspace-tabs')
    clear(box)
    var list = workspaces()
    // 当前视图不属于这个项目类型时，回到第一个
    if (!list.some(function (w) { return w.key === state.view })) state.view = list[0].key
    list.forEach(function (w) {
      var tab = el('button', 'tab', w.label)
      tab.id = 'tab-' + w.key
      tab.setAttribute('role', 'tab')
      tab.setAttribute('aria-controls', w.panel)
      tab.addEventListener('click', function () { setView(w.key) })
      box.appendChild(tab)
    })
    setView(state.view)
  }

  function setView(view) {
    state.view = view
    var list = workspaces()
    list.forEach(function (w) {
      var tab = $('tab-' + w.key)
      var panel = $(w.panel)
      var on = w.key === view
      if (tab) {
        tab.setAttribute('aria-selected', on ? 'true' : 'false')
        tab.classList.toggle('is-active', on)
      }
      if (!panel) return
      panel.classList.toggle('hidden', !on)
      // 制作视图内部是左右两栏，用 contents 让两个 section 并排；
      // 其余视图是单栏，正常流式。
      if (w.panel === 'view-make' || w.panel === 'view-product') panel.classList.toggle('contents', on)
      else panel.classList.remove('contents')
    })
    // 画面、成片、进度这一栏两种项目共用；角色库和场景库是整屏，不显示
    $('output-dock').classList.toggle('hidden', view !== 'make' && view !== 'product')
    // 不属于当前项目类型的视图整体收起，避免跨类型内容露出来
    Object.keys(WORKSPACES).forEach(function (kind) {
      WORKSPACES[kind].forEach(function (w) {
        if (kind === projectKind()) return
        var panel = $(w.panel)
        if (panel) panel.classList.add('hidden')
      })
    })
  }

  function refreshEpisodes() {
    if (!state.projectId) {
      state.episodes = []
      state.shots = []
      state.episodeId = ''
      paintEpisodes()
      return Promise.resolve()
    }
    var projectID = state.projectId
    return engine()
      .ListEpisodes(projectID)
      .then(function (episodes) {
        if (projectID !== state.projectId) return
        state.episodes = episodes || []
        // 选中的剧集还在就留着，不在就选第一集
        var stillThere = state.episodes.some(function (e) { return e.id === state.episodeId })
        if (!stillThere) state.episodeId = state.episodes.length ? state.episodes[0].id : ''
        paintEpisodes()
        // 自动选中的那一集已发布就直接放出来；用户手选的不动（可能正在看本地成片）
        if (!stillThere) {
          var first = state.episodes.filter(function (e) { return e.id === state.episodeId })[0]
          if (first && first.videoId) showYouTube(first.videoId)
          else clearStageEmbed()
        }
        return state.episodeId ? refreshShots() : null
      })
      .catch(function (err) {
        state.episodes = []
        paintEpisodes()
      })
  }

  // 本集状态：把「已发布」和「还缺什么」摆在一起。
  //
  // 从 YouTube 导入的剧集只有标题和链接 —— 出场角色、分镜、场景都得自己做。
  // 这一栏要说清哪些是现成的、哪些要补，不能让人以为导入完就成了。
  function paintEpisodeStatus() {
    var panel = $('episode-status')
    var body = $('episode-status-body')
    if (!panel || !body) return
    var episode = state.episodes.filter(function (e) { return e.id === state.episodeId })[0]
    clear(body)
    if (!episode) {
      panel.classList.add('hidden')
      return
    }
    panel.classList.remove('hidden')
    var line = function (text, kind) {
      var row = el('div', 'flex items-baseline justify-between gap-3 text-2xs')
      row.appendChild(el('span', kind === 'ok' ? 'text-ink-mid' : 'text-ink-lo', text))
      row.appendChild(el('span', kind === 'ok' ? 'text-ink-dim' : 'text-ink-lo', kind === 'ok' ? '有' : '缺'))
      body.appendChild(row)
    }
    if (episode.publishPlatform) {
      var pub = el('div', 'flex items-baseline justify-between gap-3 text-2xs')
      pub.appendChild(el('span', 'text-ink-mid', '已发布到 ' + episode.publishPlatform))
      var open = el('button', 'text-ink-dim underline decoration-dotted', '打开原片')
      open.type = 'button'
      open.addEventListener('click', function () { openExternal(episode.publishUrl) })
      pub.appendChild(open)
      body.appendChild(pub)
    }
    line('出场角色', (episode.characterCount || 0) > 0 ? 'ok' : 'gap')
    line('分镜镜头', (episode.shotCount || 0) > 0 ? 'ok' : 'gap')
    if ((episode.characterCount || 0) === 0 && (episode.shotCount || 0) === 0) {
      body.appendChild(el('p', 'mt-1 text-2xs leading-relaxed text-ink-lo',
        '发布平台的标题和链接能自动抓到，但出场角色和分镜要自己排 —— 视频里没有这些信息。'))
    }
  }

  function refreshShots() {
    if (!state.episodeId) {
      state.shots = []
      paintShots()
      return Promise.resolve()
    }
    var episodeID = state.episodeId
    return engine()
      .ListShots(episodeID)
      .then(function (shots) {
        if (episodeID !== state.episodeId) return
        state.shots = shots || []
        paintShots()
        paintEpisodeStatus()
      })
      .catch(function () {
        state.shots = []
        paintShots()
        paintEpisodeStatus()
      })
  }

  function paintEpisodes() {
    var list = $('episode-list')
    clear(list)
    if (!state.projectId) {
      list.appendChild(el('p', 'px-2.5 py-2 text-2xs leading-relaxed text-ink-lo', '先选一个项目'))
      return
    }
    if (!state.episodes.length) {
      list.appendChild(el('p', 'px-2.5 py-2 text-2xs leading-relaxed text-ink-lo', '还没有剧集。点右上角 ＋ 建第一集。'))
      return
    }
    state.episodes.forEach(function (episode) {
      var button = el('button', 'project-item' + (episode.id === state.episodeId ? ' is-active' : ''))
      button.type = 'button'
      var row = el('span', 'flex min-w-0 flex-1 items-baseline gap-2')
      // 序章（number=0）显示「序」，正片用两位序号
      var numLabel = episode.number === 0 ? '序' : String(episode.number).padStart(2, '0')
      row.appendChild(el('span', 'text-[10px] font-semibold tabular-nums text-ink-dim', numLabel))
      row.appendChild(el('span', 'truncate', episode.title || '未命名剧集'))
      // 已发布的集标一个平台小圆点：侧栏只有 210px，徽章文字会把标题挤没
      if (episode.publishPlatform) {
        var tag = el('span', 'publish-dot shrink-0')
        tag.title = '已发布到 ' + episode.publishPlatform
        tag.setAttribute('aria-label', '已发布到 ' + episode.publishPlatform)
        row.appendChild(tag)
      }
      // 完备度：只有发布链接、还没分镜的集要标出来，不能让人以为已经做完
      var ready = (episode.shotCount || 0) > 0 || (episode.characterCount || 0) > 0
      if (!ready) {
        var gap = el('span', 'episode-gap shrink-0')
        gap.textContent = '待分镜'
        gap.title = episode.publishPlatform
          ? '这一集只有已发布的链接，还没有出场角色与分镜'
          : '这一集还没有出场角色与分镜'
        gap.setAttribute('aria-label', gap.title)
        row.appendChild(gap)
      }
      button.appendChild(el('span', 'project-dot'))
      button.appendChild(row)
      button.addEventListener('click', function () {
        state.episodeId = episode.id
        paintEpisodes()
        refreshShots()
        var picked = state.episodes.filter(function (e) { return e.id === state.episodeId })[0]
        if (picked && picked.videoId) showYouTube(picked.videoId)
        else clearStageEmbed()
      })
      list.appendChild(button)
    })
  }

  function paintShots() {
    var box = $('shot-list')
    if (!box) return
    clear(box)
    var episode = state.episodes.filter(function (e) { return e.id === state.episodeId })[0]
    $('shot-episode-title').textContent = episode ? episode.title : '本集镜头'
    if (!state.shots.length) {
      box.appendChild(el('p', 'text-2xs leading-relaxed text-ink-lo', '这一集还没有镜头。点「＋ 镜头」加一个。'))
      return
    }
    state.shots.forEach(function (shot) {
      var card = el('div', 'shot-card' + (shot.status === 'done' ? ' is-done' : ''))
      var head = el('div', 'flex items-center justify-between gap-2')
      var title = el('div', 'flex min-w-0 items-baseline gap-2')
      title.appendChild(el('span', 'text-[10px] font-semibold tabular-nums text-ink-dim', String(shot.number).padStart(2, '0')))
      title.appendChild(el('span', 'truncate text-sm font-medium text-ink', shot.title || '未命名镜头'))
      head.appendChild(title)
      head.appendChild(el('span', 'badge', shotStatusLabel(shot.status)))
      card.appendChild(head)
      if (shot.action) {
        card.appendChild(el('p', 'mt-1.5 text-2xs leading-relaxed text-ink-lo', shot.action))
      }
      if (shot.lines && shot.lines.length) {
        card.appendChild(el('p', 'mt-1 text-2xs leading-relaxed text-ink-dim', '旁白：' + shot.lines.join(' / ')))
      }
      var who = subjectName(shot.characterId) || '未选角色'
      var where = shot.sceneId ? (subjectName(shot.sceneId) || '场景已不在中台') : '未指定场景'
      card.appendChild(el('p', 'mt-1.5 text-2xs text-ink-mid', who + (shot.look ? ' · ' + shot.look : '') + ' · ' + where))
      var actions = el('div', 'mt-2.5 flex flex-wrap items-center gap-1.5')
      var busy = shot.status === 'shooting' || shot.status === 'interrupted' || state.shotBusy === shot.id
      var shoot = el('button', 'btn btn-secondary btn-sm', shot.clipAssetId ? '重新出镜' : '出镜')
      shoot.type = 'button'
      shoot.disabled = busy || !shot.characterId || !shot.action
      shoot.title = !shot.characterId ? '先选角色' : 'MiniMax H3 出一段镜头，占用套餐额度'
      shoot.addEventListener('click', function () { shootShot(shot) })
      actions.appendChild(shoot)
      var finish = el('button', 'btn btn-secondary btn-sm', '做成片')
      finish.type = 'button'
      finish.disabled = busy || !shot.clipAssetId
      finish.addEventListener('click', function () { finishShot(shot) })
      actions.appendChild(finish)
      var watchID = shot.assetId || shot.clipAssetId
      if (watchID) {
        var watch = el('button', 'btn btn-ghost btn-sm', shot.assetId ? '看成片' : '看素材')
        watch.type = 'button'
        watch.addEventListener('click', function () { loadAssets().then(function () { showVideo(watchID) }) })
        actions.appendChild(watch)
      }
      if (shot.status === 'interrupted') {
        card.appendChild(el('p', 'mt-2 text-2xs leading-relaxed text-warn', '上次出镜没有正常结束，中台可能已经收单。请先在中台核对任务，避免重复扣额度。'))
        var resolve = el('button', 'btn btn-secondary btn-sm', '已核对，放回可操作')
        resolve.type = 'button'
        resolve.addEventListener('click', function () {
          app().ResolveInterruptedShot(shot.id).then(refreshShots).catch(fail)
        })
        actions.appendChild(resolve)
      }
      card.appendChild(actions)
      if (state.shotBusy === shot.id && state.shotNote) {
        card.appendChild(el('p', 'mt-1.5 text-2xs text-accent', state.shotNote))
      }
      box.appendChild(card)
    })
  }

  function openEpisodeDialog2() {
    if (!state.projectId) {
      fail(new Error('先选一个项目'))
      return
    }
    $('new-episode-form').reset()
    var dialog = $('new-episode-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('ep-title').focus()
  }

  function applyShotMention() {
    // 动作里的「@角色名」自动选角：@夜惊鸿 → 角色下拉选中夜惊鸿，动作里去掉 @名。
    var action = ($('shot-action').value || '').trim()
    var m = action.match(/@([^@\s]+)/)
    if (!m) return
    var name = m[1]
    var subject = state.subjects.filter(function (s) { return s.kind === 'person' && s.name === name })[0]
    if (!subject) return
    $('shot-character').value = subject.id
    $('shot-action').value = action.replace('@' + name, '').trim()
    loadLooksFor(subject.id)
    var hint = $('new-shot-error')
    if (hint) hint.textContent = '已按 @' + name + ' 选角：' + subject.name + '；@名已从动作中移除'
  }

  function openShotDialog() {
    if (!state.episodeId) {
      fail(new Error('先选一集'))
      return
    }
    $('new-shot-form').reset()
    $('new-shot-error').textContent = ''
    fillSubjectSelect($('shot-character'), 'person', state.subjects.length ? '— 选角色 —' : '— 先绑定中台项目 —')
    fillSubjectSelect($('shot-scene'), 'scene', '不指定')
    fillLooks([])
    var dialog = $('new-shot-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('shot-title').focus()
  }

  function openImportDialog() {
    if (!state.projectId) {
      fail(new Error('先选一个项目'))
      return
    }
    $('import-episode-form').reset()
    $('import-episode-error').textContent = ''
    var dialog = $('import-episode-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('import-channel').focus()
  }

  function submitImportEpisodes(event) {
    event.preventDefault()
    var channel = ($('import-channel').value || '').trim()
    if (!channel) {
      $('import-episode-error').textContent = '请填写频道 id'
      return
    }
    app().ImportYouTubeEpisodes(state.projectId, channel).then(function (episodes) {
      $('import-episode-dialog').close()
      return refreshEpisodes().then(function () {
        $('run-hint').textContent = '已导入 ' + episodes.length + ' 集'
        $('run-hint').classList.remove('help-error')
      })
    }).catch(function (err) {
      $('import-episode-error').textContent = String(err && err.message ? err.message : err)
    })
  }

  // ── 素材模板 ─────────────────────────────────────────────
  //
  // 角色/场景的物料是成套的（三视图给建模、五视图给转面、定妆给换装）。
  // 模板把常用组合固化好，一键产出，不用每次手拼提示词。
  // ── 引导页 ───────────────────────────────────────────────
  //
  // 第一次进来（或条件不满足时）先给一张准备清单：MUSE 登录了吗、
  // 直连配了吗、要不要先建项目。用户知道自己缺什么，才知道下一步做什么。
  function showSetup(show) {
    var view = $('setup-view')
    if (!view) return
    view.classList.toggle('hidden', !show)
    // 只收起工作区内容，主区本身保持可见，否则引导页也跟着被隐藏
    var work = $('app-work')
    if (work) work.classList.toggle('hidden', show)
    if (show) paintSetup()
  }

  function paintSetup() {
    var box = $('setup-checks')
    var summary = $('setup-summary')
    clear(box)
    app().GetSetupState().then(function (state) {
      if (summary) summary.textContent = state.summary || ''
      state.checks.forEach(function (check) {
        var row = el('div', 'provider-option')
        var head = el('div', 'flex items-center justify-between gap-3')
        head.appendChild(el('span', 'text-sm font-medium text-ink', check.label))
        head.appendChild(el('span', 'badge', check.ready ? '就绪' : '待处理'))
        row.appendChild(head)
        row.appendChild(el('p', 'mt-1 text-2xs leading-relaxed text-ink-lo', check.detail || ''))
        if (!check.ready && check.action) {
          var actions = el('div', 'mt-2 flex flex-wrap items-center gap-2')
          if (check.key === 'museav') {
            var login = el('button', 'btn btn-secondary btn-sm', '打开登录')
            login.type = 'button'
            login.addEventListener('click', function () {
              app().OpenMuseavLogin().then(function () {
                if (summary) summary.textContent = '已在终端启动登录，请按提示在浏览器完成授权，然后点「重新检查」'
              }).catch(function (err) {
                if (summary) summary.textContent = '无法自动打开：' + String(err && err.message ? err.message : err)
              })
            })
            actions.appendChild(login)
          } else {
            var open = el('button', 'btn btn-secondary btn-sm', '去设置')
            open.type = 'button'
            open.addEventListener('click', function () { openAISettings() })
            actions.appendChild(open)
          }
          var again = el('button', 'btn btn-ghost btn-sm', '重新检查')
          again.type = 'button'
          again.addEventListener('click', paintSetup)
          actions.appendChild(again)
          row.appendChild(actions)
        }
        box.appendChild(row)
      })
    }).catch(function (err) {
      if (summary) summary.textContent = '检查失败：' + String(err && err.message ? err.message : err)
    })
  }

  // 从磁盘重建素材库：账本丢了或损坏时，media/ 目录里的文件还在。
  function rebuildAssets() {
    if (!state.projectId) {
      fail(new Error('先选一个项目'))
      return
    }
    if (!window.confirm('扫描本机素材目录，把没登记的文件补进素材库。继续？')) return
    app()
      .RebuildAssetsFromDisk(state.projectId)
      .then(function (assets) {
        if (!assets.length) {
          $('run-hint').textContent = '没有找到需要补登记的素材文件'
          return
        }
        $('run-hint').textContent = '补回 ' + assets.length + ' 个素材'
        return loadAssets()
      })
      .catch(fail)
  }

  function openTemplateDialog(kind) {
    state.templateKind = kind
    state.templateSubject = ''
    var list = $('template-list')
    clear(list)
    $('template-status').textContent = '正在读取模板…'
    var dialog = $('template-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    app().ListAssetTemplates(kind).then(function (templates) {
      $('template-status').textContent = ''
      if (!templates.length) {
        list.appendChild(el('p', 'text-2xs text-ink-lo', '没有可用模板'))
        return
      }
      // 选主体
      var subjectRow = el('div', 'flex flex-col gap-2')
      subjectRow.appendChild(el('span', 'label', kind === 'scene' ? '给哪个场景生成' : '给哪个角色生成'))
      var people = state.subjects.filter(function (s) { return s.kind === (kind === 'scene' ? 'scene' : 'person') })
      if (!people.length) {
        subjectRow.appendChild(el('p', 'text-2xs text-ink-lo', '还没有' + (kind === 'scene' ? '场景' : '角色') + '主体'))
        list.appendChild(subjectRow)
        return
      }
      var select = el('select', 'input input-md')
      people.forEach(function (subject) {
        var opt = el('option', '', subject.name)
        opt.value = subject.id
        select.appendChild(opt)
      })
      select.addEventListener('change', function () { state.templateSubject = select.value })
      state.templateSubject = people[0].id
      subjectRow.appendChild(select)
      list.appendChild(subjectRow)
      // 模板卡片
      templates.forEach(function (tpl) {
        var card = el('div', 'provider-option')
        var head = el('div', 'flex items-baseline justify-between gap-2')
        head.appendChild(el('span', 'text-sm font-medium text-ink', tpl.label))
        head.appendChild(el('span', 'text-2xs text-ink-lo', tpl.cost))
        card.appendChild(head)
        card.appendChild(el('p', 'mt-1 text-2xs leading-relaxed text-ink-lo', tpl.description))
        var run = el('button', 'btn btn-secondary btn-sm mt-2', '生成')
        run.type = 'button'
        run.addEventListener('click', function () { runTemplate(state.templateSubject, tpl.key) })
        card.appendChild(run)
        list.appendChild(card)
      })
    }).catch(function (err) {
      $('template-status').textContent = '读取模板失败：' + String(err && err.message ? err.message : err)
    })
  }

  function runTemplate(subjectID, templateKey) {
    if (!subjectID) {
      $('template-status').textContent = '先选一个主体'
      return
    }
    if (!window.confirm('按模板出图会联网并可能计费，确定继续？')) return
    $('template-status').textContent = '正在生成，可能要几分钟…'
    app().GenerateTemplate(subjectID, templateKey).then(function (names) {
      $('template-status').textContent = '已生成 ' + names.length + ' 张：' + names.join('、')
      return Promise.all([refreshSubjects(), refreshCharacters()])
    }).catch(function (err) {
      $('template-status').textContent = '生成未完成：' + String(err && err.message ? err.message : err)
      return refreshSubjects()
    })
  }

  function openSceneDialog() {
    var project = currentProject()
    if (!project || !project.workspaceId) {
      fail(new Error('这个项目还没绑定中台项目：先绑定，场景才知道建在哪'))
      return
    }
    $('new-scene-form').reset()
    var dialog = $('new-scene-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('scene-name').focus()
  }

  function submitNewEpisode(event) {
    event.preventDefault()
    engine()
      .CreateEpisode({
        ProjectID: state.projectId || '',
        Number: 0,
        Title: $('ep-title').value || '',
        Summary: $('ep-summary').value || '',
      })
      .then(function (episode) {
        $('new-episode-dialog').close()
        state.episodeId = episode.id
        return refreshEpisodes()
      })
      .catch(fail)
  }

  function submitNewShot(event) {
    event.preventDefault()
    var lines = ($('shot-lines').value || '').split('\n').map(function (l) { return l.trim() }).filter(Boolean)
    engine()
      .CreateShot({
        ProjectID: state.projectId || '',
        EpisodeID: state.episodeId || '',
        Title: $('shot-title').value || '',
        Action: $('shot-action').value || '',
        Lines: lines,
        CharacterID: $('shot-character').value || '',
        SceneID: $('shot-scene').value || '',
        Look: $('shot-look').value || '',
      })
      .then(function () {
        $('new-shot-dialog').close()
        return refreshShots()
      })
      .catch(fail)
  }

  function updateProjectKindButtons() {
    ;['series', 'clip'].forEach(function (kind) {
      // 新建对话框与引导页的两组类型按钮保持同一个选择
      ;['project-kind-', 'setup-kind-'].forEach(function (prefix) {
        var btn = $(prefix + kind)
        if (btn) btn.setAttribute('aria-checked', kind === state.projectKind ? 'true' : 'false')
      })
    })
  }

  function updateProviderButtons(provider) {
    ;['museav', 'direct'].forEach(function (key) {
      var btn = $('ai-provider-' + key)
      if (btn) btn.setAttribute('aria-checked', key === provider ? 'true' : 'false')
    })
    var direct = $('ai-direct-fields')
    if (direct) direct.classList.toggle('hidden', provider !== 'direct')
  }

  function applyProvider(provider) {
    updateProviderButtons(provider)
    app()
      .SetAIProvider(provider)
      .then(function (status) {
        var hint = $('ai-provider-status')
        if (hint) hint.textContent = status.notice || (status.ready ? '已就绪' : '尚未就绪')
      })
      .catch(function (err) {
        var hint = $('ai-provider-status')
        if (hint) hint.textContent = '切换失败：' + String(err && err.message ? err.message : err)
      })
  }

  function submitNewScene(event) {
    event.preventDefault()
    engine()
      .CreateProjectScene(state.projectId || '', $('scene-name').value || '', $('scene-desc').value || '')
      .then(function () {
        $('new-scene-dialog').close()
        return refreshSubjects()
      })
      .catch(fail)
  }

  function subjectName(id) {
    if (!id) return ''
    var hit = state.subjects.filter(function (s) { return s.id === id })[0]
    return hit ? hit.name : ''
  }

  function shootShot(shot) {
    if (state.shotBusy) return
    if (!window.confirm('用 MiniMax H3 为「' + (shot.title || '镜头') + '」出一段镜头，会占用套餐额度，约 1–5 分钟。继续？')) return
    runShot(shot, '正在出镜…', function () { return app().ShootShot(shot.id) })
  }

  function finishShot(shot) {
    if (state.shotBusy) return
    runShot(shot, '正在本机配音与合成…', function () { return app().FinishShot(shot.id, true) })
  }

  function runShot(shot, note, call) {
    state.shotBusy = shot.id
    state.shotNote = note
    paintShots()
    call().then(function (saved) {
      state.shotBusy = ''
      state.shotNote = ''
      return refreshShots().then(function () {
        var id = saved && (saved.assetId || saved.clipAssetId)
        if (id) return loadAssets().then(function () { showVideo(id) })
      })
    }).catch(function (err) {
      state.shotBusy = ''
      state.shotNote = ''
      refreshShots()
      fail(err)
    })
  }

  function fillSubjectSelect(select, kind, emptyLabel) {
    clear(select)
    var none = el('option', '', emptyLabel)
    none.value = ''
    select.appendChild(none)
    state.subjects.filter(function (s) { return s.kind === kind }).forEach(function (s) {
      var opt = el('option', '', s.name)
      opt.value = s.id
      select.appendChild(opt)
    })
  }

  // 装扮只能从角色名下的定妆稿里选：手填的名字对不上定妆稿，就会退回默认那套。
  function fillLooks(looks) {
    var select = $('shot-look')
    clear(select)
    var def = el('option', '', looks.length ? '默认' : '— 先选角色 —')
    def.value = ''
    select.appendChild(def)
    looks.forEach(function (look) {
      if (look === '默认') return
      var opt = el('option', '', look)
      opt.value = look
      select.appendChild(opt)
    })
    select.disabled = looks.length < 2
  }

  function loadLooksFor(characterID) {
    fillLooks([])
    if (!characterID) return
    state.looksFor = characterID
    if ($('shot-look').firstChild) $('shot-look').firstChild.textContent = '读取定妆稿…'
    engine().GetCharacter(characterID).then(function (c) {
      if (state.looksFor !== characterID) return
      var looks = (c && c.looks) || []
      fillLooks(looks.length ? looks : ['默认'])
    }).catch(function () {
      if (state.looksFor === characterID) fillLooks(['默认'])
    })
  }

  function shotStatusLabel(status) {
    if (status === 'done') return '已成片'
    if (status === 'shot') return '已出镜'
    if (status === 'shooting') return '出镜中'
    if (status === 'interrupted') return '待核对'
    return '待拍'
  }

  // ── 角色库 / 场景库 ─────────────────────────────────────
  //
  // 30 个角色、十几个场景，网格 + 搜索才找得动；列表一页放不下几个。
  // 角色卡和场景卡都从同一份主体表来，只按 kind 分开。
  function currentProject() {
    return state.projects.filter(function (p) { return p.id === state.projectId })[0] || null
  }

  function refreshSubjects() {
    var project = currentProject()
    state.subjectsError = ''
    paintBinding()
    if (!project || !project.workspaceId) {
      state.subjects = []
      state.subjectsError = project ? '这个项目还没绑定中台项目，角色和场景不知道该从哪读。点顶部「绑定中台项目」。' : '先选一个项目。'
      paintCast()
      paintScenes()
      return Promise.resolve()
    }
    var projectID = project.id
    return app()
      .ListProjectSubjects(projectID)
      .then(function (subjects) {
        if (projectID !== state.projectId) return
        state.subjects = subjects || []
        paintScenes()
        paintShots()
        // 头像一次批量返回（本地缓存优先），不再逐角色打网络
        return app().ListCharacterPortraits(projectID).then(function (portraits) {
          if (projectID !== state.projectId) return
          state.portraits = portraits || []
          paintCast()
        }).catch(function () { state.portraits = []; paintCast() })
      })
      .catch(function (err) {
        if (projectID !== state.projectId) return
        state.subjects = []
        state.subjectsError = '读不到中台角色：' + (err && err.message ? err.message : err)
        paintCast()
        paintScenes()
      })
  }

  function paintBinding() {
    var project = currentProject()
    var btn = $('btn-bind-workspace')
    if (!btn) return
    btn.textContent = project && project.workspaceName ? '中台：' + project.workspaceName
      : project && project.workspaceId ? '中台：已绑定' : '绑定中台项目'
    btn.disabled = !project
  }

  function openBindDialog() {
    var project = currentProject()
    if (!project) { fail(new Error('先选一个项目')); return }
    var select = $('bind-workspace-select')
    var err = $('bind-workspace-error')
    clear(select)
    err.textContent = '正在读取中台项目…'
    var dialog = $('bind-workspace-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    app().ListWorkspaces().then(function (rows) {
      state.workspaces = rows || []
      err.textContent = rows && rows.length ? '' : '这个账号下没有中台项目。'
      ;(rows || []).forEach(function (w) {
        var opt = el('option', '', w.name || w.id)
        opt.value = w.id
        if (w.id === project.workspaceId) opt.selected = true
        select.appendChild(opt)
      })
    }).catch(function (e) {
      err.textContent = '读不到中台项目：' + (e && e.message ? e.message : e)
    })
  }

  function submitBind(event) {
    event.preventDefault()
    var project = currentProject()
    var workspaceID = $('bind-workspace-select').value
    if (!project || !workspaceID) return
    app().BindProjectWorkspace(project.id, workspaceID).then(function (saved) {
      project.workspaceId = saved.workspaceId
      project.workspaceName = saved.workspaceName || ''
      $('bind-workspace-dialog').close()
      return refreshSubjects()
    }).catch(function (e) {
      $('bind-workspace-error').textContent = String(e && e.message ? e.message : e)
    })
  }

  function people() {
    return state.subjects.filter(function (s) { return s.kind === 'person' })
  }

  function scenes() {
    return state.subjects.filter(function (s) { return s.kind === 'scene' })
  }

  function paintScenes() {
    var grid = $('scene-grid')
    var empty = $('scene-empty')
    clear(grid)
    var list = scenes()
    $('scene-count').textContent = list.length + ' 个'
    if (state.subjectsError) {
      empty.textContent = state.subjectsError
      return
    }
    if (!list.length) {
      empty.textContent = '还没有场景。新建一个场景主体（kind=scene），给参考图和画面描述。'
      return
    }
    empty.textContent = ''
    list.forEach(function (subject) {
      var card = el('div', 'character-card')
      var head = el('div', 'character-head')
      var left = el('div', 'min-w-0')
      left.appendChild(el('div', 'character-name', subject.name || '未命名场景'))
      head.appendChild(left)
      head.appendChild(el('span', 'badge', (subject.asset_count || 0) + ' 图'))
      card.appendChild(head)
      var preview = el('div', 'mt-3 overflow-hidden rounded-md border border-line bg-paper')
      var image = el('img', 'block w-full object-cover')
      image.style.aspectRatio = '16 / 9'
      image.alt = (subject.name || '场景') + ' · 标准参考图'
      image.loading = 'lazy'
      preview.appendChild(image)
      var note = el('p', 'mt-2 text-2xs text-ink-lo', '正在读取参考图…')
      card.appendChild(preview)
      card.appendChild(note)
      card.appendChild(el('p', 'mt-2 text-2xs leading-relaxed text-ink-lo', (subject.traits || {})['画面描述'] || ''))
      var projectID = state.projectId
      app().SceneReferenceURL(projectID, subject.id).then(function (url) {
        if (projectID !== state.projectId || !card.isConnected) return
        image.onload = function () { note.textContent = '出镜时使用这张图作为场景参考' }
        image.onerror = function () { note.textContent = '参考图加载失败，请检查网络' }
        image.src = url
      }).catch(function (err) {
        if (projectID !== state.projectId || !card.isConnected) return
        preview.classList.add('hidden')
        note.textContent = String(err && err.message ? err.message : err)
      })
      grid.appendChild(card)
    })
  }

  function refreshCharacters() {
    // 走 App 层而不是 Engine 层：App 层是给界面用的薄封装，
    // Engine 层的方法签名会随内部实现变（带 ctx 之类），界面不该依赖它。
    return app()
      .ListCharacters('')
      .then(function (characters) {
        state.characters = characters || []
        paintCharacters()
      })
      .catch(function (err) {
        // 中台没登录或不可用不该让整个界面报错 —— 只在角色区说清楚。
        state.characters = []
        paintCharacters()
        var empty = $('character-empty')
        empty.classList.remove('hidden')
        empty.textContent = '读不到角色：' + (err && err.message ? err.message : err)
      })
  }

  function openCharacterDialog() {
    var dialog = $('character-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('ch-name').focus()
  }

  function closeCharacterDialog() {
    var dialog = $('character-dialog')
    if (dialog.close) dialog.close()
    else dialog.removeAttribute('open')
  }

  function characterTraits() {
    return {
      发型: ($('ch-trait-hair').value || '').trim(),
      脸型: ($('ch-trait-face').value || '').trim(),
      肤色: ($('ch-trait-skin').value || '').trim(),
      体型: ($('ch-trait-body').value || '').trim(),
    }
  }

  function pickFace() {
    app()
      .PickFaceImage()
      .then(function (path) {
        if (!path) return
        state.characterFace = path
        $('ch-face-name').textContent = path.split('/').pop()
      })
      .catch(fail)
  }

  function createCharacter(event) {
    event.preventDefault()
    if (state.characterBusy) return
    var name = ($('ch-name').value || '').trim()
    if (!name) { characterHint('角色名不能为空', true); return }
    if (!state.characterFace) { characterHint('先选一张人脸照片', true); return }
    var traits = characterTraits()
    var missing = Object.keys(traits).filter(function (key) { return !traits[key] })
    if (missing.length) {
      characterHint('体貌还缺：' + missing.join('、'), true)
      return
    }

    state.characterBusy = true
    $('btn-create-character').disabled = true
    characterHint('正在中台建角色并生成五视图，这一步会联网计费，请稍候…', false)

    app()
      .CreateCharacter({
        projectId: state.projectId || '',
        workspace: '',
        name: name,
        persona: state.characterPersona || 'real',
        traits: traits,
        facePath: state.characterFace,
        outfit: ($('ch-outfit').value || '').trim(),
        ratio: '3:4',
      })
      .then(function (result) {
        state.characterBusy = false
        $('btn-create-character').disabled = false
        var character = result && result.character
        if (character && character.complete) {
          characterHint('角色建好了，可以出片了。', false)
          closeCharacterDialog()
        } else {
          var gap = character && character.missing && character.missing.length
            ? character.missing.join('、')
            : '（未知原因）'
          characterHint('角色还差：' + gap, true)
        }
        return Promise.all([refreshCharacters(), refreshSubjects()])
      })
      .catch(function (err) {
        state.characterBusy = false
        $('btn-create-character').disabled = false
        characterHint(err && err.message ? err.message : String(err), true)
      })
  }

  function characterHint(text, isError) {
    var hint = $('character-hint')
    hint.textContent = text
    if (isError) hint.classList.add('help-error')
    else hint.classList.remove('help-error')
  }

  function fail(err) {
    console.error(err)
    $('run-hint').textContent = '出错了：' + (err && err.message ? err.message : err)
    $('run-hint').classList.add('help-error')
  }

  // ── 状态条 ────────────────────────────────────────────
  function paintStatus(status) {
    var dot = $('engine-dot')
    var text = $('engine-status')
    if (!status || !status.ready) {
      dot.className = 'h-1.5 w-1.5 rounded-full bg-err'
      text.textContent = status && status.note ? status.note : '工作台未就绪'
      return
    }
    dot.className = 'h-1.5 w-1.5 rounded-full bg-ok'
    text.textContent = '本地工作台已就绪'
  }

  function paintVoiceHint() {
    var channel = state.voiceChannels.filter(function (c) {
      return c.id === state.voiceBackend
    })[0]
    if (!channel) return
    var map = {
      'local-offline': '配音在本机做，不花钱',
      'cloud-paid': '配音走云端，按该渠道计费',
      'free-online': '配音免费，需要联网',
    }
    $('run-hint').textContent = channel.ready ? (map[channel.origin] || channel.origin || '') : (channel.note || '该语音通道暂不可用')
    $('run-hint').classList.remove('help-error')
  }

  function paintLayout() {
    var layout = currentLayout()
    $('layout-badge').textContent = layout
      ? layout.label
      : '—'
    $('preview-meta').textContent = layout ? layout.width + ' × ' + layout.height : '—'
  }

  function currentLayout() {
    for (var i = 0; i < state.layouts.length; i++) {
      if (state.layouts[i].ratio === state.ratio) return state.layouts[i]
    }
    return state.layouts[0]
  }

  // ── 项目 ──────────────────────────────────────────────
  function refreshProjects(selectID) {
    return engine()
      .ListProjects()
      .then(function (projects) {
        state.projects = projects || []
        var targetID = selectID || state.projectId || (state.projects[0] && state.projects[0].id) || ''
        if (targetID !== state.projectId) switchProject(targetID)
        // 标签按当前项目类型生成：等 projectId 就位后再渲染
        renderWorkspaceTabs()
        renderProjects()
        if (!selects.project) {
          selects.project = window.ReelSelect.create($('project-select'), {
            items: projectItems(),
            value: state.projectId,
            placeholder: '还没有项目',
            onChange: function (value) {
              switchProject(value)
            },
          })
        } else {
          selects.project.setItems(projectItems(), state.projectId)
        }
        return loadAssets()
      })
      .catch(fail)
  }

  function projectItems() {
    return state.projects.map(function (p) {
      return { value: p.id, label: p.name }
    })
  }

  function renderProjects() {
    var list = $('project-list')
    clear(list)
    if (!state.projects.length) {
      var empty = el('p', 'px-2.5 py-2 text-2xs leading-relaxed text-ink-lo', '还没有项目。点上面的 ＋ 建一个。')
      list.appendChild(empty)
      return
    }
    state.projects.forEach(function (project) {
      var item = el('button', 'project-item')
      if (project.id === state.projectId) {
        item.classList.add('is-active')
        item.setAttribute('aria-current', 'true')
      }
      item.appendChild(el('span', 'project-dot'))
      var text = el('span', 'min-w-0 flex-1')
      text.appendChild(el('span', 'block truncate', project.name))
      // 标识数据来源：绑定了中台显示「中台」，否则显示「本地」
      var badge = el('span', 'badge mt-0.5 inline-block')
      badge.textContent = project.workspaceId ? '中台' : '本地'
      text.appendChild(badge)
      item.appendChild(text)
      item.addEventListener('click', function () {
        if (selects.project) selects.project.pick(project.id)
        else switchProject(project.id)
      })
      // 删除：只对非当前项目提供；删除本地数据不可恢复，先确认。
      var del = el('button', 'btn btn-ghost btn-icon text-xs', '×')
      del.setAttribute('aria-label', '删除项目 ' + project.name)
      del.title = '删除本地项目（素材一并删除，不可恢复）'
      del.addEventListener('click', function (event) {
        event.stopPropagation()
        var msg = '确定删除项目「' + project.name + '」？\n\n它会连同本项目的本地素材一起删除，无法恢复。\n中台素材不受影响。'
        if (!window.confirm(msg)) return
        app().DeleteProject(project.id).then(function () {
          if (state.projectId === project.id) state.projectId = ''
          return refreshProjects()
        }).catch(fail)
      })
      item.appendChild(del)
      list.appendChild(item)
    })
  }

  function switchProject(projectID) {
    // 有项目可进了，引导页让位给工作台
    if (projectID) showSetup(false)
    if (state.projectId === projectID) return
    if (state.projectId) {
      state.drafts[state.projectId] = {
        title: $('f-title').value,
        subtitle: $('f-subtitle').value,
        lines: $('f-lines').value,
        ratio: state.ratio,
        selectedAsset: state.selectedAsset,
        product: productDraft(),
        prompt: $('ai-prompt').value,
        code: $('f-code').value,
        mode: state.mode,
        motion: state.motion,
        transition: state.transition,
        pause: $('f-pause').value,
        planId: state.planId,
      }
    }
    stopPolling()
    state.projectId = projectID
    var draft = state.drafts[projectID] || {}
    $('f-title').value = draft.title || ''
    $('f-subtitle').value = draft.subtitle || ''
    $('f-lines').value = draft.lines || ''
    $('ai-prompt').value = draft.prompt || ''
    $('f-code').value = draft.code || ''
    $('f-pause').value = draft.pause || '0.4'
    state.motion = draft.motion || 'gentle'
    state.transition = draft.transition || 'none'
    if (selects.transition) selects.transition.setItems([{value: 'none', label: '硬切'}, {value: 'fade', label: '淡入淡出'}], state.transition)
    state.planId = draft.planId || ''
    if (selects.motion) selects.motion.setItems([{value: 'none', label: '静态画面'}, {value: 'gentle', label: '轻柔运镜'}], state.motion)
    state.mode = draft.mode || 'form'
    $('form-editor').classList.toggle('hidden', state.mode !== 'form')
    $('code-editor').classList.toggle('hidden', state.mode !== 'code')
    $('mode-form').setAttribute('aria-pressed', state.mode === 'form' ? 'true' : 'false')
    $('mode-code').setAttribute('aria-pressed', state.mode === 'code' ? 'true' : 'false')
    paintLineCount()
    state.ratio = draft.ratio || '9:16'
    syncRatioSelects()
    paintLayout()
    paintVoiceHint()
    state.selectedAsset = draft.selectedAsset || ''
    restoreProductDraft(draft.product || {})
    state.assets = []
    state.videos = []
    state.videoId = ''
    renderVideos()
    state.job = null
    state.jobs = []
    state.inspectedJob = null
    renderJobs()
    setRunning(false)
    renderProjects()
    // 两类项目的界面不同，切项目必须跟着换，否则短视频项目会停在短剧页面
    renderWorkspaceTabs()
    clearStageEmbed()
    renderSteps()
    paintStage()
    loadAssets()
    // 换项目要把剧集/镜头/角色库一起换掉 —— 上一部戏的集数留在侧栏是错的
    state.episodeId = ''
    refreshEpisodes()
    refreshSubjects()
    restoreProjectJob(projectID)
  }

  function restoreProjectJob(projectID) {
    if (!projectID) return
    engine().ListJobs().then(function (jobs) {
      if (state.projectId !== projectID || state.job) return
      state.jobs = (jobs || []).filter(function (item) { return item.projectId === projectID })
      renderJobs()
      var job = state.jobs[0]
      if (!job) return
      state.job = job
      renderSteps()
      if (job.status === 'queued' || job.status === 'running') {
        setRunning(true)
        startPolling()
      }
    }).catch(fail)
  }

  // ── 素材 ──────────────────────────────────────────────
  function isRealFaceName(name) {
    return /真人参考|脸部参考|真人|脸参考|发参考|发型参考|妆造参考|妆参考|face|photo/i.test(name || '')
  }

  // 画面素材只放「能当画面用的图」：定妆立绘、场景参考等。
  //
  // 兵器与道具、三视图拼图、真人参考都不是画面素材 ——
  // 它们分别属于角色详情里的兵器区与真人参考区。
  // （分类规则见 docs/asset-classification.md）
  function isSceneMaterial(name) {
    if (isRealFaceName(name)) return false
    // 兵器与道具不是画面素材（它们在角色详情的兵器区）
    if (/武器|兵器|面具|枪|剑|刀|弓|笛|锤|鞭|匕|枷/.test(name) && !/三视图|定妆|设定/.test(name)) return false
    if (/场景参考|场景|画面/.test(name)) return true
    if (/定妆|立绘/.test(name)) return true
    return false
  }

  function loadAssets() {
    if (!state.projectId) {
      state.assets = []
      renderAssets()
      return Promise.resolve()
    }
    var projectID = state.projectId
    return engine()
      .ListAssets(projectID)
      .then(function (assets) {
        if (projectID !== state.projectId) return
        state.videos = (assets || []).filter(function (asset) { return asset.mime === 'video/mp4' })
        renderVideos()
        renderAudios((assets || []).filter(function (asset) { return (asset.mime || '').indexOf('audio/') === 0 }))
        // 画面素材只收能当画面的图：真人参考、兵器、三视图拼图都不算
        //（见 docs/asset-classification.md，它们各有各的位置）
        state.assets = (assets || []).filter(function (asset) {
          // 短视频项目里导入的图都是用户自己选的商品/人物图，名字不归分类规则管，全部显示
          return (asset.mime || '').indexOf('image/') === 0 && (projectKind() === 'clip' || isSceneMaterial(asset.name))
        })
        if (state.selectedAsset && !findAsset(state.selectedAsset)) state.selectedAsset = ''
        state.pickedImages = state.pickedImages.filter(findAsset)
        renderFilmClips()
        renderAssets()
      })
      .catch(fail)
  }

  // 配乐只列不是配音的音频：每做一条片子会多出好几条逐句配音，混在一起没法选
  function bgmItems() {
    return [{ value: '', label: '不用音乐' }].concat(state.audios.filter(function (a) {
      return !a.voiceBackend && !a.persona && a.source !== 'VoxFlow'
    }).map(function (a) { return { value: a.id, label: a.name || '音频' } }))
  }

  function setBGM(value) {
    state.bgmId = value
    syncBGM()
  }

  function syncBGM() {
    var items = bgmItems()
    if (!items.some(function (i) { return i.value === state.bgmId })) state.bgmId = ''
    if (selects.bgm) selects.bgm.setItems(items, state.bgmId)
    if (selects.filmBgm) selects.filmBgm.setItems(items, state.bgmId)
  }

  function renderAudios(audios) {
    state.audios = audios
    syncBGM()
    var box = $('audio-list')
    clear(box)
    $('audio-panel').classList.toggle('hidden', !audios.length)
    $('audio-count').textContent = audios.length + ' 条'
    audios.slice().reverse().forEach(function (asset) {
      var row = el('div')
      // 配音素材的名字多半是编号，念的那句话更好认
      row.appendChild(el('p', 'mb-1 truncate text-2xs text-ink-mid', asset.prompt || asset.name || '声音'))
      var player = el('audio', 'h-8 w-full')
      player.controls = true
      player.preload = 'none'
      player.src = '/media/' + asset.id
      player.setAttribute('aria-label', asset.prompt || asset.name || '声音')
      row.appendChild(player)
      box.appendChild(row)
    })
  }

  function renderVideos() {
    var list = $('video-list')
    clear(list)
    // 逐句备的零散镜头在「逐句看画面」里，不算成片
    var films = projectKind() === 'series' ? state.videos : state.videos.filter(function (a) { return !a.clipLine && a.source !== 'Pexels' && a.source !== 'Gemini' })
    if (!films.length) {
      list.appendChild(el('p', 'text-2xs text-ink-lo', '还没有成片。'))
      return
    }
    films.slice().reverse().forEach(function (asset) {
      var button = el('button', 'project-item', asset.name || '成片')
      button.type = 'button'
      button.addEventListener('click', function () { showVideo(asset.id) })
      // 出镜素材还不是成片：旁边给一个「做成片」，加旁白、混声音。
      // 本机合成的成片同样可以重混加旁白 —— MakeEpisode 只要求一条视频素材。
      // museav = 中台出的镜素材；muse-tv = 本机合成的成片（可再配音重混）
      if (projectKind() === 'series' && (asset.source === 'museav' || asset.source === 'muse-tv')) {
        var row = el('div', 'flex items-center gap-1')
        button.classList.add('min-w-0', 'flex-1')
        row.appendChild(button)
        var make = el('button', 'btn btn-ghost btn-sm shrink-0', '做成片')
        make.type = 'button'
        make.addEventListener('click', function () { openEpisodeDialog(asset) })
        row.appendChild(make)
        list.appendChild(row)
        return
      }
      list.appendChild(button)
    })
  }

  function openEpisodeDialog(asset) {
    state.episodeClip = asset
    $('episode-dialog-title').textContent = '做成片：' + (asset.name || '出镜素材')
    $('episode-hint').textContent = ''
    $('episode-hint').classList.remove('help-error')
    var dialog = $('episode-dialog')
    if (dialog.showModal) dialog.showModal()
    else dialog.setAttribute('open', 'open')
    $('episode-lines').focus()
  }

  function submitEpisode(event) {
    event.preventDefault()
    if (state.episodeBusy || !state.episodeClip) return
    var lines = ($('episode-lines').value || '').split('\n').map(function (l) { return l.trim() }).filter(Boolean)
    state.episodeBusy = true
    $('btn-submit-episode').disabled = true
    $('episode-hint').classList.remove('help-error')
    $('episode-hint').textContent = '正在本机配音与合成…'
    app()
      .MakeEpisode({
        ProjectID: state.projectId || '',
        ClipAssetID: state.episodeClip.id,
        Lines: lines,
        KeepAmbient: $('episode-ambient').checked,
      })
      .then(function (asset) {
        state.episodeBusy = false
        $('btn-submit-episode').disabled = false
        // 收尾：关对话框、清提示。进度事件可能晚一步到，得先把忙碌标记撤掉，
        // 否则「正在合成成片…」会留在已关的对话框上。
        $('episode-dialog').close()
        $('episode-hint').textContent = ''
        state.episodeClip = null
        return loadAssets().then(function () { if (asset && asset.id) showVideo(asset.id) })
      })
      .catch(function (err) {
        state.episodeBusy = false
        $('btn-submit-episode').disabled = false
        $('episode-hint').classList.add('help-error')
        $('episode-hint').textContent = String(err && err.message ? err.message : err)
      })
  }

  function findAsset(id) {
    for (var i = 0; i < state.assets.length; i++) {
      if (state.assets[i].id === id) return state.assets[i]
    }
    return null
  }

  function renderAssets() {
    var grid = $('asset-grid')
    var empty = $('asset-empty')
    clear(grid)
    var pgrid = $('product-asset-grid')
    var pempty = $('product-asset-empty')
    if (pgrid) clear(pgrid)
    if (!state.assets.length) {
      empty.classList.remove('hidden')
      if (pempty) pempty.classList.remove('hidden')
      $('asset-selected').textContent = '未选择'
      $('btn-view-image').classList.add('hidden')
      return
    }
    if (pempty) pempty.classList.add('hidden')
    empty.classList.add('hidden')
    state.assets.forEach(function (asset) {
      var cell = el('button', 'asset-cell')
      if (asset.id === state.selectedAsset) cell.classList.add('is-selected')
      cell.setAttribute('aria-pressed', asset.id === state.selectedAsset ? 'true' : 'false')
      cell.setAttribute('aria-label', asset.name || '图片素材')
      var img = el('img')
      img.src = '/media/' + asset.id
      img.alt = asset.name
      cell.appendChild(img)
      if (asset.width && asset.height) {
        cell.appendChild(el('span', 'asset-cell-badge', asset.width + '×' + asset.height))
      }
      cell.addEventListener('click', function () {
        state.selectedAsset = asset.id === state.selectedAsset ? '' : asset.id
        renderAssets()
        paintStage()
      })
      grid.appendChild(cell)
      // 短视频视图的素材面板用同一份格子
      if (pgrid) {
        var clone = cell.cloneNode(true)
        var order = state.pickedImages.indexOf(asset.id)
        clone.classList.toggle('is-selected', order >= 0)
        clone.setAttribute('aria-pressed', order >= 0 ? 'true' : 'false')
        if (order >= 0) clone.appendChild(el('span', 'asset-cell-order', String(order + 1)))
        clone.addEventListener('click', function () { togglePicked(asset.id) })
        pgrid.appendChild(clone)
      }
    })
    var selected = findAsset(state.selectedAsset)
    $('btn-view-image').classList.toggle('hidden', !selected)
    $('asset-selected').textContent = selected ? selected.name : '未选择'
  }

  function pickImages() {
    if (!state.projectId) {
      $('run-hint').textContent = '先建一个项目，再导入素材。'
      $('run-hint').classList.add('help-error')
      return
    }
    app()
      .PickImages(state.projectId)
      .then(function () {
        return loadAssets()
      })
      .catch(fail)
  }

  // ── 画面台 ────────────────────────────────────────────
  function paintStage() {
    state.stageMedia = null
    var video = $('stage-video')
    video.pause()
    video.classList.add('hidden')
    $('stage-image').classList.add('hidden')
    $('btn-export').classList.add('hidden')
    $('stage-note').textContent = '画面示意 · 最终以成片为准'
    var canvas = $('stage-canvas')
    canvas.classList.remove('hidden')
    var layout = currentLayout()
    var title = ($('f-title').value || '').trim()
    var subtitle = ($('f-subtitle').value || '').trim()
    var lines = splitLines($('f-lines').value)
    var caption = lines.length ? lines[0] : ''
    var asset = findAsset(state.selectedAsset)
    var imageURL = asset ? '/media/' + asset.id : ''

    if (!layout || layout.ratio === '9:16') {
      canvas.className = 'stage-canvas mp'
      canvas.innerHTML =
        '<img class="mp-scene" src="' + imageURL + '" alt="" />' +
        '<div class="mp-shade"></div>' +
        '<div class="mp-bar">' +
        '<span class="mp-tag">' + escapeHTML(subtitle) + '</span>' +
        '<h3 class="mp-title">' + escapeHTML(title) + '</h3>' +
        '</div>' +
        '<div class="mp-caption"><p>' + escapeHTML(caption) + '</p></div>' +
        '<div class="mp-foot"></div>'
    } else {
      canvas.className = 'stage-canvas ml'
      canvas.innerHTML =
        '<div class="ml-arc ml-arc-tl"></div>' +
        '<div class="ml-arc ml-arc-br"></div>' +
        '<div class="ml-pic"><img src="' + imageURL + '" alt="" /></div>' +
        '<div class="ml-panel">' +
        '<div class="ml-title">' + escapeHTML(title) + '</div>' +
        '<div class="ml-subtitle">' + escapeHTML(subtitle) + '</div>' +
        '<div class="ml-caption">' + escapeHTML(caption) + '</div>' +
        '<div class="ml-foot"></div>' +
        '</div>'
    }
    layoutStage()
  }

  // 画面台按成片尺寸排版，再整体缩放到面板宽度 —— 比例与成片一致。
  function layoutStage() {
    var canvas = $('stage-canvas')
    var wrap = $('stage-wrap')
    var portrait = canvas.classList.contains('mp')
    var cw = portrait ? 1080 : 1920
    var ch = portrait ? 1920 : 1080
    // 看真实视频/原图时跟着素材本身的比例走：H3 出的是 1344×768 横版，
    // 塞进竖版框里人物只剩一条，看不清脸也看不清镜头。
    if (state.stageMedia && state.stageMedia.w && state.stageMedia.h) {
      cw = state.stageMedia.w
      ch = state.stageMedia.h
    }
    // 已发布的剧集是横屏作品，按 16:9 给位，别缩成窄条。
    var embed = $('stage-youtube')
    if (embed && !embed.classList.contains('hidden')) {
      cw = 1920
      ch = 1080
      portrait = false
    }

    // 可用宽度取「画面面板」这一栏，而不是 stage-wrap 的父容器 ——
    // 父容器宽度由画面本身决定，拿它算会自我循环（画面永远只有 250px）。
    var panel = wrap.closest('.panel')
    var available = panel ? panel.clientWidth - 40 : wrap.parentElement.clientWidth
    if (available < 160) available = wrap.parentElement.clientWidth || 320
    // 竖版成片允许高一些；横屏（成片/已发布剧集）按宽度走，高度不额外压。
    var maxHeight = portrait ? 460 : Math.round(available * 0.62)
    var scale = Math.min(available / cw, maxHeight / ch)
    if (!isFinite(scale) || scale <= 0) scale = 0.2

    state.stageScale = scale
    canvas.style.transform = 'scale(' + scale + ')'
    wrap.style.width = Math.round(cw * scale) + 'px'
    wrap.style.height = Math.round(ch * scale) + 'px'
  }

  function splitLines(text) {
    var out = []
    String(text || '')
      .split('\n')
      .forEach(function (line) {
        var t = line.trim()
        if (t) out.push(t)
      })
    return out
  }

  function escapeHTML(text) {
    return String(text === undefined || text === null ? '' : text)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
  }

  function paintLineCount() {
    var lines = splitLines($('f-lines').value)
    $('lines-count').textContent = lines.length + ' / 8 句'
  }

  // ── 跑任务 ────────────────────────────────────────────
  function isMain() { return state.clipMode === 'image' || state.clipMode === 'talk' }
  function usesClips() { return isMain() && (state.visual === 'stock' || state.visual === 'shot') }

  function submit() {
    if (state.mode === 'code') {
      try { applyPlan(validatePlan(JSON.parse($('f-code').value))) } catch (err) { fail(err); return }
    }
    var lines = splitLines($('f-lines').value)
    if (!state.projectId) return hintError('先建一个项目。')
    if (state.clipMode === 'recommendation' && !$('repo-url').value.trim()) return hintError('先填 GitHub 项目地址。', 'repo-url')
    if (!lines.length) return hintError('先写几句文案，或者在最上面让 AI 帮你写。', 'f-lines')
    var channel = state.voiceChannels.filter(function (item) { return item.id === state.voiceBackend })[0]
    if (!channel || !channel.ready) return hintError(channel && channel.note ? channel.note : '当前语音通道不可用。')
    var pause = Number($('f-pause').value)
    if (!Number.isFinite(pause) || pause < 0 || pause > 2) return hintError('句间停顿须在 0 到 2 秒之间。', 'f-pause')
    $('run-hint').classList.remove('help-error')
    var projectID = state.projectId
    refreshVisuals().then(function (ids) {
      if (state.projectId !== projectID) return
      // 画面没备齐就先备画面，给人看过再合成：画面不对时不会白合成一条
      if (visualsMissing(lines, ids)) return prepareVisuals(lines)
      compose(lines, ids, pause)
    })
  }

  function visualsMissing(lines, ids) {
    return isMain() && state.visual !== 'own' && (!lines.length || ids.length !== lines.length || !ids.every(Boolean))
  }

  function prepareVisuals(lines) {
    var input = state.visual === 'ai'
      ? { kind: 'line-images', look: state.clipMode, title: $('f-title').value.trim(), ratio: lineImageRatio(), lines: lines }
      : { kind: state.visual === 'stock' ? 'stock-clips' : 'line-shots', ratio: state.ratio, lines: lines }
    // 配图用完整的开工检查（文案、配音、渲染一起看），免得画完图才发现做不了
    var check = state.visual === 'ai' ? filmInput(lines, [], 0.4) : input
    if (state.visual === 'ai') check.autoImages = true
    checkThen(check, function () { state.acceptedCopy = copyKey(); submitJob(input) })
  }

  function copyKey() { return [state.projectId, $('f-title').value, $('f-lines').value].join('\n') }

  function filmInput(lines, images, pause) {
    var layout = currentLayout()
    return {
      kind: { talk: 'talk', recommendation: 'recommendation' }[state.clipMode] || 'product',
      style: state.clipMode === 'talk' ? state.talkStyle : '',
      source: state.clipMode === 'talk' ? $('f-source').value.trim() : '',
      repoUrl: state.clipMode === 'recommendation' ? $('repo-url').value.trim() : '',
      bgmId: state.bgmId,
      title: $('f-title').value.trim(),
      subtitle: $('f-subtitle').value.trim(),
      ratio: state.ratio,
      lines: lines,
      voiceBackend: state.voiceBackend,
      template: layout ? layout.template : '',
      width: layout ? layout.width : 1080,
      height: layout ? layout.height : 1920,
      assetIds: images,
      prompt: $('ai-prompt').value.trim(),
      planId: state.planId,
      editingMode: state.mode,
      settings: { pause: pause, motion: state.motion, transition: state.transition },
    }
  }

  function compose(lines, ids, pause) {
    var input = usesClips()
      ? { kind: 'product-film', title: $('f-title').value.trim() || Array.from(lines[0]).slice(0, 18).join(''), ratio: state.ratio,
          clipIds: ids, lines: lines, captions: true, narrate: true, keepAmbient: false, bgmId: state.bgmId, voiceBackend: state.voiceBackend }
      : filmInput(lines, isMain() && state.visual === 'ai' ? ids : state.pickedImages.slice(), pause)
    // 备画面时已经看过同一份文案的提醒，不再问第二遍
    checkThen(input, function () { state.acceptedCopy = copyKey(); submitJob(input) }, state.acceptedCopy === copyKey())
  }

  // 知识卡片版式的画面框接近方形
  function lineImageRatio() { return state.clipMode === 'talk' ? '1:1' : state.ratio }

  function checkThen(input, go, accepted) {
    var projectID = state.projectId
    if (state.running) return
    $('check-panel').classList.add('hidden')
    engine().CheckBeforeRun(projectID, input).then(function (items) {
      if (state.projectId !== projectID) return
      items = items || []
      var blocked = items.some(function (i) { return i.level === 'block' })
      if (!blocked && accepted) return go()
      if (!blocked && !items.some(function (i) { return i.level === 'warn' })) return go()
      var list = $('check-list')
      clear(list)
      items.forEach(function (item) {
        var row = el('li', 'flex gap-2')
        row.appendChild(el('span', 'shrink-0 ' + (item.level === 'block' ? 'text-danger' : item.level === 'warn' ? 'text-ink' : 'text-ink-lo'),
          item.area + ' · ' + { ok: '没问题', warn: '建议改', block: '必须改' }[item.level]))
        row.appendChild(el('span', '', item.text))
        list.appendChild(row)
      })
      $('check-go').classList.toggle('hidden', blocked)
      $('check-go').onclick = function () { $('check-panel').classList.add('hidden'); go() }
      $('check-panel').classList.remove('hidden')
      $('check-panel').scrollIntoView({ block: 'nearest' })
      $('run-hint').textContent = blocked ? '有必须改的地方，还没开始，也没花钱。' : '有几处建议改，还没开始，也没花钱。'
      $('run-hint').classList.toggle('help-error', blocked)
    }).catch(fail)
  }

  var visualTimer = 0
  function refreshVisualsSoon() {
    window.clearTimeout(visualTimer)
    visualTimer = window.setTimeout(refreshVisuals, 250)
  }

  // 按现在的文案查每句话的画面备好没有。画面跟着句子走，改了哪句就缺哪句
  function refreshVisuals() {
    var projectID = state.projectId
    var lines = splitLines($('f-lines').value)
    if (!projectID || !lines.length || !isMain() || state.visual === 'own' || !state.visual) {
      state.visualIds = []
      paintVisuals([], [])
      return Promise.resolve([])
    }
    var visual = state.visual
    var ask = visual === 'ai'
      ? engine().LineImagesFor(projectID, lineImageRatio(), lines)
      : engine().LineClipsFor(projectID, visual === 'stock' ? 'stock' : 'ai', state.ratio, lines)
    return ask.then(function (ids) {
      ids = ids || []
      if (state.projectId !== projectID || state.visual !== visual) return []
      state.visualIds = ids
      paintVisuals(lines, ids)
      return ids
    }).catch(function (err) { fail(err); return [] })
  }

  function paintVisuals(lines, ids) {
    var some = ids.some(Boolean)
    $('line-images-panel').classList.toggle('hidden', !some)
    var box = $('line-images-list')
    clear(box)
    if (some) lines.forEach(function (line, i) {
      var id = ids[i]
      var row = el('div', 'flex items-center gap-3')
      var media
      if (!id) media = el('div', 'flex h-24 w-20 shrink-0 items-center justify-center rounded border border-line text-2xs text-ink-lo', '还没有')
      else if (usesClips()) {
        media = el('video', 'h-24 w-20 shrink-0 cursor-pointer rounded object-cover')
        media.muted = true
        media.preload = 'metadata'
        media.src = '/media/' + id + '#t=0.5'
        media.title = '点一下放大看'
        media.addEventListener('click', function () { showVideo(id); $('stage-note').textContent = '第 ' + (i + 1) + ' 句的画面' })
      } else {
        media = el('img', 'h-24 w-20 shrink-0 cursor-pointer rounded object-cover')
        media.src = '/media/' + id
        media.alt = line
        media.addEventListener('click', function () { state.selectedAsset = id; showImage() })
      }
      row.appendChild(media)
      row.appendChild(el('p', 'min-w-0 flex-1 text-xs leading-relaxed text-ink-mid', (i + 1) + '. ' + line))
      if (id) {
        var again = el('button', 'btn btn-secondary btn-sm shrink-0', '换一个')
        again.type = 'button'
        again.title = { ai: '重新画这一张，约 0.03 美元', stock: '换一段实拍，免费', shot: '重新生成这一段，每秒约 0.07 美元' }[state.visual]
        again.addEventListener('click', function () {
          var input = { kind: { ai: 'line-images', stock: 'stock-clips', shot: 'line-shots' }[state.visual], lines: [line], redo: true,
            ratio: state.visual === 'ai' ? lineImageRatio() : state.ratio }
          // 重拍一段 AI 视频比较贵，先报价
          if (state.visual === 'shot') checkThen(input, function () { submitJob(input) })
          else submitJob(input)
        })
        row.appendChild(again)
      }
      box.appendChild(row)
    })
    paintRunButton(lines, ids)
  }

  function paintRunButton(lines, ids) {
    var button = $('btn-run')
    button.classList.toggle('hidden', state.clipMode === 'product')
    if (state.running) { button.textContent = '制作中…'; return }
    var missing = visualsMissing(lines, ids)
    button.textContent = missing
      ? (ids.some(Boolean) ? '补齐画面' : { ai: '下一步：配图', stock: '下一步：找实拍', shot: '下一步：生成画面' }[state.visual])
      : '合成成片'
  }

  // 没选过时：能自动配图就配图，否则用自己的图
  function defaultVisual() { return state.hasGemini ? 'ai' : 'own' }

  function setVisual(value) {
    state.visual = value
    var clips = value === 'stock' || value === 'shot'
    ;['ai', 'stock', 'shot', 'own'].forEach(function (v) {
      $('visual-' + v).setAttribute('aria-checked', v === value ? 'true' : 'false')
    })
    var main = isMain()
    $('asset-panel').classList.toggle('hidden', main && value !== 'own')
    // 实拍和 AI 视频铺满全屏，不套卡片版式
    $('look-field').classList.toggle('hidden', !main || clips)
    $('style-field').classList.toggle('hidden', state.clipMode !== 'talk' || clips)
    $('talk-fields').classList.toggle('hidden', state.clipMode !== 'talk' || clips)
    $('ratio-field').classList.toggle('hidden', state.clipMode === 'talk' && !clips)
    var need = main && ((value === 'stock' && !state.hasPexels) ? 'Pexels API Key，在 pexels.com/api 免费申请'
      : ((value === 'ai' || value === 'shot') && !state.hasGemini) ? 'Gemini API Key，在 Google AI Studio 获取' : '')
    $('visual-note').textContent = need ? '用这个要先填 ' + need + '。'
      : { ai: '画好先给你看，满意再合成。', stock: '找好先给你看。视频素材由 Pexels 提供。', shot: '开始前会先报总价。', own: '点选图片，按点选顺序逐句配。' }[value] || ''
    $('visual-setup').classList.toggle('hidden', !need)
    $('check-panel').classList.add('hidden')
    return refreshVisuals()
  }

  function submitJob(input) {
    if (state.running) return
    setRunning(true)
    state.inspectedJob = null
    $('run-hint').classList.remove('help-error')
    var submittedProjectID = state.projectId
    engine()
      .SubmitJob(submittedProjectID, input)
      .then(function (job) {
        if (submittedProjectID !== state.projectId) return
        state.job = job
        renderSteps()
        startPolling()
      })
      .catch(function (err) {
        if (submittedProjectID === state.projectId) { setRunning(false); fail(err) }
      })
  }

  // ── 商品视频 ──────────────────────────────────────────
  var SHOT_PRESETS = [
    { label: '上新展示', text: '开头近景缓慢扫过商品，看清外形和材质；中段一只手自然拿起商品，展示大小和握持；最后放回桌面，商品正面朝镜头停稳。浅色干净背景，柔和侧光。' },
    { label: '使用演示', text: '一个人拿起商品，按真实方式使用一次，动作连贯、手部自然；用完后把商品收好放回原处，完整展示商品。日常室内环境，自然光。' },
    { label: '人群场景', text: '清晨户外，一位穿运动服的人停下休息，从包侧取出商品使用；镜头从人物中景推近到商品，最后商品清晰停在画面中央。' },
    { label: '节日礼物', text: '商品放在打开的礼盒里，周围是简洁的节日装饰和暖色灯光；镜头从礼盒全景缓慢推近商品，最后停在商品正面。装饰不遮挡商品，也不附着在商品上。' },
  ]

  function wireProductVideo() {
    ;['main', 'recommendation', 'product'].forEach(function (mode) {
      $('clip-mode-' + mode).addEventListener('click', function () { setClipMode(mode) })
    })
    $('btn-read-repo').addEventListener('click', readRepo)
    SHOT_PRESETS.forEach(function (preset) {
      var button = el('button', 'btn btn-secondary btn-sm', preset.label)
      button.type = 'button'
      button.addEventListener('click', function () {
        var current = $('pv-action').value.trim()
        var untouched = !current || SHOT_PRESETS.some(function (p) { return p.text === current })
        // 用户自己写过的描述不覆盖，接在后面
        $('pv-action').value = untouched ? preset.text : current + '\n' + preset.text
        $('pv-action').focus()
      })
      $('shot-presets').appendChild(button)
    })
    $('btn-shot').addEventListener('click', submitShotJob)
    $('btn-film').addEventListener('click', submitFilm)
    $('film-narrate').addEventListener('change', paintFilmOptions)
    $('film-end').addEventListener('change', paintFilmOptions)
    $('gemini-save').addEventListener('click', saveGeminiKey)
    $('gemini-clear').addEventListener('click', function () {
      engine().ClearGeminiKey().then(refreshGemini).catch(function (err) { $('gemini-status').textContent = String(err) })
    })
    ;['ai', 'stock', 'shot', 'own'].forEach(function (v) {
      $('visual-' + v).addEventListener('click', function () { state.visualChosen = true; setVisual(v) })
    })
    $('visual-setup').addEventListener('click', openAISettings)
    $('check-close').addEventListener('click', function () { $('check-panel').classList.add('hidden'); $('run-hint').textContent = '' })
    selects.look = window.ReelSelect.create($('select-look'), { items: LOOKS, value: state.look || 'talk', onChange: setClipMode })
    $('pexels-save').addEventListener('click', function () {
      $('pexels-save').disabled = true
      $('pexels-status').textContent = '正在验证…'
      engine().SavePexelsKey($('pexels-key').value).then(function () {
        $('pexels-key').value = ''
        return refreshPexels()
      }).catch(function (err) { $('pexels-status').textContent = '没保存：' + err })
        .then(function () { $('pexels-save').disabled = false })
    })
    $('pexels-clear').addEventListener('click', function () {
      engine().ClearPexelsKey().then(refreshPexels).catch(function (err) { $('pexels-status').textContent = String(err) })
    })
    refreshPexels()
    refreshGemini()
    setClipMode('main')
  }

  var LOOKS = [{ value: 'talk', label: '知识卡片' }, { value: 'image', label: '全屏大图' }]

  function refreshPexels() {
    return engine().HasPexelsKey().then(function (has) {
      state.hasPexels = has
      $('pexels-status').textContent = has ? '已保存在系统钥匙串。' : '还没有填。免费，每小时可以搜 200 次。'
      if (state.visual) setVisual(state.visual)
    }).catch(fail)
  }


  // 找好的实拍按句子顺序放进「做成片」，文案一起带过去

  function refreshGemini() {
    return engine().HasGeminiKey().then(function (has) {
      state.hasGemini = has
      $('gemini-status').textContent = has ? '已保存在系统钥匙串。' : '还没有填。密钥只存在系统钥匙串。'
      setVisual(state.visualChosen ? state.visual : defaultVisual())
    }).catch(fail)
  }

  function saveGeminiKey() {
    var button = $('gemini-save')
    button.disabled = true
    $('gemini-status').textContent = '正在验证，不会产生费用…'
    engine().SaveGeminiKey($('gemini-key').value).then(function () {
      $('gemini-key').value = ''
      return refreshGemini()
    }).catch(function (err) { $('gemini-status').textContent = '没保存：' + err })
      .then(function () { button.disabled = false })
  }

  function setClipMode(mode) {
    // 旧草稿里的做法并进主流程
    if (mode === 'stock') { mode = 'image'; state.visual = 'stock'; state.visualChosen = true }
    if (mode === 'text') { mode = 'image'; state.visual = 'shot'; state.visualChosen = true }
    if (mode === 'main') mode = state.look || 'talk'
    state.clipMode = mode
    var product = mode === 'product'
    var main = isMain()
    if (main) {
      state.look = mode
      if (selects.look) selects.look.setItems(LOOKS, mode)
    }
    $('clip-mode-main').setAttribute('aria-pressed', main ? 'true' : 'false')
    $('clip-mode-product').setAttribute('aria-pressed', product ? 'true' : 'false')
    $('clip-mode-recommendation').setAttribute('aria-pressed', mode === 'recommendation' ? 'true' : 'false')
    $('panel-ai-plan').classList.toggle('hidden', !main)
    $('visual-panel').classList.toggle('hidden', !main)
    $('copy-panel').classList.toggle('hidden', product)
    $('clip-image-form').classList.toggle('hidden', product)
    $('clip-product-form').classList.toggle('hidden', !product)
    $('repo-fields').classList.toggle('hidden', mode !== 'recommendation')
    $('product-asset-help').textContent = product
      ? '选同一款商品的图，最多 9 张。要演示开盖这类动作，把打开后的样子也选上。'
      : mode === 'recommendation' ? '至少选一张项目画面，按点选顺序逐句配图。' : '按点选顺序逐句配图，图不够就循环用。'
    return setVisual(state.visualChosen ? state.visual : defaultVisual())
  }

  function readRepo() {
    if (!state.projectId) return hintError('先建一个项目。')
    var projectID = state.projectId
    $('btn-read-repo').disabled = true
    $('run-hint').classList.remove('help-error')
    $('run-hint').textContent = '正在读取 GitHub 项目…'
    engine().DraftProjectRecommendation(projectID, $('repo-url').value.trim()).then(function (draft) {
      if (state.projectId !== projectID) return
      setMode('form')
      $('f-title').value = draft.title
      $('repo-url').value = draft.repoUrl
      $('f-lines').value = draft.lines.join('\n')
      state.pickedImages = draft.assetIds.slice()
      state.selectedAsset = state.pickedImages[0] || ''
      paintLineCount()
      $('run-hint').textContent = draft.assetIds.length
        ? '草稿好了，请核对旁白和画面。'
        : '旁白好了，但没找到截图，请自己导入一张项目画面。'
      return loadAssets().then(paintStage)
    }).catch(fail).then(function () { $('btn-read-repo').disabled = false })
  }

  function paintFilmOptions() {
    $('film-voice-field').classList.toggle('hidden', !$('film-narrate').checked)
    $('film-end-fields').classList.toggle('hidden', !$('film-end').checked)
  }

  function setRatio(value) {
    state.ratio = value
    syncRatioSelects()
    paintLayout()
    paintStage()
  }

  function syncRatioSelects() {
    if (selects.ratio) selects.ratio.setItems(layoutItems(), state.ratio)
    if (selects.pvRatio) selects.pvRatio.setItems(layoutItems(), state.ratio)
    refreshVisualsSoon()
  }

  function setVoice(value) {
    state.voiceBackend = value
    if (selects.voice) selects.voice.setItems(voiceItems(), value)
    if (selects.filmVoice) selects.filmVoice.setItems(voiceItems(), value)
    paintVoiceHint()
  }

  function togglePicked(id) {
    var at = state.pickedImages.indexOf(id)
    if (at >= 0) state.pickedImages.splice(at, 1)
    else state.pickedImages.push(id)
    state.selectedAsset = at >= 0 ? (state.pickedImages[0] || '') : id
    renderAssets()
    if (state.clipMode === 'product' && state.selectedAsset) showImage()
    else paintStage()
  }

  function hintError(text, focusID) {
    $('run-hint').textContent = text
    $('run-hint').classList.add('help-error')
    if (focusID) $(focusID).focus()
  }

  function submitShotJob() {
    if (!state.projectId) return hintError('先建一个项目。')
    if (!state.pickedImages.length) return hintError('先选至少一张商品图。')
    if (state.pickedImages.length > 9) return hintError('商品图最多选 9 张。')
    var action = $('pv-action').value.trim()
    if (!action) return hintError('先写镜头描述，或点一个镜头类型。', 'pv-action')
    var duration = Number($('pv-duration').value)
    if (!Number.isInteger(duration) || duration < 4 || duration > 15) return hintError('时长须是 4 到 15 的整数秒。', 'pv-duration')
    var input = { kind: 'product-shot', assetIds: state.pickedImages.slice(), action: action, ratio: state.ratio, duration: duration }
    checkThen(input, function () { submitJob(input) })
  }

  function shotAssets() {
    // 成片不能再当镜头用（字幕会叠两层）；生成的、导入的都算镜头
    return state.videos.filter(function (asset) {
      return !asset.exported && ['muse-tv', 'reel-kit', 'GitHub 项目推荐'].indexOf(asset.source) < 0
    })
  }

  function renderFilmClips() {
    var box = $('film-clips')
    var shots = shotAssets()
    state.filmClips = state.filmClips.filter(function (id) { return shots.some(function (a) { return a.id === id }) })
    clear(box)
    $('film-empty').classList.toggle('hidden', shots.length > 0)
    // 用上的按出场顺序排在前面，没用的跟在后面
    var place = function (a) { var at = state.filmClips.indexOf(a.id); return at < 0 ? 99 : at }
    shots.sort(function (a, b) { return place(a) - place(b) })
    shots.forEach(function (asset, index) {
      var row = el('div', 'rounded-md border border-line p-2.5')
      var head = el('div', 'flex items-center gap-2')
      var order = state.filmClips.indexOf(asset.id)
      var name = '镜头 ' + (index + 1)
      var check = el('input')
      check.type = 'checkbox'
      check.checked = order >= 0
      check.setAttribute('aria-label', '使用' + name)
      check.addEventListener('change', function () {
        var at = state.filmClips.indexOf(asset.id)
        if (check.checked && at < 0) state.filmClips.push(asset.id)
        else if (!check.checked && at >= 0) state.filmClips.splice(at, 1)
        renderFilmClips()
      })
      head.appendChild(check)
      head.appendChild(el('span', 'min-w-0 flex-1 truncate text-xs text-ink-mid', name + (asset.duration ? ' · ' + Math.round(asset.duration) + ' 秒' : '') + (order >= 0 ? ' · 第 ' + (order + 1) + ' 个出场' : '')))
      var view = el('button', 'btn btn-ghost btn-sm', '查看')
      view.type = 'button'
      view.setAttribute('aria-label', '查看' + name)
      view.addEventListener('click', function () { showVideo(asset.id); $('stage-note').textContent = asset.source === 'Pexels' ? '实拍 · ' + (asset.author || '') + ' / Pexels' : '镜头' })
      head.appendChild(view)
      row.appendChild(head)
      if (order >= 0) {
        var line = el('input', 'input input-md mt-2')
        line.maxLength = 40
        line.placeholder = '这个镜头的文案（可不写）'
        line.setAttribute('aria-label', name + '的文案')
        line.value = state.filmLines[asset.id] || ''
        line.addEventListener('input', function () { state.filmLines[asset.id] = line.value })
        row.appendChild(line)
      }
      box.appendChild(row)
    })
  }

  function submitFilm() {
    if (!state.projectId) return hintError('先建一个项目。')
    if (!state.filmClips.length) return hintError('先勾选要用的镜头。')
    if (state.filmClips.length > 8) return hintError('一条成片最多用 8 个镜头。')
    var lines = state.filmClips.map(function (id) { return (state.filmLines[id] || '').trim() })
    var hasLine = lines.some(Boolean)
    var narrate = $('film-narrate').checked
    var end = $('film-end').checked
    if (narrate && !hasLine) return hintError('要旁白的话，先给镜头写文案。')
    if (narrate) {
      var channel = state.voiceChannels.filter(function (c) { return c.id === state.voiceBackend })[0]
      if (!channel || !channel.ready) return hintError(channel && channel.note ? channel.note : '当前语音通道不可用。')
    }
    if (end && !$('film-end-title').value.trim()) return hintError('片尾还没写标题。', 'film-end-title')
    submitJob({
      kind: 'product-film',
      title: $('film-end-title').value.trim() || (state.clipMode === 'product' ? '商品视频' : Array.from(lines.filter(Boolean)[0] || '混剪').slice(0, 18).join('')),
      ratio: state.ratio,
      clipIds: state.filmClips.slice(),
      lines: lines,
      // 一句文案都没写时，字幕开关没有意义，按没开处理
      captions: $('film-captions').checked && hasLine,
      narrate: narrate,
      keepAmbient: $('film-ambient').checked,
      bgmId: state.bgmId,
      voiceBackend: state.voiceBackend,
      endCard: end,
      endImageId: end ? (state.pickedImages[0] || '') : '',
      endTitle: $('film-end-title').value.trim(),
      endOffer: $('film-end-offer').value.trim(),
      endFooter: $('film-end-footer').value.trim(),
    })
  }

  var PRODUCT_FIELDS = { 'pv-action': '', 'pv-duration': '8', 'film-end-title': '', 'film-end-offer': '', 'film-end-footer': '', 'f-source': '', 'repo-url': '' }
  var PRODUCT_CHECKS = { 'film-captions': true, 'film-narrate': false, 'film-ambient': true, 'film-end': false }

  function productDraft() {
    var draft = { style: state.talkStyle, bgm: state.bgmId, mode: state.clipMode, visual: state.visual, visualChosen: state.visualChosen, picked: state.pickedImages.slice(), clips: state.filmClips.slice(), lines: state.filmLines, fields: {}, checks: {} }
    Object.keys(PRODUCT_FIELDS).forEach(function (id) { draft.fields[id] = $(id).value })
    Object.keys(PRODUCT_CHECKS).forEach(function (id) { draft.checks[id] = $(id).checked })
    return draft
  }

  function restoreProductDraft(draft) {
    state.pickedImages = draft.picked || []
    state.filmClips = draft.clips || []
    state.bgmId = draft.bgm || ''
    renderScriptExtras(null)
    state.talkStyle = draft.style || 'paper'
    if (selects.style) selects.style.setItems(selects.style.items, state.talkStyle)
    state.filmLines = draft.lines || {}
    var fields = draft.fields || {}
    var checks = draft.checks || {}
    Object.keys(PRODUCT_FIELDS).forEach(function (id) { $(id).value = fields[id] === undefined ? PRODUCT_FIELDS[id] : fields[id] })
    Object.keys(PRODUCT_CHECKS).forEach(function (id) { $(id).checked = checks[id] === undefined ? PRODUCT_CHECKS[id] : checks[id] })
    paintFilmOptions()
    state.visualChosen = !!draft.visualChosen
    state.visual = draft.visual || ''
    setClipMode(draft.mode || 'talk')
  }

  function cancel() {
    if (!state.job) return
    engine()
      .CancelJob(state.job.id)
      .catch(fail)
  }

  function setRunning(running) {
    state.running = running
    $('btn-shot').disabled = running
    $('btn-film').disabled = running
    $('btn-run').disabled = running
    $('btn-generate-plan').disabled = running
    paintRunButton(splitLines($('f-lines').value), state.visualIds)
    $('btn-cancel').classList.toggle('hidden', !running)
  }

  function startPolling() {
    stopPolling()
    var projectID = state.projectId
    var jobID = state.job.id
    state.pollTimer = window.setInterval(function () {
      engine()
        .GetJob(jobID)
        .then(function (job) {
          if (state.projectId !== projectID || !state.job || state.job.id !== jobID || !job) return
          state.job = job
          renderSteps()
          if (job.status === 'succeeded' || job.status === 'failed' || job.status === 'canceled') {
            stopPolling()
            setRunning(false)
            onJobFinished(job)
          }
        })
        .catch(function (err) {
          if (state.projectId !== projectID || !state.job || state.job.id !== jobID) return
          stopPolling()
          setRunning(false)
          fail(err)
        })
    }, 700)
  }

  function stopPolling() {
    if (state.pollTimer) {
      window.clearInterval(state.pollTimer)
      state.pollTimer = null
    }
  }

  function onJobFinished(job) {
    refreshJobs()
    if (job.status === 'succeeded' && job.assetId && job.input && job.input.kind === 'storyboard') {
      var projectID = state.projectId
      engine().ReadStoryboard(projectID, job.assetId).then(function (plan) {
        if (state.projectId !== projectID) return
        applyPlan(plan)
        state.planId = job.assetId
        $('f-code').value = JSON.stringify(plan, null, 2)
        setMode('form')
        renderScriptExtras(plan)
        $('run-hint').textContent = '稿子写好了。看一遍，改顺口了，再选画面。'
        $('run-hint').classList.remove('help-error')
      }).catch(fail)
    } else if (job.status === 'succeeded' && job.input && ['line-images', 'stock-clips', 'line-shots'].indexOf(job.input.kind) >= 0) {
      loadAssets().then(refreshVisuals).then(function () {
        $('line-images-panel').scrollIntoView({ block: 'nearest' })
        $('run-hint').textContent = job.input.redo ? '换好了。' : '画面好了。逐句看一遍，不合适就换；都满意了，点「合成成片」。'
        $('run-hint').classList.remove('help-error')
      }).catch(fail)
    } else if (job.status === 'succeeded' && job.assetId) {
      var isText = job.input && job.input.kind === 'text-shot'
      var isShot = isText || (job.input && job.input.kind === 'product-shot')
      if (isShot && state.filmClips.indexOf(job.assetId) < 0 && state.filmClips.length < 8) state.filmClips.push(job.assetId)
      loadAssets()
      showVideo(job.assetId)
      if (isShot) $('stage-note').textContent = isText ? '镜头' : '商品镜头'
      $('run-hint').textContent = isText ? '镜头好了，已加到下面「做成片」。可以再生成几个，或直接做成片。' : isShot ? '镜头好了。先对照商品图看颜色、外形和标识有没有变，再做成片。' : '成片好了。'
      $('run-hint').classList.remove('help-error')
      var quality = (job.steps || []).filter(function (s) { return s.id === 'quality' })[0]
      if (quality && quality.status === 'failed') hintError('成片做出来了，但自检发现问题：' + quality.error + '。先看一遍再导出。')
      else if (quality) $('run-hint').textContent = '成片好了，自检通过。'
    } else if (job.status === 'canceled') {
      $('run-hint').textContent = job.input && job.input.kind === 'product-shot'
        ? '已停止等待。MUSE AV 那边可能还在生成并扣额度，请先去核对，再决定要不要重做。'
        : job.input && (job.input.kind === 'text-shot' || job.input.autoImages) ? '已停止等待。已经发给 Gemini 的那次可能仍会计费。' : '已取消，没有产生成片。'
      $('run-hint').classList.add('help-error')
    } else {
      $('run-hint').textContent = '没做成：' + (job.error || '未知原因')
      $('run-hint').classList.add('help-error')
    }
  }

  function showImage() {
    if (!state.selectedAsset) return
    clearStageEmbed()
    $('stage-video').pause()
    $('stage-video').classList.add('hidden')
    $('stage-canvas').classList.add('hidden')
    $('btn-export').classList.add('hidden')
    var image = $('stage-image')
    image.onload = function () {
      state.stageMedia = { w: image.naturalWidth, h: image.naturalHeight }
      layoutStage()
    }
    image.src = '/media/' + state.selectedAsset
    image.classList.remove('hidden')
    $('stage-note').textContent = '图片原图 · ' + (findAsset(state.selectedAsset).name || '')
  }

  // 已发布的剧集：用 YouTube 内嵌播放器直接放（不下载、不转存）。
  // 用系统浏览器打开外链。桌面窗口里 <a target=_blank> 不会跳出去，要走 Wails 运行时。
  function openExternal(url) {
    if (!url) return
    if (window.runtime && window.runtime.BrowserOpenURL) window.runtime.BrowserOpenURL(url)
    else window.open(url, '_blank', 'noopener')
  }

  // 页面是否由 http(s) 提供。打包后的桌面窗口跑在 wails:// 上，不是。
  function servedOverHTTP() {
    return /^https?:$/.test(location.protocol)
  }

  // 已发布剧集的播放区。
  //
  // YouTube 内嵌播放器要求请求带 HTTP Referer，否则报「视频播放器配置错误 错误 153」。
  // 打包后的桌面窗口页面在 wails:// 上，WebKit 不会给非 http(s) 来源发 Referer，
  // referrerpolicy 也改变不了（2026-11-19 在原生窗口实测仍是 153）。
  // 所以桌面里不嵌 iframe：显示封面，点按钮用系统浏览器播放；http(s) 环境照旧内嵌。
  function showYouTube(videoID) {
    var box = $('stage-youtube')
    if (!box || !videoID) return
    $('stage-image').classList.add('hidden')
    $('stage-video').classList.add('hidden')
    $('stage-canvas').classList.add('hidden')
    box.classList.remove('hidden')
    var id = encodeURIComponent(videoID)
    var watch = 'https://www.youtube.com/watch?v=' + id
    if (servedOverHTTP()) {
      box.innerHTML = '<iframe class="h-full w-full" src="https://www.youtube-nocookie.com/embed/' + id +
        '?rel=0" title="已发布剧集" allow="accelerometer; autoplay; encrypted-media; picture-in-picture" allowfullscreen></iframe>'
      $('stage-note').textContent = '已发布版本 · YouTube 内嵌播放'
    } else {
      box.innerHTML = ''
      var btn = el('button', 'yt-cover')
      btn.type = 'button'
      btn.setAttribute('aria-label', '在浏览器里播放这一集')
      var img = el('img', 'h-full w-full object-cover')
      img.src = 'https://i.ytimg.com/vi/' + id + '/hqdefault.jpg'
      img.alt = ''
      btn.appendChild(img)
      btn.appendChild(el('span', 'yt-cover-play', '▶ 在浏览器播放'))
      btn.addEventListener('click', function () { openExternal(watch) })
      box.appendChild(btn)
      $('stage-note').textContent = '已发布版本 · YouTube 不允许在桌面窗口内嵌播放，点封面用浏览器打开'
    }
    $('preview-meta').textContent = 'YouTube · 16:9'
    $('btn-export').classList.add('hidden')
    layoutStage()
  }

  // 切回本地成片/素材时，收起 YouTube 播放器。
  function clearStageEmbed() {
    var box = $('stage-youtube')
    if (!box) return
    box.classList.add('hidden')
    box.innerHTML = ''
    paintLayout()
    layoutStage()
  }

  function showVideo(assetID) {
    clearStageEmbed()
    $('stage-image').classList.add('hidden')
    var video = $('stage-video')
    var canvas = $('stage-canvas')
    state.videoId = assetID
    video.onloadedmetadata = function () {
      state.stageMedia = { w: video.videoWidth, h: video.videoHeight }
      layoutStage()
    }
    video.src = '/media/' + assetID
    $('btn-export').classList.remove('hidden')
    video.classList.remove('hidden')
    canvas.classList.add('hidden')
    $('stage-note').textContent = '成片'
    layoutStage()
  }

  function refreshJobs() {
    var projectID = state.projectId
    if (!projectID) return
    engine().ListJobs().then(function (jobs) {
      if (state.projectId !== projectID) return
      state.jobs = (jobs || []).filter(function (job) { return job.projectId === projectID })
      renderJobs()
    }).catch(fail)
  }

  function renderJobs() {
    var box = $('job-list')
    clear(box)
    if (!state.jobs.length) {
      box.appendChild(el('p', 'text-2xs text-ink-lo', '这里会保存生成要求与每次制作过程。'))
      return
    }
    state.jobs.forEach(function (job) {
      var input = job.input || {}
      var title = { storyboard: 'AI 写稿', 'product-shot': '商品镜头', 'text-shot': '文字生成镜头', 'stock-clips': '找实拍素材', 'line-shots': 'AI 视频画面', 'line-images': '按文案配图', 'product-film': '商品成片',
        talk: '知识口播', recommendation: '项目推荐', export: '素材合成', speech: '配音', image: '图片', video: 'AI 镜头', 'voice-design': '新建音色', clone: '克隆配音' }[input.kind] || '视频制作'
      var row = el('div', 'flex items-center gap-2')
      var button = el('button', 'btn btn-ghost btn-sm min-w-0 flex-1 justify-start', title + ' · ' + (job.createdAt || '').replace('T', ' ').slice(0, 16))
      button.type = 'button'
      button.addEventListener('click', function () {
        state.inspectedJob = job
        renderSteps()
        // 从网页版迁来的记录类型更多（口播、推荐、合成…），按产出是不是视频来判断能不能放
        if (job.assetId && state.videos.some(function (v) { return v.id === job.assetId })) showVideo(job.assetId)
      })
      row.appendChild(button)
      if (input.kind === 'storyboard' && job.status === 'succeeded' && job.assetId) {
        var use = el('button', 'btn btn-secondary btn-sm', '载入稿子')
        use.type = 'button'
        use.addEventListener('click', function () {
          var projectID = state.projectId
          engine().ReadStoryboard(projectID, job.assetId).then(function (plan) {
            if (state.projectId !== projectID) return
            applyPlan(plan)
            state.planId = job.assetId
            $('ai-prompt').value = input.prompt || ''
            $('f-code').value = JSON.stringify(plan, null, 2)
            setMode('form')
            renderScriptExtras(plan)
          }).catch(fail)
        })
        row.appendChild(use)
      }
      // 镜头已经生成、只是没下载下来：取回不花钱，重新生成要再付一次
      if (input.kind === 'product-shot' && !job.assetId && job.upstream && job.upstream.url &&
          ['failed', 'canceled', 'interrupted'].indexOf(job.status) >= 0) {
        var fetchBack = el('button', 'btn btn-secondary btn-sm', '取回镜头')
        fetchBack.type = 'button'
        fetchBack.disabled = state.running
        fetchBack.addEventListener('click', function () { submitJob({ kind: 'product-shot', resumeJobId: job.id }) })
        row.appendChild(fetchBack)
      }
      box.appendChild(row)
    })
  }

  // ── 工序 ──────────────────────────────────────────────
  function renderSteps() {
    var box = $('steps')
    var empty = $('steps-empty')
    clear(box)
    var job = state.inspectedJob || state.job
    var labels = { queued: '排队中', running: '制作中', succeeded: '已完成', failed: '制作失败', canceled: '已取消', interrupted: '已中断' }
    var input = job && job.input ? job.input : {}
    var upstream = job && job.upstream ? job.upstream : {}
    var details = []
    if (input.prompt) details.push('生成要求：' + input.prompt)
    if (input.action) details.push('镜头描述：' + input.action)
    if (Array.isArray(input.lines)) details.push('分镜文案：\n' + input.lines.join('\n'))
    if (typeof input.captions === 'string' && input.captions) details.push('分镜文案：\n' + input.captions)
    if (input.repoUrl) details.push('项目地址：' + input.repoUrl)
    if (upstream.requestedModel) details.push('请求模型：' + upstream.requestedModel)
    if (upstream.actualModel) details.push('实际模型：' + upstream.actualModel)
    if (job && job.message) details.push('状态：' + job.message)
    if (job && job.error) details.push('错误：' + job.error)
    $('job-detail').textContent = details.join('\n')
    $('job-state').textContent = job ? (labels[job.status] || job.status || '') : ''
    if (job && job.message && (job.status === 'queued' || job.status === 'running')) $('run-hint').textContent = job.message
    if (!job || !job.steps || !job.steps.length) {
      empty.classList.remove('hidden')
      return
    }
    empty.classList.add('hidden')

    job.steps.forEach(function (step) {
      var row = el('div', 'step-row')
      var mark = el('span', 'step-mark')
      var status = step.status || 'idle'
      if (status === 'done') {
        mark.classList.add('is-done')
        mark.textContent = '✓'
      } else if (status === 'running') {
        mark.classList.add('is-running')
        mark.textContent = '·'
        row.classList.add('is-running')
      } else if (status === 'failed') {
        mark.classList.add('is-failed')
        mark.textContent = '✕'
        row.classList.add('is-failed')
      } else if (status === 'canceled') {
        mark.classList.add('is-idle')
        mark.textContent = '–'
      } else {
        mark.classList.add('is-idle')
        mark.textContent = '·'
      }
      row.appendChild(mark)
      row.appendChild(el('span', 'step-label', step.label))
      var meta = step.engine || step.origin || ''
      if (step.detail) meta = meta ? meta + ' · ' + step.detail : step.detail
      if (step.startedAt && step.endedAt) {
        var seconds = (Date.parse(step.endedAt) - Date.parse(step.startedAt)) / 1000
        if (Number.isFinite(seconds) && seconds >= 0) meta += ' · ' + seconds.toFixed(1) + ' 秒'
      }
      if (step.error) meta = step.error
      row.appendChild(el('span', 'step-meta', meta))
      box.appendChild(row)
    })
  }

  document.addEventListener('DOMContentLoaded', function () {
    try {
      boot()
    } catch (err) {
      console.error(err)
    }
    var fbBtn = document.getElementById('btn-open-feedback')
    var fbDialog = document.getElementById('feedback-dialog')
    var fbForm = document.getElementById('feedback-form')
    var fbStatus = document.getElementById('fb-status')
    if (fbBtn && fbDialog && fbForm) {
      fbBtn.addEventListener('click', function () {
        if (fbStatus) fbStatus.textContent = ''
        fbDialog.showModal()
      })
      var fbCancel = document.getElementById('fb-cancel')
      if (fbCancel) fbCancel.addEventListener('click', function () { fbDialog.close() })
      fbForm.addEventListener('submit', function (e) {
        e.preventDefault()
        var api = window.go && window.go.main && window.go.main.App
        if (!api || !api.SubmitFeedback) {
          if (fbStatus) fbStatus.textContent = '仅桌面端支持提交'
          return
        }
        var submit = document.getElementById('fb-submit')
        if (submit.disabled) return
        submit.disabled = true
        if (fbStatus) fbStatus.textContent = '正在提交…'
        var rawTitle = document.getElementById('fb-title').value
        var rawBody = document.getElementById('fb-body').value
        api.SubmitFeedback(
          document.getElementById('fb-kind').value,
          rawTitle,
          rawBody,
          ''
        ).then(function (res) {
          var seq = res && res.item && res.item.seq
          if (seq) {
            if (fbStatus) fbStatus.textContent = '提交成功，单号 #' + seq
            fbForm.reset()
          } else if (fbStatus) {
            fbStatus.textContent = '服务已收到，但没有返回单号；内容先留在这里。'
          }
        }).catch(function (err) {
          if (fbStatus) fbStatus.textContent = '没提交成功：' + String(err).replace(/^Error:\s*/, '') + '；你写的内容还在。'
        }).finally(function () { submit.disabled = false })
      })
    }

    var settingsButton = document.getElementById('btn-open-settings')
    var settingsDialog = document.getElementById('settings-dialog')
    var telemetryCheckbox = document.getElementById('telemetry-enabled')
    var telemetryStatus = document.getElementById('telemetry-settings-status')
    var settingsClose = document.getElementById('settings-close')
    if (settingsButton && settingsDialog && telemetryCheckbox) {
      settingsButton.addEventListener('click', function () {
        var api = window.go && window.go.main && window.go.main.App
        if (telemetryStatus) telemetryStatus.textContent = '正在读取设置…'
        settingsDialog.showModal()
        if (!api || !api.GetTelemetryEnabled) {
          telemetryCheckbox.checked = false
          if (telemetryStatus) telemetryStatus.textContent = '仅桌面端支持保存此设置。'
          return
        }
        api.GetTelemetryEnabled().then(function (enabled) {
          telemetryCheckbox.checked = !!enabled
          if (telemetryStatus) telemetryStatus.textContent = ''
        }).catch(function () {
          telemetryCheckbox.checked = false
          if (telemetryStatus) telemetryStatus.textContent = '读取失败，匿名统计不会发送。'
        })
      })
      telemetryCheckbox.addEventListener('change', function () {
        var api = window.go && window.go.main && window.go.main.App
        if (!api || !api.SetTelemetryEnabled) return
        var requested = telemetryCheckbox.checked
        telemetryCheckbox.disabled = true
        if (telemetryStatus) telemetryStatus.textContent = '正在保存…'
        api.SetTelemetryEnabled(requested).then(function () {
          return api.GetTelemetryEnabled()
        }).then(function (enabled) {
          telemetryCheckbox.checked = !!enabled
          if (telemetryStatus) telemetryStatus.textContent = enabled ? '匿名统计已开启。' : (requested ? '系统隐私设置已关闭匿名统计。' : '匿名统计已关闭。')
        }).catch(function () {
          telemetryCheckbox.checked = !requested
          if (telemetryStatus) telemetryStatus.textContent = '保存失败，设置没有改变。'
        }).finally(function () { telemetryCheckbox.disabled = false })
      })
      if (settingsClose) settingsClose.addEventListener('click', function () { settingsDialog.close() })
    }

    var upBtn = document.getElementById('btn-check-update')
    var upDialog = document.getElementById('update-dialog')
    var upText = document.getElementById('update-status-text')
    var upNotes = document.getElementById('update-notes-text')
    var upInstall = document.getElementById('update-install')
    var upClose = document.getElementById('update-close')
    var upProgress = document.getElementById('update-progress')
    var upRelease = document.getElementById('update-release-link')
    var latestAssetUrl = ''
    var latestReleaseUrl = 'https://github.com/museav-ai/muse-tv/releases/latest'
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('update:progress', function (progress) {
        var done = Number(progress && progress.done) || 0
        var total = Number(progress && progress.total) || 0
        if (upProgress && total > 0) {
          upProgress.classList.remove('hidden')
          upProgress.value = Math.min(100, done / total * 100)
        }
        if (upText && total > 0) upText.textContent = '正在下载更新：' + (done / 1048576).toFixed(1) + ' / ' + (total / 1048576).toFixed(1) + ' MB（' + Math.floor(done / total * 100) + '%）'
      })
    }
    if (upRelease) {
      upRelease.addEventListener('click', function (e) {
        e.preventDefault()
        if (window.runtime && window.runtime.BrowserOpenURL) window.runtime.BrowserOpenURL(latestReleaseUrl)
      })
    }
    if (upBtn && upDialog) {
      if (upClose) upClose.addEventListener('click', function () { upDialog.close() })
      upBtn.addEventListener('click', function () {
        var api = window.go && window.go.main && window.go.main.App
        if (upText) upText.textContent = '正在检查最新版本…'
        if (upNotes) upNotes.textContent = ''
        if (upInstall) upInstall.classList.add('hidden')
        if (upRelease) upRelease.classList.add('hidden')
        if (upProgress) { upProgress.classList.add('hidden'); upProgress.value = 0 }
        upDialog.showModal()
        if (!api || !api.CheckUpdate) {
          if (upText) upText.textContent = '仅桌面端支持检查更新'
          return
        }
        api.CheckUpdate().then(function (info) {
          latestReleaseUrl = info.release_url || latestReleaseUrl
          if (upRelease) upRelease.href = latestReleaseUrl
          if (info.update_available) {
            if (upText) upText.textContent = '发现新版本 v' + info.latest + '（当前 v' + info.current + '）'
            if (upNotes) upNotes.textContent = info.notes || ''
            latestAssetUrl = info.asset_url || ''
            if (upInstall && latestAssetUrl) upInstall.classList.remove('hidden')
            if (!latestAssetUrl && upText) upText.textContent += '，当前平台暂无可用安装包'
          } else {
            if (upText) upText.textContent = '已是最新版本 v' + info.current
            if (upNotes) upNotes.textContent = (info && info.notes) || ''
          }
        }).catch(function (err) {
          if (upText) upText.textContent = '检查失败：' + String(err)
        })
      })
      if (upInstall) {
        upInstall.addEventListener('click', function () {
          var api = window.go && window.go.main && window.go.main.App
          if (!api || !api.InstallUpdate || !latestAssetUrl) return
          // 更新会重启应用，正在做的片子会断
          if (state.running) { if (upText) upText.textContent = '正在制作，等这条做完再更新。'; return }
          upInstall.disabled = true
          if (upRelease) upRelease.classList.add('hidden')
          if (upProgress) { upProgress.classList.remove('hidden'); upProgress.value = 0 }
          if (upText) upText.textContent = '正在下载，完成后会自动重启…'
          api.InstallUpdate(latestAssetUrl).catch(function (err) {
            upInstall.disabled = false
            if (upText) upText.textContent = '更新失败：' + String(err)
            if (upRelease) upRelease.classList.remove('hidden')
          })
        })
      }
      // 打开时和之后每 6 小时自己查一次。查不到（断网）就安静跳过，不打扰
      var quietCheck = function () {
        var api = window.go && window.go.main && window.go.main.App
        if (!api || !api.CheckUpdate) return
        api.CheckUpdate().then(function (info) {
          if (!info.update_available || !info.asset_url) return
          upBtn.textContent = '有新版 v' + info.latest
          upBtn.classList.add('btn-primary')
          upBtn.classList.remove('btn-ghost')
        }).catch(function () {})
      }
      window.setTimeout(quietCheck, 3000)
      window.setInterval(quietCheck, 6 * 3600 * 1000)
    }
  })
})()
