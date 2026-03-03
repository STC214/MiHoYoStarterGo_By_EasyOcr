import ctypes
import json
import os
import subprocess
import sys
import time

import cv2
import numpy as np
import pyautogui
import win32con
import win32gui


def is_admin() -> bool:
    try:
        return bool(ctypes.windll.shell32.IsUserAnAdmin())
    except Exception:
        return False


def is_c_drive(path: str) -> bool:
    p = os.path.abspath(path).replace('/', '\\')
    return len(p) >= 2 and p[1] == ':' and p[0].lower() == 'c'


def first_non_c_dir(*candidates: str) -> str:
    for c in candidates:
        if not c:
            continue
        p = os.path.abspath(c)
        if is_c_drive(p):
            continue
        if os.path.exists(p):
            return p
    return ''


def resolve_runtime_root() -> str:
    root = first_non_c_dir(
        os.environ.get('MHY_DATA_ROOT', ''),
        os.environ.get('MHY_RUNTIME_ROOT', ''),
        os.environ.get('GOPATH', ''),
        os.environ.get('CONDA_PREFIX', ''),
        os.environ.get('NPM_CONFIG_PREFIX', ''),
        os.path.dirname(os.path.abspath(__file__)),
    )
    if not root:
        raise RuntimeError('No non-C runtime root found. Set MHY_DATA_ROOT or GOPATH/CONDA_PREFIX.')
    runtime_root = os.path.join(root, 'MiHoYoStarterGo')
    os.makedirs(runtime_root, exist_ok=True)
    return runtime_root


def resolve_ocr_exe(base_dir: str) -> str:
    explicit = os.environ.get('MHY_OCR_EXE', '').strip()
    if explicit:
        if is_c_drive(explicit):
            raise RuntimeError(f'MHY_OCR_EXE points to C drive and is blocked: {explicit}')
        if os.path.isfile(explicit):
            return os.path.abspath(explicit)

    roots = [
        os.environ.get('MHY_OCR_ROOT', ''),
        resolve_runtime_root(),
        base_dir,
    ]
    rels = [
        os.path.join('PaddleOCR-json_v1.4.1', 'PaddleOCR-json.exe'),
        os.path.join('bin', 'PaddleOCR-json_v1.4.1', 'PaddleOCR-json.exe'),
        os.path.join('ocr', 'PaddleOCR-json_v1.4.1', 'PaddleOCR-json.exe'),
    ]
    for root in roots:
        if not root:
            continue
        if is_c_drive(root):
            continue
        for rel in rels:
            p = os.path.abspath(os.path.join(root, rel))
            if os.path.isfile(p):
                return p
    raise RuntimeError('PaddleOCR-json.exe not found. Set MHY_OCR_ROOT or MHY_OCR_EXE (non-C path).')


BASE_DIR = os.path.dirname(os.path.abspath(__file__))
RUNTIME_ROOT = resolve_runtime_root()
OCR_EXE = resolve_ocr_exe(BASE_DIR)
TMP_DIR = os.path.join(RUNTIME_ROOT, 'tmp')
os.makedirs(TMP_DIR, exist_ok=True)
TMP_IMG = os.path.join(TMP_DIR, 'sr_debug_temp.png')


if not is_admin():
    print('Requesting admin privilege for window position access...')
    ctypes.windll.shell32.ShellExecuteW(None, 'runas', sys.executable, __file__, None, 1)
    sys.exit()


def get_game_screenshot():
    targets = ['崩坏：星穹铁道', '崩坏:星穹铁道', 'Star Rail']
    hwnd = 0
    for t in targets:
        hwnd = win32gui.FindWindow(None, t)
        if hwnd:
            break

    if not hwnd:
        print('Target game window not found.')
        return None

    if win32gui.IsIconic(hwnd):
        win32gui.ShowWindow(hwnd, win32con.SW_RESTORE)
        time.sleep(1)

    try:
        win32gui.SetForegroundWindow(hwnd)
        time.sleep(1)
    except Exception as e:
        print(f'Cannot foreground window: {e}')

    x1, y1, x2, y2 = win32gui.GetWindowRect(hwnd)
    w, h = x2 - x1, y2 - y1
    if w <= 0 or h <= 0:
        print(f'Invalid window size: {w}x{h}')
        return None

    screenshot = pyautogui.screenshot()
    frame = cv2.cvtColor(np.array(screenshot), cv2.COLOR_RGB2BGR)

    img_h, img_w = frame.shape[:2]
    crop_y1, crop_y2 = max(0, y1), min(img_h, y2)
    crop_x1, crop_x2 = max(0, x1), min(img_w, x2)
    return frame[crop_y1:crop_y2, crop_x1:crop_x2]


def run_debug():
    frame = get_game_screenshot()
    if frame is None:
        return

    cv2.imwrite(TMP_IMG, frame)
    print(f'Screenshot: {TMP_IMG}')

    if not os.path.exists(OCR_EXE):
        print(f'OCR executable missing: {OCR_EXE}')
        return

    args = [OCR_EXE, f'--image_path={TMP_IMG}']
    try:
        proc = subprocess.Popen(
            args,
            cwd=os.path.dirname(OCR_EXE),
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            encoding='utf-8',
            errors='ignore',
        )
        stdout, stderr = proc.communicate()
        if not stdout:
            print('OCR returned empty output.')
            if stderr:
                print(stderr)
            return

        result = json.loads(stdout)
        print('=' * 75)
        print(f"{'text':<30} | {'x':<8} | {'y':<8} | {'score':<8}")
        print('-' * 75)

        if result.get('code') == 100:
            for item in result.get('data', []):
                text = item.get('text', '')
                box = item.get('box', [[0, 0], [0, 0], [0, 0]])
                cx = (box[0][0] + box[2][0]) // 2
                cy = (box[0][1] + box[2][1]) // 2
                print(f"{text:<30} | {cx:<8} | {cy:<8} | {item.get('score', 0):.2f}")
        else:
            print(f"OCR failed: {result.get('msg')}")

    except Exception as e:
        print(f'Execution error: {e}')

    print('=' * 75)
    input('Done, press Enter to exit...')


if __name__ == '__main__':
    for lib in ['psutil', 'pyautogui', 'opencv-python', 'numpy', 'pywin32']:
        try:
            __import__(lib)
        except ImportError:
            subprocess.check_call([sys.executable, '-m', 'pip', 'install', lib])

    run_debug()
