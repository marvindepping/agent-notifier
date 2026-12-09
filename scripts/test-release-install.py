"""Exercise the published installer against a local mirror on disposable CI runners."""

import functools
import http.server
import json
import os
import platform
import shutil
import subprocess
import sys
import tempfile
import threading
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


def check_desktop(system, env, binary, installed):
    if system == "windows":
        import winreg
        protocol = r"Software\Classes\agent-notifier\shell\open\command"
        identity = r"Software\Classes\AppUserModelId\agent-notifier"
        for key, name, value in [(protocol, "", f'"{binary}" click "%1"'), (identity, "DisplayName", "Agent Notifier")]:
            try:
                with winreg.OpenKey(winreg.HKEY_CURRENT_USER, key) as handle:
                    actual = winreg.QueryValueEx(handle, name)[0]
            except FileNotFoundError:
                actual = None
            if actual != (value if installed else None):
                raise ValueError(f"unexpected registry value in {key}")
        files = [Path(env["LOCALAPPDATA"]) / "agent-notifier" / "agent-notifier.png"]
    elif system == "darwin":
        app = Path(env["AGENT_NOTIFIER_APP_DIR"]) / "Agent Notifier.app"
        if installed:
            subprocess.run(["/usr/bin/codesign", "--verify", "--strict", app], check=True)
        files = [app]
    else:
        base = Path(env["XDG_DATA_HOME"])
        files = [base / "applications/agent-notifier.desktop",
                 base / "icons/hicolor/256x256/apps/agent-notifier.png",
                 base / "icons/hicolor/512x512/apps/agent-notifier.png"]
    if any(f.exists() != installed for f in files):
        raise ValueError("unexpected desktop integration files")


def check_windows_installer(run, installer, binary, settings):
    import winreg

    with winreg.CreateKeyEx(winreg.HKEY_CURRENT_USER, "Environment", access=winreg.KEY_READ | winreg.KEY_SET_VALUE) as key:
        def set_value(value):
            if value is not None:
                data, kind = value
                winreg.SetValueEx(key, "Path", 0, kind, data)
            else:
                try:
                    winreg.DeleteValue(key, "Path")
                except FileNotFoundError:
                    pass

        try:
            original = winreg.QueryValueEx(key, "Path")
        except FileNotFoundError:
            original = None
        try:
            set_value(None)
            before = settings.read_bytes()
            settings.write_text("{", encoding="utf-8")
            failure_output = run(*installer, success=False)
            binary_exists = binary.is_file()
            settings_preserved = settings.read_bytes() == b"{"
            if not binary_exists or not settings_preserved:
                raise ValueError(f"unexpected state after failed native setup: binary={binary_exists}, "
                                 f"settings_preserved={settings_preserved}\n{failure_output}")
            settings.write_bytes(before)

            directory = str(binary.parent)
            raw = r"%USERPROFILE%\my tools;;%SystemRoot%\System32;"
            existing = r"%LOCALAPPDATA%\Programs\agent-notifier"
            for value, expected in [
                (None, (directory, winreg.REG_EXPAND_SZ)),
                (("", winreg.REG_SZ), (directory, winreg.REG_SZ)),
                ((raw, winreg.REG_EXPAND_SZ), (raw + directory, winreg.REG_EXPAND_SZ)),
                ((existing, winreg.REG_EXPAND_SZ), (existing, winreg.REG_EXPAND_SZ)),
            ]:
                set_value(value)
                run(*installer)
                if winreg.QueryValueEx(key, "Path") != expected:
                    raise ValueError("installer failed to preserve the user PATH and registry type")
            run(*installer)
            if winreg.QueryValueEx(key, "Path") != (existing, winreg.REG_EXPAND_SZ):
                raise ValueError("reinstall changed the user PATH")
        finally:
            set_value(original)


def smoke(dist, home):
    system = platform.system().lower()
    windows = system == "windows"
    if system in ("darwin", "windows") and os.getenv("RUNNER_ENVIRONMENT") != "github-hosted":
        raise RuntimeError("Run desktop installation checks on a disposable hosted runner.")
    env = os.environ.copy()
    for key in ("CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "OPENCODE_CONFIG_DIR",
                "GROK_HOME", "AGENT_NOTIFIER_CONFIG_DIR", "AGENT_NOTIFIER_STATE_DIR", "AGENT_NOTIFIER_APP_DIR",
                "XDG_DATA_HOME", "XDG_CONFIG_HOME", "APPDATA", "LOCALAPPDATA"):
        env[key] = str(home / key.lower())
    env.update(HOME=str(home), USERPROFILE=str(home), AGENT_NOTIFIER_INSTALL_DIR=str(home / "bin"))
    settings = Path(env["CLAUDE_CONFIG_DIR"]) / "settings.json"
    settings.parent.mkdir()
    settings.write_text('{"hooks":{},"language":"English"}', encoding="utf-8")
    if windows:
        # Windows PowerShell must load its own modules rather than inherit PowerShell 7's.
        env.pop("PSMODULEPATH", None)
        binary = Path(env["LOCALAPPDATA"]) / "Programs" / "agent-notifier" / "agent-notifier.exe"
        installer = ["powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
                     "$ErrorActionPreference = 'Stop'; Invoke-Expression (Get-Content -Raw -LiteralPath 'install.ps1')"]
    else:
        binary = Path(env["AGENT_NOTIFIER_INSTALL_DIR"]) / "agent-notifier"
        installer = ["sh", "install.sh"]

    def run(*cmd, success=True):
        result = subprocess.run(cmd, env=env, cwd=ROOT, stdin=subprocess.DEVNULL,
                                capture_output=True, text=True, timeout=220)
        if (result.returncode == 0) != success:
            raise RuntimeError(f"{cmd[0]} returned {result.returncode}\n{result.stdout}\n{result.stderr}")
        return result.stdout if success else result.stdout + result.stderr

    machine = platform.machine()
    if windows:
        machine = env.get("PROCESSOR_ARCHITEW6432") or env["PROCESSOR_ARCHITECTURE"]
    arch = {"aarch64": "arm64", "arm64": "arm64", "x86_64": "amd64", "amd64": "amd64"}[machine.lower()]
    if env.get("EXPECTED_ARCH", arch) != arch:
        raise ValueError(f"runner selected {arch} for the {env['EXPECTED_ARCH']} release check")
    archive = f"agent-notifier_{system}_{arch}." + ("zip" if windows else "tar.gz")
    mirror = home / "mirror"
    mirror.mkdir()
    shutil.copyfile(dist / archive, mirror / archive)
    sums = mirror / "checksums.txt"
    sums.write_text(f"{'0' * 64}  {archive}\n")
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(mirror))
    with http.server.ThreadingHTTPServer(("127.0.0.1", 0), handler) as server:
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        env["AGENT_NOTIFIER_DOWNLOAD_BASE"] = f"http://127.0.0.1:{server.server_port}"
        try:
            failure_output = run(*installer, success=False)
            if "checksum mismatch" not in failure_output.lower():
                raise ValueError(f"installer failed before checksum verification\n{failure_output}")
            if binary.exists():
                raise ValueError("installer accepted a corrupt checksum")
            shutil.copyfile(dist / "checksums.txt", sums)
            if windows:
                check_windows_installer(run, installer, binary, settings)
            else:
                run(*installer)
        finally:
            server.shutdown()
            thread.join()
    if run(binary, "version").strip() != "agent-notifier " + env["EXPECTED_VERSION"]:
        raise ValueError("incorrect installed version")
    check_desktop(system, env, binary, True)
    original = settings.read_bytes()
    config = json.loads(original)
    if len(config["hooks"].get("Stop", [])) != 1 or config.get("language") != "English":
        raise ValueError("installer did not update existing agent settings correctly")
    run(binary, "install", "--claude")
    if settings.read_bytes() != original:
        raise ValueError("reinstall changed existing hooks")
    run(binary, "uninstall")
    check_desktop(system, env, binary, False)
    config = json.loads(settings.read_bytes())
    if config.get("hooks") or config.get("language") != "English":
        raise ValueError("uninstall did not preserve the user's settings")
    print(f"Verified installer, version, reinstall and uninstall on {system}/{arch}")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(prefix="Agent Notifier release ") as directory:
        smoke(Path(sys.argv[1]).resolve(), Path(directory))
