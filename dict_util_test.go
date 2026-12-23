// Copyright 2016 ego authors
//
// Licensed under the Apache License, Version 2.0 (the "License"): you may
// not use this file except in compliance with the License. You may obtain
// a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package gse

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/go-ego/gse/types"
	"github.com/vcaesar/tt"
)

// writeFile writes the content to dir/name, creating the parent dirs
func writeFile(t *testing.T, dir, name, content string) string {
	file := filepath.Join(dir, name)
	tt.Nil(t, os.MkdirAll(filepath.Dir(file), 0o755))
	tt.Nil(t, os.WriteFile(file, []byte(content), 0o644))
	return file
}

// newDictPathSeg returns a segmenter with the data dir in dir
func newDictPathSeg(dir string) *Segmenter {
	return &Segmenter{
		SkipLog:    true,
		NotLoadHMM: true,
		DictPath:   filepath.Join(dir, "gse.go"),
	}
}

func TestRemoveTokenTotalFreq(t *testing.T) {
	seg := Segmenter{Dict: NewDict()}
	tt.Nil(t, seg.AddToken("apple", 10))
	tt.Nil(t, seg.AddToken("pear", 3))
	tt.NotNil(t, seg.RemoveToken("app"))
	tt.Equal(t, 13.0, seg.Dict.TotalFreq())
	freq, _, ok := seg.Find("apple")
	tt.True(t, ok)
	tt.Equal(t, 10.0, freq)
	tt.Nil(t, seg.ReAddToken("apple", 5))
	tt.Equal(t, 8.0, seg.Dict.TotalFreq())
	tt.Nil(t, seg.RemoveToken("apple"))
	tt.Equal(t, 3.0, seg.Dict.TotalFreq())
	tt.NotNil(t, seg.RemoveToken("apple"))
	tt.Equal(t, 3.0, seg.Dict.TotalFreq())
}

func TestReAddTokenErr(t *testing.T) {
	seg := newDagSeg(t)
	tt.NotNil(t, seg.ReAddToken("不存在", 10))
	tt.Nil(t, seg.ReAddToken("丁戊", 10))
}

func TestLoadDictMapNil(t *testing.T) {
	seg := &Segmenter{SkipLog: true, NotLoadHMM: true}
	err := seg.LoadDictMap([]map[string]string{
		{"text": "to be", "freq": "10"},
		{"text": "no freq"},
	})
	tt.Nil(t, err)

	_, _, ok := seg.Find("to be")
	tt.Bool(t, ok)
	_, _, ok = seg.Find("no freq")
	tt.False(t, ok)
}

func TestLoadDictErr(t *testing.T) {
	seg := &Segmenter{SkipLog: true, NotLoadHMM: true}
	tt.NotNil(t, seg.LoadDict("testdata/not_exist.txt"))

	dir := t.TempDir()
	seg = newDictPathSeg(dir)
	tt.NotNil(t, seg.LoadDict())

	// s_1 exists but t_1 is missing
	writeFile(t, dir, "data/"+zhS1, "测试 10 n\n")
	seg = newDictPathSeg(dir)
	tt.NotNil(t, seg.LoadDict())
	_, _, ok := seg.Find("测试")
	tt.Bool(t, ok)
}

func TestLoadTFIDFDict(t *testing.T) {
	dir := t.TempDir()
	file := writeFile(t, dir, "tfidf.txt", "测试 10 3.5\n分词 20 4\n")

	seg := &Segmenter{NotLoadHMM: true}
	err := seg.LoadTFIDFDict([]*types.LoadDictFile{
		{FilePath: "en"},
		{FilePath: file},
	})
	tt.Nil(t, err)

	freq, idf, ok := seg.FindTFIDF("测试")
	tt.Bool(t, ok)
	tt.Equal(t, 10, freq)
	tt.Equal(t, 3.5, idf)

	err = seg.LoadTFIDFDict([]*types.LoadDictFile{{FilePath: "not_exist.txt"}})
	tt.NotNil(t, err)
}

func TestLoadCorpusAverLen(t *testing.T) {
	dir := t.TempDir()
	seg := newDictPathSeg(dir)

	tt.Equal(t, filepath.Join(dir, "data/dict/zh/tf_idf.txt"), seg.GetTfIdfPath()[0])
	tt.Equal(t, []string{"a.txt", filepath.Join(dir, "data/dict/zh/idf.txt")},
		seg.GetIdfPath("a.txt"))
	tt.Equal(t, filepath.Join(dir, "data/dict/zh/tf_idf_origin.txt"), seg.GetCorpusPath()[0])

	// the default corpus file is missing
	_, err := seg.LoadCorpusAverLen()
	tt.NotNil(t, err)

	writeFile(t, dir, "data/dict/zh/tf_idf_origin.txt", "ab\ncdef\n")
	file := writeFile(t, dir, "corpus.txt", "一二三四五六\n")
	seg.SkipLog = false

	avg, err := seg.LoadCorpusAverLen(file)
	tt.Nil(t, err)
	// (6 + (2+4)/2) / 2
	tt.Equal(t, 4.5, avg)
}

func TestLoadStopDictPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data/dict/zh/stop_word.txt", "停用\n")
	writeFile(t, dir, "data/dict/zh/stop_tokens.txt", "标记\n")

	seg := newDictPathSeg(dir)
	tt.Nil(t, seg.LoadStop())
	tt.True(t, seg.IsStop("停用"))

	tt.Nil(t, seg.LoadStop("zh"))
	tt.True(t, seg.IsStop("标记"))
}

func TestSizeNoFreq(t *testing.T) {
	seg := &Segmenter{LoadNoFreq: true, TextFreq: "5", MinTokenFreq: 2}
	tt.Equal(t, 5, seg.Size(1, "测试", ""))
	tt.Equal(t, 0, seg.Size(0, "测试", "10"))
	tt.Equal(t, 0, seg.Size(2, "测试", "abc"))
	tt.Equal(t, 0, seg.Size(2, "测试", "1"))
	tt.Equal(t, 2, seg.Size(2, "测", "10"))
}

func TestReaderFinalRecord(t *testing.T) {
	for _, tc := range []struct {
		name, sep, last string
		loadNoFreq      bool
		wantFreq        float64
		wantPOS         string
	}{
		{"word and frequency", "", "last 20", false, 20, ""},
		{"trailing newline", "", "last 20\n", false, 20, ""},
		{"tagged", "", "last 20 v", false, 20, "v"},
		{"default frequency", "", "last", true, 5, ""},
		{"missing frequency", "", "last", false, 0, ""},
		{"invalid frequency", "", "last bad", true, 0, ""},
		{"blank", "", "\n", true, 0, ""},
		{"custom separator", ",", "last, 20", false, 20, ""},
		{"custom separator tagged", ",", "last, 20, v", false, 20, "v"},
		{"custom separator default frequency", ",", "last", true, 5, ""},
		{"custom separator empty", ",", "", true, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			seg := Segmenter{Dict: NewDict(), DictSep: tc.sep, LoadNoFreq: tc.loadNoFreq, TextFreq: "5"}
			first := strings.Join([]string{"first", "10", "n"}, tc.sep+" ")
			tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader(first+"\n"+tc.last))))

			if tc.wantFreq == 0 {
				tt.Equal(t, 1, seg.Dict.NumTokens())
				return
			}
			freq, pos, found := seg.Find("last")
			tt.True(t, found)
			tt.Equal(t, tc.wantFreq, freq)
			tt.Equal(t, tc.wantPOS, pos)
		})
	}
}

func TestReaderMoreLog(t *testing.T) {
	seg := &Segmenter{SkipLog: true, NotLoadHMM: true, MoreLog: true}
	seg.Dict = NewDict()
	seg.Init()

	r := bufio.NewReader(strings.NewReader("测试 10 n extra\n分词 20\n"))
	tt.Nil(t, seg.Reader(r))

	_, pos, ok := seg.Find("测试")
	tt.Bool(t, ok)
	tt.Equal(t, "n", pos)
	_, _, ok = seg.Find("分词")
	tt.Bool(t, ok)
}

func TestReaderTFIDF(t *testing.T) {
	seg := &Segmenter{SkipLog: true, NotLoadHMM: true, MoreLog: true}
	seg.Dict = NewDict()
	seg.Init()

	text := "测试 10 3\n低频 1 3\n\n额外 10 3 x\n"
	tt.Nil(t, seg.ReaderTFIDF(bufio.NewReader(strings.NewReader(text)), "a.txt"))

	freq, idf, ok := seg.FindTFIDF("测试")
	tt.Bool(t, ok)
	tt.Equal(t, 10, freq)
	tt.Equal(t, 3, idf)
	_, _, ok = seg.FindTFIDF("低频")
	tt.False(t, ok)
	_, _, ok = seg.FindTFIDF("额外")
	tt.Bool(t, ok)

	seg.DictSep = ","
	seg.MoreLog = false
	text = "分词, 20, 4\n缺少, 5\n结尾, 30, 6"
	tt.Nil(t, seg.ReaderTFIDF(bufio.NewReader(strings.NewReader(text))))

	freq, idf, ok = seg.FindTFIDF("分词")
	tt.Bool(t, ok)
	tt.Equal(t, 20, freq)
	tt.Equal(t, 4, idf)
	_, _, ok = seg.FindTFIDF("缺少")
	tt.False(t, ok)
	freq, idf, ok = seg.FindTFIDF("结尾")
	tt.Bool(t, ok)
	tt.Equal(t, 30, freq)
	tt.Equal(t, 6, idf)

	seg.MoreLog = true
	tt.Nil(t, seg.ReaderTFIDF(bufio.NewReader(strings.NewReader("末尾, 30, 6"))))
	_, _, ok = seg.FindTFIDF("末尾")
	tt.Bool(t, ok)
}

func newReaderSeg(sep string) *Segmenter {
	seg := &Segmenter{SkipLog: true, NotLoadHMM: true, DictSep: sep}
	seg.Dict = NewDict()
	seg.Init()
	return seg
}

// https://github.com/go-ego/gse/issues/173
func TestReaderLastLine(t *testing.T) {
	cases := []struct{ sep, text string }{
		{"", "a1 10 n\nb1 20 n\nc1 30 n"},
		{"", "a1 10\nb1 20\nc1 30"},
		{"", "a1 10 n\nb1 20 n\nc1 30"},
		{"", "a1 10 n\r\n\nb1 20 n\r\nc1 30\r\n"},
		{",", "a1, 10, n\nb1, 20, n\nc1, 30"},
		{",", "a1, 10\n\nb1, 20\nc1, 30\n"},
	}
	for _, c := range cases {
		seg := newReaderSeg(c.sep)
		tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader(c.text))))
		tt.Equal(t, 3, seg.Dict.NumTokens(), c.text)

		freq, _, ok := seg.Find("c1")
		tt.Bool(t, ok, c.text)
		tt.Equal(t, 30, freq)
	}

	seg := newReaderSeg("")
	tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader("a1 10 n\nb1 20 v"))))
	_, pos, ok := seg.Find("b1")
	tt.Bool(t, ok)
	tt.Equal(t, "v", pos)
}

func TestReaderEmpty(t *testing.T) {
	for _, sep := range []string{"", ","} {
		for _, text := range []string{"", "\n\n", " \n"} {
			seg := newReaderSeg(sep)
			seg.LoadNoFreq = true
			seg.TextFreq = "5"
			tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader(text))))
			tt.Nil(t, seg.ReaderTFIDF(bufio.NewReader(strings.NewReader(text))))
			tt.Equal(t, 0, seg.Dict.NumTokens())
		}
	}
}

func TestReaderNoFreqSep(t *testing.T) {
	seg := newReaderSeg(",")
	seg.LoadNoFreq = true
	seg.TextFreq = "5"
	tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader("单词\n\n末尾"))))
	tt.Equal(t, 2, seg.Dict.NumTokens())
	freq, _, ok := seg.Find("末尾")
	tt.Bool(t, ok)
	tt.Equal(t, 5, freq)
}

func TestReaderError(t *testing.T) {
	errRead := errors.New("read failed")
	for _, sep := range []string{"", ","} {
		seg := newReaderSeg(sep)
		tt.Equal(t, errRead, seg.Reader(bufio.NewReader(iotest.ErrReader(errRead))))
		tt.Equal(t, errRead, seg.ReaderTFIDF(bufio.NewReader(iotest.ErrReader(errRead))))
	}
}

func TestNonFiniteFreq(t *testing.T) {
	for _, freq := range []string{"1e999", "inf", "-inf", "NaN"} {
		seg := newReaderSeg("")
		tt.Equal(t, 0, seg.Size(2, "测试", freq), freq)

		text := "测试 " + freq + " n\n中文 10 n\n"
		tt.Nil(t, seg.Reader(bufio.NewReader(strings.NewReader(text))))
		tt.Nil(t, seg.LoadDictMap([]map[string]string{{"text": "分词", "freq": freq}}))
		tt.Equal(t, 1, seg.Dict.NumTokens(), freq)
		tt.Equal(t, 10, seg.Dict.TotalFreq(), freq)
	}
}

func TestLoadTFIDFDictStrCRLF(t *testing.T) {
	seg := newReaderSeg("")
	tt.Nil(t, seg.LoadTFIDFDictStr(&types.LoadDictFile{FilePath: "测试 10 3\r\n结尾 30 6\r\n"}))
	freq, idf, ok := seg.FindTFIDF("结尾")
	tt.Bool(t, ok)
	tt.Equal(t, 30, freq)
	tt.Equal(t, 6, idf)
}

func TestReaderTFIDFLastLine(t *testing.T) {
	seg := newReaderSeg("")
	tt.Nil(t, seg.ReaderTFIDF(bufio.NewReader(strings.NewReader("测试 10 3\n结尾 30 6"))))
	freq, idf, ok := seg.FindTFIDF("结尾")
	tt.Bool(t, ok)
	tt.Equal(t, 30, freq)
	tt.Equal(t, 6, idf)
}
