<template>
  <div :class="['container', settings.theme]">
    <MenuBar
      :monitorActive="monitorActive"
      :pauseStatus="pauseStatus"
      @toggleTheme="toggleTheme"
      @handleExport="handleExport"
      @openStatus="openStatusModal"
      @openPath="modalType = 'path'"
      @openAdd="openAddModal"
    />

    <section v-if="showOCRPanel" class="ocr-panel">
      <div class="ocr-controls">
        <input v-model="ocrState.username" class="ocr-input" placeholder="OCR账号(可空)" />
        <input v-model="ocrState.password" class="ocr-input" type="password" placeholder="OCR密码(可空)" />
        <input v-model="ocrState.credentialFile" class="ocr-input ocr-file" placeholder="凭据文件路径" />
        <input v-model.number="ocrState.intervalMs" class="ocr-input ocr-interval" type="number" min="100" step="100" />
        <label class="ocr-toggle">
          <input v-model="ocrState.testMode" type="checkbox" />
          测试模式
        </label>
        <button class="ocr-btn" @click="startGenshinOCRFlow">启动EasyOCR流程</button>
        <button class="ocr-btn danger" @click="stopGenshinOCRFlow">停止</button>
      </div>
      <div class="ocr-status-line">
        <span>OCR状态: {{ ocrState.running ? '运行中' : '未运行' }}</span>
        <span class="ocr-mode">模式: {{ ocrState.lastPreprocessMode || '-' }}</span>
        <span>界面: {{ ocrState.lastInterface || '-' }}</span>
        <span>动作: {{ ocrState.lastAction || '-' }}</span>
        <span v-if="ocrState.lastError" class="ocr-error">错误: {{ ocrState.lastError }}</span>
      </div>
      <pre class="ocr-log">{{ formattedOCRLogs }}</pre>
    </section>

    <div class="tab-bar">
      <div
        v-for="game in games"
        :key="game.id"
        :class="['tab', activeTab === game.id ? 'active' : '']"
        @click="activeTab = game.id"
      >
        {{ game.name }}
      </div>
    </div>

    <main class="content-area">
      <div v-if="filteredAccounts.length > 0" class="account-grid">
        <div
          v-for="acc in filteredAccounts"
          :key="acc.id"
          class="account-draggable"
          :class="{ 'drag-over': dragState.overId === acc.id && dragState.sourceId !== acc.id }"
          draggable="true"
          @dragstart="onCardDragStart(acc, $event)"
          @dragover="onCardDragOver(acc, $event)"
          @drop="onCardDrop(acc, $event)"
          @dragend="onCardDragEnd"
        >
          <AccountCard
            :account="acc"
            @copy="copyToClipboard"
            @togglePass="togglePassword"
            @run="handleRunRequest"
            @edit="openEditModal"
            @delete="handleDelete"
          />
        </div>
      </div>
      <div v-else class="empty-state">暂无账号，请点击上方“添加账号”</div>
    </main>

    <Modals
      :isOpen="isAnyModalOpen"
      :activeType="modalType"
      :newAcc="newAcc"
      :statusTip="statusTip"
      :messageText="messageText"
      :pauseStatus="pauseStatus"
      :runContext="runContext"
      :zzzCalibrate="zzzCalibrate"
      :games="games"
      :gamePaths="settings.game_paths"
      @close="closeModal"
      @confirmAdd="handleAdd"
      @confirmEdit="handleEdit"
      @runAction="handleRunAction"
      @openZZZCalibrate="openZZZCalibrate"
      @startZZZCalibrate="handleCalibrateZZZ"
      @captureDebug="handleCaptureDebug"
      @togglePause="togglePause"
      @confirmLoginSuccess="handleManualConfirmLoginSuccess"
      @stopMonitor="handleStopMonitor"
      @updatePath="updatePathValue"
      @browse="handleBrowse"
      @savePaths="handleSavePaths"
      @cancelStop="modalType = 'status'"
      @confirmStop="confirmStopMonitor"
      @confirmDelete="confirmDelete"
    />

    <button class="ocr-floating-toggle" @click="toggleOCRPanel">
      {{ showOCRPanel ? '隐藏OCR区域' : '显示OCR区域' }}
    </button>
  </div>
</template>

<script setup>
import { ref, reactive, computed, onMounted, onUnmounted } from 'vue'
import MenuBar from './components/MenuBar.vue'
import AccountCard from './components/AccountCard.vue'
import Modals from './components/Modals.vue'

import {
  GetSettings,
  SaveTheme,
  SaveGamePaths,
  SaveAccountsOrder,
  SelectGameFile,
  AddAccount,
  DeleteAccount,
  UpdateAccount,
  GetPlaintext,
  ExportBackup,
  CaptureDebugWindow,
  ExecuteLoginAction,
  ConfirmLoginSuccess,
  IsGameRunning,
  StopMonitor,
  TogglePauseMonitor,
  GetMonitorStatus,
  CalibrateZZZPoints,
  StartGenshinOCRFlow,
  StopGenshinOCRFlow,
  GetGenshinOCRFlowStatus,
  GetGenshinOCRFlowLogs
} from '../wailsjs/go/main/App'
import { EventsOn, EventsOff } from '../wailsjs/runtime'

const games = [
  { id: 'GenshinCN', name: '原神 (国服)' },
  { id: 'StarRailCN', name: '崩坏：星穹铁道' },
  { id: 'ZZZCN', name: '绝区零' }
]

const activeTab = ref('GenshinCN')
const modalType = ref('')
const statusTip = ref('正在启动...')
const messageText = ref('')
const pauseStatus = ref('RUNNING')
const monitorActive = ref(false)
const showOCRPanel = ref(true)
const selectedAccount = ref(null)
const pendingDeleteAccount = ref(null)
const editingAccountId = ref('')
const runContext = reactive({
  isRunning: false,
  alias: '',
  gameID: ''
})
const zzzCalibrate = reactive({
  running: false,
  phase: 'idle',
  step: 0,
  total: 4,
  label: '',
  text: '',
  x: 0,
  y: 0
})
const dragState = reactive({
  sourceId: '',
  overId: '',
  saving: false
})
const ocrState = reactive({
  running: false,
  username: '',
  password: '',
  credentialFile: 'genshin_ocr\\credentials.json',
  intervalMs: 800,
  testMode: true,
  lastInterface: '',
  lastAction: '',
  lastPreprocessMode: '',
  lastError: '',
  logs: []
})
let ocrPollTimer = null
const OCR_PANEL_VISIBLE_KEY = 'mihoyo_ui_show_ocr_panel'

const settings = reactive({
  theme: 'theme-darcula',
  accounts: [],
  game_paths: {}
})

const newAcc = reactive({ alias: '', username: '', password: '' })

const filteredAccounts = computed(() => {
  return settings.accounts.filter(acc => (acc.game_id === activeTab.value || acc.GameID === activeTab.value))
})

const isAnyModalOpen = computed(() => modalType.value !== '')

const tryParseOCRLine = line => {
  if (typeof line !== 'string') {
    return null
  }
  const trimmed = line.trim()
  if (!trimmed) {
    return null
  }
  const first = trimmed.indexOf('{')
  const last = trimmed.lastIndexOf('}')
  if (first < 0 || last <= first) {
    return null
  }
  try {
    return JSON.parse(trimmed.slice(first, last + 1))
  } catch (err) {
    return null
  }
}

const formatModeResult = mr => {
  if (!mr || typeof mr !== 'object') {
    return ''
  }
  if (mr.skip) {
    return `  [${mr.mode || '-'}] 跳过 | 中文=${mr.chinese_chars ?? 0} | ${mr.skip_reason || ''}`
  }
  return `  [${mr.mode || '-'}] 界面=${mr.interface || '-'} | 分数=${mr.score ?? 0} | 中文=${mr.chinese_chars ?? 0}`
}

const extractRecognizedWords = parsed => {
  const texts = parsed?.decision?.texts
  if (!Array.isArray(texts)) {
    return []
  }
  return texts
    .map(v => (typeof v === 'string' ? v.trim() : ''))
    .filter(Boolean)
}

const formatOCRLineForPanel = line => {
  const parsed = tryParseOCRLine(line)
  if (!parsed) {
    return line
  }
  const header = `RUN#${parsed.run ?? '-'} | 模式=${parsed.preprocess_mode || '-'} | 界面=${parsed?.decision?.interface || '-'} | 动作=${parsed.action || '-'}`
  const words = extractRecognizedWords(parsed)
  const wordsLine = words.length > 0
    ? `当前模式识别词(${words.length}): ${words.join(' | ')}`
    : '当前模式识别词(0): -'
  const modeLines = Array.isArray(parsed.mode_results) ? parsed.mode_results.map(formatModeResult).filter(Boolean) : []
  if (modeLines.length === 0) {
    return [header, wordsLine].join('\n')
  }
  return [header, wordsLine, ...modeLines].join('\n')
}

const formattedOCRLogs = computed(() => {
  const rows = ocrState.logs.slice(0, 6).map(formatOCRLineForPanel)
  return rows.join('\n----------------------------------------\n')
})

const formatError = err => {
  if (typeof err === 'string') {
    return err
  }
  if (err?.message) {
    return err.message
  }
  return '未知错误'
}

const callApi = async (label, fn, userMessage = '') => {
  try {
    return await fn()
  } catch (err) {
    console.error(`[ui_mihoyo_clone] ${label} failed`, err)
    if (userMessage) {
      showMessage(`${userMessage}: ${formatError(err)}`)
    }
    return null
  }
}

onMounted(async () => {
  const savedPanelVisible = localStorage.getItem(OCR_PANEL_VISIBLE_KEY)
  if (savedPanelVisible === '0') {
    showOCRPanel.value = false
  }

  const loaded = await callApi('loadAll@mounted', () => loadAll(), '加载配置失败')
  if (loaded === null) {
    return
  }
  const status = await callApi('GetMonitorStatus@mounted', () => GetMonitorStatus(), '读取监控状态失败')
  if (typeof status === 'string') {
    pauseStatus.value = status
  }

  EventsOn('monitor_status', tip => {
    statusTip.value = tip
  })

  EventsOn('monitor_finished', () => {
    monitorActive.value = false
    modalType.value = ''
    pauseStatus.value = 'RUNNING'
    void callApi('loadAll@monitor_finished', () => loadAll(), '')
  })

  EventsOn('zzz_calibration_progress', payload => {
    zzzCalibrate.phase = payload?.phase || 'idle'
    zzzCalibrate.step = Number(payload?.step || 0)
    zzzCalibrate.total = Number(payload?.total || 4)
    zzzCalibrate.label = payload?.label || ''
    zzzCalibrate.text = payload?.text || ''
    zzzCalibrate.x = Number(payload?.x || 0)
    zzzCalibrate.y = Number(payload?.y || 0)
    modalType.value = 'zzzCalibrate'
  })

  EventsOn('genshin_ocr_output', line => {
    if (!line) {
      return
    }
    const parsed = tryParseOCRLine(line)
    const mode = parsed?.preprocess_mode || ''
    if (mode) {
      ocrState.lastPreprocessMode = String(mode)
    }
    ocrState.logs.unshift(line)
    if (ocrState.logs.length > 80) {
      ocrState.logs = ocrState.logs.slice(0, 80)
    }
  })

  EventsOn('genshin_ocr_exit', () => {
    ocrState.running = false
    void refreshGenshinOCRStatus()
  })

  await refreshGenshinOCRStatus()
  await refreshGenshinOCRLogs()
  ocrPollTimer = setInterval(() => {
    void refreshGenshinOCRStatus()
    if (ocrState.running) {
      void refreshGenshinOCRLogs()
    }
  }, 1200)
})

onUnmounted(() => {
  if (ocrPollTimer) {
    clearInterval(ocrPollTimer)
    ocrPollTimer = null
  }
  EventsOff('monitor_status', 'monitor_finished', 'zzz_calibration_progress', 'genshin_ocr_output', 'genshin_ocr_exit')
})

const refreshGenshinOCRStatus = async () => {
  const status = await callApi('GetGenshinOCRFlowStatus', () => GetGenshinOCRFlowStatus(), '')
  if (!status) {
    return
  }
  ocrState.running = !!status.running
  ocrState.lastInterface = status.last_interface || ''
  ocrState.lastAction = status.last_action || ''
  ocrState.lastPreprocessMode = status.last_preprocess_mode || ''
  ocrState.lastError = status.last_error || ''
}

const refreshGenshinOCRLogs = async () => {
  const logs = await callApi('GetGenshinOCRFlowLogs', () => GetGenshinOCRFlowLogs(80), '')
  if (!Array.isArray(logs)) {
    return
  }
  ocrState.logs = logs.slice().reverse()
}

const startGenshinOCRFlow = async () => {
  const res = await callApi(
    'StartGenshinOCRFlow',
    () => StartGenshinOCRFlow(ocrState.username, ocrState.password, ocrState.credentialFile, Number(ocrState.intervalMs || 800), !!ocrState.testMode),
    '启动OCR流程失败'
  )
  if (res === null) {
    return
  }
  if (typeof res === 'string' && res.startsWith('START_FAILED')) {
    showMessage('启动失败: ' + res)
    return
  }
  await refreshGenshinOCRStatus()
  await refreshGenshinOCRLogs()
}

const stopGenshinOCRFlow = async () => {
  const res = await callApi('StopGenshinOCRFlow', () => StopGenshinOCRFlow(), '停止OCR流程失败')
  if (res === null) {
    return
  }
  await refreshGenshinOCRStatus()
}

const toggleOCRPanel = () => {
  showOCRPanel.value = !showOCRPanel.value
  localStorage.setItem(OCR_PANEL_VISIBLE_KEY, showOCRPanel.value ? '1' : '0')
}

const loadAll = async () => {
  const data = await GetSettings()
  settings.theme = data.theme || 'theme-darcula'
  settings.accounts = (data.accounts || []).map(acc => ({
    ...acc,
    id: acc.id || acc.ID,
    game_id: acc.game_id || acc.GameID,
    alias: acc.alias || acc.Alias,
    username: acc.username || acc.Username,
    password: acc.password || acc.Password,
    token: acc.token || acc.Token,
    device_fingerprint: acc.device_fingerprint || acc.DeviceFingerprint,
    is_first_login: acc.is_first_login ?? acc.IsFirstLogin,
    showPlain: false,
    plainText: ''
  }))
  settings.game_paths = data.game_paths || {}
}

const openAddModal = () => {
  editingAccountId.value = ''
  newAcc.alias = ''
  newAcc.username = ''
  newAcc.password = ''
  modalType.value = 'add'
}

const openEditModal = acc => {
  editingAccountId.value = acc.id
  newAcc.alias = acc.alias || ''
  newAcc.username = acc.username || ''
  newAcc.password = ''
  modalType.value = 'edit'
}

const handleAdd = async () => {
  const res = await callApi('AddAccount', () => AddAccount(newAcc.alias, newAcc.username, newAcc.password, activeTab.value), '保存失败')
  if (res === null) {
    return
  }
  if (res === 'SUCCESS') {
    modalType.value = ''
    await callApi('loadAll@handleAdd', () => loadAll(), '刷新账号列表失败')
  } else {
    showMessage('保存失败: ' + res)
  }
}

const handleEdit = async () => {
  if (!editingAccountId.value) {
    showMessage('编辑目标无效，请重试')
    return
  }
  const res = await callApi('UpdateAccount', () => UpdateAccount(editingAccountId.value, newAcc.alias, newAcc.username, newAcc.password), '修改失败')
  if (res === null) {
    return
  }
  if (res === 'SUCCESS') {
    editingAccountId.value = ''
    modalType.value = ''
    await callApi('loadAll@handleEdit', () => loadAll(), '刷新账号列表失败')
  } else {
    showMessage('修改失败: ' + res)
  }
}

const handleRunRequest = async acc => {
  selectedAccount.value = acc
  runContext.alias = acc.alias
  runContext.gameID = acc.game_id
  const running = await callApi('IsGameRunning', () => IsGameRunning(acc.game_id), '读取游戏状态失败')
  if (running === null) {
    return
  }
  runContext.isRunning = running
  modalType.value = 'runAction'
}

const handleRunAction = async action => {
  if (!selectedAccount.value || action === 'cancel') {
    modalType.value = ''
    return
  }
  if (action === 'zzz_calibrate') {
    openZZZCalibrate()
    return
  }

  const res = await callApi('ExecuteLoginAction', () => ExecuteLoginAction(selectedAccount.value, action), '执行失败')
  if (res === null) {
    return
  }
  if (res === 'PATH_NOT_FOUND') {
    modalType.value = 'path'
    return
  }
  if (res === 'START_FAILED') {
    showMessage('启动游戏失败，请检查路径和权限')
    return
  }
  if (res === 'GAME_NOT_RUNNING') {
    showMessage('目标游戏进程当前未运行，请改用“换号并启动游戏”或“手动启动游戏”')
    return
  }
  if (res === 'GAME_RUNNING') {
    showMessage('目标游戏进程已在运行，请改用“切换账号并自动重启”或“手动切换到登录界面”')
    return
  }
  if (res.startsWith('PATCH_FAILED:')) {
    showMessage('写入账号环境失败：' + res)
    return
  }
  if (res !== 'STARTED') {
    showMessage('执行失败：' + res)
    return
  }

  statusTip.value = '流程已启动，正在等待识别登录界面...'
  monitorActive.value = true
  modalType.value = 'status'
}

const openZZZCalibrate = () => {
  zzzCalibrate.running = false
  zzzCalibrate.phase = 'idle'
  zzzCalibrate.step = 0
  zzzCalibrate.total = 4
  zzzCalibrate.label = ''
  zzzCalibrate.text = '点击开始记录后，将按步骤倒计时自动读取鼠标位置。'
  zzzCalibrate.x = 0
  zzzCalibrate.y = 0
  modalType.value = 'zzzCalibrate'
}

const handleCalibrateZZZ = async () => {
  zzzCalibrate.running = true
  zzzCalibrate.text = '正在初始化绝区零坐标标定...'
  const res = await callApi('CalibrateZZZPoints', () => CalibrateZZZPoints(), '标定失败')
  zzzCalibrate.running = false
  if (res === null) {
    return
  }

  if (res === 'SUCCESS') {
    zzzCalibrate.phase = 'done'
    zzzCalibrate.text = '绝区零坐标标定完成，后续登录将优先使用坐标流程。'
    return
  }
  if (res === 'ZZZ_WINDOW_NOT_FOUND') {
    showMessage('未检测到绝区零窗口，请先打开并切到登录界面。')
    return
  }
  if (res === 'CAPTURE_TIMEOUT') {
    showMessage('坐标采集超时，请重试。')
    return
  }
  if (res === 'INVALID_PROFILE') {
    showMessage('标定结果无效，请重试。')
    return
  }
  if (res === 'SAVE_FAILED') {
    showMessage('坐标保存失败，请检查配置文件权限。')
    return
  }
  showMessage('标定失败：' + res)
}

const togglePause = async () => {
  const toggled = await callApi('TogglePauseMonitor', () => TogglePauseMonitor(), '切换监控状态失败')
  if (toggled === null) {
    return
  }
  const status = await callApi('GetMonitorStatus@togglePause', () => GetMonitorStatus(), '读取监控状态失败')
  if (typeof status === 'string') {
    pauseStatus.value = status
  }
}

const handleStopMonitor = () => {
  modalType.value = 'stopConfirm'
}

const handleManualConfirmLoginSuccess = async () => {
  if (!selectedAccount.value) {
    showMessage('未找到当前账号，无法回写配置')
    return
  }
  const res = await callApi('ConfirmLoginSuccess', () => ConfirmLoginSuccess(selectedAccount.value), '手动确认登录成功失败')
  if (res === null) {
    return
  }
  if (res !== 'SUCCESS') {
    showMessage('回写失败：' + res)
    return
  }
  monitorActive.value = false
  modalType.value = ''
  await callApi('loadAll@manualConfirmSuccess', () => loadAll(), '')
}

const confirmStopMonitor = async () => {
  const stopped = await callApi('StopMonitor', () => StopMonitor(), '停止监控失败')
  if (stopped === null) {
    return
  }
  monitorActive.value = false
  modalType.value = ''
}

const openStatusModal = () => {
  if (!monitorActive.value) {
    showMessage('当前无进行中的登录流程')
    return
  }
  modalType.value = 'status'
}

const closeModal = () => {
  pendingDeleteAccount.value = null
  editingAccountId.value = ''
  modalType.value = ''
}

const updatePathValue = ({ id, val }) => {
  settings.game_paths[id] = val
}

const handleBrowse = async id => {
  const path = await callApi('SelectGameFile', () => SelectGameFile(), '选择文件失败')
  if (path === null) {
    return
  }
  if (path) settings.game_paths[id] = path
}

const handleSavePaths = async () => {
  const saved = await callApi('SaveGamePaths', () => SaveGamePaths(settings.game_paths), '路径保存失败')
  if (saved === null) {
    return
  }
  messageText.value = '游戏执行文件路径已保存'
  modalType.value = 'message'
}

const toggleTheme = async () => {
  settings.theme = settings.theme === 'theme-darcula' ? 'theme-monokai' : 'theme-darcula'
  const saved = await callApi('SaveTheme', () => SaveTheme(settings.theme), '主题保存失败')
  if (saved === null) {
    settings.theme = settings.theme === 'theme-darcula' ? 'theme-monokai' : 'theme-darcula'
  }
}

const showMessage = msg => {
  messageText.value = msg
  modalType.value = 'message'
}

const togglePassword = async acc => {
  if (!acc.showPlain) {
    const plaintext = await callApi('GetPlaintext', () => GetPlaintext(acc.password), '解密失败')
    if (plaintext === null) {
      return
    }
    acc.plainText = plaintext
    acc.showPlain = true
  } else {
    acc.showPlain = false
  }
}

const handleDelete = async acc => {
  pendingDeleteAccount.value = acc
  messageText.value = `确定删除账号「${acc.alias}」吗？`
  modalType.value = 'deleteConfirm'
}

const confirmDelete = async () => {
  if (!pendingDeleteAccount.value) {
    modalType.value = ''
    return
  }
  const deleted = await callApi('DeleteAccount', () => DeleteAccount(pendingDeleteAccount.value.id), '删除失败')
  if (deleted === null) {
    return
  }
  pendingDeleteAccount.value = null
  modalType.value = ''
  await callApi('loadAll@confirmDelete', () => loadAll(), '刷新账号列表失败')
}

const handleExport = async () => {
  const file = await callApi('ExportBackup', () => ExportBackup(), '导出失败')
  if (file !== null) {
    showMessage('备份已导出: ' + file)
  }
}

const handleCaptureDebug = async () => {
  const gameID = selectedAccount.value?.game_id || activeTab.value
  const fileName = await callApi('CaptureDebugWindow', () => CaptureDebugWindow(gameID), '截图失败')
  if (fileName === null) {
    return
  }
  if (fileName === 'FAILED_CAPTURE') {
    showMessage('截图失败：未找到目标游戏窗口，请先打开对应游戏窗口')
    return
  }
  if (fileName === 'FAILED_WRITE') {
    showMessage('截图失败：无法写入项目根目录')
    return
  }
  showMessage('调试截图已保存到项目根目录：' + fileName)
}

const copyToClipboard = text => {
  navigator.clipboard.writeText(text).catch(err => {
    console.error('[ui_mihoyo_clone] clipboard failed', err)
    showMessage('复制失败: ' + formatError(err))
  })
}

const getAccGameID = acc => acc.game_id || acc.GameID

const reorderActiveTabAccounts = (sourceID, targetID) => {
  if (!sourceID || !targetID || sourceID === targetID) {
    return false
  }

  const source = settings.accounts.find(acc => acc.id === sourceID)
  const target = settings.accounts.find(acc => acc.id === targetID)
  if (!source || !target) {
    return false
  }
  if (getAccGameID(source) !== activeTab.value || getAccGameID(target) !== activeTab.value) {
    return false
  }

  const tabAccounts = settings.accounts.filter(acc => getAccGameID(acc) === activeTab.value)
  const from = tabAccounts.findIndex(acc => acc.id === sourceID)
  const to = tabAccounts.findIndex(acc => acc.id === targetID)
  if (from < 0 || to < 0 || from === to) {
    return false
  }

  const reordered = [...tabAccounts]
  const [moved] = reordered.splice(from, 1)
  reordered.splice(to, 0, moved)

  let p = 0
  settings.accounts = settings.accounts.map(acc => {
    if (getAccGameID(acc) !== activeTab.value) {
      return acc
    }
    const replacement = reordered[p]
    p += 1
    return replacement
  })
  return true
}

const saveAccountOrder = async () => {
  const order = settings.accounts.map(acc => acc.id)
  return SaveAccountsOrder(order)
}

const resetDragState = () => {
  dragState.sourceId = ''
  dragState.overId = ''
}

const onCardDragStart = (acc, event) => {
  dragState.sourceId = acc.id
  dragState.overId = acc.id
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', acc.id)
  }
}

const onCardDragOver = (acc, event) => {
  event.preventDefault()
  if (dragState.sourceId && dragState.sourceId !== acc.id) {
    dragState.overId = acc.id
  }
}

const onCardDrop = async (acc, event) => {
  event.preventDefault()
  if (!dragState.sourceId || dragState.saving) {
    resetDragState()
    return
  }

  const snapshot = [...settings.accounts]
  const moved = reorderActiveTabAccounts(dragState.sourceId, acc.id)
  resetDragState()
  if (!moved) {
    return
  }

  dragState.saving = true
  const res = await callApi('SaveAccountsOrder', () => saveAccountOrder(), '排序保存失败')
  dragState.saving = false
  if (res === null) {
    settings.accounts = snapshot
    return
  }
  if (res !== 'SUCCESS') {
    settings.accounts = snapshot
    showMessage('排序保存失败: ' + res)
  }
}

const onCardDragEnd = () => {
  resetDragState()
}
</script>

<style>
:root {
  --bg-app: #1e1e1e;
  --bg-card: #252526;
  --primary: #007acc;
  --border: #3c3c3c;
  --text: #cccccc;
  --text-dim: #888888;
}

.theme-monokai {
  --bg-app: #272822;
  --bg-card: #3e3d32;
  --primary: #a6e22e;
  --border: #49483e;
  --text: #f8f8f2;
  --text-dim: #75715e;
}

body {
  margin: 0;
  font-family: 'Segoe UI', sans-serif;
  background: var(--bg-app);
  color: var(--text);
  overflow: hidden;
}

.container {
  width: 100vw;
  height: 100vh;
  display: flex;
  flex-direction: column;
}

.ocr-panel {
  border-bottom: 1px solid var(--border);
  background: var(--bg-card);
  padding: 0 10px 8px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.ocr-controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.ocr-input {
  background: var(--bg-app);
  border: 1px solid var(--border);
  color: var(--text);
  padding: 6px 8px;
  border-radius: 6px;
  font-size: 12px;
}

.ocr-file {
  min-width: 200px;
  flex: 1 1 240px;
}

.ocr-interval {
  width: 92px;
}

.ocr-toggle {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
}

.ocr-btn {
  border: 1px solid var(--border);
  background: var(--primary);
  color: #fff;
  padding: 6px 10px;
  border-radius: 6px;
  font-size: 12px;
  cursor: pointer;
}

.ocr-btn.danger {
  background: #a14545;
}

.ocr-status-line {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12px;
}

.ocr-mode {
  color: #ffdf6b;
  font-weight: 700;
  padding: 0 6px;
  border: 1px solid rgba(255, 223, 107, 0.45);
  border-radius: 4px;
  background: rgba(255, 223, 107, 0.12);
}

.ocr-error {
  color: #ff8f8f;
}

.ocr-log {
  margin: 0;
  min-height: 72px;
  max-height: 180px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-word;
  background: var(--bg-app);
  border: 1px solid var(--border);
  padding: 8px 10px;
  border-radius: 6px;
  color: #d8d8d8;
}

.tab-bar {
  display: flex;
  justify-content: center;
  align-items: stretch;
  gap: 10px;
  background: var(--bg-card);
  border-bottom: 1px solid var(--border);
  width: 100%;
  box-sizing: border-box;
  padding: 8px 12px 0;
  margin: 0 auto;
}

.tab {
  padding: 10px 14px;
  cursor: pointer;
  border-bottom: 2px solid transparent;
  font-size: 14px;
  text-align: center;
  box-sizing: border-box;
  flex: 1 1 0;
  min-width: 0;
  max-width: 280px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

@media (max-width: 860px) {
  .tab-bar {
    gap: 8px;
    padding: 8px 10px 0;
  }

  .tab {
    font-size: 13px;
    padding: 9px 10px;
    max-width: none;
  }
}

.tab.active {
  border-bottom-color: var(--primary);
  color: var(--primary);
  font-weight: bold;
}

.content-area {
  flex: 1;
  padding: 20px;
  overflow-y: auto;
  scrollbar-width: thin;
  scrollbar-color: var(--primary) var(--bg-card);
}

.content-area::-webkit-scrollbar {
  width: 10px;
}

.content-area::-webkit-scrollbar-track {
  background: var(--bg-card);
  border-left: 1px solid var(--border);
}

.content-area::-webkit-scrollbar-thumb {
  background: var(--primary);
  border: 2px solid var(--bg-card);
  border-radius: 999px;
}

.content-area::-webkit-scrollbar-thumb:hover {
  filter: brightness(1.12);
}

.account-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
  gap: 15px;
}

.account-draggable {
  cursor: grab;
}

.account-draggable.drag-over {
  outline: 2px dashed var(--primary);
  outline-offset: 4px;
  border-radius: 8px;
}

.empty-state {
  text-align: center;
  margin-top: 100px;
  color: var(--text-dim);
}

.ocr-floating-toggle {
  position: fixed;
  right: 16px;
  bottom: 16px;
  z-index: 25;
  border: 1px solid var(--border);
  background: var(--bg-card);
  color: var(--text);
  padding: 7px 12px;
  border-radius: 8px;
  font-size: 12px;
  cursor: pointer;
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.25);
}

.ocr-floating-toggle:hover {
  border-color: var(--primary);
  color: var(--primary);
}
</style>

