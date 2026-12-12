package helper

import (
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var lfuSampleRDB = []byte("REDIS0010" +
	"\xfe\x00\xfb\x03\x00" +
	"\xf9\x07\x00\x06user:a\x01a" +
	"\xf9\x08\x00\x07admin:c\x01c" +
	"\xf9\x06\x00\x06user:b\x01b" +
	"\xff\x00\x00\x00\x00\x00\x00\x00\x00")

type wantHotKey struct {
	key, freq string
}

func runHotKeysCSV(t *testing.T, rdbPath string, topN int, opts ...interface{}) [][]string {
	t.Helper()
	out, err := os.Create(filepath.Join(t.TempDir(), "hotkey.csv"))
	if err != nil {
		t.Fatalf("create output: %v", err)
	}
	defer func() { _ = out.Close() }()
	if err := FindHotKeys(rdbPath, topN, out, opts...); err != nil {
		t.Fatalf("FindHotKeys(%d): %v", topN, err)
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("seek output: %v", err)
	}
	rows, err := csv.NewReader(out).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	return rows
}

func assertHotKeysCSV(t *testing.T, rows [][]string, want []wantHotKey) {
	t.Helper()
	wantHeader := []string{"database", "key", "type", "size", "size_readable", "freq"}
	if len(rows) == 0 || !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("unexpected header: got %v, want %v", rows, wantHeader)
	}
	data := rows[1:]
	if len(data) != len(want) {
		t.Fatalf("row count: got %d (%v), want %d", len(data), data, len(want))
	}
	for i, w := range want {
		got := wantHotKey{key: data[i][1], freq: data[i][5]}
		if got != w {
			t.Fatalf("row %d: got %+v, want %+v", i, got, w)
		}
	}
}

func TestFindHotKeysLFU(t *testing.T) {
	rdbPath := filepath.Join(t.TempDir(), "lfu.rdb")
	if err := os.WriteFile(rdbPath, lfuSampleRDB, 0600); err != nil {
		t.Fatalf("write rdb: %v", err)
	}
	allKeys := []wantHotKey{{key: "admin:c", freq: "8"}, {key: "user:a", freq: "7"}, {key: "user:b", freq: "6"}}
	cases := []struct {
		name string
		topN int
		opts []interface{}
		want []wantHotKey
	}{
		{name: "top1", topN: 1, want: allKeys[:1]},
		{name: "top10", topN: 10, want: allKeys},
		{name: "top100", topN: 100, want: allKeys},
		{name: "regex_user_top1", topN: 1, opts: []interface{}{WithRegexOption("^user:")}, want: []wantHotKey{{key: "user:a", freq: "7"}}},
		{name: "regex_empty", topN: 10, opts: []interface{}{WithRegexOption("^nomatch:")}, want: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := runHotKeysCSV(t, rdbPath, tc.topN, tc.opts...)
			assertHotKeysCSV(t, rows, tc.want)
		})
	}
}
