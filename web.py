"""本机音乐曲库和下载队列。"""
import argparse
import json
import mimetypes
import re
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from queue import Queue
from threading import Lock, Thread
from types import SimpleNamespace
from urllib.error import HTTPError
from urllib.parse import parse_qs, urlsplit

import music_downloader as music


class Library:
    def __init__(self, folder):
        self.folder = folder
        self.request = music.make_request("netease", 6.1, 30)
        self.catalog = {}
        self.jobs = {}
        self.queue = Queue()
        self.lock = Lock()

    def files(self):
        covers = {p.stem: p.name for p in (self.folder / "covers").glob("*")
                  if p.suffix.lower() in music.COVER_SUFFIXES}
        items = []
        for path in (self.folder / "songs").glob("*"):
            if path.suffix.lower() not in music.AUDIO_SUFFIXES or not path.is_file():
                continue
            title, _, artist = path.stem.rpartition(" - ")
            stat = path.stat()
            items.append(dict(title=title or path.stem, artist=artist if title else "",
                              file=path.name, stem=path.stem, cover=covers.get(path.stem),
                              size=stat.st_size, modified=stat.st_mtime))
        return sorted(items, key=lambda row: row["modified"], reverse=True)

    def search(self, query, mode, page):
        if mode == "playlist":
            playlist = re.search(r"(?:^|[?&])id=([0-9]+)", query)
            identity = playlist[1] if playlist else query
            if not re.fullmatch("[0-9]+", identity):
                raise ValueError("请输入歌单 ID 或包含 id 的分享链接")
            data = self.request("playlist", identity)
        else:
            data = self.request("search", name=query, count=30, pages=page)
        results = []
        for index, song in enumerate(music.fetch_playlist(data), 1):
            if not isinstance(song, dict):
                continue
            title, artist, identity = music.track_details(song, index)
            if not identity:
                continue
            key = str(identity)
            album = song.get("album") or song.get("al") or ""
            if isinstance(album, dict):
                album = album.get("name", "")
            stem = music.sanitize_filename(f"{title} - {artist}" if artist else title)
            self.catalog[key] = song
            results.append(dict(id=key, title=title, artist=artist, album=album, stem=stem))
        return results

    def enqueue(self, ids, bitrate):
        if bitrate not in ("128", "192", "320", "740", "999"):
            raise ValueError("请选择音质")
        if not isinstance(ids, list) or not ids or any(
                not isinstance(key, str) or key not in self.catalog for key in ids):
            raise ValueError("请重新搜索歌曲")
        with self.lock:
            for key in ids:
                if key in self.jobs and self.jobs[key]["state"] in ("waiting", "running"):
                    continue
                song = self.catalog[key]
                title, artist, _ = music.track_details(song, 1)
                self.jobs[key] = dict(id=key, title=title, artist=artist, bitrate=bitrate,
                                      state="waiting", message="排队中")
                self.queue.put((key, song))

    def work(self):
        while True:
            key, song = self.queue.get()
            job = self.jobs[key]
            errors = []

            def report(message, file=None):
                if file:
                    errors.append(message.strip())
                elif message.startswith("正在"):
                    job["message"] = message

            job.update(state="running", message="准备下载")
            args = SimpleNamespace(save_dir=self.folder, bitrate=job["bitrate"], delay=6.1,
                                   timeout=30, lyrics_only=False, cover_only=False)
            try:
                music.download_tracks([song], args, self.request, report)
            except Exception as exc:
                # 隔离单个任务异常，后面的歌曲仍可下载。
                errors.append(str(exc))
            if errors:
                job.update(state="failed", message=" / ".join(errors))
            else:
                job.update(state="done", message="已完成")
            self.queue.task_done()


class Handler(BaseHTTPRequestHandler):
    def respond(self, data, status=200, mime="application/json"):
        if mime == "application/json":
            data = json.dumps(data, ensure_ascii=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", mime + "; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def media(self, folder, name):
        suffixes = music.AUDIO_SUFFIXES if folder == "songs" else music.COVER_SUFFIXES
        path = self.server.library.folder / folder / name
        if path.name != name or path.suffix.lower() not in suffixes or not path.is_file():
            return self.send_error(404)
        with path.open("rb") as stream:
            size = path.stat().st_size
            span = re.fullmatch(r"bytes=(\d+)-(\d*)", self.headers.get("Range", ""))
            start, end = 0, size - 1
            if span:
                start = int(span[1])
                end = min(end, int(span[2] or end))
                if start > end:
                    return self.send_error(416)
            self.send_response(206 if span else 200)
            if span:
                self.send_header("Content-Range", f"bytes {start}-{end}/{size}")
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("Content-Type", mimetypes.guess_type(name)[0] or "application/octet-stream")
            self.send_header("Content-Length", str(end - start + 1))
            self.send_header("Cache-Control", "private, max-age=3600")
            self.end_headers()
            stream.seek(start)
            remaining = end - start + 1
            while remaining:
                chunk = stream.read(min(65536, remaining))
                if not chunk:
                    break
                try:
                    self.wfile.write(chunk)
                except (BrokenPipeError, ConnectionResetError):
                    break
                remaining -= len(chunk)

    def do_GET(self):
        url = urlsplit(self.path)
        library = self.server.library
        if url.path == "/":
            return self.respond(Path(__file__).with_name("index.html").read_bytes(), mime="text/html")
        if url.path == "/library":
            return self.respond(library.files())
        if url.path == "/jobs":
            with library.lock:
                jobs = [job.copy() for job in library.jobs.values()]
            return self.respond(jobs)
        if url.path in ("/songs", "/covers"):
            return self.media(url.path[1:], parse_qs(url.query).get("name", [""])[0])
        self.send_error(404)

    def do_POST(self):
        if self.headers.get("Content-Type") != "application/json":
            return self.send_error(415)
        library = self.server.library
        try:
            body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            if self.path == "/search":
                query = body["query"].strip()
                if not query:
                    raise ValueError("请输入搜索内容")
                result = library.search(query, body["mode"], int(body["page"]))
            elif self.path == "/download":
                library.enqueue(body["ids"], body["bitrate"])
                result = {}
            else:
                return self.send_error(404)
        except (KeyError, TypeError, AttributeError, ValueError) as exc:
            return self.respond({"error": str(exc)}, 400)
        except HTTPError as exc:
            return self.respond({"error": f"音源暂时无法响应（HTTP {exc.code}），请稍后重试"}, 502)
        except music.REQUEST_ERRORS as exc:
            return self.respond({"error": f"音源请求失败，请稍后重试（{exc}）"}, 502)
        self.respond(result)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--save-dir", type=Path, default=Path("music"))
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    if music.mutagen is None:
        parser.error("请安装 requirements.txt 中的依赖")
    server = ThreadingHTTPServer(("127.0.0.1", args.port), Handler)
    server.library = Library(args.save_dir)
    Thread(target=server.library.work, daemon=True).start()
    print(f"打开 http://127.0.0.1:{args.port}", flush=True)
    server.serve_forever()
