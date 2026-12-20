#!/usr/bin/env python3
"""Drive the real agentic-manager TUI in a pseudo-terminal and keep evidence.

  launch  RUN              build the binary, make an isolated HOME, seed fixtures
  doctor  RUN              read-only check that the run is isolated and usable
  drive   RUN SCENARIO     run a scenario JSON step by step, saving screens
  inspect RUN WHAT ARG     read one stored value from the run's HOME (read-only)
  cleanup RUN              stop what the run started, remove its HOME (keeps evidence)

Everything the TUI reads or writes lives under .verify/runs/RUN/home, because
the TUI takes its paths from $HOME. The real ~/.claude and friends are never
opened. Evidence goes to .verify/evidence/RUN and survives cleanup.
"""

import argparse
import fcntl
import hashlib
import json
import os
import pty
import re
import select
import shutil
import signal
import sqlite3
import struct
import subprocess
import sys
import termios
import time
from datetime import datetime, timezone
from pathlib import Path

import pyte

SKILL = Path(__file__).resolve().parents[1]
REPO = Path(__file__).resolve().parents[4]
VERIFY = REPO / ".verify"
RUNS = VERIFY / "runs"
EVIDENCE = VERIFY / "evidence"
BIN = VERIFY / "bin" / "agentic-manager-verify"
ROWS, COLS = 40, 120
REAL_HOME = Path(os.path.expanduser("~")).resolve()

# Fixture IDs. Scenarios refer to these, so keep them stable.
CLAUDE_ONE = "11111111-1111-4111-8111-111111111111"
CLAUDE_TWO = "22222222-2222-4222-8222-222222222222"
CODEX_ID = "01f00000-0000-7000-8000-000000000001"
OPENCODE_ID = "ses_fixture0000000000000001"
AGY_ID = "a6e10000-0000-4000-8000-000000000001"

NAMED_KEYS = {
    "ENTER": b"\r",
    "ESC": b"\x1b",
    "TAB": b"\t",
    "BACKSPACE": b"\x7f",
    "UP": b"\x1b[A",
    "DOWN": b"\x1b[B",
    "CTRL-U": b"\x15",
    "CTRL-C": b"\x03",
}


def fail(msg, code=1):
    print(f"verify: {msg}", file=sys.stderr)
    sys.exit(code)


def now_iso():
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def run_paths(run):
    base = RUNS / run
    return base, base / "home", base / "state.json"


def load_state(run):
    _, home, state_file = run_paths(run)
    if not state_file.exists():
        fail(f"no run named {run!r}; start one with: verify.sh launch {run}")
    return json.loads(state_file.read_text()), home


def git_revision():
    rev = subprocess.run(["git", "rev-parse", "--short", "HEAD"], cwd=REPO,
                         capture_output=True, text=True).stdout.strip()
    dirty = subprocess.run(["git", "status", "--porcelain", "--untracked-files=no"], cwd=REPO,
                           capture_output=True, text=True).stdout.strip() != ""
    return rev + ("-dirty" if dirty else "")


# ---------------------------------------------------------------- fixtures

def seed_fixtures(home):
    """Write one session per tool in the layout each tool expects."""
    demo = home / "demo-project"
    demo.mkdir(parents=True, exist_ok=True)
    cwd = str(demo)

    # Claude Code: a transcript under projects/<encoded cwd>/<uuid>.jsonl
    project = home / ".claude" / "projects" / re.sub(r"[^A-Za-z0-9]", "-", cwd)
    project.mkdir(parents=True, exist_ok=True)
    for uuid, prompt in [(CLAUDE_ONE, "claude fixture one"), (CLAUDE_TWO, "claude fixture two")]:
        lines = [
            {"type": "user", "cwd": cwd, "message": {"content": prompt}},
            {"type": "assistant", "message": {"content": [{"type": "text", "text": f"reply to {prompt}"}]}},
        ]
        # Claude Code writes compact JSON, and the move matches "cwd":"..." in that form.
        (project / f"{uuid}.jsonl").write_text("\n".join(json.dumps(x, separators=(",", ":")) for x in lines) + "\n")

    # Codex: state_5.sqlite threads table, plus the rollout file it points at
    codex = home / ".codex"
    codex.mkdir(parents=True, exist_ok=True)
    rollout = codex / "sessions" / "2026" / "12" / "14" / "rollout-fixture.jsonl"
    rollout.parent.mkdir(parents=True, exist_ok=True)
    rollout.write_text("")
    db = sqlite3.connect(codex / "state_5.sqlite")
    db.execute("create table threads (id text primary key, rollout_path text, updated_at integer, cwd text, title text)")
    db.execute("insert into threads values (?,?,?,?,?)",
               (CODEX_ID, str(rollout), int(time.time()), cwd, "codex fixture thread"))
    db.commit()
    db.close()
    (codex / "session_index.jsonl").write_text("")

    # OpenCode: session_v2 (what it lists) and session (older table)
    oc = home / ".local" / "share" / "opencode"
    oc.mkdir(parents=True, exist_ok=True)
    db = sqlite3.connect(oc / "opencode.db")
    db.execute("create table session_v2 (id text primary key, parent_id text, directory text, title text, time_updated integer)")
    db.execute("create table session (id text primary key, title text)")
    db.execute("insert into session_v2 values (?,?,?,?,?)",
               (OPENCODE_ID, None, cwd, "opencode fixture", int(time.time() * 1000)))
    db.execute("insert into session values (?,?)", (OPENCODE_ID, "opencode fixture"))
    db.commit()
    db.close()

    # Antigravity: conversation_summaries plus its FTS index and per-conversation db
    agy = home / ".gemini" / "antigravity-cli"
    (agy / "conversations").mkdir(parents=True, exist_ok=True)
    (agy / "conversations" / f"{AGY_ID}.db").write_bytes(b"")
    db = sqlite3.connect(agy / "conversation_summaries.db")
    db.execute("create table conversation_summaries (conversation_id text primary key, title text, preview text, "
               "last_modified_time text, workspace_uris text, parent_conversation_id text not null default '')")
    db.execute("create virtual table conversations_fts using fts5(conversation_id unindexed, title)")
    stamp = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S.000000000+00:00")
    db.execute("insert into conversation_summaries (conversation_id, title, preview, last_modified_time, workspace_uris) values (?,?,?,?,?)",
               (AGY_ID, "agy fixture", "agy fixture", stamp, json.dumps([f"file://{cwd}"])))
    # agy indexes a conversation in several rows (checked on a real database), and a rename must reach all of them.
    for _ in range(2):
        db.execute("insert into conversations_fts values (?,?)", (AGY_ID, "agy fixture"))
    db.commit()
    db.close()


# ---------------------------------------------------------------- processes

def agy_running():
    """True when some agy process is alive. Its rename is refused in that case,
    so it matters even though the process is not ours."""
    for comm in Path("/proc").glob("[0-9]*/comm"):
        try:
            if comm.read_text().strip() == "agy":
                return True
        except OSError:
            pass
    return False


def process_home(pid):
    """HOME in a process's environment, or None when the process is gone."""
    try:
        env = Path(f"/proc/{pid}/environ").read_bytes().split(b"\0")
    except OSError:
        return None
    for item in env:
        if item.startswith(b"HOME="):
            return item[5:].decode(errors="replace")
    return ""


class Pty:
    """One TUI process on a pseudo-terminal, with a terminal emulator to read it."""

    def __init__(self, argv, env, cwd):
        # pty.fork makes the pseudo-terminal the child's controlling terminal.
        # tcell opens /dev/tty, which fails without one.
        pid, master = pty.fork()
        if pid == 0:  # child
            fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
            os.chdir(cwd)
            os.execve(argv[0], argv, env)
        self.pid = pid
        self.master = master
        self.screen = pyte.Screen(COLS, ROWS)
        self.stream = pyte.ByteStream(self.screen)
        self.raw = bytearray()
        self.eof = False
        self.returncode = None

    def poll(self):
        """Exit code once the child has exited, else None."""
        if self.returncode is None:
            done, status = os.waitpid(self.pid, os.WNOHANG)
            if done:
                self.returncode = os.waitstatus_to_exitcode(status)
        return self.returncode

    def wait(self, timeout):
        end = time.time() + timeout
        while time.time() < end:
            if self.poll() is not None:
                return self.returncode
            time.sleep(0.05)
        raise TimeoutError

    def pump(self, seconds):
        end = time.time() + seconds
        while True:
            left = end - time.time()
            if left <= 0 or self.eof:
                return
            ready, _, _ = select.select([self.master], [], [], min(left, 0.05))
            if not ready:
                continue
            try:
                data = os.read(self.master, 65536)
            except OSError:
                data = b""
            if not data:
                self.eof = True
                return
            self.raw.extend(data)
            if b"\x1b[6n" in data:  # cursor position query: answer it, or tcell waits
                os.write(self.master, b"\x1b[1;1R")
            self.stream.feed(data)

    def text(self):
        return "\n".join(line.rstrip() for line in self.screen.display)

    def wait_for(self, needle, timeout):
        end = time.time() + timeout
        while time.time() < end:
            if needle in self.text():
                return True
            self.pump(0.1)
        return needle in self.text()

    def send(self, data):
        os.write(self.master, data)

    def stop(self):
        if self.poll() is None:
            try:
                os.kill(self.pid, signal.SIGTERM)
                self.wait(3)
            except (ProcessLookupError, TimeoutError):
                try:
                    os.kill(self.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                self.poll()
        os.close(self.master)


# ---------------------------------------------------------------- commands

def cmd_launch(run):
    base, home, state_file = run_paths(run)
    if base.exists():
        fail(f"run {run!r} already exists; clean it up first: verify.sh cleanup {run}")
    home.mkdir(parents=True)
    BIN.parent.mkdir(parents=True, exist_ok=True)
    build = subprocess.run(["go", "build", "-o", str(BIN), "./cmd/agentic-manager"], cwd=REPO)
    if build.returncode != 0:
        fail("go build failed; nothing started")
    seed_fixtures(home)
    state = {
        "run": run,
        "home": str(home),
        "binary": str(BIN),
        "binary_sha256": sha256(BIN),
        "revision": git_revision(),
        "created": now_iso(),
    }
    state_file.write_text(json.dumps(state, indent=2))
    print(json.dumps(state, indent=2))
    print(f"launched run {run}; HOME is {home}")


def check(label, ok, detail=""):
    print(f"{'ok  ' if ok else 'FAIL'} {label}" + (f" ({detail})" if detail else ""))
    return ok


def cmd_doctor(run):
    state, home = load_state(run)
    good = True
    good &= check("binary present and unchanged since launch",
                  Path(state["binary"]).exists() and sha256(state["binary"]) == state["binary_sha256"])
    good &= check("HOME is the run's own folder, not the real home",
                  home.resolve() != REAL_HOME and home.is_relative_to(RUNS.resolve()))
    fixtures = {
        "claude": home / ".claude" / "projects",
        "codex": home / ".codex" / "state_5.sqlite",
        "opencode": home / ".local" / "share" / "opencode" / "opencode.db",
        "agy": home / ".gemini" / "antigravity-cli" / "conversation_summaries.db",
    }
    for tool, path in fixtures.items():
        good &= check(f"{tool} fixture present", path.exists(), str(path.relative_to(home)))
    if agy_running():
        print("note agy is running on this machine (not ours); its rename is refused until it exits")
    print(f"revision {state['revision']}, created {state['created']}")
    if not good:
        fail("doctor found problems; do not drive this run", 1)
    print("doctor: ok")


def cmd_inspect(run, what, arg):
    _, home, _ = run_paths(run)
    print(read_value(home, what, arg))


def read_value(home, what, arg):
    if what == "path-exists":  # arg is a glob under the run's HOME
        return str(any(home.glob(arg))).lower()
    if what == "claude-exists":
        return str(any(home.glob(f".claude/projects/*/{arg}.jsonl"))).lower()
    if what == "claude-title":
        files = list(home.glob(f".claude/projects/*/{arg}.jsonl"))
        title = ""
        for line in files[0].read_text(errors="replace").splitlines() if files else []:
            if '"custom-title"' in line:
                title = json.loads(line).get("customTitle", title)
        return title
    if what == "claude-cwd":  # last folder name of the session's first cwd
        files = list(home.glob(f".claude/projects/*/{arg}.jsonl"))
        for line in files[0].read_text(errors="replace").splitlines() if files else []:
            if json.loads(line).get("cwd"):
                return os.path.basename(json.loads(line)["cwd"])
        return ""
    if what == "codex-index":
        name = ""
        index = home / ".codex" / "session_index.jsonl"
        for line in index.read_text().splitlines() if index.exists() else []:
            rec = json.loads(line)
            if rec.get("id") == arg:
                name = rec.get("thread_name", name)
        return name
    if what == "opencode-title":
        return sql_one(home / ".local/share/opencode/opencode.db",
                       "select title from session_v2 where id = ?", (arg,))
    if what == "opencode-title-legacy":
        return sql_one(home / ".local/share/opencode/opencode.db",
                       "select title from session where id = ?", (arg,))
    if what == "agy-title":
        return sql_one(home / ".gemini/antigravity-cli/conversation_summaries.db",
                       "select title from conversation_summaries where conversation_id = ?", (arg,))
    if what == "agy-search":
        return sql_one(home / ".gemini/antigravity-cli/conversation_summaries.db",
                       "select count(*) from conversations_fts where conversations_fts match ?", (f'"{arg}"',))
    raise SystemExit(f"unknown inspect {what!r}")


def sql_one(path, query, params):
    db = sqlite3.connect(f"file:{path}?mode=ro", uri=True)
    try:
        row = db.execute(query, params).fetchone()
        return "" if row is None or row[0] is None else str(row[0])
    finally:
        db.close()


def cmd_drive(run, scenario_path):
    state, home = load_state(run)
    scenario = json.loads(Path(scenario_path).read_text())
    stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S")
    ev = EVIDENCE / run / f"{scenario['name']}-{stamp}"
    (ev / "screens").mkdir(parents=True)
    env = {"HOME": str(home), "PATH": os.environ["PATH"], "TERM": "xterm-256color", "LANG": "C.UTF-8"}
    argv = [state["binary"], *scenario.get("args", [])]
    term = Pty(argv, env, cwd=str(home))
    steps_log, ok, shot_no = [], True, 0

    def record(n, action, arg, passed, detail=""):
        steps_log.append({"step": n, "action": action, "arg": arg, "ok": passed, "detail": detail})
        print(f"{'ok  ' if passed else 'FAIL'} {n:02d} {action} {arg!s:.60}" + (f"  -> {detail}" if detail else ""))

    try:
        for n, step in enumerate(scenario["steps"], 1):
            if "wait" in step:
                passed = term.wait_for(step["wait"], step.get("timeout", 10))
                record(n, "wait", step["wait"], passed)
            elif "type" in step:
                for ch in step["type"]:
                    term.send(ch.encode())
                    term.pump(0.03)
                term.pump(0.2)
                record(n, "type", step["type"], True)
                passed = True
            elif "key" in step:
                # A name from NAMED_KEYS sends that control key; anything else is a literal character.
                term.send(NAMED_KEYS.get(step["key"], step["key"].encode()))
                term.pump(0.4)
                record(n, "key", step["key"], True)
                passed = True
            elif "expect" in step:
                passed = step["expect"] in term.text()
                record(n, "expect", step["expect"], passed)
            elif "absent" in step:
                passed = step["absent"] not in term.text()
                record(n, "absent", step["absent"], passed)
            elif "snapshot" in step:
                shot_no += 1
                path = ev / "screens" / f"{shot_no:02d}-{step['snapshot']}.txt"
                path.write_text(term.text() + "\n")
                passed = True
                record(n, "snapshot", step["snapshot"], True, str(path.relative_to(EVIDENCE)))
            elif "inspect" in step:
                value = read_value(home, step["inspect"], step.get("arg", ""))
                want = step.get("equals")
                passed = (value == want) if want is not None else True
                record(n, "inspect", f"{step['inspect']} {step.get('arg', '')}", passed, f"value={value!r}")
            elif "sleep" in step:
                term.pump(float(step["sleep"]))
                record(n, "sleep", step["sleep"], True)
                passed = True
            else:
                raise SystemExit(f"step {n} has no known action: {step}")
            if not passed:
                ok = False
                shot_no += 1
                (ev / "screens" / f"{shot_no:02d}-failure.txt").write_text(term.text() + "\n")
                break

        exit_code = term.poll()
        if exit_code is None:
            term.send(NAMED_KEYS["CTRL-C"] if scenario.get("quit") == "ctrl-c" else b"q")
            try:
                exit_code = term.wait(5)
            except TimeoutError:
                exit_code = "killed"
        if exit_code != 0:
            ok = False
    finally:
        term.stop()
        (ev / "transcript.bin").write_bytes(bytes(term.raw))

    with (ev / "steps.jsonl").open("w") as f:
        for rec in steps_log:
            f.write(json.dumps(rec) + "\n")
    summary = {
        "scenario": scenario["name"],
        "feature": scenario.get("feature", ""),
        "run": run,
        "revision": state["revision"],
        "binary_sha256": state["binary_sha256"],
        "ok": ok,
        "exit_code": exit_code,
        "steps": len(steps_log),
        "finished": now_iso(),
    }
    (ev / "summary.json").write_text(json.dumps(summary, indent=2))
    print(json.dumps(summary, indent=2))
    print(f"evidence: {ev.relative_to(REPO)}")
    if not ok:
        fail("scenario failed; see the failure screen in the evidence folder", 1)


def cmd_cleanup(run):
    base, home, _ = run_paths(run)
    if not base.exists():
        print(f"nothing to clean for {run!r}")
        return
    # Stop only processes whose HOME is this run's home. Never match by name.
    for proc in Path("/proc").glob("[0-9]*"):
        pid = int(proc.name)
        if process_home(pid) == str(home):
            os.kill(pid, signal.SIGTERM)
            print(f"stopped pid {pid} started by run {run!r}")
    time.sleep(0.5)
    shutil.rmtree(base)
    print(f"removed {base.relative_to(REPO)}")
    if (EVIDENCE / run).exists():
        print(f"evidence kept in {(EVIDENCE / run).relative_to(REPO)}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="cmd", required=True)
    sub.add_parser("launch").add_argument("run")
    sub.add_parser("doctor").add_argument("run")
    d = sub.add_parser("drive")
    d.add_argument("run")
    d.add_argument("scenario")
    i = sub.add_parser("inspect")
    i.add_argument("run")
    i.add_argument("what")
    i.add_argument("arg", nargs="?", default="")
    sub.add_parser("cleanup").add_argument("run")
    a = parser.parse_args()
    if a.cmd == "launch":
        cmd_launch(a.run)
    elif a.cmd == "doctor":
        cmd_doctor(a.run)
    elif a.cmd == "drive":
        cmd_drive(a.run, a.scenario)
    elif a.cmd == "inspect":
        cmd_inspect(a.run, a.what, a.arg)
    elif a.cmd == "cleanup":
        cmd_cleanup(a.run)


if __name__ == "__main__":
    main()
