#!/usr/bin/env python3
"""自作の VRM から、アプリ同梱用の zundamon.glb を作る。

テクスチャを縮小して JPEG にする以外は変更しない（元ファイルは書き換えない）。
使い方: scripts/build-zundamon-model.py <入力.vrm> [テクスチャの最大辺(px)]
必要なもの: macOS の sips
"""
import json
import struct
import subprocess
import sys
import tempfile
from pathlib import Path

OUTPUT = Path(__file__).resolve().parent.parent / "ios/ZunTalk/Resources/Zundamon/zundamon.glb"


def pad(data: bytes, fill: bytes) -> bytes:
    return data + fill * (-len(data) % 4)


def to_jpeg(png: bytes, size: int) -> bytes:
    width, height = struct.unpack_from(">II", png, 16)
    with tempfile.TemporaryDirectory() as tmp:
        src, dst = Path(tmp, "in.png"), Path(tmp, "out.jpg")
        src.write_bytes(png)
        command = ["sips", "-s", "format", "jpeg", "-s", "formatOptions", "92"]
        if max(width, height) > size:
            command += ["-Z", str(size)]
        subprocess.run([*command, str(src), "--out", str(dst)], check=True, capture_output=True)
        return dst.read_bytes()


def main() -> None:
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    size = int(sys.argv[2]) if len(sys.argv) > 2 else 2048
    data = Path(sys.argv[1]).read_bytes()
    if data[:4] != b"glTF":
        sys.exit("GLB / VRM ファイルではありません")
    json_len = struct.unpack_from("<I", data, 12)[0]
    gltf = json.loads(data[20:20 + json_len])
    bin_start = 20 + json_len + 8
    images = {image["bufferView"]: image for image in gltf.get("images", [])}

    out = b""
    for index, view in enumerate(gltf["bufferViews"]):
        start = bin_start + view.get("byteOffset", 0)
        chunk = data[start:start + view["byteLength"]]
        # 透明度を持たない PNG（カラータイプ 2 = RGB）だけ JPEG にする。
        if index in images and images[index].get("mimeType") == "image/png" and chunk[25] == 2:
            chunk = to_jpeg(chunk, size)
            images[index]["mimeType"] = "image/jpeg"
        view["byteOffset"], view["byteLength"] = len(out), len(chunk)
        out = pad(out + chunk, b"\0")
    gltf["buffers"] = [{"byteLength": len(out)}]

    body = pad(json.dumps(gltf, ensure_ascii=False, separators=(",", ":")).encode(), b" ")
    total = 12 + 8 + len(body) + 8 + len(out)
    OUTPUT.write_bytes(
        struct.pack("<4sII", b"glTF", 2, total)
        + struct.pack("<I4s", len(body), b"JSON") + body
        + struct.pack("<I4s", len(out), b"BIN\0") + out
    )
    print(f"{OUTPUT}: {total / 1e6:.1f} MB")


if __name__ == "__main__":
    main()
