// @ts-check
// Hybrid adapter: use Wails bridge when available, fallback to in-browser mock for UI cloning.

import { EventsEmit } from '../../runtime/runtime';

const STORAGE_KEY = 'ui_mihoyo_clone_mock_state_v1';

const defaultState = {
  theme: 'theme-darcula',
  game_paths: {
    GenshinCN: '',
    StarRailCN: '',
    ZZZCN: ''
  },
  accounts: [
    {
      id: 'mock-genshin-1',
      game_id: 'GenshinCN',
      alias: '示例账号A',
      username: 'demo_a@example.com',
      password: 'mock-password-a',
      token: 'token-ready',
      device_fingerprint: 'mock-device-a',
      is_first_login: false
    },
    {
      id: 'mock-zzz-1',
      game_id: 'ZZZCN',
      alias: '示例账号B',
      username: 'demo_b@example.com',
      password: 'mock-password-b',
      token: '',
      device_fingerprint: 'mock-device-b',
      is_first_login: true
    }
  ]
};

let mockMonitorStatus = 'RUNNING';
let mockMonitorRunning = false;
let mockMonitorTimer = null;
let mockMonitorTick = 0;

function clearMockMonitorTimer() {
  if (mockMonitorTimer) {
    clearInterval(mockMonitorTimer);
    mockMonitorTimer = null;
  }
}

function emitMockMonitorStep() {
  if (!mockMonitorRunning || mockMonitorStatus === 'PAUSED') {
    return;
  }

  const steps = [
    '模拟OCR持续识别中：等待登录界面...',
    '模拟OCR持续识别中：检测账号密码区域...',
    '模拟OCR持续识别中：检测协议与进入按钮...'
  ];
  const tip = steps[mockMonitorTick % steps.length];
  mockMonitorTick += 1;
  EventsEmit('monitor_status', tip);
}

function startMockMonitor(action) {
  mockMonitorStatus = 'RUNNING';
  mockMonitorRunning = true;
  mockMonitorTick = 0;
  clearMockMonitorTimer();

  EventsEmit('monitor_status', `模拟流程启动: ${action || 'manual_start'}`);
  emitMockMonitorStep();
  mockMonitorTimer = setInterval(() => {
    emitMockMonitorStep();
  }, 1200);
}

function finishMockMonitor(result) {
  clearMockMonitorTimer();
  mockMonitorRunning = false;
  EventsEmit('monitor_finished', result || 'CANCELLED');
}

function getBridge() {
  return window?.go?.main?.App || null;
}

function clone(value) {
  return JSON.parse(JSON.stringify(value));
}

function loadState() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) {
      return clone(defaultState);
    }
    const parsed = JSON.parse(raw);
    return {
      ...clone(defaultState),
      ...parsed,
      game_paths: {
        ...clone(defaultState).game_paths,
        ...(parsed.game_paths || {})
      },
      accounts: Array.isArray(parsed.accounts) ? parsed.accounts : clone(defaultState).accounts
    };
  } catch {
    return clone(defaultState);
  }
}

function saveState(state) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
}

function withMock(fn) {
  const state = loadState();
  const result = fn(state);
  saveState(state);
  return result;
}

function generateID() {
  return `mock-${Date.now()}-${Math.random().toString(16).slice(2, 8)}`;
}

function byID(acc, id) {
  return (acc.id || acc.ID) === id;
}

export function AddAccount(arg1, arg2, arg3, arg4) {
  const bridge = getBridge();
  if (bridge) return bridge.AddAccount(arg1, arg2, arg3, arg4);

  if (!arg1 || !arg2 || !arg3 || !arg4) {
    return Promise.resolve('INVALID_INPUT');
  }
  return Promise.resolve(
    withMock((state) => {
      state.accounts.push({
        id: generateID(),
        game_id: arg4,
        alias: arg1,
        username: arg2,
        password: arg3,
        token: '',
        device_fingerprint: '',
        is_first_login: true
      });
      return 'SUCCESS';
    })
  );
}

export function CalibrateZZZPoints() {
  const bridge = getBridge();
  if (bridge) return bridge.CalibrateZZZPoints();

  EventsEmit('zzz_calibration_progress', { phase: 'start', step: 0, total: 4, text: '开始标定' });
  setTimeout(() => {
    EventsEmit('zzz_calibration_progress', {
      phase: 'done',
      step: 4,
      total: 4,
      text: '模拟标定完成',
      label: '完成',
      x: 960,
      y: 540
    });
  }, 300);
  return Promise.resolve('SUCCESS');
}

export function CaptureDebugWindow(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.CaptureDebugWindow(arg1);
  return Promise.resolve(`mock_capture_${arg1 || 'game'}.png`);
}

export function DeleteAccount(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.DeleteAccount(arg1);

  return Promise.resolve(
    withMock((state) => {
      state.accounts = state.accounts.filter((acc) => !byID(acc, arg1));
      return 'SUCCESS';
    })
  );
}

export function ExecuteLoginAction(arg1, arg2) {
  const bridge = getBridge();
  if (bridge) return bridge.ExecuteLoginAction(arg1, arg2);

  if (!arg1 || !arg2) {
    return Promise.resolve('INVALID_INPUT');
  }

  startMockMonitor(arg2);
  return Promise.resolve('STARTED');
}

export function ExportBackup() {
  const bridge = getBridge();
  if (bridge) return bridge.ExportBackup();
  return Promise.resolve('mock_backup_2026-02-26.json');
}

export function GetMonitorStatus() {
  const bridge = getBridge();
  if (bridge) return bridge.GetMonitorStatus();
  return Promise.resolve(mockMonitorStatus);
}

export function GetPlaintext(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.GetPlaintext(arg1);
  return Promise.resolve(arg1 || '');
}

export function GetSettings() {
  const bridge = getBridge();
  if (bridge) return bridge.GetSettings();
  return Promise.resolve(loadState());
}

export function IsGameRunning(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.IsGameRunning(arg1);
  return Promise.resolve(false);
}

export function PrepareAccountEnvironment(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.PrepareAccountEnvironment(arg1);
  return Promise.resolve('SUCCESS');
}

export function SaveAccountsOrder(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.SaveAccountsOrder(arg1);

  return Promise.resolve(
    withMock((state) => {
      if (!Array.isArray(arg1) || arg1.length === 0) {
        return 'INVALID_ORDER';
      }
      const map = new Map(state.accounts.map((acc) => [acc.id || acc.ID, acc]));
      const reordered = [];
      for (const id of arg1) {
        const acc = map.get(id);
        if (acc) reordered.push(acc);
      }
      if (reordered.length === state.accounts.length) {
        state.accounts = reordered;
        return 'SUCCESS';
      }
      return 'INVALID_ORDER';
    })
  );
}

export function SaveGamePaths(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.SaveGamePaths(arg1);

  return Promise.resolve(
    withMock((state) => {
      state.game_paths = { ...(arg1 || {}) };
      return undefined;
    })
  );
}

export function SaveTheme(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.SaveTheme(arg1);

  return Promise.resolve(
    withMock((state) => {
      state.theme = arg1 || 'theme-darcula';
      return undefined;
    })
  );
}

export function SelectGameFile() {
  const bridge = getBridge();
  if (bridge) return bridge.SelectGameFile();
  return Promise.resolve('F:\\Games\\MockGame\\MockGame.exe');
}

export function StartGame(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.StartGame(arg1);
  return Promise.resolve('SUCCESS');
}

export function StartMonitor(arg1) {
  const bridge = getBridge();
  if (bridge) return bridge.StartMonitor(arg1);
  startMockMonitor('start_monitor');
  return Promise.resolve();
}

export function StopMonitor() {
  const bridge = getBridge();
  if (bridge) return bridge.StopMonitor();
  finishMockMonitor('CANCELLED');
  return Promise.resolve();
}

export function TogglePauseMonitor() {
  const bridge = getBridge();
  if (bridge) return bridge.TogglePauseMonitor();
  mockMonitorStatus = mockMonitorStatus === 'PAUSED' ? 'RUNNING' : 'PAUSED';
  EventsEmit('monitor_status', mockMonitorStatus === 'PAUSED' ? '模拟监控已暂停' : '模拟监控已恢复');
  return Promise.resolve();
}

export function UpdateAccount(arg1, arg2, arg3, arg4) {
  const bridge = getBridge();
  if (bridge) return bridge.UpdateAccount(arg1, arg2, arg3, arg4);

  return Promise.resolve(
    withMock((state) => {
      const idx = state.accounts.findIndex((acc) => byID(acc, arg1));
      if (idx < 0) {
        return 'NOT_FOUND';
      }
      state.accounts[idx] = {
        ...state.accounts[idx],
        alias: arg2 || state.accounts[idx].alias,
        username: arg3 || state.accounts[idx].username,
        password: arg4 || state.accounts[idx].password
      };
      return 'SUCCESS';
    })
  );
}
