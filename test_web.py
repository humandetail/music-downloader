import tempfile
import unittest
from pathlib import Path
from threading import Thread
from unittest.mock import Mock, patch

from web import Library


class LibraryTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.library = Library(Path(folder.name))
        self.library.request = Mock(return_value=[
            {"id": 1, "name": "江南", "artist": ["林俊杰"], "album": "第二天堂"},
            {"id": 2, "name": "我不难过", "ar": [{"name": "孙燕姿"}]},
        ])

    def test_search(self):
        songs = self.library.search("江南", "song", 2)
        self.library.request.assert_called_once_with("search", name="江南", count=30, pages=2)
        self.assertEqual(songs[0]["stem"], "江南 - 林俊杰")
        self.assertEqual(songs[1]["artist"], "孙燕姿")

    def test_playlist(self):
        self.library.search("https://music.163.com/#/playlist?id=3778678", "playlist", 1)
        self.library.request.assert_called_once_with("playlist", "3778678")
        with self.assertRaises(ValueError):
            self.library.search("abc", "playlist", 1)

    def test_unknown_track_or_bitrate(self):
        self.library.search("江南", "song", 1)
        with self.assertRaises(ValueError):
            self.library.enqueue(["1", "3"], "320")
        with self.assertRaises(ValueError):
            self.library.enqueue(["1"], "bad")
        self.assertTrue(self.library.queue.empty())

    @patch("music_downloader.write_audio_tags")
    @patch("music_downloader.download_file")
    def test_batch_deduplication_failure_and_retry(self, download, tags):
        self.library.search("江南", "song", 1)
        self.library.request.side_effect = [
            {}, {"url": "https://example.org/a.mp3"}, {"lyric": "歌词"},
            {"url": "https://example.org/b.mp3"}, {"lyric": "歌词"},
        ]

        def save(url, folder, name, timeout):
            path = folder / (name + ".mp3")
            return path, path.write_bytes(b"audio")

        download.side_effect = save
        self.library.enqueue(["1", "1", "2"], "320")
        self.assertEqual(self.library.queue.qsize(), 2)
        Thread(target=self.library.work, daemon=True).start()
        self.library.queue.join()
        self.assertEqual(self.library.jobs["1"]["state"], "failed")
        self.assertEqual(self.library.jobs["2"]["state"], "done")
        self.library.enqueue(["1"], "320")
        self.library.queue.join()
        self.assertEqual(self.library.jobs["1"]["state"], "done")
        self.assertEqual(len(self.library.files()), 2)
        self.assertEqual(tags.call_count, 2)


if __name__ == "__main__":
    unittest.main()
