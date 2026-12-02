#!/usr/bin/env python3
"""在已有双监听的宝塔站点上预演、切换或还原公网 HTTPS 分流。"""

import argparse
import fcntl
import json
import os
import re
import stat
import subprocess
import sys
import tempfile
import time
from pathlib import Path


NGINX = "/www/server/nginx/sbin/nginx"
NGINX_CONF = Path("/www/server/nginx/conf")
VHOST = Path("/www/server/panel/vhost/nginx")
PREVIEW = VHOST / "tcp/newapi-subsite-preview.conf"
LIVE = VHOST / "tcp/newapi-subsite-443.conf"
STATE = Path("/root/.newapi-subsite-443")
TEMPLATE = Path(__file__).resolve().with_name("subsite-stream.zzshu.conf")
SITES = (
    "api.zzshu.me", "canvas.zzshu.cc", "docs.zzshu.cc", "fk.zzshu.cc", "pay.zzshu.cc",
    "sub.zzshu.cc", "upos.zzshu.cc", "us.zzshu.cc", "vm2api.zzshu.cc", "zzshu.cc",
)
EXPECTED_FILES = {VHOST / (name + ".conf") for name in SITES}
PUBLIC_LISTEN = re.compile(r"(?m)^[ \t]*listen[ \t]+443[ \t]+ssl[ \t]*;[ \t]*(?:\r?\n|$)")
PRIVATE_LISTEN = re.compile(r"(?m)^([ \t]*listen[ \t]+127\.0\.0\.1:18443[ \t]+ssl)[ \t]+proxy_protocol([ \t]*;)")
FORWARDED_PORT = re.compile(
    r"(?m)^(?P<directive>[ \t]*(?:proxy_set_header\s+(?i:X-Forwarded-Port)|fastcgi_param\s+SERVER_PORT)\s+)"
    r"(?P<quote>[\"']?)\$(?:server_port|\{server_port\})(?P=quote)(?=(?:\s+if_not_empty)?\s*;)"
)
PORT_MAP = """# 将宝塔内部 HTTPS 监听还原为用户访问的公网端口。
map $server_port $newapi_subsite_public_port {
    18443   443;
    default $server_port;
}
"""


def contents(path):
    if path.absolute() != path.resolve():
        raise ValueError(f"请先核对符号链接 {path}")
    return path.read_bytes().decode("utf-8") if path.exists() else None


def replace_file(path, value):
    if value is None:
        path.unlink()
        return
    old = path.stat() if path.exists() else None
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as dest:
        temp = Path(dest.name)
        try:
            if old:
                os.fchown(dest.fileno(), old.st_uid, old.st_gid)
                os.fchmod(dest.fileno(), stat.S_IMODE(old.st_mode))
            dest.write(value.encode("utf-8"))
            dest.flush()
            os.fsync(dest.fileno())
            os.replace(temp, path)
        finally:
            temp.unlink(missing_ok=True)


def reload_nginx():
    subprocess.run([NGINX, "-t"], check=True)
    subprocess.run([NGINX, "-s", "reload"], check=True)


def switch_files(changes, revert=False):
    # 先检查全部文件。回滚兼容修改执行到一半，但遇到后来由管理员编辑的内容就停止。
    for filename, (before, after) in changes.items():
        current = contents(Path(filename))
        if current != before and not (revert and current == after):
            raise ValueError(f"文件内容已变动，请手工核对 {filename}")
    for filename, (before, after) in changes.items():
        path = Path(filename)
        actual = contents(path)
        target = before if revert else after
        if actual == target:
            continue
        if actual != (after if revert else before):
            raise ValueError(f"文件内容已变动，请手工核对 {filename}")
        replace_file(path, target)


def restore(journal):
    changes = json.loads(contents(journal))
    switch_files(changes, revert=True)
    reload_nginx()
    if journal.name == "enable.json":
        main = {("api.zzshu.me", "/api/status"): "200"}
        # 用旧监听要求的 PROXY 协议确认 Nginx 已经接管了回滚后的配置。
        verify(18443, main, proxy_protocol=True)
        verify(443, main)
    journal.unlink()


def health(port, hostname, path, proxy_protocol=False):
    args = ["curl", "-q", "--noproxy", "*", "--connect-timeout", "3", "--max-time", "12",
            "--connect-to", f"{hostname}:443:127.0.0.1:{port}", "-sS", "-o", "/dev/null",
            "-w", "%{http_code} %{redirect_url}"]
    if proxy_protocol:
        args.append("--haproxy-protocol")
    proc = subprocess.run(args + [f"https://{hostname}{path}"], capture_output=True, text=True)
    if proc.returncode:
        raise ValueError(f"{hostname} 端口 {port} 检查失败。{proc.stderr.strip()}")
    return proc.stdout.strip()


def baseline(check_www):
    results = {}
    names = (*SITES, "www.zzshu.cc") if check_www else SITES
    for name in names:
        # 宝塔配置文件沿用旧名 us.zzshu.cc，站点实际证书使用 usdj.zzshu.cc。
        host = "usdj.zzshu.cc" if name == "us.zzshu.cc" else name
        path = "/api/status" if host == "api.zzshu.me" else "/"
        results[host, path] = health(443, host, path)
    if results["api.zzshu.me", "/api/status"] != "200":
        raise ValueError("现有主站 /api/status 未返回 200，请先核对宝塔主站。")
    return results


def verify(port, expected, proxy_protocol=False):
    # reload 由 Nginx 主进程异步执行，等新 worker 接管监听后再判定。
    for attempt in range(6):
        try:
            for (host, path), wanted in expected.items():
                result = health(port, host, path, proxy_protocol)
                if result != wanted:
                    raise ValueError(f"{host} 在 {port} 返回 {result}，预期 {wanted}")
            break
        except ValueError:
            if attempt == 5:
                raise
            time.sleep(0.5)
    for (name, path), result in expected.items():
        print(f"{name}{path}  HTTP {result}", flush=True)


def vhost_changes(template):
    dump = subprocess.run([NGINX, "-T"], check=True, stdout=subprocess.PIPE, text=True).stdout
    listen_files = set()
    port_files = set()
    sections = re.split(r"(?m)^# configuration file (/[^\n]+):$", dump)
    for filename, data in zip(sections[1::2], sections[2::2]):
        path = Path(filename)
        if re.search(r"(?m)^\s*listen\s+(?:[^;\s]+:)?(?:443|18443)(?:[\s;]|$)", data):
            listen_files.add(path)
        if FORWARDED_PORT.search(data):
            if path.resolve() != path or not (NGINX_CONF in path.parents or VHOST in path.parents):
                raise ValueError(f"端口转发设置位于预期配置目录以外或包含符号链接，请核对 {path}")
            port_files.add(path)
    if listen_files != EXPECTED_FILES:
        raise ValueError(f"生效的 443 / 18443 站点清单与预期有差异，请核对 {listen_files ^ EXPECTED_FILES}")

    legacy_server = re.sub(r"(?m)#.*$", "", template).split("pass 127.0.0.1:18443;")[0]
    host_directive = re.search(r"(?m)^\s*server_name\s+([^;]+);", legacy_server)
    if not host_directive:
        raise ValueError("分流模板缺少宝塔站点的 server_name")
    known_names = set(host_directive[1].split())
    active_names = set()
    changes = {}
    for path in sorted(EXPECTED_FILES):
        before = contents(path)
        directives = re.sub(r"(?m)#.*$", "", before)
        for group in re.findall(r"(?m)^\s*server_name\s+([^;]+);", directives):
            for name in group.split():
                if name not in known_names:
                    raise ValueError(f"分流模板中缺少 {path.name} 的域名 {name}")
                active_names.add(name)
        after, public_count = PUBLIC_LISTEN.subn("", before)
        after, private_count = PRIVATE_LISTEN.subn(r"\1\2", after)
        listeners = re.findall(r"(?m)^\s*listen\s+(?:[^;\s]+:)?(?:443|18443)(?:[\s;]|$)", directives)
        if public_count != 1 or private_count != 1 or len(listeners) != 2:
            raise ValueError(f"{path} 的双监听与预期不符")
        changes[str(path)] = (before, after)
    if port_files:
        port_map = VHOST / "0.newapi-subsite-port.conf"
        if contents(port_map) is not None or "$newapi_subsite_public_port" in dump:
            raise ValueError(f"对外端口配置已存在，请核对 {port_map}")
        changes[str(port_map)] = (None, PORT_MAP)
        for path in sorted(port_files):
            before = contents(path)
            original, planned = changes.get(str(path), (before, before))
            after, count = FORWARDED_PORT.subn(
                r"\g<directive>\g<quote>$newapi_subsite_public_port\g<quote>", planned)
            if before != original or not count:
                raise ValueError(f"检测期间配置已变更，请重新核对 {path}")
            changes[str(path)] = (original, after)
    return changes, "www.zzshu.cc" in active_names


def deploy(journal, changes, port, expected):
    if journal.exists():
        raise ValueError(f"已有部署记录 {journal}，需要重试时请先运行 rollback")
    for filename, (before, _) in changes.items():
        if contents(Path(filename)) != before:
            raise ValueError(f"文件已发生变化，请核对 {filename}")
    replace_file(journal, json.dumps(changes, ensure_ascii=False))
    try:
        switch_files(changes)
        reload_nginx()
        verify(port, expected)
    except (Exception, KeyboardInterrupt):
        print("切换未通过，正在按记录还原。", file=sys.stderr, flush=True)
        restore(journal)
        raise


def run(action, subsite):
    preview_state = STATE / "prepare.json"
    live_state = STATE / "enable.json"
    if action == "rollback":
        for journal in (live_state, preview_state):
            if journal.exists():
                restore(journal)
        print("还原操作完成。")
        return
    if live_state.exists():
        raise ValueError("已有正式切换记录，恢复可运行 rollback。")

    template = contents(TEMPLATE)
    if template is None:
        raise ValueError(f"找不到分流模板 {TEMPLATE}，请将模板上传到此路径后重新运行 prepare。")
    if template.count("listen 443") != 2 or template.count("pass 127.0.0.1:18443;") != 1:
        raise ValueError(f"{TEMPLATE} 已存在，请用包含两处 listen 443 和 pass 127.0.0.1:18443; 的新版分流模板替换。")
    preview = template.replace("listen 443", "listen 127.0.0.1:19443").replace(
        "pass 127.0.0.1:18443;", "pass 0.0.0.0:443;")
    changes, check_www = vhost_changes(template)
    path = "/.well-known/newapi-subsite"
    if health(10443, subsite, path, proxy_protocol=True) != "204":
        raise ValueError(f"分站 {subsite} 的本机 Caddy 验证未返回 204")
    # 预演时旧站可能读到本机端口 19443。业务首页在正式的 443 上逐站对比。
    preview_checks = {(subsite, path): "204", ("api.zzshu.me", "/api/status"): "200"}
    if contents(LIVE) is not None:
        raise ValueError(f"{LIVE} 已存在，请核对其来源")
    if preview_state.exists():
        if contents(PREVIEW) != preview or json.loads(contents(preview_state)) != {str(PREVIEW): [None, preview]}:
            raise ValueError("预演记录与配置不一致，请先核对并运行 rollback。")
        verify(19443, preview_checks)
    else:
        if action == "enable":
            raise ValueError("请先运行 prepare。")
        deploy(preview_state, {str(PREVIEW): (None, preview)}, 19443, preview_checks)
    if action == "prepare":
        print("本机预演通过。正式切换请运行 enable。")
        return
    changes[str(PREVIEW)] = (preview, None)
    changes[str(LIVE)] = (None, template)
    expected = {(subsite, path): "204", **baseline(check_www)}
    deploy(live_state, changes, 443, expected)
    print("本机 443 分流已启用，请用外部网络访问分站。")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("prepare", "enable", "rollback"))
    parser.add_argument("--subsite", default="test1.zzshu.me", help="已通过证书验证的分站域名")
    options = parser.parse_args()
    try:
        if os.geteuid() != 0:
            raise ValueError("请在宝塔的 root 终端执行。")
        os.umask(0o077)
        STATE.mkdir(mode=0o700, exist_ok=True)
        with (STATE / "lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            run(options.action, options.subsite)
    except (ValueError, OSError, subprocess.SubprocessError, KeyboardInterrupt) as error:
        sys.exit(f"操作停止。{error}")
