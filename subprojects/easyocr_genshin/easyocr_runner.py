import argparse
import json
from pathlib import Path
import sys
import os

# Ensure Unicode text is emitted as UTF-8 even when stdout is a pipe.
if hasattr(sys.stdout, "reconfigure"):
    sys.stdout.reconfigure(encoding="utf-8")
if hasattr(sys.stderr, "reconfigure"):
    sys.stderr.reconfigure(encoding="utf-8")


def parse_bool(raw: str) -> bool:
    v = raw.strip().lower()
    if v in {"1", "true", "yes", "y", "on"}:
        return True
    if v in {"0", "false", "no", "n", "off"}:
        return False
    raise argparse.ArgumentTypeError(f"invalid bool value: {raw}")


def to_jsonable(value):
    if value is None or isinstance(value, (str, int, float, bool)):
        return value
    if hasattr(value, "item"):
        try:
            return to_jsonable(value.item())
        except Exception:
            pass
    if isinstance(value, (list, tuple)):
        return [to_jsonable(x) for x in value]
    if isinstance(value, dict):
        return {str(k): to_jsonable(v) for k, v in value.items()}
    return str(value)


def is_c_drive(path: Path) -> bool:
    return str(path).lower().startswith("c:\\")


def resolve_runtime_root(script_dir: Path) -> Path:
    candidates = [
        os.environ.get("EASYOCR_RUNTIME_ROOT"),
        os.environ.get("MHY_DATA_ROOT"),
        os.environ.get("CONDA_PREFIX"),
        os.environ.get("GOPATH"),
        str(script_dir),
    ]
    for raw in candidates:
        if not raw:
            continue
        p = Path(raw).resolve()
        if not is_c_drive(p):
            return p
    raise RuntimeError("no non-C runtime root available (set EASYOCR_RUNTIME_ROOT or MHY_DATA_ROOT)")


def main() -> int:
    script_dir = Path(__file__).resolve().parent
    try:
        runtime_root = resolve_runtime_root(script_dir)
    except Exception as exc:
        print(str(exc), file=sys.stderr)
        return 6
    project_model_dir = script_dir / ".models" / "easyocr"
    project_user_network_dir = script_dir / ".models" / "easyocr_user_network"
    default_model_dir = project_model_dir if not is_c_drive(project_model_dir) else runtime_root / "MiHoYoStarterGo" / "easyocr_models"
    default_user_network_dir = (
        project_user_network_dir if not is_c_drive(project_user_network_dir)
        else runtime_root / "MiHoYoStarterGo" / "easyocr_user_network"
    )

    parser = argparse.ArgumentParser(description="Run EasyOCR on a single image file.")
    parser.add_argument("--image", required=True, help="Path to image file")
    parser.add_argument("--langs", required=True, help="Comma separated language list, e.g. ch_sim,en")
    parser.add_argument("--gpu", default="false", type=parse_bool, help="Enable GPU mode")
    parser.add_argument("--detail", default=1, type=int, choices=[0, 1], help="EasyOCR detail mode")
    parser.add_argument("--paragraph", default="false", type=parse_bool, help="Enable paragraph mode")
    parser.add_argument(
        "--model-dir",
        default=str(default_model_dir),
        help="EasyOCR model storage directory (defaults to project-local .models)",
    )
    parser.add_argument(
        "--user-network-dir",
        default=str(default_user_network_dir),
        help="EasyOCR custom network storage directory (defaults to project-local .models)",
    )
    args = parser.parse_args()

    langs = [x.strip() for x in args.langs.split(",") if x.strip()]
    if not langs:
        print("empty language list", file=sys.stderr)
        return 2

    try:
        import easyocr  # type: ignore
    except Exception as exc:
        print(
            "import easyocr failed. Install dependencies first. "
            "See subprojects/easyocr_genshin/README.md",
            file=sys.stderr,
        )
        print(str(exc), file=sys.stderr)
        return 3

    # Official usage reference:
    # reader = easyocr.Reader(['ch_sim','en']); reader.readtext('img.png')
    model_dir = Path(args.model_dir).resolve()
    user_network_dir = Path(args.user_network_dir).resolve()
    if str(model_dir).lower().startswith("c:\\") or str(user_network_dir).lower().startswith("c:\\"):
        print("model dir on C drive is forbidden", file=sys.stderr)
        return 5
    model_dir.mkdir(parents=True, exist_ok=True)
    user_network_dir.mkdir(parents=True, exist_ok=True)

    # Official docs parameters:
    # model_storage_directory / user_network_directory
    reader = easyocr.Reader(
        langs,
        gpu=args.gpu,
        model_storage_directory=str(model_dir),
        user_network_directory=str(user_network_dir),
        verbose=False,
    )
    try:
        result = reader.readtext(args.image, detail=args.detail, paragraph=args.paragraph)
    except Exception as exc:
        print(f"easyocr readtext failed: {exc}", file=sys.stderr)
        return 4

    items = []
    if args.detail == 0:
        for text in result:
            items.append(
                {
                    "text": str(text),
                    "confidence": 0.0,
                    "bbox": [],
                    "raw": to_jsonable(text),
                }
            )
    else:
        for row in result:
            bbox, text, conf = row[0], row[1], row[2]
            box = []
            for pt in bbox:
                box.append([int(round(pt[0])), int(round(pt[1]))])
            items.append(
                {
                    "text": str(text),
                    "confidence": float(conf),
                    "bbox": box,
                    "raw": to_jsonable(row),
                }
            )

    payload = {
        "engine": "easyocr",
        "langs": langs,
        "detail": int(args.detail),
        "paragraph": bool(args.paragraph),
        "items": items,
    }
    print(json.dumps(payload, ensure_ascii=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
