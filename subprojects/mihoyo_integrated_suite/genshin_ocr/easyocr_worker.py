import argparse
import json
from pathlib import Path
import sys

try:
    sys.stdout.reconfigure(encoding="utf-8", errors="strict")
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")
except Exception:
    pass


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


def run_one(reader, image: str, langs, detail: int, paragraph: bool):
    result = reader.readtext(image, detail=detail, paragraph=paragraph)

    items = []
    if detail == 0:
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

    return {
        "engine": "easyocr",
        "langs": langs,
        "detail": int(detail),
        "paragraph": bool(paragraph),
        "items": items,
    }


def main() -> int:
    script_dir = Path(__file__).resolve().parent
    project_root = script_dir.parent.parent.parent
    shared_model_dir = project_root / "subprojects" / "easyocr_genshin" / ".models" / "easyocr"
    shared_user_network_dir = project_root / "subprojects" / "easyocr_genshin" / ".models" / "easyocr_user_network"
    if shared_model_dir.exists():
        default_model_dir = shared_model_dir
    else:
        default_model_dir = script_dir / ".models" / "easyocr"
    if shared_user_network_dir.exists():
        default_user_network_dir = shared_user_network_dir
    else:
        default_user_network_dir = script_dir / ".models" / "easyocr_user_network"

    parser = argparse.ArgumentParser(description="Persistent EasyOCR worker. Read image requests from stdin.")
    parser.add_argument("--langs", required=True, help="Comma separated language list, e.g. ch_sim,en")
    parser.add_argument("--gpu", default="false", type=parse_bool, help="Enable GPU mode")
    parser.add_argument("--detail", default=1, type=int, choices=[0, 1], help="EasyOCR detail mode")
    parser.add_argument("--paragraph", default="false", type=parse_bool, help="Enable paragraph mode")
    parser.add_argument(
        "--model-dir",
        default=str(default_model_dir),
        help="EasyOCR model storage directory",
    )
    parser.add_argument(
        "--user-network-dir",
        default=str(default_user_network_dir),
        help="EasyOCR custom network storage directory",
    )
    args = parser.parse_args()

    langs = [x.strip() for x in args.langs.split(",") if x.strip()]
    if not langs:
        print(json.dumps({"error": "empty language list"}), flush=True)
        return 2

    try:
        import easyocr  # type: ignore
    except Exception as exc:
        print(json.dumps({"error": f"import easyocr failed: {exc}"}), flush=True)
        return 3

    model_dir = Path(args.model_dir).resolve()
    user_network_dir = Path(args.user_network_dir).resolve()
    model_dir.mkdir(parents=True, exist_ok=True)
    user_network_dir.mkdir(parents=True, exist_ok=True)

    reader = easyocr.Reader(
        langs,
        gpu=args.gpu,
        model_storage_directory=str(model_dir),
        user_network_directory=str(user_network_dir),
        verbose=False,
    )

    for line in sys.stdin:
        raw = line.strip()
        if not raw:
            continue

        try:
            req = json.loads(raw)
            if isinstance(req, str):
                image = req
            else:
                image = str(req.get("image", "")).strip()
        except Exception:
            image = raw

        if not image:
            print(json.dumps({"error": "empty image path"}), flush=True)
            continue

        try:
            payload = run_one(reader, image, langs, args.detail, args.paragraph)
            print(json.dumps(payload, ensure_ascii=False), flush=True)
        except Exception as exc:
            print(json.dumps({"error": f"easyocr readtext failed: {exc}"}), flush=True)

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
