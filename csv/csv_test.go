package csv

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-A-Suite/go-calc-engine/cell"
	"github.com/The-A-Suite/go-calc-engine/engine"
)

func coord(sheet uint16, row, col uint32) cell.Coord {
	return cell.MakeCoord(sheet, row, col)
}

func setString(t *testing.T, wb *engine.Workbook, c cell.Coord, s string) {
	t.Helper()
	if err := wb.SetValue(c, cell.NewString(wb.Intern(s))); err != nil {
		t.Fatalf("SetValue(%v, %q): %v", c, s, err)
	}
}

func setNumber(t *testing.T, wb *engine.Workbook, c cell.Coord, n float64) {
	t.Helper()
	if err := wb.SetValue(c, cell.NewNumber(n)); err != nil {
		t.Fatalf("SetValue(%v, %v): %v", c, n, err)
	}
}

func wantString(t *testing.T, wb *engine.Workbook, c cell.Coord, want string) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeString {
		t.Fatalf("cell %+v type = %v (%+v), want string %q", c, v.Type, v, want)
	}
	if got := wb.String(v.Handle); got != want {
		t.Fatalf("cell %+v = %q, want %q", c, got, want)
	}
}

func wantNumber(t *testing.T, wb *engine.Workbook, c cell.Coord, want float64) {
	t.Helper()
	v := wb.Get(c)
	if v.Type != cell.TypeNumber || v.Num != want {
		t.Fatalf("cell %+v = %+v, want number %v", c, v, want)
	}
}

func wantEmpty(t *testing.T, wb *engine.Workbook, c cell.Coord) {
	t.Helper()
	if v := wb.Get(c); v.Type != cell.TypeEmpty {
		t.Fatalf("cell %+v = %+v, want empty", c, v)
	}
}

func TestSniff(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want Dialect
	}{
		{"comma", []byte("a,b,c\n1,2,3\n"), Dialect{',', '.', EncodingUTF8}},
		{"semicolon decimal comma", []byte("a;b\n1,5;2,5\n"), Dialect{';', ',', EncodingUTF8}},
		{"tab", []byte("a\tb\n1\t2\n"), Dialect{'\t', '.', EncodingUTF8}},
		{"pipe", []byte("a|b\n1|2\n"), Dialect{'|', '.', EncodingUTF8}},
		{"utf8 bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("a,b\n1,2\n")...), Dialect{',', '.', EncodingUTF8BOM}},
		{"utf16le", mustEncode(t, "a;b\n1,5;2,5\n", EncodingUTF16LE), Dialect{';', ',', EncodingUTF16LE}},
		{"latin1", []byte("a,b\ncaf\xe9,x\n"), Dialect{',', '.', EncodingLatin1}},
		{"empty", nil, Dialect{',', '.', EncodingUTF8}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sniff(tc.data); got != tc.want {
				t.Fatalf("Sniff = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func mustEncode(t *testing.T, s, enc string) []byte {
	t.Helper()
	b, err := encodeString(s, enc)
	if err != nil {
		t.Fatalf("encodeString(%q, %s): %v", s, enc, err)
	}
	return b
}

func TestOpenDetectsAndCoerces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fruits.csv")
	data := "name,qty,price,active,err\n" +
		"Apple,3,1.50,TRUE,#DIV/0!\n" +
		"\"Pear, green\",2,\"2.25\",false,#N/A\n" +
		"00123,x,1e3,yes,1,2\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	wb, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	sheets := wb.Sheets()
	if len(sheets) != 1 || sheets[0].Name != "fruits" {
		t.Fatalf("sheets = %+v, want one sheet named fruits", sheets)
	}
	wantString(t, wb, coord(0, 0, 0), "name")
	wantNumber(t, wb, coord(0, 1, 1), 3)
	wantNumber(t, wb, coord(0, 1, 2), 1.5)
	if v := wb.Get(coord(0, 1, 3)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("D2 = %+v, want TRUE", v)
	}
	if v := wb.Get(coord(0, 1, 4)); v.Type != cell.TypeError || v.Err != cell.ErrDiv0 {
		t.Fatalf("E2 = %+v, want #DIV/0!", v)
	}
	wantString(t, wb, coord(0, 2, 0), "Pear, green")
	wantNumber(t, wb, coord(0, 2, 2), 2.25)
	if v := wb.Get(coord(0, 2, 3)); v.Type != cell.TypeBool || v.Bool {
		t.Fatalf("D3 = %+v, want FALSE", v)
	}
	if v := wb.Get(coord(0, 2, 4)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("E3 = %+v, want #N/A", v)
	}
	wantNumber(t, wb, coord(0, 3, 0), 123)
	wantString(t, wb, coord(0, 3, 1), "x")
	wantNumber(t, wb, coord(0, 3, 2), 1000)
	wantString(t, wb, coord(0, 3, 3), "yes")
	wantNumber(t, wb, coord(0, 3, 4), 1)
	wantNumber(t, wb, coord(0, 3, 5), 2)
}

func TestOpenSemicolonDecimalComma(t *testing.T) {
	data := "item;qty;price\nApple;3;1,50\nPear;2;2,25\nBulk;1;1.234,56\n"
	wb, err := Read(strings.NewReader(data), Options{SheetName: "Prices"})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got := wb.Sheets()[0].Name; got != "Prices" {
		t.Fatalf("sheet name = %q, want Prices", got)
	}
	wantString(t, wb, coord(0, 0, 0), "item")
	wantNumber(t, wb, coord(0, 1, 2), 1.5)
	wantNumber(t, wb, coord(0, 2, 2), 2.25)
	wantNumber(t, wb, coord(0, 3, 2), 1234.56)
}

func TestOpenTabsPipesAndTSVExtension(t *testing.T) {
	wb, err := Read(strings.NewReader("a\tb\n1\t2\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, wb, coord(0, 0, 0), "a")
	wantNumber(t, wb, coord(0, 1, 1), 2)

	wb, err = Read(strings.NewReader("a|b\n1|2\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, coord(0, 1, 1), 2)

	// A .tsv path forces tab delimiting even when the data contains commas.
	path := filepath.Join(t.TempDir(), "notes.tsv")
	if err := os.WriteFile(path, []byte("hello, world\nsecond, line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wb, err = Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, wb, coord(0, 0, 0), "hello, world")
	wantString(t, wb, coord(0, 1, 0), "second, line")
}

func TestOpenQuotedFieldsAndEmbeddedNewline(t *testing.T) {
	data := "a,b\r\n\"line1\nline2\",\"say \"\"hi\"\"\"\r\n"
	wb, err := Read(strings.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, wb, coord(0, 0, 1), "b")
	wantString(t, wb, coord(0, 1, 0), "line1\nline2")
	wantString(t, wb, coord(0, 1, 1), `say "hi"`)
}

func TestOpenEncodings(t *testing.T) {
	const text = "name,amount\ncafé,1.5\n"
	cases := []struct {
		name   string
		enc    string
		data   []byte
		opts   Options
		expect string
	}{
		{"utf8-bom", EncodingUTF8BOM, mustEncode(t, text, EncodingUTF8BOM), Options{}, "café"},
		{"utf16le", EncodingUTF16LE, mustEncode(t, text, EncodingUTF16LE), Options{}, "café"},
		{"utf16be", EncodingUTF16BE, mustEncode(t, text, EncodingUTF16BE), Options{}, "café"},
		{"latin1", EncodingLatin1, mustEncode(t, text, EncodingLatin1), Options{}, "café"},
		{"explicit utf16le", EncodingUTF16LE, mustEncode(t, text, EncodingUTF16LE), Options{Encoding: EncodingUTF16LE}, "café"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wb, err := Read(bytes.NewReader(tc.data), tc.opts)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			wantString(t, wb, coord(0, 1, 0), tc.expect)
			wantNumber(t, wb, coord(0, 1, 1), 1.5)
		})
	}

	// Explicit encoding that contradicts the BOM is an error.
	if _, err := Read(bytes.NewReader(mustEncode(t, text, EncodingUTF16LE)), Options{Encoding: EncodingUTF16BE}); err == nil {
		t.Fatal("expected encoding mismatch error")
	}
	if _, err := Read(strings.NewReader("a,b\n"), Options{Encoding: "bogus"}); err == nil {
		t.Fatal("expected unknown encoding error")
	}
}

func TestOpenTextOnlyAndEmptyFields(t *testing.T) {
	data := "123,TRUE,\"\",\n"
	wb, err := Read(strings.NewReader(data), Options{TextOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, wb, coord(0, 0, 0), "123")
	wantString(t, wb, coord(0, 0, 1), "TRUE")
	wantString(t, wb, coord(0, 0, 2), "")
	wantEmpty(t, wb, coord(0, 0, 3))

	wb, err = Read(strings.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantNumber(t, wb, coord(0, 0, 0), 123)
	if v := wb.Get(coord(0, 0, 1)); v.Type != cell.TypeBool || !v.Bool {
		t.Fatalf("B1 = %+v, want TRUE", v)
	}
	wantString(t, wb, coord(0, 0, 2), "")
	wantEmpty(t, wb, coord(0, 0, 3))
}

func TestOpenBlankLinesAndRaggedRows(t *testing.T) {
	wb, err := Read(strings.NewReader("a,b\n\nc\n1,2,3\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, wb, coord(0, 0, 0), "a")
	wantString(t, wb, coord(0, 2, 0), "c")
	wantEmpty(t, wb, coord(0, 2, 1))
	wantNumber(t, wb, coord(0, 3, 2), 3)
}

func TestOpenExplicitDelimiterAndSheetName(t *testing.T) {
	wb, err := Read(strings.NewReader("a;b\n1;2\n"), Options{Delimiter: ';', SheetName: "Custom"})
	if err != nil {
		t.Fatal(err)
	}
	if got := wb.Sheets()[0].Name; got != "Custom" {
		t.Fatalf("sheet name = %q", got)
	}
	wantNumber(t, wb, coord(0, 1, 1), 2)
}

func TestOpenEmptyFile(t *testing.T) {
	wb, err := Read(strings.NewReader(""), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := wb.Sheets()[0].Name; got != "Sheet1" {
		t.Fatalf("sheet name = %q, want Sheet1", got)
	}
	data, err := Marshal(wb, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("Marshal(empty) = %q, want empty", data)
	}
}

func TestSaveBasicValues(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "x")
	setNumber(t, wb, coord(0, 0, 1), 1.5)
	if err := wb.SetValue(coord(0, 1, 0), cell.NewBool(true)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 1, 1), cell.NewError(cell.ErrDiv0)); err != nil {
		t.Fatal(err)
	}
	setString(t, wb, coord(0, 2, 0), "a,\"b\"\nc")
	if err := wb.SetFormula(coord(0, 3, 1), "=1+2"); err != nil {
		t.Fatal(err)
	}
	if _, err := wb.Calculate(); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb, Options{})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	want := "x,1.5\nTRUE,#DIV/0!\n\"a,\"\"b\"\"\nc\",\n,3\n"
	if string(data) != want {
		t.Fatalf("Marshal = %q, want %q", data, want)
	}
	if strings.Contains(string(data), "=1+2") {
		t.Fatal("Marshal leaked formula text")
	}
}

func TestSaveOptions(t *testing.T) {
	wb := engine.New()
	setNumber(t, wb, coord(0, 0, 0), 1.5)
	setString(t, wb, coord(0, 0, 1), "")
	setString(t, wb, coord(0, 0, 2), "a;b")
	setString(t, wb, coord(0, 0, 3), " lead")

	data, err := Marshal(wb, Options{Delimiter: ';', DecimalSeparator: ',', LineEnding: "crlf"})
	if err != nil {
		t.Fatal(err)
	}
	want := "1,5;\"\";\"a;b\";\" lead\"\r\n"
	if string(data) != want {
		t.Fatalf("Marshal = %q, want %q", data, want)
	}

	data, err = Marshal(wb, Options{QuoteAll: true})
	if err != nil {
		t.Fatal(err)
	}
	want = "\"1.5\",\"\",\"a;b\",\" lead\"\n"
	if string(data) != want {
		t.Fatalf("Marshal(QuoteAll) = %q, want %q", data, want)
	}
}

func TestSaveMultiSheetSelection(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "first")
	if _, err := wb.AddSheet("Second"); err != nil {
		t.Fatal(err)
	}
	setString(t, wb, coord(1, 0, 0), "second")

	data, err := Marshal(wb, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "first\n" {
		t.Fatalf("default sheet = %q, want first", data)
	}
	data, err = Marshal(wb, Options{Sheet: 1})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "second\n" {
		t.Fatalf("sheet 1 = %q, want second", data)
	}
	if _, err := Marshal(wb, Options{Sheet: 2}); err == nil {
		t.Fatal("expected out-of-range sheet error")
	}
}

func TestSaveEncodings(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "café")
	setNumber(t, wb, coord(0, 0, 1), 1.5)

	bom, err := Marshal(wb, Options{Encoding: EncodingUTF8BOM})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(bom, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("utf-8-bom output missing BOM: % x", bom[:3])
	}

	for _, enc := range []string{EncodingUTF16LE, EncodingUTF16BE} {
		data, err := Marshal(wb, Options{Encoding: enc})
		if err != nil {
			t.Fatal(err)
		}
		back, err := Read(bytes.NewReader(data), Options{})
		if err != nil {
			t.Fatalf("%s round trip: %v", enc, err)
		}
		wantString(t, back, coord(0, 0, 0), "café")
		wantNumber(t, back, coord(0, 0, 1), 1.5)
	}

	lat, err := Marshal(wb, Options{Encoding: EncodingLatin1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(lat, []byte{0xE9}) {
		t.Fatalf("latin-1 output = % x, want 0xE9 for é", lat)
	}
	back, err := Read(bytes.NewReader(lat), Options{Encoding: EncodingLatin1})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, back, coord(0, 0, 0), "café")

	setString(t, wb, coord(0, 1, 0), "→")
	if _, err := Marshal(wb, Options{Encoding: EncodingLatin1}); err == nil {
		t.Fatal("expected latin-1 encoding error for non-Latin rune")
	}
}

func TestRoundTrip(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "plain")
	setNumber(t, wb, coord(0, 0, 1), 1.5)
	setNumber(t, wb, coord(0, 0, 2), -3)
	setString(t, wb, coord(0, 1, 0), "a,\"b\"\nc")
	setString(t, wb, coord(0, 1, 1), " padded ")
	setString(t, wb, coord(0, 1, 2), "")
	if err := wb.SetValue(coord(0, 2, 0), cell.NewBool(false)); err != nil {
		t.Fatal(err)
	}
	if err := wb.SetValue(coord(0, 2, 1), cell.NewError(cell.ErrNA)); err != nil {
		t.Fatal(err)
	}

	data, err := Marshal(wb, Options{LineEnding: "crlf"})
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(bytes.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, back, coord(0, 0, 0), "plain")
	wantNumber(t, back, coord(0, 0, 1), 1.5)
	wantNumber(t, back, coord(0, 0, 2), -3)
	wantString(t, back, coord(0, 1, 0), "a,\"b\"\nc")
	wantString(t, back, coord(0, 1, 1), " padded ")
	wantString(t, back, coord(0, 1, 2), "")
	if v := back.Get(coord(0, 2, 0)); v.Type != cell.TypeBool || v.Bool {
		t.Fatalf("A3 = %+v, want FALSE", v)
	}
	if v := back.Get(coord(0, 2, 1)); v.Type != cell.TypeError || v.Err != cell.ErrNA {
		t.Fatalf("B3 = %+v, want #N/A", v)
	}

	// Semicolon + comma decimal round trip keeps numbers numeric.
	numWB := engine.New()
	setNumber(t, numWB, coord(0, 0, 0), 1.5)
	setNumber(t, numWB, coord(0, 0, 1), 1234.56)
	data, err = Marshal(numWB, Options{Delimiter: ';', DecimalSeparator: ','})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "1,5;1234,56\n" {
		t.Fatalf("Marshal = %q", data)
	}
	back, err = Read(bytes.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantNumber(t, back, coord(0, 0, 0), 1.5)
	wantNumber(t, back, coord(0, 0, 1), 1234.56)
}

func TestSaveTSVExtension(t *testing.T) {
	wb := engine.New()
	setString(t, wb, coord(0, 0, 0), "a,b")
	setNumber(t, wb, coord(0, 0, 1), 2)
	path := filepath.Join(t.TempDir(), "out.tsv")
	if err := Save(wb, path, Options{}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "a,b\t2\n" {
		t.Fatalf("tsv = %q", raw)
	}
	back, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantString(t, back, coord(0, 0, 0), "a,b")
	wantNumber(t, back, coord(0, 0, 1), 2)
}

func TestSheetNameSanitize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "my:report[1].csv")
	if err := os.WriteFile(path, []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wb, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := wb.Sheets()[0].Name; got != "myreport1" {
		t.Fatalf("sheet name = %q, want myreport1", got)
	}
	long := strings.Repeat("x", 40)
	if got := sanitizeSheetName(long); len([]rune(got)) != 31 {
		t.Fatalf("sanitizeSheetName(long) len = %d, want 31", len([]rune(got)))
	}
}

func TestParseNumberLocale(t *testing.T) {
	cases := []struct {
		in      string
		decimal rune
		want    float64
		ok      bool
	}{
		{"1.5", '.', 1.5, true},
		{"1,234.56", '.', 1234.56, true},
		{"1,23", '.', 0, false},
		{"1_000", '.', 0, false},
		{"1e3", '.', 1000, true},
		{"+.5", '.', 0.5, true},
		{"12.5", ',', 12.5, true},
		{"1.234", ',', 1234, true},
		{"1,5", ',', 1.5, true},
		{"1.234,56", ',', 1234.56, true},
		{"1.234.567", ',', 1234567, true},
		{"1,2,3", ',', 0, false},
		{"abc", '.', 0, false},
		{"", '.', 0, false},
	}
	for _, tc := range cases {
		got, ok := parseNumber(tc.in, tc.decimal)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("parseNumber(%q, %q) = %v, %v; want %v, %v", tc.in, tc.decimal, got, ok, tc.want, tc.ok)
		}
	}
}

func TestOptionsAndLimitErrors(t *testing.T) {
	wb := engine.New()
	if _, err := Marshal(wb, Options{Delimiter: '"'}); err == nil {
		t.Fatal("expected invalid delimiter error")
	}
	if _, err := Marshal(wb, Options{Delimiter: ',', DecimalSeparator: ','}); err == nil {
		t.Fatal("expected decimal/delimiter conflict")
	}
	if _, err := Marshal(wb, Options{LineEnding: "weird"}); err == nil {
		t.Fatal("expected invalid line ending error")
	}
	if _, err := Marshal(wb, Options{Encoding: "bogus"}); err == nil {
		t.Fatal("expected unknown encoding error")
	}
	if _, err := Marshal(nil, Options{}); err == nil {
		t.Fatal("expected nil workbook error")
	}
	if _, err := Marshal(engine.NewBlank(), Options{}); err == nil {
		t.Fatal("expected no-sheets error")
	}
	if _, err := Read(strings.NewReader("a,b\n"), Options{Delimiter: ',', DecimalSeparator: ','}); err == nil {
		t.Fatal("expected decimal/delimiter conflict on read")
	}
	many := strings.Repeat("1,", cell.MaxCols) + "1"
	if _, err := Read(strings.NewReader(many), Options{}); err == nil {
		t.Fatal("expected too-many-fields error")
	}
}
