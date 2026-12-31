package clockwork

import (
	"bytes"
	"errors"
	"io"
	"math"
	"strings"
	"testing"
	"testing/iotest"
)

type testCase struct {
	plain   string
	encoded string
}

var testCasesEncode = []testCase{
	// from https://github.com/szktty/go-clockwork-base32/blob/c2cac4daa7ad2045089b943b377b12ac57e3254e/base32_test.go#L36-L44
	{"foobar", "CSQPYRK1E8"},
	{"Hello, world!", "91JPRV3F5GG7EVVJDHJ22"},
	{
		"The quick brown fox jumps over the lazy dog.",
		"AHM6A83HENMP6TS0C9S6YXVE41K6YY10D9TPTW3K41QQCSBJ41T6GS90DHGQMY90CHQPEBG",
	},
	{
		"Wow, it really works!",
		"AXQQEB10D5T20WK5C5P6RY90EXQQ4TVK44",
	},

	// from https://github.com/shiguredo/erlang-base32/blob/0cc88a702ce1d8ca345e516a05a9a85f7f23a718/test/base32_clockwork_test.erl#L7-L18
	{"", ""},
	{"f", "CR"},
	{"fo", "CSQG"},
	{"foo", "CSQPY"},
	{"foob", "CSQPYRG"},
	{"fooba", "CSQPYRK1"},
	{"foobar", "CSQPYRK1E8"},
	{
		"\x01\xdd\x3e\x62\xfe\x15\x4e\xd7\x2b\x6d\x2d\x24\x39\x74\x66\x9d",
		"07EKWRQY2N7DEAVD5MJ3JX36KM",
	},
	{
		"Wow, it really works!",
		"AXQQEB10D5T20WK5C5P6RY90EXQQ4TVK44",
	},
}

var bigtest = testCase{
	"The quick brown fox jumps over the lazy dog.",
	"AHM6A83HENMP6TS0C9S6YXVE41K6YY10D9TPTW3K41QQCSBJ41T6GS90DHGQMY90CHQPEBG",
}

func TestEncode(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesEncode {
		plain := []byte(testCase.plain)
		encoded := make([]byte, enc.EncodedLen(len(plain)))
		enc.Encode(encoded, plain)
		if !bytes.Equal(encoded, []byte(testCase.encoded)) {
			t.Errorf("encoded %q, expected %q, actual %q\n",
				testCase.plain, testCase.encoded, encoded)
		}
	}
}

// Encode must not write past EncodedLen(len(src)) bytes.
func TestEncode_LargeBuffer(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesEncode {
		dst := bytes.Repeat([]byte{'_'}, len(testCase.encoded)+16)
		want := testCase.encoded + strings.Repeat("_", 16)
		enc.Encode(dst, []byte(testCase.plain))
		if string(dst) != want {
			t.Errorf("encoded %q, expected %q, actual %q\n",
				testCase.plain, want, dst)
		}
	}
}

func TestEncodedLen(t *testing.T) {
	enc := NewEncoding()
	for _, tt := range []struct {
		n    int
		want int
	}{
		{0, 0},
		{1, 2},
		{2, 4},
		{3, 5},
		{4, 7},
		{5, 8},
		{6, 10},
		{10, 16},
		// n*8 overflows int, but the encoded length does not.
		{math.MaxInt/8 + 1, math.MaxInt/8/5*8 + ((math.MaxInt/8%5+1)*8+4)/5},
		{math.MaxInt / 8 * 5, math.MaxInt - 7},
		{math.MaxInt/8*5 + 1, math.MaxInt - 5},
		{math.MaxInt/8*5 + 4, math.MaxInt},
	} {
		if got := enc.EncodedLen(tt.n); got != tt.want {
			t.Errorf("EncodedLen(%d): got %d, want %d", tt.n, got, tt.want)
		}
	}
}

func TestEncodedLen_Overflow(t *testing.T) {
	enc := NewEncoding()
	for _, n := range []int{math.MaxInt/8*5 + 5, math.MaxInt} {
		func() {
			defer func() {
				const want = "encoded length overflows int"
				if got := recover(); got != want {
					t.Errorf("EncodedLen(%d): got panic %v, want %q", n, got, want)
				}
			}()
			enc.EncodedLen(n)
		}()
	}
}

func TestAppendEncode(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesEncode {
		want := []byte("lead" + testCase.encoded)
		got := enc.AppendEncode([]byte("lead"), []byte(testCase.plain))
		if !bytes.Equal(got, want) {
			t.Errorf("encoded %q, expected %q, actual %q\n",
				testCase.plain, want, got)
		}
	}
}

func TestEncoder(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesEncode {
		var buf bytes.Buffer
		w := NewEncoder(enc, &buf)
		if _, err := w.Write([]byte(testCase.plain)); err != nil {
			t.Errorf("error while encoding %q: %v", testCase.plain, err)
			continue
		}
		if err := w.Close(); err != nil {
			t.Errorf("error while encoding %q: %v", testCase.plain, err)
			continue
		}
		if !bytes.Equal(buf.Bytes(), []byte(testCase.encoded)) {
			t.Errorf("encoded %q, expected %q, actual %q\n",
				testCase.plain, testCase.encoded, buf.Bytes())
		}
	}
}

func TestEncoder_Buffering(t *testing.T) {
	input := []byte(bigtest.plain)
	for bs := 1; bs <= 24; bs++ {
		bb := &strings.Builder{}
		encoder := NewEncoder(NewEncoding(), bb)
		for pos := 0; pos < len(input); pos += bs {
			end := pos + bs
			if end > len(input) {
				end = len(input)
			}
			n, err := encoder.Write(input[pos:end])
			if err != nil {
				t.Errorf("error while encoding %q: %v", bigtest.plain, err)
			}
			if n != end-pos {
				t.Errorf("unexpected wrote length: got %d, want %d", n, end-pos)
			}
		}
		if err := encoder.Close(); err != nil {
			t.Errorf("error while encoding %q: %v", bigtest.plain, err)
		}
	}
}

var testCasesDecode = []testCase{
	// from https://github.com/szktty/go-clockwork-base32/blob/c2cac4daa7ad2045089b943b377b12ac57e3254e/base32_test.go#L36-L44
	{"foobar", "CSQPYRK1E8"},
	{"Hello, world!", "91JPRV3F5GG7EVVJDHJ22"},
	{
		"The quick brown fox jumps over the lazy dog.",
		"AHM6A83HENMP6TS0C9S6YXVE41K6YY10D9TPTW3K41QQCSBJ41T6GS90DHGQMY90CHQPEBG",
	},
	{
		"Wow, it really works!",
		"AXQQEB10D5T20WK5C5P6RY90EXQQ4TVK44",
	},

	// from https://github.com/shiguredo/erlang-base32/blob/0cc88a702ce1d8ca345e516a05a9a85f7f23a718/test/base32_clockwork_test.erl#L20-L31
	{"", ""},
	{"f", "CR"},
	{"fo", "CSQG"},
	{"foo", "CSQPY"},
	{"foob", "CSQPYRG"},
	{"fooba", "CSQPYRK1"},
	{"foobar", "CSQPYRK1E8"},
	{
		"\x01\xdd\x3e\x62\xfe\x15\x4e\xd7\x2b\x6d\x2d\x24\x39\x74\x66\x9d",
		"07EKWRQY2N7DEAVD5MJ3JX36KM",
	},
	{
		"Wow, it really works!",
		"AXQQEB10D5T20WK5C5P6RY90EXQQ4TVK44",
	},

	// from https://gist.github.com/szktty/228f85794e4187882a77734c89c384a8#gistcomment-3392026
	// > For example, both of `CR` and `CR0` can be decoded to `f`.
	{"f", "CR0"},

	// Clockwork-Base32 accepts both upper and lower case letters.
	{"foobar", "csqpyrk1e8"},
	{"Hello, world!", "91jprv3f5gg7evvjdhj22"},
	{
		"The quick brown fox jumps over the lazy dog.",
		"ahm6a83henmp6ts0c9s6yxve41k6yy10d9tptw3k41qqcsbj41t6gs90dhgqmy90chqpebg",
	},
	{
		"Wow, it really works!",
		"axqqeb10d5t20wk5c5p6ry90exqq4tvk44",
	},
	{"f", "cr"},
	{"f", "cr0"},
	{"fo", "csqg"},
	{"foo", "csqpy"},
	{"foob", "csqpyrg"},
	{"fooba", "csqpyrk1"},
	{"foobar", "csqpyrk1e8"},
	{
		"\x01\xdd\x3e\x62\xfe\x15\x4e\xd7\x2b\x6d\x2d\x24\x39\x74\x66\x9d",
		"07ekwrqy2n7deavd5mj3jx36km",
	},
	{
		"Wow, it really works!",
		"axqqeb10d5t20wk5c5p6ry90exqq4tvk44",
	},

	// "O" and "0" are treated as the same character.
	{
		"Wow, it really works!",
		"AXQQEB1OD5T2OWK5C5P6RY9OEXQQ4TVK44",
	},
	{
		"Wow, it really works!",
		"axqqeb1od5t2owk5c5p6ry9oexqq4tvk44",
	},

	// "I", "L" and "1" are treated as the same character.
	{"foobar", "CSQPYRKIE8"},
	{"foobar", "CSQPYRKLE8"},
	{"foobar", "csqpyrkie8"},
	{"foobar", "csqpyrkle8"},
}

func TestDecode(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesDecode {
		plain := make([]byte, enc.DecodedLen(len(testCase.encoded)))
		encoded := []byte(testCase.encoded)
		n, err := enc.Decode(plain, encoded)
		if err != nil {
			t.Errorf("error while decoding %q: %v", testCase.encoded, err)
		}
		if n != len(plain) {
			t.Errorf("unexpected length: want %d, got %d", len(plain), n)
		}
		if !bytes.Equal(plain, []byte(testCase.plain)) {
			t.Errorf("decoded %q, expected %q, actual %q\n",
				testCase.encoded, testCase.plain, plain)
		}
	}
}

func TestDecodedLen(t *testing.T) {
	enc := NewEncoding()
	for _, tt := range []struct {
		n    int
		want int
	}{
		{0, 0},
		{1, 0},
		{2, 1},
		{3, 1},
		{4, 2},
		{5, 3},
		{6, 3},
		{7, 4},
		{8, 5},
		{10, 6},
		{16, 10},
		// n*5 overflows int, but the decoded length does not.
		{math.MaxInt/5 + 1, (math.MaxInt/5+1)/8*5 + (math.MaxInt/5+1)%8*5/8},
		{math.MaxInt - 7, math.MaxInt / 8 * 5},
		{math.MaxInt, math.MaxInt/8*5 + 4},
	} {
		if got := enc.DecodedLen(tt.n); got != tt.want {
			t.Errorf("DecodedLen(%d): got %d, want %d", tt.n, got, tt.want)
		}
	}
}

func TestAppendDecode(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesDecode {
		want := []byte("lead" + testCase.plain)
		got, err := enc.AppendDecode([]byte("lead"), []byte(testCase.encoded))
		if err != nil {
			t.Errorf("error while decoding %q: %v", testCase.encoded, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("decoded %q, expected %q, actual %q\n",
				testCase.encoded, want, got)
		}
	}
}

var testCasesDecodeError = []struct {
	input string
	pos   int64
}{
	{"U", 0},
	{"u", 0},
	{"CSQG*", 4},
	{"CSQPYRK*", 7},

	// ':' and '/' are adjacent to the digits in ASCII, but not in the alphabet.
	{"::", 0},
	{"CSQG:", 4},
	{"CSQPYRK:", 7},
	{"//", 0},
}

func TestDecode_Error(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesDecodeError {
		_, err := enc.DecodeString(testCase.input)
		switch err := err.(type) {
		case CorruptInputError:
			if int64(err) != testCase.pos {
				t.Errorf("unexpected error position: want %d, got %d", testCase.pos, int64(err))
			}
		default:
			t.Errorf("unexpected error type: want CorruptInputError, got %T", err)
		}
	}
}

func TestDecoder(t *testing.T) {
	enc := NewEncoding()
	for _, testCase := range testCasesDecode {
		r := strings.NewReader(testCase.encoded)
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(NewDecoder(enc, r)); err != nil {
			t.Errorf("error while decoding %q: %v", testCase.encoded, err)
		}
		plain := buf.Bytes()
		if !bytes.Equal(plain, []byte(testCase.plain)) {
			t.Errorf("decoded %q, expected %q, actual %q\n",
				testCase.encoded, testCase.plain, plain)
		}
	}
}

func TestDecoder_Buffering(t *testing.T) {
	for bs := 1; bs <= 24; bs++ {
		decoder := NewDecoder(Base32, strings.NewReader(bigtest.encoded))
		buf := make([]byte, len(bigtest.plain)+24)
		var total int
		var n int
		var err error
		for total = 0; total < len(bigtest.plain) && err == nil; {
			n, err = decoder.Read(buf[total : total+bs])
			total += n
		}
		if err != nil && err != io.EOF {
			t.Errorf("error while decoding %q: %v", bigtest.encoded, err)
		}
		if string(buf[0:total]) != bigtest.plain {
			t.Errorf("decoded %q, expected %q, actual %q\n",
				bigtest.encoded, bigtest.plain, buf[0:total])
		}
	}
}

// readerWrappers simulate underlying readers that split the input in various ways.
var readerWrappers = []struct {
	name string
	wrap func(io.Reader) io.Reader
}{
	{"Plain", func(r io.Reader) io.Reader { return r }},
	{"OneByteReader", iotest.OneByteReader},
	{"HalfReader", iotest.HalfReader},
	{"DataErrReader", iotest.DataErrReader},
	{"DataErrReader+OneByteReader", func(r io.Reader) io.Reader {
		return iotest.DataErrReader(iotest.OneByteReader(r))
	}},
	{"DataErrReader+HalfReader", func(r io.Reader) io.Reader {
		return iotest.DataErrReader(iotest.HalfReader(r))
	}},
}

// readAllSize reads r until an error occurs, using a buffer of the given size.
func readAllSize(r io.Reader, size int) ([]byte, error) {
	var out []byte
	buf := make([]byte, size)
	for {
		n, err := r.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			return out, err
		}
	}
}

func TestDecoder_ShortReads(t *testing.T) {
	large := strings.Repeat(bigtest.plain, 100) + "x"
	testCases := append([]testCase{
		{large, Base32.EncodeToString([]byte(large))},
	}, testCasesDecode...)

	for _, w := range readerWrappers {
		t.Run(w.name, func(t *testing.T) {
			for _, testCase := range testCases {
				for _, size := range []int{1, 2, 4, 5, 6, 7, 11, 15, 512, 4096} {
					r := NewDecoder(Base32, w.wrap(strings.NewReader(testCase.encoded)))
					got, err := readAllSize(r, size)
					if err != io.EOF {
						t.Errorf("size %d: error while decoding %q: %v", size, testCase.encoded, err)
					}
					if string(got) != testCase.plain {
						t.Errorf("size %d: decoded %q, expected %q, actual %q",
							size, testCase.encoded, testCase.plain, got)
					}
				}

				r := NewDecoder(Base32, w.wrap(strings.NewReader(testCase.encoded)))
				if err := iotest.TestReader(r, []byte(testCase.plain)); err != nil {
					t.Errorf("decoding %q: %v", testCase.encoded, err)
				}
			}
		})
	}
}

// Errors other than io.EOF must be reported after the complete blocks
// preceding them, and the incomplete block must not be decoded.
func TestDecoder_ReadError(t *testing.T) {
	errRead := errors.New("read error")
	testCases := []struct {
		encoded string
		plain   string
	}{
		{"", ""},
		{"CSQPY", ""},
		{"CSQPYRK1", "fooba"},
		{"CSQPYRK1E8", "fooba"},
	}
	for _, w := range readerWrappers {
		t.Run(w.name, func(t *testing.T) {
			for _, testCase := range testCases {
				for _, size := range []int{1, 5, 7, 512} {
					r := NewDecoder(Base32, w.wrap(io.MultiReader(
						strings.NewReader(testCase.encoded),
						iotest.ErrReader(errRead),
					)))
					got, err := readAllSize(r, size)
					if err != errRead {
						t.Errorf("size %d: decoding %q: want error %v, got %v", size, testCase.encoded, errRead, err)
					}
					if string(got) != testCase.plain {
						t.Errorf("size %d: decoded %q, expected %q, actual %q",
							size, testCase.encoded, testCase.plain, got)
					}
					// The error is sticky.
					if n, err := r.Read(make([]byte, size)); n != 0 || err != errRead {
						t.Errorf("size %d: Read after error = %d, %v, want 0, %v", size, n, err, errRead)
					}
				}
			}
		})
	}
}

// The error position is relative to the beginning of the stream,
// no matter how the input is split.
func TestDecoder_CorruptInput(t *testing.T) {
	testCases := []struct {
		encoded string
		plain   string
		pos     int64
	}{
		{"*", "", 0},
		{"CSQG*", "", 4},
		{"CSQPYRK*", "", 7},
		{"CSQPYRK1*", "fooba", 8},
		{"CSQPYRK1E*", "fooba", 9},
		{"CSQPYRK1E*QPYRK1", "fooba", 9},
		{strings.Repeat("CSQPYRK1", 300) + "CS*", strings.Repeat("fooba", 300), 2402},
	}
	for _, w := range readerWrappers {
		t.Run(w.name, func(t *testing.T) {
			for _, testCase := range testCases {
				for _, size := range []int{1, 5, 7, 512, 4096} {
					r := NewDecoder(Base32, w.wrap(strings.NewReader(testCase.encoded)))
					got, err := readAllSize(r, size)
					if err != CorruptInputError(testCase.pos) {
						t.Errorf("size %d: decoding %q: want error %v, got %v",
							size, testCase.encoded, CorruptInputError(testCase.pos), err)
					}
					if string(got) != testCase.plain {
						t.Errorf("size %d: decoded %q, expected %q, actual %q",
							size, testCase.encoded, testCase.plain, got)
					}
				}
			}
		})
	}
}

func TestBig(t *testing.T) {
	n := 3*1000 + 1
	raw := make([]byte, n)
	const alpha = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for i := 0; i < n; i++ {
		raw[i] = alpha[i%len(alpha)]
	}
	encoded := new(bytes.Buffer)
	w := NewEncoder(Base32, encoded)
	nn, err := w.Write(raw)
	if nn != n || err != nil {
		t.Fatalf("Encoder.Write(raw) = %d, %v want %d, nil", nn, err, n)
	}
	err = w.Close()
	if err != nil {
		t.Fatalf("Encoder.Close() = %v want nil", err)
	}
	decoded, err := io.ReadAll(NewDecoder(Base32, encoded))
	if err != nil {
		t.Fatalf("io.ReadAll(NewDecoder(...)): %v", err)
	}

	if !bytes.Equal(raw, decoded) {
		var i int
		for i = 0; i < len(decoded) && i < len(raw); i++ {
			if decoded[i] != raw[i] {
				break
			}
		}
		t.Errorf("Decode(Encode(%d-byte string)) failed at offset %d", n, i)
	}
}

func BenchmarkEncode(b *testing.B) {
	data := make([]byte, 8192)
	buf := make([]byte, Base32.EncodedLen(len(data)))
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		Base32.Encode(buf, data)
	}
}

func BenchmarkEncodeToString(b *testing.B) {
	data := make([]byte, 8192)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		Base32.EncodeToString(data)
	}
}

func BenchmarkDecode(b *testing.B) {
	data := make([]byte, Base32.EncodedLen(8192))
	Base32.Encode(data, make([]byte, 8192))
	buf := make([]byte, 8192)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		Base32.Decode(buf, data)
	}
}
func BenchmarkDecodeString(b *testing.B) {
	data := Base32.EncodeToString(make([]byte, 8192))
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		Base32.DecodeString(data)
	}
}
