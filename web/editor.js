'use strict'
const $ = (id) => document.getElementById(id),
  all = (s) => document.querySelectorAll(s)
const icons = {
  folder:
    'M3 6a2 2 0 012-2h5l2 3h7a2 2 0 012 2v9a2 2 0 01-2 2H5a2 2 0 01-2-2Z M3 10h18',
  down: 'm6 9 6 6 6-6',
  plus: 'M12 5v14M5 12h14',
  minus: 'M5 12h14',
  export: 'M12 16V3m-5 5 5-5 5 5M4 14v6h16v-6',
  filter: 'M3 5h18M6 12h12M9 19h6',
  search: 'M17 10a7 7 0 11-14 0 7 7 0 1114 0Zm-2 5 6 6',
  expand: 'M4 9V4h5m6 0h5v5m0 6v5h-5m-6 0H4v-5',
  play: 'M6 4v16l13-8Z',
  pause: 'M6 4h4v16H6Zm8 0h4v16h-4Z',
  prev: 'M5 5v14M19 5 8 12l11 7Z',
  next: 'M19 5v14M5 5l11 7-11 7Z',
  sound: 'M11 4 6 9H3v6h3l5 5ZM15 9q3 3 0 6m3-10q6 7 0 14',
  muted: 'M11 4 6 9H3v6h3l5 5Zm5 6 5 5m0-5-5 5',
  spark: 'm10 4 2.1 6L18 12l-5.9 2L10 20l-2-6-6-2 6-2Zm9-2v6m-3-3h6',
  wide: 'M2 6h20v12H2Z',
  tall: 'M7 2h10v20H7Z',
  square: 'M4 4h16v16H4Z',
  cc: 'M2 5h20v14H2Zm8 5q-4-3-4 2t4 2m8-4q-4-3-4 2t4 2',
  music:
    'M8 17V6l12-3v12M8 17a3 3 0 11-6 0 3 3 0 016 0Zm12-2a3 3 0 11-6 0 3 3 0 016 0Z',
  x: 'm6 6 12 12M6 18 18 6',
  undo: 'M8 5 3 10l5 5M3 10h12a5 5 0 015 5v3',
  redo: 'm16 5 5 5-5 5m5-5H9a5 5 0 00-5 5v3',
  cut: 'M9 6a3 3 0 11-6 0 3 3 0 016 0Zm0 12a3 3 0 11-6 0 3 3 0 016 0ZM8 8l13 13M8 16 21 3',
  trash: 'M4 6h16M9 3h6M6 6l1 15h10l1-15M10 10v7m4-7v7',
  left: 'M20 12H4m7-7-7 7 7 7',
  right: 'M4 12h16m-7-7 7 7-7 7',
  video: 'M3 5h13v14H3Zm13 5 5-3v10l-5-3',
  wave: 'M3 10v4m4-9v14m5-17v20m5-16v12m4-9v6',
  check: 'm4 12 5 5L20 6',
}
const icon = (name) =>
  '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="' +
  icons[name] +
  '"/></svg>'
all('[data-i]').forEach((i) => (i.outerHTML = icon(i.dataset.i)))
all('button[title]').forEach((b) => b.setAttribute('aria-label', b.title))
const movie = $('movie'),
  main = document.querySelector('main')
const text = (id, s) => ($(id).textContent = s),
  base = (p) => p.split(/[\\/]/).pop()
const pad = (n) => String(n).padStart(2, '0')
const clock = (t) => pad(Math.floor(t / 60)) + ':' + pad(Math.floor(t % 60))
const timecode = (t) => clock(t) + ':' + pad(Math.floor((t % 1) * fps + 0.0001))
const round = (n) => Math.round(n * 1000) / 1000
const len = (c) => c.Out - c.In
const clone = (x) => JSON.parse(JSON.stringify(x))
const show = (id, on) => ($(id).hidden = !on)
const fail = (e) => {
  text('problem', e.message || String(e))
  $('error').showModal()
}
const on = (id, fn) =>
  ($(id).onclick = async (e) => {
    try {
      await fn(e)
    } catch (err) {
      fail(err)
    }
  })
async function api(action, payload = {}) {
  const res = await fetch('api/' + action, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  })
  if (!res.ok) throw Error((await res.text()).trim())
  return res.json()
}
let state,
  project,
  clips,
  shots,
  finish,
  selected = 0,
  pos = 0,
  total = 0,
  fps = 30,
  rendered = false,
  filtered = false,
  before = [],
  after = [],
  saving = false,
  offsets = [],
  drag = -1,
  sourcePicked = false
const frame = (id, end = false) =>
  'frame/' + id + (end ? '/end' : '') + '?' + state.Key
function recent(id, items) {
  $(id).replaceChildren()
  items.forEach((name, Index) => {
    const b = document.createElement('button')
    b.textContent = name
    b.onclick = async () => {
      try {
        await api('recent', { Index })
        $('libraryMenu').close()
        await init()
      } catch (e) {
        fail(e)
      }
    }
    $(id).append(b)
  })
}
async function init() {
  state = await api('state')
  const has = state.HasProject
  main.hidden = !has
  show('home', !has)
  show('export', has)
  show('new', has)
  recent('recent', (state.Recent || []).slice(0, 3))
  recent('history', state.Recent || [])
  $('model').title = state.Model
  if (!has) {
    artwork()
    return
  }
  project = state.Project
  clips = project.Plan.Clips
  shots = project.Scan.Shots
  finish = project.Finish
  fps = project.Scan.Source.FPS
  selected = 0
  pos = 0
  before = []
  after = []
  filtered = false
  $('find').value = ''
  $('zoom').value = 1
  text('title', project.Plan.Title)
  text('headline', project.Plan.Title)
  text('summary', project.Plan.Summary)
  const m = project.Scan.Source
  text('fileName', base(m.Path))
  text(
    'details',
    clock(m.Seconds) +
      '   ·   ' +
      m.Width +
      ' × ' +
      m.Height +
      '   ·   ' +
      round(fps) +
      ' fps',
  )
  $('captions').disabled = !project.Scan.Cues?.length
  draw()
  mode(state.Export, 0)
}
function draw() {
  offsets = []
  total = 0
  for (const c of clips) {
    offsets.push(total)
    total += len(c)
  }
  $('undo').disabled = !before.length
  $('redo').disabled = !after.length
  $('output').disabled = !state.Export
  $('captions').checked = finish.Captions
  text('music', finish.Music ? base(finish.Music) : 'Add soundtrack')
  show('clear', !!finish.Music)
  show('focusRow', finish.Format !== 'source')
  all('[data-format]').forEach((b) =>
    b.classList.toggle('active', b.dataset.format === finish.Format),
  )
  text(
    'meta',
    clips.length +
      (clips.length === 1 ? ' clip' : ' clips') +
      '   ·   ' +
      total.toFixed(1) +
      's',
  )
  text('end', timecode(Math.round(total * fps) / fps))
  const q = state.Quality
  text(
    'quality',
    state.Export
      ? [
          q.Width + ' × ' + q.Height,
          'H.264',
          q.LUFS + ' LUFS',
          ...(q.Warnings || []),
        ].join('    ·    ')
      : 'Target  ' + project.Plan.Target.toFixed(1) + 's',
  )
  $('saved').innerHTML =
    icon('check') + (state.Export ? 'Export verified' : 'Saved locally')
  library()
  timeline()
  select(selected)
}
function library() {
  const needle = $('find').value.toLowerCase(),
    box = $('shots')
  const used = new Set(clips.map((c) => c.ID))
  $('filter').classList.toggle('active', filtered)
  const list = shots.filter(
    (s) =>
      (!filtered || used.has(s.ID)) &&
      (s.Speech + ' ' + s.Description).toLowerCase().includes(needle),
  )
  text('count', list.length)
  box.replaceChildren()
  if (!list.length) {
    box.textContent = 'No matching moments'
    return
  }
  for (const s of list) {
    const row = document.createElement('div')
    row.className = 'shot' + (s.ID === clips[selected].ID ? ' sel' : '')
    row.dataset.id = s.ID
    row.tabIndex = 0
    row.innerHTML =
      '<div class="still"><img loading="lazy" alt=""><small></small></div><div><label></label><p></p></div>'
    row.querySelector('img').src = frame(s.ID)
    row.querySelector('small').textContent = len(s).toFixed(1) + 's'
    const label = row.querySelector('label')
    label.textContent = clock(s.In)
    if (used.has(s.ID)) label.insertAdjacentHTML('beforeend', '<b>In cut</b>')
    const desc = row.querySelector('p')
    desc.textContent = s.Description
    row.title = s.Speech || s.Description
    row.onclick = () => {
      const k = clips.findIndex((c) => c.ID === s.ID)
      if (k >= 0) {
        jump(k)
        return
      }
      audition(s)
    }
    row.onkeydown = (e) => {
      if (e.key === 'Enter') row.click()
    }
    if (!used.has(s.ID)) {
      const b = document.createElement('button')
      b.className = 'icon'
      b.innerHTML = icon('plus')
      b.title = 'Insert after current clip'
      b.onclick = (e) => {
        e.stopPropagation()
        change(() => {
          clips.splice(++selected, 0, {
            ID: s.ID,
            In: s.In,
            Out: s.Out,
            Focus: s.Focus ?? 0.5,
            Reason: s.Description,
          })
        })
      }
      row.append(b)
    }
    box.append(row)
  }
}
let auditioning = null
function audition(s) {
  mode(false, 0)
  auditioning = s
  movie.currentTime = s.In
  text('label', 'Source   ·   ' + clock(s.In))
  movie.play().catch(fail)
}
function select(index) {
  selected = index
  cropPreview()
  const c = clips[index]
  if (!c) return
  all('.tile').forEach((el, k) => el.classList.toggle('sel', k === index))
  all('.shot').forEach((el) =>
    el.classList.toggle('sel', Number(el.dataset.id) === c.ID),
  )
  text('clipNum', 'Clip ' + pad(index + 1))
  text('clipLen', len(c).toFixed(2) + 's')
  text('reason', c.Reason)
  $('start').value = round(c.In)
  $('stop').value = round(c.Out)
  $('focus').value = c.Focus
  $('left').disabled = index === 0
  $('right').disabled = index === clips.length - 1
  $('remove').disabled = clips.length === 1
}
function update(t) {
  pos = Math.min(total, Math.max(0, t))
  text('now', timecode(pos))
  $('head').style.left = (100 * pos) / total + '%'
  const i = offsets.findLastIndex((x) => x <= pos + 0.00001)
  if (i >= 0 && i !== selected) select(i)
  const lane = $('lane'),
    px = (pos / total) * $('track').clientWidth
  if (px < lane.scrollLeft || px > lane.scrollLeft + lane.clientWidth)
    lane.scrollLeft = Math.max(0, px - 40)
}
function seek(t) {
  auditioning = null
  update(t)
  text(
    'label',
    rendered
      ? 'H.264   ·   ' + state.Quality.Width + ' × ' + state.Quality.Height
      : 'Original media',
  )
  movie.currentTime = rendered
    ? pos
    : clips[selected].In + pos - offsets[selected]
}
function jump(k) {
  seek(offsets[Math.max(0, Math.min(k, clips.length - 1))])
}
function cropPreview() {
  if (!clips || !clips[selected]) return
  const stage = $('stage'),
    m = project.Scan.Source
  if (rendered || finish.Format === 'source') {
    movie.style.cssText = ''
    return
  }
  const ratio = finish.Format === 'portrait' ? 9 / 16 : 1
  const height = Math.min(stage.clientHeight, stage.clientWidth / ratio)
  const shown = Math.min(1, (ratio * m.Height) / m.Width)
  const focus =
    shown === 1
      ? 0.5
      : Math.max(
          0,
          Math.min(1, (clips[selected].Focus - shown / 2) / (1 - shown)),
        )
  movie.style.width = height * ratio + 'px'
  movie.style.height = height + 'px'
  movie.style.objectFit = 'cover'
  movie.style.objectPosition = 100 * focus + '% 50%'
}
new ResizeObserver(cropPreview).observe($('stage'))
function mode(useExport, t = pos) {
  movie.pause()
  auditioning = null
  rendered = !!useExport
  cropPreview()
  $('sequence').classList.toggle('active', !rendered)
  $('output').classList.toggle('active', rendered)
  show('proxy', false)
  const src = (rendered ? 'cut' : 'original') + '?' + state.Key
  if (movie.getAttribute('src') !== src) movie.src = src
  seek(t)
}
function tick() {
  if (!movie.paused && !movie.seeking && clips) {
    const t = movie.currentTime
    if (auditioning) {
      if (t >= auditioning.Out) {
        movie.pause()
        seek(pos)
      }
    } else if (rendered) {
      update(t)
    } else if (t >= clips[selected].Out - 0.005) {
      if (selected + 1 < clips.length) jump(selected + 1)
      else {
        movie.pause()
        update(total)
      }
    } else {
      update(offsets[selected] + Math.max(0, t - clips[selected].In))
    }
  }
  requestAnimationFrame(tick)
}
movie.onplay = () => {
  $('play').innerHTML = icon('pause')
}
movie.onpause = () => {
  $('play').innerHTML = icon('play')
}
movie.onended = () => {
  if (auditioning) {
    seek(pos)
    return
  }
  if (!rendered && selected < clips.length - 1) {
    jump(selected + 1)
    movie.play().catch(fail)
  } else update(total)
}
movie.onerror = () => {
  if (!rendered) show('proxy', true)
  else fail(Error('Could not play the export. Check system H.264 support.'))
}
function play() {
  if (movie.paused) {
    if (pos >= total - 0.02) seek(0)
    return movie.play()
  }
  movie.pause()
}
on('play', play)
movie.onclick = () => play()?.catch(fail)
on('prev', () => jump(selected - 1))
on('next', () => jump(selected + 1))
on('sequence', () => mode(false))
on('output', () => mode(true))
on('mute', () => {
  movie.muted = !movie.muted
  $('mute').innerHTML = icon(movie.muted ? 'muted' : 'sound')
})
on('fit', () => {
  if (movie.requestFullscreen) return movie.requestFullscreen()
  movie.webkitEnterFullscreen()
})
on('filter', () => {
  filtered = !filtered
  library()
})
$('find').oninput = library
function timeline() {
  if (!clips) return
  const track = $('track'),
    strip = $('strip'),
    ruler = $('ruler')
  track.style.width = Number($('zoom').value) * 100 + '%'
  const width = track.clientWidth
  strip.replaceChildren()
  ruler.replaceChildren()
  const step =
    [0.5, 1, 2, 5, 10, 15, 20, 30, 60, 120, 300, 600, 1800, 3600].find(
      (v) => (v * width) / total >= 68,
    ) || 7200
  for (let t = 0; t < total && (t / total) * width < width - 34; t += step) {
    let mark = document.createElement('span')
    mark.style.left = (t / total) * 100 + '%'
    mark.textContent = clock(t) + (t % 1 ? '.5' : '')
    ruler.append(mark)
  }
  clips.forEach((c, i) => {
    const tile = document.createElement('div')
    tile.className = 'tile' + (i === selected ? ' sel' : '')
    tile.draggable = true
    tile.style.width = (len(c) / total) * 100 + '%'
    tile.title = c.Reason
    const count = Math.max(1, Math.round(((len(c) / total) * width) / 106))
    for (let k = 0; k < count; k++) {
      const img = document.createElement('img')
      img.src = frame(c.ID, k >= count / 2 && shots[c.ID - 1].Frames.length > 1)
      img.alt = ''
      img.draggable = false
      tile.append(img)
    }
    const label = document.createElement('span')
    label.textContent = pad(i + 1)
    tile.append(label)
    tile.ondragstart = (e) => {
      drag = i
      e.dataTransfer.setData('text/plain', String(i))
    }
    tile.ondragover = (e) => {
      e.preventDefault()
      tile.classList.add('over')
    }
    tile.ondragleave = () => tile.classList.remove('over')
    tile.ondrop = (e) => {
      e.preventDefault()
      tile.classList.remove('over')
      if (drag >= 0 && drag !== i) move(drag, i)
      drag = -1
    }
    tile.ondragend = () => {
      drag = -1
    }
    strip.append(tile)
  })
  const canvas = $('wave'),
    ctx = canvas.getContext('2d'),
    h = canvas.clientHeight
  canvas.width = Math.min(width * 2, 16000)
  canvas.height = h * 2
  ctx.scale(canvas.width / width, 2)
  const wave = project.Scan.Wave || []
  for (let i = 0; i < clips.length; i++) {
    const c = clips[i],
      start = (width * offsets[i]) / total,
      stop = start + (width * len(c)) / total
    ctx.fillStyle = '#b3a3ef'
    for (let x = start; x < stop - 1; x += 2) {
      const t = c.In + ((x - start) * total) / width
      const amp = Math.max(
        1,
        (wave[Math.floor((t / project.Scan.Source.Seconds) * wave.length)] ||
          0) *
          (h - 6),
      )
      ctx.fillRect(x, (h - amp) / 2, 1.4, amp)
    }
    ctx.fillStyle = '#16171a'
    ctx.fillRect(stop - 1, 0, 2, h)
  }
  update(pos)
}
$('track').onclick = (e) => {
  const r = $('track').getBoundingClientRect()
  seek(((e.clientX - r.left) / r.width) * total)
}
$('zoom').oninput = timeline
on('plus', () => {
  $('zoom').stepUp()
  timeline()
})
on('minus', () => {
  $('zoom').stepDown()
  timeline()
})
new ResizeObserver(() => {
  if (clips && $('lane').clientWidth) timeline()
}).observe($('lane'))
const snapshot = () => clone({ clips, finish, selected })
function restore(s) {
  clips = s.clips
  finish = s.finish
  selected = s.selected
}
async function change(fn, type = 'edit') {
  if (saving || !clips) return
  saving = true
  movie.pause()
  const old = snapshot()
  try {
    fn()
    await api('save', { Clips: clips, ...finish })
    if (type === 'edit') {
      before.push(old)
      after = []
      if (before.length > 60) before.shift()
    }
    if (type === 'undo') {
      before.pop()
      after.push(old)
    }
    if (type === 'redo') {
      after.pop()
      before.push(old)
    }
    state.Export = false
    state.Quality = {}
    pos = clips.slice(0, selected).reduce((t, c) => t + len(c), 0)
    draw()
    mode(false, pos)
  } catch (e) {
    restore(old)
    draw()
    fail(e)
  } finally {
    saving = false
  }
}
function move(from, to) {
  if (to < 0 || to >= clips.length) return
  return change(() => {
    const [clip] = clips.splice(from, 1)
    clips.splice(to, 0, clip)
    selected = to
  })
}
on('undo', () => before.length && change(() => restore(before.at(-1)), 'undo'))
on('redo', () => after.length && change(() => restore(after.at(-1)), 'redo'))
on('left', () => move(selected, selected - 1))
on('right', () => move(selected, selected + 1))
on(
  'remove',
  () =>
    clips.length > 1 &&
    change(() => {
      clips.splice(selected, 1)
      selected = Math.min(selected, clips.length - 1)
    }),
)
on('split', () => {
  const c = clips[selected],
    x = round(c.In + pos - offsets[selected])
  if (x - c.In < 0.2 || c.Out - x < 0.2)
    throw Error(
      'Place the playhead at least 0.2 seconds from either end of a clip.',
    )
  return change(() => {
    clips.splice(selected + 1, 0, { ...c, In: x })
    c.Out = x
    selected++
  })
})
for (const [id, key] of [
  ['start', 'In'],
  ['stop', 'Out'],
  ['focus', 'Focus'],
]) {
  $(id).onchange = () =>
    change(() => {
      const n = $(id).valueAsNumber
      if (!Number.isFinite(n)) throw Error('Enter a number.')
      clips[selected][key] = n
    })
}
all('[data-format]').forEach(
  (b) => (b.onclick = () => change(() => (finish.Format = b.dataset.format))),
)
$('captions').onchange = () =>
  change(() => (finish.Captions = $('captions').checked))
on('music', async () => {
  const path = await api('music')
  if (path) await change(() => (finish.Music = path))
})
on('clear', () => change(() => (finish.Music = '')))
on('reveal', () => api('reveal'))
async function task(action, name, args = {}) {
  movie.pause()
  await api(action, args)
  text('task', name)
  text('message', 'Starting…')
  $('busy').showModal()
  try {
    while (true) {
      const result = await api('status')
      text('message', result.Message)
      document.querySelector('progress').value = result.Progress
      if (!result.Busy) {
        if (result.Error === 'Cancelled') return
        if (result.Error) throw Error(result.Error)
        await init()
        if (action === 'install') {
          text('problem', 'Local models installed.')
          $('error').showModal()
        }
        break
      }
      await new Promise((r) => setTimeout(r, 450))
    }
  } finally {
    $('busy').close()
  }
}
on('cancel', () => api('cancel'))
$('busy').oncancel = (e) => e.preventDefault()
on('proxy', () => task('proxy', 'Playback'))
on('export', async () => {
  if (!saving) await task('export', 'Exporting movie')
})
on('setup', () => $('install').showModal())
on('download', () => {
  $('install').close()
  return task('install', 'Model setup')
})
all('[data-close]').forEach(
  (b) => (b.onclick = () => b.closest('dialog').close()),
)
async function pick() {
  const m = await api('pick')
  if (!m) return
  text('picked', base(m.Path) + '  ·  ' + clock(m.Seconds))
  sourcePicked = true
  $('voice').checked = m.Audio
  $('voice').disabled = !m.Audio
  $('seconds').max = Math.ceil(m.Seconds)
  if (!$('create').open) $('create').showModal()
}
on('pick', pick)
on('import', pick)
function newCut() {
  movie.pause()
  $('libraryMenu').close()
  $('create').showModal()
}
on('new', newCut)
on('fresh', newCut)
on('generate', async () => {
  if (!sourcePicked) {
    await pick()
    return
  }
  if (!$('seconds').reportValidity()) return
  $('create').close()
  await task('create', 'Building your cut', {
    Brief: $('brief').value,
    Seconds: Number($('seconds').value),
    VisualOnly: !$('voice').checked,
  })
})
on('projects', () => {
  movie.pause()
  $('libraryMenu').showModal()
})
async function openProject() {
  if (await api('open')) {
    $('libraryMenu').close()
    await init()
  }
}
on('browse', openProject)
on('open', openProject)
document.addEventListener('keydown', (e) => {
  if (
    e.target.matches('input,textarea') ||
    document.querySelector('dialog[open]')
  )
    return
  const cmd = e.ctrlKey || e.metaKey
  const key = e.key.toLowerCase()
  if (cmd && key === 'o') {
    e.preventDefault()
    $('open').click()
    return
  }
  if (cmd && key === 'n') {
    e.preventDefault()
    newCut()
    return
  }
  if (!clips) return
  let action
  if (cmd)
    action = { z: e.shiftKey ? 'redo' : 'undo', y: 'redo', e: 'export' }[key]
  else
    action = {
      ' ': 'play',
      s: 'split',
      delete: 'remove',
      backspace: 'remove',
      m: 'mute',
    }[key]
  if (action) {
    e.preventDefault()
    $(action).click()
  }
  if (key === 'arrowleft' || key === 'arrowright') {
    e.preventDefault()
    movie.pause()
    const sign = key === 'arrowleft' ? -1 : 1
    if (e.shiftKey) jump(selected + sign)
    else seek(pos + sign / fps)
  }
})
function artwork() {
  const c = $('artwork'),
    ctx = c.getContext('2d')
  c.width = 1080
  c.height = 340
  for (let k = 0; k < 140; k++) {
    const x = 7 * k + 52,
      u = k / 140
    const h = (0.55 + 0.45 * Math.cos(k * 0.12)) * Math.sin(u * Math.PI)
    ctx.fillStyle = k < 80 ? '#d2fb83' : '#b8a3ff'
    ctx.globalAlpha = 0.2 + 0.8 * Math.sin(Math.PI * u)
    ctx.fillRect(x, 170 - h * 136, 3, 272 * h + 1)
  }
}
requestAnimationFrame(tick)
init().catch(fail)
