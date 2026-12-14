"""Run with python -B -m unittest test_prefix78 from ops."""
from concurrent.futures import ThreadPoolExecutor
from types import SimpleNamespace
from unittest import TestCase, main
from unittest.mock import patch

import prefix78 as meter


class Encoder:
    def __init__(self):
        self.calls = 0

    def encode(self, text, **kwargs):
        self.calls += 1
        return list(map(ord, text))


class PrefixTests(TestCase):
    def setUp(self):
        meter.PREFIX.clear()
        meter.COUNTS.clear()
        meter.PENDING.clear()
        meter._pending_blocks = 0
        self.enc = Encoder()
        self.now = 1234
        clock = patch.object(meter, "monotonic", lambda: self.now)
        clock.start()
        self.addCleanup(clock.stop)

    def preview(self, text="A" * 1025, *, scope="user-1", ttl="5m"):
        parts = (text,) if isinstance(text, str) else text
        segments = [SimpleNamespace(text=p, allow_special=False) for p in parts]
        count, view = meter.get_count(scope, segments, self.enc, ttl)
        self.assertEqual(count, sum(map(len, parts)))
        self.assertRegex(view["ticket"], "^[0-9a-f]{64}$")
        self.assertEqual(view["ttl"], ttl)
        self.assertEqual(view["source"], "gateway-tokenizer-prefix-v1")
        self.assertEqual(view["read"] + view["write_5m"] + view["write_1h"],
                         count // 512 * 512)
        return view

    def test_retry_after_uncommitted_attempt_is_still_cold(self):
        for _ in range(4):
            trial = self.preview()
            self.assertEqual(trial["read"], 0)
            self.assertEqual(trial["write_5m"], 1024)
            self.assertEqual(trial["write_1h"], 0)
            self.assertFalse(meter.PREFIX)
            self.assertFalse(meter.COUNTS)
        self.assertTrue(meter.commit(trial["ticket"]))
        self.assertFalse(meter.commit(trial["ticket"]))
        self.assertEqual(self.preview()["read"], 1024)
        self.assertEqual(self.enc.calls, 4)

    def test_single_use_ticket_under_contention(self):
        with ThreadPoolExecutor(max_workers=8) as workers:
            trials = list(workers.map(lambda _: self.preview(), range(48)))
            self.assertTrue(all(t["read"] == 0 for t in trials))
            self.assertEqual(len({t["ticket"] for t in trials}), 48)
            results = list(workers.map(meter.commit, [trials[0]["ticket"]] * 48))
        self.assertEqual(sum(results), 1)
        self.assertEqual(self.preview()["read"], 1024)

    def test_short_input_and_malformed_or_expired_ticket(self):
        for ticket in ([], {}, None, 2, "unknown", "f" * 64):
            self.assertFalse(meter.commit(ticket))
        small = self.preview("abc")
        self.assertTrue(meter.commit(small["ticket"]))
        self.assertFalse(meter.PREFIX)
        value = self.preview()
        self.now += meter.TICKET_LIFETIME
        self.assertFalse(meter.commit(value["ticket"]))
        self.assertEqual(meter._pending_blocks, 0)
        self.assertEqual(self.preview()["read"], 0)

    def test_only_success_refreshes_ttl_from_commit(self):
        for ttl, seconds in (("5m", 300), ("1h", 3600)):
            with self.subTest(ttl=ttl):
                cold = self.preview(ttl=ttl)
                self.assertEqual(cold["write_" + ttl], 1024)
                self.now += 15
                self.assertTrue(meter.commit(cold["ticket"]))
                self.now += seconds - 1
                self.assertEqual(self.preview(ttl=ttl)["read"], 1024)
                self.now += 1
                self.assertEqual(self.preview(ttl=ttl)["read"], 0)

    def test_ttl_and_scope_isolation(self):
        self.assertTrue(meter.commit(self.preview()["ticket"]))
        self.assertEqual(self.preview(scope="user-2")["read"], 0)
        self.assertEqual(self.preview(ttl="1h")["read"], 0)
        self.assertEqual(self.preview()["read"], 1024)
        for bad in ({"scope": ""}, {"ttl": "30s"}):
            with self.assertRaises(ValueError):
                self.preview(**bad)

    def test_partial_match_across_segments_excludes_unfinished_blocks(self):
        ticket = self.preview(("甲" * 128, "甲" * 384, "乙" * 701))["ticket"]
        self.assertTrue(meter.commit(ticket))
        extended = self.preview("甲" * 512 + "丙" * 771)
        self.assertEqual(extended["read"], 512)
        self.assertEqual(extended["write_5m"], 512)
        self.assertEqual(self.preview("丁" + "甲" * 511 + "乙" * 700)["read"], 0)

    def test_evictions_are_bounded_and_never_count_holes_as_hits(self):
        with patch.object(meter, "MAX_PENDING", 2):
            old = self.preview()
            new = self.preview()
            self.preview()
            self.assertEqual(len(meter.PENDING), 2)
            self.assertFalse(meter.commit(old["ticket"]))
            self.assertTrue(meter.commit(new["ticket"]))
        meter.PREFIX.popitem(last=False)
        self.assertEqual(self.preview()["read"], 0)
        self.now += meter.TICKET_LIFETIME
        self.preview()
        self.assertEqual(meter._pending_blocks, 2)
        self.assertEqual(len(meter.PENDING), 1)


if __name__ == "__main__":
    main()
