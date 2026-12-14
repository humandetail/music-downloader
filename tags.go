package main

import (
	"errors"
	"github.com/bogem/id3v2/v2"
	"github.com/go-flac/flacpicture"
	"github.com/go-flac/flacvorbis"
	flac "github.com/go-flac/go-flac"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func validHeader(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var buf [4]byte
	if _, err = io.ReadFull(file, buf[:]); err != nil {
		return false
	}
	return string(buf[:]) == "fLaC" || string(buf[:3]) == "ID3" || buf[0] == 255 && buf[1]&224 == 224
}
func writeTags(path, title, artist, album string, cover []byte, lyrics string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		tag, err := id3v2.Open(path, id3v2.Options{Parse: true})
		if err != nil {
			return err
		}
		defer tag.Close()
		// ID3v2.4 supports UTF-8 for titles, descriptions and lyrics.
		tag.SetVersion(4)
		tag.SetTitle(title)
		tag.SetArtist(artist)
		tag.SetAlbum(album)
		if len(cover) > 0 {
			tag.AddAttachedPicture(id3v2.PictureFrame{Encoding: tag.DefaultEncoding(), MimeType: http.DetectContentType(cover), PictureType: id3v2.PTFrontCover, Picture: cover})
		}
		if lyrics != "" {
			tag.AddUnsynchronisedLyricsFrame(id3v2.UnsynchronisedLyricsFrame{Encoding: tag.DefaultEncoding(), Language: "zho", Lyrics: lyrics})
		}
		return tag.Save()
	case ".flac":
		file, err := flac.ParseFile(path)
		if err != nil {
			return err
		}
		comments := flacvorbis.New()
		blocks := file.Meta[:0]
		for _, block := range file.Meta {
			if block.Type == flac.VorbisComment {
				comments, err = flacvorbis.ParseFromMetaDataBlock(*block)
				if err != nil {
					return err
				}
			} else {
				blocks = append(blocks, block)
			}
		}
		fields := map[string]string{"TITLE": title, "ARTIST": artist, "ALBUM": album}
		if lyrics != "" {
			fields["LYRICS"] = lyrics
		}
		keep := comments.Comments[:0]
		for _, comment := range comments.Comments {
			key, _, _ := strings.Cut(comment, "=")
			if _, replace := fields[strings.ToUpper(key)]; !replace {
				keep = append(keep, comment)
			}
		}
		comments.Comments = keep
		for key, value := range fields {
			comments.Add(key, value)
		}
		block := comments.Marshal()
		file.Meta = append(blocks, &block)
		if len(cover) > 0 {
			p, err := flacpicture.NewFromImageData(flacpicture.PictureTypeFrontCover, "", cover, http.DetectContentType(cover))
			if err != nil {
				return err
			}
			picture := p.Marshal()
			file.Meta = append(file.Meta, &picture)
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), ".tags-*")
		if err != nil {
			return err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		if err = file.Save(tmp.Name()); err != nil {
			return err
		}
		return os.Rename(tmp.Name(), path)
	}
	return errors.New("仅 MP3 和 FLAC 支持写入标签")
}
