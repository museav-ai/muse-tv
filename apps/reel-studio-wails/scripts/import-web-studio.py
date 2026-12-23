#!/usr/bin/env python3
"""把网页版工作台（~/.reel-kit/studio）的项目并进桌面版（~/.reel-kit/studio-desktop）。

用法：import-web-studio.py <网页版目录> <桌面版目录> [--apply]
默认只检查不写。网页版目录只读，从不修改；重复运行不会产生重复数据。
桌面版认不出的字段（制作方法版本、推荐设置等）随原账本完整存进 imported/web-studio/。
运行前先退出桌面应用，否则它会用内存里的旧状态盖掉账本。
"""
import hashlib, json, os, shutil, sys
from pathlib import Path


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def main():
    # 英文版 Windows 的终端默认编码写不出中文
    sys.stdout.reconfigure(encoding="utf-8")
    sys.stderr.reconfigure(encoding="utf-8")
    args = [a for a in sys.argv[1:] if a != "--apply"]
    if len(args) != 2:
        sys.exit(__doc__)
    src, dst = (Path(a).expanduser().resolve() for a in args)
    apply = "--apply" in sys.argv
    old = json.loads((src / "studio.json").read_text("utf-8"))
    ledger = dst / "studio.json"
    before = ledger.read_bytes()
    new = json.loads(before)

    have = {k: {x["id"] for x in new.get(k) or []} for k in ("projects", "assets", "jobs")}
    projects = [dict(p, kind=p.get("kind") or "clip") for p in old["projects"] if p["id"] not in have["projects"]]
    jobs = [j for j in old["jobs"] if j["id"] not in have["jobs"]]
    assets = []
    for a in old["assets"]:
        if a["id"] in have["assets"]:
            continue
        source, target = src / "media" / a["file"], dst / "media" / a["file"]
        if Path(a["file"]).name != a["file"] or not source.is_file():
            sys.exit(f"素材文件缺失或路径异常，未写入任何内容：{a['name']}")
        sha = digest(source)
        if target.exists() and digest(target) != sha:
            sys.exit(f"桌面版已有同名但内容不同的文件，未写入任何内容：{a['file']}")
        assets.append(dict(a, hash=sha))
    known = {v.get("persona") for v in new.get("voices") or []}
    voices = [v for v in old.get("voices") or [] if v.get("persona") not in known]
    print(f"待迁入：项目 {len(projects)}，素材 {len(assets)}，制作记录 {len(jobs)}，音色 {len(voices)}")
    if not apply:
        return

    archive = dst / "imported" / "web-studio"
    archive.mkdir(parents=True, exist_ok=True)
    if not (archive / "studio.json").exists():
        shutil.copy2(src / "studio.json", archive / "studio.json")
    (dst / "media").mkdir(exist_ok=True)
    for a in assets:
        target = dst / "media" / a["file"]
        if not target.exists():
            shutil.copy2(src / "media" / a["file"], target)
        if digest(target) != a["hash"]:
            sys.exit(f"复制后校验不一致，账本未改动：{a['file']}")
    for key, items in (("projects", projects), ("assets", assets), ("jobs", jobs), ("voices", voices)):
        new[key] = (new.get(key) or []) + items
    if ledger.read_bytes() != before:
        sys.exit("迁移期间桌面版账本被改过，未覆盖；请退出桌面应用后重试")
    tmp = dst / "studio.json.import"
    tmp.write_text(json.dumps(new, ensure_ascii=False, indent=2), "utf-8")
    os.chmod(tmp, 0o600)
    os.replace(tmp, ledger)
    print("已写入")


main()
