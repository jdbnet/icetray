<script setup lang="ts">
import {
  Check,
  Download,
  ImagePlus,
  Info,
  LoaderCircle,
  Music2,
  Pause,
  Pencil,
  Play,
  Plus,
  Radio,
  Settings,
  SkipBack,
  SkipForward,
  Square,
  Trash2,
  Upload,
  Users,
  Volume2,
  X,
} from '@lucide/vue'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  AddStream,
  ExportStreams,
  ImportStreams,
  GetNowPlaying,
  GetPlaybackState,
  GetSettings,
  GetStreams,
  NextStream,
  Pause as PausePlayback,
  PickStreamImage,
  PreviousStream,
  PlayStream,
  RemoveStream,
  ReorderStreams,
  Resume,
  SetAutoplay,
  SetCrossfadeSeconds,
  SetLaunchMinimized,
  SetLaunchOnLogin,
  SetVolume,
  Stop,
  TestStream,
  UpdateStream,
} from '../bindings/github.com/jdbnet/icetray/app'
import type { StreamTestView } from '../bindings/github.com/jdbnet/icetray/models'
import type { NowPlaying, PlaybackState, SettingsView, StreamView, WailsEvent } from './types'
import { Browser, Events } from '@wailsio/runtime'

const webPlayer = import.meta.env.VITE_ICETRAY_WEB === '1'

const iconSize = 18
const iconSizeLg = 22
const iconSizeSm = 15

const CARD_MIN = 112
const CARD_MAX = 220
const CARD_GAP = 16
const CARD_TITLE = 56

const streams = ref<StreamView[]>([])
const playback = ref<PlaybackState>({ playing: false, paused: false, loading: false, streamId: '', volume: 80 })
const settings = ref<SettingsView>({
  autoplay: false,
  launchOnLogin: false,
  launchMinimized: false,
  volume: 80,
  crossfadeSeconds: 2,
  desktop: true,
  version: '',
})
const nowPlaying = ref<NowPlaying>({ station: '', title: '' })

const showModal = ref(false)
const showSettings = ref(false)
const showAbout = ref(false)
const copyrightYear = new Date().getFullYear()
const editMode = ref(false)
const editing = ref<StreamView | null>(null)
const pendingDelete = ref<StreamView | null>(null)
const showImportConfirm = ref(false)
const importReplace = ref(true)
const backupMessage = ref('')
const updateAvailable = ref('')
const updateSiteUrl = 'https://icetray.jdbnet.co.uk'
const BACKUP_MESSAGE_MS = 5000
let backupMessageTimer: ReturnType<typeof setTimeout> | null = null

function setBackupMessage(message: string) {
  if (backupMessageTimer) {
    clearTimeout(backupMessageTimer)
    backupMessageTimer = null
  }
  backupMessage.value = message
  if (!message) return
  backupMessageTimer = setTimeout(() => {
    backupMessage.value = ''
    backupMessageTimer = null
  }, BACKUP_MESSAGE_MS)
}

const formName = ref('')
const formURL = ref('')
const formError = ref('')
const formTesting = ref(false)
const formTest = ref<StreamTestView | null>(null)
const loading = ref(true)
const dragFromId = ref<string | null>(null)
const gridHost = ref<HTMLElement | null>(null)
const cardSize = ref(CARD_MAX)
const gridCols = ref(2)
const gridOverflow = ref(false)

let gridObserver: ResizeObserver | null = null

function columnsForSize(width: number, size: number): number {
  return Math.max(1, Math.floor((width + CARD_GAP) / (size + CARD_GAP)))
}

function gridFits(count: number, width: number, height: number, size: number): boolean {
  const cols = columnsForSize(width, size)
  const rows = Math.ceil(count / cols)
  const totalW = cols * size + (cols - 1) * CARD_GAP
  const totalH = rows * (size + CARD_TITLE) + (rows - 1) * CARD_GAP
  return totalW <= width + 0.5 && totalH <= height + 0.5
}

function fitStationGrid(count: number, width: number, height: number): { size: number; cols: number; overflow: boolean } {
  const minSize = Math.min(CARD_MIN, Math.max(72, Math.floor(width)))
  if (count < 1 || width < 1 || height < 1) {
    return { size: CARD_MAX, cols: 1, overflow: false }
  }
  if (gridFits(count, width, height, CARD_MAX)) {
    return { size: CARD_MAX, cols: columnsForSize(width, CARD_MAX), overflow: false }
  }
  let lo = minSize
  let hi = CARD_MAX
  let best = minSize
  while (lo <= hi) {
    const mid = Math.floor((lo + hi) / 2)
    if (gridFits(count, width, height, mid)) {
      best = mid
      lo = mid + 1
    } else {
      hi = mid - 1
    }
  }
  return {
    size: best,
    cols: columnsForSize(width, best),
    overflow: !gridFits(count, width, height, best),
  }
}

function measureGrid() {
  const el = gridHost.value
  if (!el) return
  const styles = getComputedStyle(el)
  const width = el.clientWidth - parseFloat(styles.paddingLeft) - parseFloat(styles.paddingRight)
  const height = el.clientHeight - parseFloat(styles.paddingTop) - parseFloat(styles.paddingBottom)
  const layout = fitStationGrid(streams.value.length, width, height)
  cardSize.value = layout.size
  gridCols.value = layout.cols
  gridOverflow.value = layout.overflow
}

const currentStream = computed(() => streams.value.find((s) => s.id === playback.value.streamId))
const displayTitle = computed(() => nowPlaying.value.title || currentStream.value?.name || 'Nothing playing')
const displaySubtitle = computed(() => {
  if (playback.value.loading) return 'Connecting…'
  if (nowPlaying.value.station && nowPlaying.value.title) return nowPlaying.value.station
  if (nowPlaying.value.genre) return nowPlaying.value.genre
  return currentStream.value?.url || 'Select a stream to begin'
})

let unsubs: Array<() => void> = []
let nowPlayingGeneration = 0

function applyNowPlaying(next: NowPlaying) {
  const generation = next.generation ?? 0
  if (generation < nowPlayingGeneration) return
  if (generation > nowPlayingGeneration) nowPlayingGeneration = generation
  nowPlaying.value = next
}

async function refreshStreams() {
  streams.value = (await GetStreams()) ?? []
}

async function refreshPlayback() {
  playback.value = await GetPlaybackState()
}

function versionParts(value: string): number[] {
  return value
    .trim()
    .replace(/^v/i, '')
    .split('.')
    .map((part) => {
      const n = Number.parseInt(part, 10)
      return Number.isFinite(n) ? n : 0
    })
}

function isNewerVersion(latest: string, current: string): boolean {
  const next = versionParts(latest)
  const now = versionParts(current)
  const length = Math.max(next.length, now.length)
  for (let i = 0; i < length; i++) {
    const a = next[i] ?? 0
    const b = now[i] ?? 0
    if (a !== b) return a > b
  }
  return false
}

async function checkForUpdate() {
  if (webPlayer || !settings.value.desktop) return
  try {
    const response = await fetch(`${updateSiteUrl}/version.json`, { cache: 'no-store' })
    if (!response.ok) return
    const body = (await response.json()) as { version?: string }
    const latest = (body.version ?? '').trim()
    if (latest && isNewerVersion(latest, settings.value.version)) {
      updateAvailable.value = latest.replace(/^v/i, '')
    }
  } catch {
    updateAvailable.value = ''
  }
}

async function refreshSettings() {
  settings.value = await GetSettings()
}

async function refreshNowPlaying() {
  applyNowPlaying(await GetNowPlaying())
}

async function loadAll() {
  loading.value = true
  await Promise.all([refreshStreams(), refreshPlayback(), refreshSettings(), refreshNowPlaying()])
  loading.value = false
}

function openAdd() {
  editing.value = null
  formName.value = ''
  formURL.value = ''
  formError.value = ''
  formTest.value = null
  showModal.value = true
}

function openEdit(stream: StreamView) {
  editing.value = stream
  formName.value = stream.name
  formURL.value = stream.url
  formError.value = ''
  formTest.value = null
  showModal.value = true
}

async function testStream() {
  formError.value = ''
  formTest.value = null
  formTesting.value = true
  try {
    formTest.value = await TestStream(formURL.value)
  } catch (e: any) {
    formTest.value = { ok: false, error: e?.message || 'Could not test stream' }
  } finally {
    formTesting.value = false
  }
}

async function saveStream() {
  formError.value = ''
  try {
    if (editing.value) {
      await UpdateStream(editing.value.id, formName.value, formURL.value)
    } else {
      await AddStream(formName.value, formURL.value)
    }
    showModal.value = false
    await refreshStreams()
  } catch (e: any) {
    formError.value = e?.message || 'Failed to save stream'
  }
}

function requestDelete(stream: StreamView) {
  pendingDelete.value = stream
}

function cancelDelete() {
  pendingDelete.value = null
}

async function confirmDelete() {
  const stream = pendingDelete.value
  if (!stream) return
  pendingDelete.value = null
  await RemoveStream(stream.id)
  await refreshStreams()
  await refreshPlayback()
  if (streams.value.length === 0) {
    editMode.value = false
  }
}

function toggleEditMode() {
  if (streams.value.length === 0) return
  editMode.value = !editMode.value
}

function onCardClick(stream: StreamView) {
  if (editMode.value) return
  play(stream)
}

function onCardDragStart(event: DragEvent, id: string) {
  if (!editMode.value) return
  dragFromId.value = id
  event.dataTransfer?.setData('text/plain', id)
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
  }
}

function onCardDragOver(event: DragEvent) {
  if (!editMode.value) return
  event.preventDefault()
  if (event.dataTransfer) {
    event.dataTransfer.dropEffect = 'move'
  }
}

async function onCardDrop(event: DragEvent, targetId: string) {
  event.preventDefault()
  const fromId = dragFromId.value || event.dataTransfer?.getData('text/plain') || ''
  dragFromId.value = null
  if (!fromId || fromId === targetId) return
  const list = [...streams.value]
  const from = list.findIndex((s) => s.id === fromId)
  const to = list.findIndex((s) => s.id === targetId)
  if (from < 0 || to < 0) return
  const [item] = list.splice(from, 1)
  list.splice(to, 0, item)
  streams.value = list
  await ReorderStreams(list.map((s) => s.id))
}

function onCardDragEnd() {
  dragFromId.value = null
}

async function uploadImage(stream: StreamView) {
  try {
    const updated = await PickStreamImage(stream.id)
    if (!updated?.id) return
    const idx = streams.value.findIndex((s) => s.id === stream.id)
    if (idx >= 0) {
      streams.value[idx] = { ...streams.value[idx], ...updated }
    }
  } catch {
    // user cancelled picker
  }
}

async function play(stream: StreamView) {
  await PlayStream(stream.id)
  await refreshPlayback()
  await refreshNowPlaying()
}

async function togglePlay() {
  if (playback.value.loading) {
    await Stop()
    nowPlaying.value = { station: '', title: '' }
    await refreshPlayback()
    return
  }
  if (playback.value.playing) {
    await PausePlayback()
  } else if (playback.value.paused) {
    await Resume()
  } else if (currentStream.value) {
    await PlayStream(currentStream.value.id)
  } else if (streams.value.length > 0) {
    await PlayStream(streams.value[0].id)
  }
  await refreshPlayback()
}

async function previousStream() {
  if (streams.value.length === 0) return
  await PreviousStream()
  await refreshPlayback()
  await refreshNowPlaying()
}

async function nextStream() {
  if (streams.value.length === 0) return
  await NextStream()
  await refreshPlayback()
  await refreshNowPlaying()
}

async function stopPlayback() {
  await Stop()
  nowPlaying.value = { station: '', title: '' }
  await refreshPlayback()
}

async function onVolumeInput(event: Event) {
  const value = Number((event.target as HTMLInputElement).value)
  playback.value.volume = value
  await SetVolume(value)
}

async function setAutoplay(enabled: boolean) {
  await SetAutoplay(enabled)
  settings.value.autoplay = enabled
}

async function setLaunchOnLogin(enabled: boolean) {
  await SetLaunchOnLogin(enabled)
  settings.value.launchOnLogin = enabled
}

async function setLaunchMinimized(enabled: boolean) {
  await SetLaunchMinimized(enabled)
  settings.value.launchMinimized = enabled
}

async function onCrossfadeInput(event: Event) {
  const value = Number((event.target as HTMLInputElement).value)
  settings.value.crossfadeSeconds = value
  await SetCrossfadeSeconds(value)
}

function isDialogCancelled(err: unknown): boolean {
  const msg = (err as { message?: string })?.message ?? ''
  return msg.toLowerCase().includes('cancel')
}

async function exportStreams() {
  setBackupMessage('')
  try {
    await ExportStreams()
    setBackupMessage(settings.value.desktop ? 'Export saved.' : 'Choose where to save the backup.')
  } catch (e: unknown) {
    if (isDialogCancelled(e)) return
    setBackupMessage((e as { message?: string })?.message || 'Export failed')
  }
}

function openImportConfirm() {
  importReplace.value = true
  setBackupMessage('')
  showImportConfirm.value = true
}

function cancelImport() {
  showImportConfirm.value = false
}

async function confirmImport() {
  showImportConfirm.value = false
  setBackupMessage('')
  try {
    const result = await ImportStreams(importReplace.value)
    if (result.imported === 0) {
      setBackupMessage(
        importReplace.value
          ? 'Import finished but no streams were loaded.'
          : 'No new streams to add (URLs already present).',
      )
    } else {
      setBackupMessage(`Imported ${result.imported} stream(s).`)
    }
    await refreshStreams()
    await refreshPlayback()
    await refreshSettings()
  } catch (e: unknown) {
    if (isDialogCancelled(e)) return
    setBackupMessage((e as { message?: string })?.message || 'Import failed')
  }
}

watch(() => streams.value.length, () => nextTick(measureGrid))
watch(showSettings, (open) => {
  nextTick(measureGrid)
  if (!open) setBackupMessage('')
})

onMounted(async () => {
  await loadAll()
  void checkForUpdate()
  await nextTick()
  gridObserver = new ResizeObserver(() => measureGrid())
  if (gridHost.value) gridObserver.observe(gridHost.value)
  measureGrid()
  unsubs.push(
    Events.On('playback:state', (event: WailsEvent<PlaybackState>) => {
      playback.value = event.data
    }),
    Events.On('nowplaying:update', (event: WailsEvent<NowPlaying>) => {
      applyNowPlaying(event.data)
    }),
    Events.On('streams:changed', () => {
      refreshStreams()
    }),
  )
})

onUnmounted(() => {
  if (backupMessageTimer) clearTimeout(backupMessageTimer)
  gridObserver?.disconnect()
  gridObserver = null
  unsubs.forEach((u) => u())
})
</script>

<template>
  <div class="flex h-full min-h-0 flex-col">
    <header class="flex items-center justify-between border-b border-white/10 px-4 py-3 sm:px-6 sm:py-4">
      <div>
        <h1 class="text-xl font-semibold tracking-tight">IceTray</h1>
        <p class="text-sm text-zinc-400">Your Icecast stations</p>
      </div>
      <div class="flex gap-2">
        <button
          v-if="streams.length > 0"
          class="icon-btn"
          :class="editMode ? 'icon-btn-active' : ''"
          title="Edit streams"
          aria-label="Edit streams"
          :aria-pressed="editMode"
          @click="toggleEditMode"
        >
          <Pencil :size="iconSize" />
        </button>
        <button
          class="icon-btn"
          :class="showSettings ? 'icon-btn-active' : ''"
          title="Settings"
          aria-label="Settings"
          @click="showSettings = !showSettings"
        >
          <Settings :size="iconSize" />
        </button>
        <button class="icon-btn icon-btn-primary" title="Add stream" aria-label="Add stream" @click="openAdd">
          <Plus :size="iconSize" />
        </button>
      </div>
    </header>

    <div v-if="showSettings" class="border-b border-white/10 bg-white/5 px-4 py-4 sm:px-6">
      <p class="mb-3 text-sm font-medium text-zinc-300">Settings</p>
      <div class="space-y-4">
        <div v-if="!webPlayer" class="setting-row">
          <div class="setting-copy">
            <p class="setting-title">Autoplay on startup</p>
          </div>
          <label class="setting-switch">
            <input
              type="checkbox"
              :checked="settings.autoplay"
              aria-label="Autoplay on startup"
              @change="setAutoplay(($event.target as HTMLInputElement).checked)"
            />
            <span class="setting-switch-track" />
          </label>
        </div>
        <div v-if="settings.desktop && !webPlayer" class="setting-row">
          <div class="setting-copy">
            <p class="setting-title">Launch on login</p>
          </div>
          <label class="setting-switch">
            <input
              type="checkbox"
              :checked="settings.launchOnLogin"
              aria-label="Launch on login"
              @change="setLaunchOnLogin(($event.target as HTMLInputElement).checked)"
            />
            <span class="setting-switch-track" />
          </label>
        </div>
        <div v-if="!webPlayer" class="setting-row">
          <div class="setting-copy">
            <p class="setting-title">Stream crossfade</p>
          </div>
          <div class="flex w-36 shrink-0 items-center gap-3 sm:w-52">
            <input
              type="range"
              min="0"
              max="8"
              step="1"
              :value="settings.crossfadeSeconds"
              class="w-full accent-emerald-400"
              :title="`Crossfade ${settings.crossfadeSeconds}s`"
              :aria-label="`Crossfade ${settings.crossfadeSeconds} seconds`"
              @input="onCrossfadeInput"
            />
            <span class="w-8 shrink-0 text-right font-mono text-sm text-zinc-400"
              >{{ settings.crossfadeSeconds }}s</span
            >
          </div>
        </div>
        <div v-if="settings.desktop && !webPlayer" class="setting-row">
          <div class="setting-copy">
            <p class="setting-title">Start minimised</p>
          </div>
          <label class="setting-switch">
            <input
              type="checkbox"
              :checked="settings.launchMinimized"
              aria-label="Start minimised"
              @change="setLaunchMinimized(($event.target as HTMLInputElement).checked)"
            />
            <span class="setting-switch-track" />
          </label>
        </div>
        <div class="setting-row">
          <div class="setting-copy">
            <p class="setting-title">Backup streams</p>
            <p v-if="backupMessage" class="mt-2 text-sm text-emerald-300/90">{{ backupMessage }}</p>
          </div>
          <div class="flex shrink-0 flex-wrap gap-2">
            <button type="button" class="text-btn gap-2" @click="exportStreams">
              <Download :size="iconSizeSm" />
              Export
            </button>
            <button type="button" class="text-btn gap-2" @click="openImportConfirm">
              <Upload :size="iconSizeSm" />
              Import
            </button>
          </div>
        </div>
        <div class="setting-row">
          <p class="setting-title">About</p>
          <button type="button" class="text-btn gap-2" @click="showAbout = true">
            <Info :size="iconSizeSm" />
            About
          </button>
        </div>
        <div v-if="!webPlayer" class="setting-row">
          <p class="setting-title">Version</p>
          <p class="font-mono text-sm text-zinc-400">
            {{ settings.version }}
            <button
              v-if="updateAvailable"
              type="button"
              class="ml-2 text-emerald-300 underline-offset-2 hover:underline"
              @click="Browser.OpenURL(updateSiteUrl)"
            >
              {{ updateAvailable }} available
            </button>
          </p>
        </div>
      </div>
    </div>

    <main
      ref="gridHost"
      class="min-h-0 flex-1 px-4 py-4 sm:px-6 sm:py-6"
      :class="gridOverflow ? 'overflow-y-auto' : 'overflow-hidden'"
    >
      <div v-if="loading" class="flex items-center gap-2 text-zinc-400">
        <LoaderCircle :size="iconSize" class="animate-spin" />
      </div>
      <div v-else-if="streams.length === 0" class="rounded-2xl border border-dashed border-white/10 p-12 text-center">
        <Music2 :size="48" class="mx-auto text-zinc-600" />
        <p class="mt-4 text-lg text-zinc-300">No streams yet</p>
        <button class="icon-btn icon-btn-primary mx-auto mt-6" title="Add stream" aria-label="Add stream" @click="openAdd">
          <Plus :size="iconSize" />
        </button>
      </div>
      <div
        v-else
        class="station-grid"
        :class="gridOverflow ? 'station-grid-overflow' : 'station-grid-fit'"
        :style="{
          gridTemplateColumns: `repeat(${gridCols}, ${cardSize}px)`,
          gap: CARD_GAP + 'px',
        }"
      >
        <article
          v-for="stream in streams"
          :key="stream.id"
          class="group relative overflow-hidden rounded-2xl border border-white/10 bg-white/5 transition hover:border-emerald-400/40 hover:bg-white/10"
          :class="[
            playback.streamId === stream.id ? 'ring-2 ring-emerald-400/60' : '',
            editMode ? 'cursor-grab' : '',
            dragFromId === stream.id ? 'opacity-70' : '',
          ]"
          :style="{ width: cardSize + 'px' }"
          :draggable="editMode"
          @dragstart="onCardDragStart($event, stream.id)"
          @dragover="onCardDragOver"
          @drop="onCardDrop($event, stream.id)"
          @dragend="onCardDragEnd"
        >
          <button class="block w-full text-left" :tabindex="editMode ? -1 : 0" @click="onCardClick(stream)">
            <div
              class="relative overflow-hidden bg-zinc-900"
              :style="{ width: cardSize + 'px', height: cardSize + 'px' }"
            >
              <img
                v-if="stream.imageData"
                :src="stream.imageData"
                :alt="stream.name"
                class="h-full w-full object-contain p-3"
              />
              <div v-else class="flex h-full items-center justify-center bg-gradient-to-br from-zinc-800 to-zinc-900 text-zinc-600">
                <Music2 :size="40" />
              </div>
              <div
                v-if="!editMode"
                class="absolute inset-0 flex items-center justify-center bg-black/40 opacity-0 transition group-hover:opacity-100"
              >
                <Play :size="32" class="text-white" fill="currentColor" />
              </div>
            </div>
            <div class="p-3">
              <h2 class="truncate font-medium">{{ stream.name }}</h2>
            </div>
          </button>
          <div v-if="editMode" class="absolute right-2 top-2 z-10 flex gap-1" @mousedown.stop @pointerdown.stop>
            <button class="card-action-btn" title="Upload artwork" aria-label="Upload artwork" draggable="false" @click.stop="uploadImage(stream)">
              <ImagePlus :size="iconSizeSm" />
            </button>
            <button class="card-action-btn" title="Edit stream" aria-label="Edit stream" draggable="false" @click.stop="openEdit(stream)">
              <Pencil :size="iconSizeSm" />
            </button>
            <button class="card-action-btn card-action-btn-danger" title="Delete stream" aria-label="Delete stream" draggable="false" @click.stop="requestDelete(stream)">
              <Trash2 :size="iconSizeSm" />
            </button>
          </div>
        </article>
      </div>
    </main>

    <footer class="border-t border-white/10 bg-black/40 px-4 py-3 backdrop-blur sm:px-6 sm:py-4">
      <div class="flex flex-wrap items-center gap-3 sm:gap-4">
        <div class="h-12 w-12 shrink-0 overflow-hidden rounded-lg bg-zinc-800 sm:h-14 sm:w-14">
          <img
            v-if="currentStream?.imageData"
            :src="currentStream.imageData"
            class="h-full w-full object-contain p-1"
            alt=""
          />
          <div v-else class="flex h-full items-center justify-center text-zinc-500">
            <Music2 :size="iconSizeLg" />
          </div>
        </div>
        <div class="min-w-0 flex-1">
          <p class="truncate font-medium">{{ displayTitle }}</p>
          <p class="truncate text-sm text-zinc-400">{{ displaySubtitle }}</p>
          <p v-if="nowPlaying.listeners" class="flex items-center gap-1 text-xs text-zinc-500">
            <Users :size="12" />
            {{ nowPlaying.listeners }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <button
            class="icon-btn icon-btn-lg"
            title="Previous station"
            aria-label="Previous station"
            :disabled="streams.length === 0"
            @click="previousStream"
          >
            <SkipBack :size="iconSize" fill="currentColor" />
          </button>
          <button
            class="icon-btn icon-btn-lg"
            :title="playback.playing ? 'Pause' : playback.loading ? 'Cancel' : 'Play'"
            :aria-label="playback.playing ? 'Pause' : playback.loading ? 'Cancel' : 'Play'"
            @click="togglePlay"
          >
            <Pause v-if="playback.playing" :size="iconSizeLg" fill="currentColor" />
            <LoaderCircle v-else-if="playback.loading" :size="iconSizeLg" class="animate-spin" />
            <Play v-else :size="iconSizeLg" fill="currentColor" />
          </button>
          <button
            class="icon-btn icon-btn-lg"
            title="Next station"
            aria-label="Next station"
            :disabled="streams.length === 0"
            @click="nextStream"
          >
            <SkipForward :size="iconSize" fill="currentColor" />
          </button>
          <button class="icon-btn icon-btn-lg" title="Stop" aria-label="Stop" @click="stopPlayback">
            <Square :size="iconSize" fill="currentColor" />
          </button>
        </div>
        <div v-if="settings.desktop" class="flex w-full items-center gap-2 sm:w-44 sm:max-w-none">
          <Volume2 :size="iconSizeSm" class="shrink-0 text-zinc-500" />
          <input
            type="range"
            min="0"
            max="100"
            :value="playback.volume"
            class="w-full accent-emerald-400"
            :title="`Volume ${playback.volume}%`"
            :aria-label="`Volume ${playback.volume}%`"
            @input="onVolumeInput"
          />
        </div>
      </div>
    </footer>

    <div v-if="showAbout" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4" @click.self="showAbout = false">
      <div class="max-h-[90vh] w-full max-w-lg overflow-y-auto rounded-2xl border border-white/10 bg-zinc-900 p-6 shadow-2xl">
        <div class="flex items-start justify-between gap-4">
          <div class="flex items-center gap-4">
            <img src="/icon.png" alt="" class="h-16 w-16 rounded-2xl" />
            <div>
              <h3 class="text-lg font-semibold">About IceTray</h3>
              <p v-if="settings.version && !webPlayer" class="font-mono text-sm text-zinc-400">{{ settings.version }}</p>
            </div>
          </div>
          <button class="icon-btn" title="Close" aria-label="Close" @click="showAbout = false">
            <X :size="iconSize" />
          </button>
        </div>
        <div class="mt-5 space-y-4 text-sm leading-relaxed text-zinc-300">
          <p>
            IceTray is a simple, dedicated player for internet radio. Add any stream you like, whether it's your own
            Icecast server or a station you love, and it stays exactly where you put it.
          </p>
          <p>
            I built IceTray because I couldn't find an app that did this well. Most radio apps are built around their
            own catalogue, so adding a custom stream is a chore, it can disappear without warning, and you get pushed
            adverts for stations you never asked for. I wanted something that just plays the streams I choose, with no
            ads and no clutter.
          </p>
          <p>
            IceTray is for anyone who listens to internet radio, and especially for people who run their own Icecast
            servers. It's free and open source, and it works the same way on Windows, macOS, Linux and Android.
          </p>
          <p>
            <span class="font-medium text-zinc-100">Website:</span>
            <button
              type="button"
              class="ml-1 text-emerald-300 underline-offset-2 hover:underline"
              @click="Browser.OpenURL('https://icetray.jdbnet.co.uk/')"
            >
              icetray.jdbnet.co.uk
            </button>
          </p>
          <p>
            <span class="font-medium text-zinc-100">Licence:</span>
            GNU General Public License v3.0<br />
            Copyright © {{ copyrightYear }} JDB-NET Limited
          </p>
        </div>
      </div>
    </div>

    <div v-if="showModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
      <div class="w-full max-w-md rounded-2xl border border-white/10 bg-zinc-900 p-6 shadow-2xl">
        <div class="flex items-center justify-between">
          <h3 class="text-lg font-semibold">{{ editing ? 'Edit stream' : 'Add stream' }}</h3>
          <button class="icon-btn" title="Close" aria-label="Close" @click="showModal = false">
            <X :size="iconSize" />
          </button>
        </div>
        <div class="mt-4 space-y-3">
          <input
            v-model="formName"
            placeholder="Station name"
            class="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 outline-none focus:border-emerald-400"
          />
          <input
            v-model="formURL"
            type="url"
            inputmode="url"
            autocapitalize="none"
            autocomplete="url"
            autocorrect="off"
            spellcheck="false"
            placeholder="https://example.com/stream.mp3"
            class="w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 outline-none focus:border-emerald-400"
            @input="formTest = null"
          />
          <div v-if="formTest?.ok" class="space-y-1 text-sm text-emerald-300">
            <p>Stream connected.</p>
            <p v-if="formTest.name">{{ formTest.name }}</p>
            <p v-if="formTest.contentType" class="text-zinc-400">{{ formTest.contentType }}</p>
            <p v-if="formTest.bitrate" class="text-zinc-400">{{ formTest.bitrate }}</p>
            <p v-if="formTest.genre" class="text-zinc-400">{{ formTest.genre }}</p>
          </div>
          <p v-else-if="formTest && !formTest.ok" class="text-sm text-red-400">{{ formTest.error }}</p>
          <p v-if="formError" class="text-sm text-red-400">{{ formError }}</p>
        </div>
        <div class="mt-6 flex justify-end gap-2">
          <button
            v-if="!webPlayer"
            class="icon-btn"
            title="Test stream"
            aria-label="Test stream"
            :disabled="formTesting"
            @click="testStream"
          >
            <LoaderCircle v-if="formTesting" :size="iconSize" class="animate-spin" />
            <Radio v-else :size="iconSize" />
          </button>
          <button class="icon-btn" title="Cancel" aria-label="Cancel" @click="showModal = false">
            <X :size="iconSize" />
          </button>
          <button class="icon-btn icon-btn-primary" title="Save" aria-label="Save" @click="saveStream">
            <Check :size="iconSize" />
          </button>
        </div>
      </div>
    </div>
    <div v-if="showImportConfirm" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4" @click.self="cancelImport">
      <div class="w-full max-w-md rounded-2xl border border-white/10 bg-zinc-900 p-6 shadow-2xl">
        <h3 class="text-lg font-semibold">Import streams</h3>
        <label class="mt-4 flex cursor-pointer items-start gap-3 text-sm text-zinc-300">
          <input v-model="importReplace" type="checkbox" class="mt-1" />
          <span>Replace existing streams</span>
        </label>
        <div class="mt-6 flex justify-end gap-2">
          <button type="button" class="text-btn" @click="cancelImport">Cancel</button>
          <button type="button" class="text-btn text-btn-danger" @click="confirmImport">Import</button>
        </div>
      </div>
    </div>

    <div v-if="pendingDelete" class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4" @click.self="cancelDelete">
      <div class="w-full max-w-md rounded-2xl border border-white/10 bg-zinc-900 p-6 shadow-2xl">
        <div class="flex items-center justify-between">
          <h3 class="text-lg font-semibold">Remove stream</h3>
          <button class="icon-btn" title="Close" aria-label="Close" @click="cancelDelete">
            <X :size="iconSize" />
          </button>
        </div>
        <p class="mt-4 text-sm text-zinc-300">
          Remove <span class="font-medium text-white">{{ pendingDelete.name }}</span>? This cannot be undone.
        </p>
        <div class="mt-6 flex justify-end gap-2">
          <button class="text-btn" type="button" @click="cancelDelete">Cancel</button>
          <button class="text-btn text-btn-danger" type="button" @click="confirmDelete">Remove</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.station-grid {
  display: grid;
  justify-content: center;
  width: 100%;
  min-height: 100%;
}

.station-grid-fit {
  align-content: center;
}

.station-grid-overflow {
  align-content: start;
}

.icon-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  border: 1px solid rgb(255 255 255 / 0.1);
  background: rgb(255 255 255 / 0.05);
  padding: 0.5rem;
  color: rgb(212 212 216);
  transition: background-color 150ms, color 150ms, border-color 150ms;
}

.icon-btn:hover {
  background: rgb(255 255 255 / 0.12);
  color: rgb(255 255 255);
}

.icon-btn:disabled,
.icon-btn:disabled:hover {
  opacity: 0.35;
  background: rgb(255 255 255 / 0.05);
  color: rgb(212 212 216);
  cursor: default;
}

.icon-btn-active {
  border-color: rgb(52 211 153 / 0.5);
  background: rgb(52 211 153 / 0.15);
  color: rgb(110 231 183);
}

.icon-btn-primary {
  border-color: rgb(52 211 153 / 0.4);
  background: rgb(52 211 153);
  color: rgb(0 0 0);
}

.icon-btn-primary:hover {
  background: rgb(74 222 128);
  color: rgb(0 0 0);
}

.icon-btn-lg {
  padding: 0.75rem;
}

.setting-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.setting-copy {
  min-width: 0;
}

.setting-title {
  font-size: 0.9375rem;
  font-weight: 500;
  color: rgb(244 244 245);
}

.setting-switch {
  position: relative;
  display: inline-flex;
  flex-shrink: 0;
  cursor: pointer;
}

.setting-switch input {
  position: absolute;
  opacity: 0;
  width: 0;
  height: 0;
}

.setting-switch-track {
  display: block;
  width: 2.75rem;
  height: 1.5rem;
  border-radius: 9999px;
  background: rgb(63 63 70);
  transition: background-color 150ms;
}

.setting-switch-track::after {
  content: '';
  position: absolute;
  top: 0.1875rem;
  left: 0.1875rem;
  width: 1.125rem;
  height: 1.125rem;
  border-radius: 9999px;
  background: rgb(255 255 255);
  transition: transform 150ms;
}

.setting-switch input:checked + .setting-switch-track {
  background: rgb(52 211 153);
}

.setting-switch input:checked + .setting-switch-track::after {
  transform: translateX(1.25rem);
}

.setting-switch input:focus-visible + .setting-switch-track {
  outline: 2px solid rgb(52 211 153 / 0.6);
  outline-offset: 2px;
}

.card-action-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 0.375rem;
  background: rgb(0 0 0 / 0.65);
  padding: 0.375rem;
  color: rgb(228 228 231);
  backdrop-filter: blur(4px);
  transition: background-color 150ms, color 150ms;
}

.card-action-btn:hover {
  background: rgb(0 0 0 / 0.85);
  color: rgb(255 255 255);
}

.card-action-btn-danger:hover {
  color: rgb(252 165 165);
}

.text-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 0.75rem;
  border: 1px solid rgb(255 255 255 / 0.1);
  background: rgb(255 255 255 / 0.05);
  padding: 0.5rem 0.9rem;
  font-size: 0.875rem;
  font-weight: 500;
  color: rgb(212 212 216);
  transition: background-color 150ms, color 150ms, border-color 150ms;
}

.text-btn:hover {
  background: rgb(255 255 255 / 0.12);
  color: rgb(255 255 255);
}

.text-btn:disabled {
  opacity: 0.5;
  cursor: default;
}

.text-btn-danger {
  border-color: rgb(248 113 113 / 0.4);
  background: rgb(239 68 68);
  color: rgb(255 255 255);
}

.text-btn-danger:hover {
  background: rgb(248 113 113);
  color: rgb(255 255 255);
}
</style>
