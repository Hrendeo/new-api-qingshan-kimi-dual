"""Offline reference count: python count_reference.py request.json [--image-sizes sizes.json].

The sizes file maps external image URLs to their decoded [width, height].
Inline data URLs are inspected locally. Dependencies: tiktoken and Pillow.
"""

import argparse
import ast
import base64
import io
import json
import math
from functools import lru_cache
from pathlib import Path

import tiktoken
from PIL import Image

from encoding_k3 import build_chat_segments

ROOT = Path(__file__).resolve().parent
REVISION = "80aff651e9b2d2f5b9f70f92a0a7a77054418e16"


@lru_cache(maxsize=1)
def tokenizer():
    module = ast.parse((ROOT / "tokenization_kimi.py").read_text(encoding="utf-8"))
    klass = next(node for node in module.body if isinstance(node, ast.ClassDef))
    regex = next(node.value for node in klass.body if isinstance(node, ast.Assign)
                 and node.targets[0].id == "pat_str")
    pattern = "|".join(ast.literal_eval(regex.args[0]))
    ranks = {base64.b64decode(k): int(v) for k, v in
             (line.split() for line in (ROOT / "tiktoken.model").read_bytes().splitlines())}
    added = json.loads((ROOT / "tokenizer_config.json").read_bytes())["added_tokens_decoder"]
    special = {added.get(str(i), {}).get("content", f"<|reserved_token_{i}|>"): i
               for i in range(len(ranks), len(ranks) + 256)}
    return tiktoken.Encoding(name="kimi-k3-reference", pat_str=pattern,
                             mergeable_ranks=ranks, special_tokens=special)


def image_size(url, sizes):
    if not isinstance(url, str):
        raise ValueError("image_url must contain a URL")
    if url.startswith("data:"):
        header, sep, data = url.partition(",")
        if not sep or ";base64" not in header.lower():
            raise ValueError("image must be a base64 data URL")
        with Image.open(io.BytesIO(base64.b64decode(data, validate=True))) as image:
            return image.size
    size = sizes.get(url)
    if not isinstance(size, (list, tuple)) or len(size) != 2 or not all(type(x) is int and x > 0 for x in size):
        raise ValueError("provide decoded dimensions for each external image in --image-sizes")
    return size


def image_tokens(w, h):
    # navit_resize_image and preprocessor_config.json at REVISION.
    scale = min(1.0, math.sqrt(65536 / (max(1, w // 14) * max(1, h // 14))), 7168 / w, 7168 / h)
    width = min(7168, max(1, int(w * scale)))
    height = min(7168, max(1, int(h * scale)))
    return ((width + 27) // 28) * ((height + 27) // 28)


def count_reference(body, image_sizes=None, scope=None, ttl=None):
    if body.get("model") not in (None, "kimi-k3.1-pro"):
        raise ValueError("only kimi-k3.1-pro is supported")
    if not isinstance(body.get("messages"), list):
        raise ValueError("a Chat messages array is required")
    prompts = []
    extra_tokens = 0
    for message in body["messages"]:
        if isinstance(message.get("content"), list):
            for part in message["content"]:
                if part["type"] == "text":
                    continue
                if part["type"] != "image_url":
                    raise ValueError("unsupported content type: " + str(part["type"]))
                img = part.get("image_url")
                w, h = image_size(img.get("url") if isinstance(img, dict) else img, image_sizes or {})
                prompts.append(f"<|media_begin|>image {w}x{h}<|media_content|><|media_pad|><|media_end|>")
                # The encoded media marker already contains one pad token.
                extra_tokens += image_tokens(w, h) - 1
    thinking = body.get("thinking") or {}
    effort = thinking.get("effort", body.get("reasoning_effort", "max"))
    on = thinking.get("type") != "disabled" and effort != "none"
    segments = build_chat_segments(body["messages"], tools=body.get("tools"), image_prompts=prompts or None,
                                   response_format=body.get("response_format"), thinking=on,
                                   thinking_effort=effort, thinking_keep=thinking.get("keep"),
                                   tool_choice=body.get("tool_choice"))
    # This network protocol places the final channel-opening marker on the generation side.
    if [s.text for s in segments[-3:]] != ["<|open|>", "think" if on else "response", "<|sep|>"]:
        raise ValueError("unrecognized generation boundary")
    enc = tokenizer()
    if scope and not prompts and ttl in ("5m", "1h"):
        from prefix78 import get_count
        count, blocks = get_count(scope, segments[:-3], enc, ttl)
        return {"reference_input_tokens":count, "source":"kimi-k3.1-pro-public-template",
                "revision":REVISION, "image_count":0, "gateway_cache":blocks}
    count = extra_tokens + sum(len(enc.encode(s.text, allowed_special="all" if s.allow_special else set(),
                                              disallowed_special=())) for s in segments[:-3])
    return {"reference_input_tokens": count, "source": "kimi-k3.1-pro-public-template",
            "revision": REVISION, "image_count": len(prompts)}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("request", type=Path)
    parser.add_argument("--image-sizes", type=Path)
    args = parser.parse_args()
    sizes = json.loads(args.image_sizes.read_bytes()) if args.image_sizes else {}
    print(json.dumps(count_reference(json.loads(args.request.read_bytes()), sizes)))
