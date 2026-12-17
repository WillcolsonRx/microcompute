#!/usr/bin/env python3
"""Compare direct FFmpeg and MicroCompute-managed local execution on one host."""

import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import shutil
import statistics
import subprocess
import sys
import tempfile
import time


FIELDS = [
    "pair", "mode", "wall_ms", "microcompute_exec_ms", "microcompute_total_ms",
    "executed_on", "output_bytes", "output_sha256",
]


def measure(command, cwd, env):
    start = time.perf_counter_ns()
    result = subprocess.run(command, cwd=cwd, env=env, capture_output=True, timeout=120)
    elapsed_ms = (time.perf_counter_ns() - start) / 1e6
    if result.returncode != 0:
        raise RuntimeError(result.stderr.decode(errors="replace"))
    return elapsed_ms, result.stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("microcompute", help="path to a built MicroCompute binary")
    parser.add_argument("--pairs", type=int, default=11)
    args = parser.parse_args()
    if args.pairs < 2:
        parser.error("--pairs must be at least 2")
    app = Path(args.microcompute).resolve(strict=True)
    ffmpeg = shutil.which("ffmpeg")
    if ffmpeg is None:
        parser.error("ffmpeg with libx264 is required")

    rows = []
    with tempfile.TemporaryDirectory(prefix="microcompute-ffmpeg-") as directory:
        work = Path(directory)
        home = work / "microcompute-home"
        home.mkdir()
        config = home / "config.yaml"
        config.write_text("version: 1\ndefaults:\n  tailscale_discovery: false\ndevices: {}\n")
        env = dict(os.environ, MICROCOMPUTE_HOME=str(home), MICROCOMPUTE_CONFIG=str(config))

        measure([
            ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error",
            "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=24:duration=8",
            "-an", "-c:v", "libx264", "-preset", "veryfast", "-threads", "2",
            "input.mp4",
        ], work, env)

        transcode = [
            ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error",
            "-threads", "2", "-i", "input.mp4", "-an", "-filter_threads", "2",
            "-vf", "scale=854:480", "-c:v", "libx264", "-preset", "medium",
            "-crf", "23", "-threads", "2", "output.mp4",
        ]
        commands = {
            "direct": transcode,
            "microcompute": [
                str(app), "--config", str(config), "--json", "run",
                "--input", "input.mp4", "--output", "output.mp4", "--", *transcode,
            ],
        }
        input_bytes = (work / "input.mp4").stat().st_size
        expected_hash = None
        for index in range(2 + args.pairs):
            # Two warm-up pairs, then alternate which command goes first.
            modes = ("direct", "microcompute") if index % 2 == 0 else ("microcompute", "direct")
            for mode in modes:
                output = work / "output.mp4"
                output.unlink(missing_ok=True)
                wall_ms, stdout = measure(commands[mode], work, env)
                outcome = json.loads(stdout) if mode == "microcompute" else None
                if outcome is not None and (
                    not outcome["is_local"] or outcome["executed_on"] != "local"
                    or outcome["exit_code"] != 0 or outcome.get("fallback_used", False)
                    or outcome["transfer_duration"] != 0
                ):
                    raise RuntimeError("unexpected MicroCompute placement or transfer")
                with output.open("rb") as handle:
                    checksum = hashlib.file_digest(handle, "sha256").hexdigest()
                if expected_hash is None:
                    expected_hash = checksum
                if checksum != expected_hash:
                    raise RuntimeError(f"FFmpeg output differs in {mode} run")
                if index >= 2:
                    rows.append({
                        "pair": index - 1, "mode": mode, "wall_ms": f"{wall_ms:.3f}",
                        "microcompute_exec_ms": "" if outcome is None else f'{outcome["exec_duration"] / 1e6:.3f}',
                        "microcompute_total_ms": "" if outcome is None else f'{outcome["total_duration"] / 1e6:.3f}',
                        "executed_on": "local" if outcome is None else outcome["executed_on"],
                        "output_bytes": output.stat().st_size, "output_sha256": checksum,
                    })

    writer = csv.DictWriter(sys.stdout, fieldnames=FIELDS, lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    times = {mode: [float(row["wall_ms"]) for row in rows if row["mode"] == mode] for mode in commands}
    deltas = [m - d for d, m in zip(times["direct"], times["microcompute"])]
    print(f"Input: {input_bytes} bytes; output SHA-256: {expected_hash}", file=sys.stderr)
    for mode, samples in times.items():
        print(f"{mode}: median {statistics.median(samples):.3f} ms "
              f"(range {min(samples):.3f}–{max(samples):.3f} ms)", file=sys.stderr)
    print(f"Median paired difference: {statistics.median(deltas):+.3f} ms", file=sys.stderr)


if __name__ == "__main__":
    main()
