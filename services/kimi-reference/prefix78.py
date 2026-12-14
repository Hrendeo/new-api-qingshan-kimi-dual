"""Bounded, local-only cache of public template token lengths and prefix digests.
No prompts, token IDs, or completions are retained. No billing side effects.
"""
from collections import OrderedDict
from hashlib import sha256
from secrets import token_hex
from threading import Lock
from time import monotonic
from array import array

BLOCK = 512
CAPACITY = 65536
MAX_BLOCKS = 1024
MAX_PENDING = 4096
TICKET_LIFETIME = 900
LOCK = Lock()
PREFIX = OrderedDict()
COUNTS = OrderedDict()
PENDING = OrderedDict()
_pending_blocks = 0


def _set(store, key, value, capacity):
    store[key] = value
    store.move_to_end(key)
    if len(store) > capacity:
        store.popitem(last=False)


def get_count(scope, segments, enc, ttl):
    """Preview the local prefix cache. Only commit() makes a ticket visible.

    Scope includes tenant, key ID, channel, protocol, model, effort and TTL.
    These statistics make no claim about the inference server's KV cache.
    """
    if not scope or ttl not in ("5m", "1h"):
        raise ValueError("no scoped cache")
    seed = sha256((scope + ":" + ttl).encode("ascii"))
    key = seed.copy()
    for seg in segments:
        b = seg.text.encode("utf8")
        key.update(bytes([seg.allow_special]))
        key.update(len(b).to_bytes(8, "big"))
        key.update(b)
    key = key.digest()
    with LOCK:
        now = monotonic()
        cached = COUNTS.get(key)
        if cached and cached[0] > now and all(PREFIX.get(h, 0) > now for h in cached[2]):
            # Reuse the actual count without re-encoding unchanged input.
            return _preview(key, cached[1], cached[2], ttl)
    # Make a checkpoint at each complete block in the public token sequence.
    # Matching works even if the tail of one message was extended or changed.
    blocks = []
    count = 0
    for seg in segments:
        tokens = enc.encode(seg.text, allowed_special="all" if seg.allow_special else set(), disallowed_special=())
        start = 0
        while start < len(tokens):
            end = min(len(tokens), start + BLOCK - count % BLOCK)
            seed.update(array("I", tokens[start:end]).tobytes())
            count += end - start
            start = end
            if count % BLOCK == 0:
                blocks.append(seed.digest())
                if len(blocks) > MAX_BLOCKS:
                    raise ValueError("input too large for local cache")
    with LOCK:
        return _preview(key, count, tuple(blocks), ttl)


def _preview(key, count, blocks, ttl):
    """Caller holds LOCK. Expired or evicted tickets fail closed on commit."""
    global _pending_blocks
    now = monotonic()
    hits = 0
    for h in blocks:
        if PREFIX.get(h, 0) <= now:
            break
        hits += BLOCK
    while PENDING and (len(PENDING) >= MAX_PENDING or
                       _pending_blocks + len(blocks) > CAPACITY or
                       next(iter(PENDING.values()))[0] <= now):
        _, expired = PENDING.popitem(last=False)
        _pending_blocks -= len(expired[3])
    ticket = token_hex(32)
    PENDING[ticket] = (now + TICKET_LIFETIME, key, count, blocks, ttl)
    _pending_blocks += len(blocks)
    written = len(blocks)*BLOCK - hits
    return count, dict(source="gateway-tokenizer-prefix-v1", ticket=ticket, ttl=ttl, read=hits,
                       write_5m=written if ttl == "5m" else 0, write_1h=written if ttl == "1h" else 0)


def commit(ticket):
    """Consume a single ticket after the corresponding relay attempt succeeds."""
    global _pending_blocks
    if not isinstance(ticket, str) or len(ticket) != 64:
        return False
    with LOCK:
        pending = PENDING.pop(ticket, None)
        if pending is None:
            return False
        deadline, key, count, blocks, ttl = pending
        _pending_blocks -= len(blocks)
        now = monotonic()
        if deadline <= now:
            return False
        expires = now + (3600 if ttl == "1h" else 300)
        for h in blocks:
            _set(PREFIX, h, expires, CAPACITY)
        if blocks:
            _set(COUNTS, key, (expires, count, blocks), 4096)
        return True
