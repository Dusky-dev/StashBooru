package booru

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// X's web app signs each API request with an x-client-transaction-id
// header. Its ingredients come from the signed-in x.com/home page (a
// verification key and loading-animation SVG frames) and from its
// ondemand.s script (which key bytes to use). The algorithm follows
// XClientTransaction (MIT, github.com/iSarabjitDhiman/XClientTransaction)
// and antibot.blog's write-up of it.

type xTransaction struct {
	keyBytes     []byte
	animationKey string
}

var (
	xOndemandIndex = regexp.MustCompile(`\(\w\[(\d\d?)\],\s*16\)`)
	xNonDigits     = regexp.MustCompile(`[^\d]+`)
)

// xVerificationKey reads the twitter-site-verification meta tag.
func xVerificationKey(page string) string {
	pos := strings.Index(page, `name="twitter-site-verification"`)
	if pos < 0 {
		return ""
	}
	begin := strings.LastIndex(page[:pos], "<")
	end := strings.Index(page[pos:], ">")
	if begin < 0 || end < 0 {
		return ""
	}
	tag := page[begin : pos+end]
	_, after, ok := strings.Cut(tag, `content="`)
	if !ok {
		return ""
	}
	value, _, _ := strings.Cut(after, `"`)
	return value
}

// xOndemandHash finds the ondemand.s chunk's file hash: the page maps the
// chunk name to a number (12345:"ondemand.s") and that number to a hash
// (12345:"abcdef"). The older name-to-hash form ("ondemand.s":"abcdef") is
// read too.
func xOndemandHash(page string) string {
	pos := strings.Index(page, `"ondemand.s"`)
	if pos < 0 {
		return ""
	}
	if rest := page[pos+len(`"ondemand.s"`):]; strings.HasPrefix(rest, `:"`) {
		hash, _, _ := strings.Cut(rest[2:], `"`)
		return hash
	}
	colon := strings.LastIndex(page[:pos], ":")
	start := strings.LastIndexAny(page[:max(colon, 0)], ",{")
	if colon < 0 || start < 0 || colon-start > 12 {
		return ""
	}
	key := strings.TrimSpace(page[start+1 : colon])
	if key == "" {
		return ""
	}
	marker := key + `:"`
	at := strings.Index(page[pos:], marker)
	if at < 0 {
		return ""
	}
	hash, _, _ := strings.Cut(page[pos+at+len(marker):], `"`)
	if len(hash) > 64 || strings.ContainsAny(hash, "/<> ") {
		return ""
	}
	return hash
}

func xOndemandIndices(script string) []int {
	var out []int
	for _, match := range xOndemandIndex.FindAllStringSubmatch(script, -1) {
		n, _ := strconv.Atoi(match[1])
		out = append(out, n)
	}
	return out
}

func xAnimationFrames(page string) []string {
	var frames []string
	rest := page
	for {
		_, after, ok := strings.Cut(rest, `id="loading-x-anim-`)
		if !ok {
			return frames
		}
		frame, tail, ok := strings.Cut(after, "</svg>")
		if !ok {
			return frames
		}
		frames = append(frames, frame)
		rest = tail
	}
}

func newXTransaction(page, script string) (*xTransaction, error) {
	key, err := base64.StdEncoding.DecodeString(xVerificationKey(page))
	if err != nil || len(key) < 6 {
		return nil, fmt.Errorf("x.com/home has no site verification key")
	}
	indices := xOndemandIndices(script)
	if len(indices) < 2 {
		return nil, fmt.Errorf("ondemand.s has no key byte indices")
	}
	frames := xAnimationFrames(page)
	if len(frames) < 4 {
		return nil, fmt.Errorf("x.com/home has no animation frames")
	}
	animation, err := xAnimationKey(frames, indices[0], key, indices[1:])
	if err != nil {
		return nil, err
	}
	return &xTransaction{keyBytes: key, animationKey: animation}, nil
}

func xAnimationKey(frames []string, rowIndex int, key []byte, keyIndices []int) (string, error) {
	if rowIndex >= len(key) {
		return "", fmt.Errorf("key byte index out of range")
	}
	frame := frames[int(key[5])%4]
	_, after, ok := strings.Cut(frame, `</path><path d="`)
	if !ok {
		return "", fmt.Errorf("animation frame has no path")
	}
	pathData, _, _ := strings.Cut(after, `"`)
	if len(pathData) < 9 {
		return "", fmt.Errorf("animation path is too short")
	}
	var rows [][]int
	for _, segment := range strings.Split(pathData[9:], "C") {
		var row []int
		for _, field := range xNonDigits.Split(segment, -1) {
			if field == "" {
				continue
			}
			n, _ := strconv.Atoi(field)
			row = append(row, n)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return "", fmt.Errorf("animation path has no rows")
	}
	row := rows[int(key[rowIndex])%16%len(rows)]
	if len(row) < 11 {
		return "", fmt.Errorf("animation row is too short")
	}
	frameTime := 1.0
	for _, index := range keyIndices {
		if index >= len(key) {
			return "", fmt.Errorf("key byte index out of range")
		}
		frameTime *= float64(int(key[index]) % 16)
	}
	frameTime = roundJS(frameTime/10) * 10
	return xAnimate(row, frameTime/4096), nil
}

func xAnimate(frames []int, target float64) string {
	curve := make([]float64, 0, len(frames)-7)
	for i, frame := range frames[7:] {
		odd := 0.0
		if i%2 == 1 {
			odd = -1.0
		}
		curve = append(curve, xScale(float64(frame), odd, 1.0, false))
	}
	for len(curve) < 4 {
		curve = append(curve, 0)
	}
	cubic := cubicValue(curve, target)
	var color [3]float64
	for i := range color {
		a, b := float64(frames[i]), float64(frames[i+3])
		c := a*(1-cubic) + b*cubic
		color[i] = math.Min(255, math.Max(0, c))
	}
	rotation := 0*(1-cubic) + xScale(float64(frames[6]), 60, 360, true)*cubic
	rad := rotation * math.Pi / 180
	matrix := []float64{math.Cos(rad), -math.Sin(rad), math.Sin(rad), math.Cos(rad)}
	var out strings.Builder
	for _, c := range color {
		out.WriteString(strconv.FormatInt(int64(math.RoundToEven(c)), 16))
	}
	for _, m := range matrix {
		out.WriteString(floatToHex(math.Abs(round2(m))))
	}
	out.WriteString("00")
	return strings.NewReplacer(".", "", "-", "").Replace(out.String())
}

// generate is the header value for one request (method and path without
// query) at a time.
func (t *xTransaction) generate(method, path string, now time.Time, random int) string {
	nowi := now.Unix()
	elapsed := nowi - 1682924400
	timeBytes := []byte{byte(elapsed), byte(elapsed >> 8), byte(elapsed >> 16), byte(elapsed >> 24)}
	payload := method + "!" + path + "!" + strconv.FormatInt(elapsed, 10) + "obfiowerehiring" + t.animationKey
	sum := sha256.Sum256([]byte(payload))
	num := byte((random&15)<<4) + byte(now.Nanosecond() * 16 / 1e9)
	raw := append([]byte{0}, t.keyBytes...)
	raw = append(raw, timeBytes...)
	raw = append(raw, sum[:16]...)
	raw = append(raw, 3)
	for i := range raw {
		raw[i] ^= num
	}
	return base64.RawStdEncoding.EncodeToString(raw)
}

func cubicValue(curve []float64, t float64) float64 {
	if t <= 0 {
		value := 0.0
		if curve[0] > 0 {
			value = curve[1] / curve[0]
		} else if curve[1] == 0 && curve[2] > 0 {
			value = curve[3] / curve[2]
		}
		return value * t
	}
	if t >= 1 {
		value := 0.0
		if curve[2] < 1 {
			value = (curve[3] - 1) / (curve[2] - 1)
		} else if curve[2] == 1 && curve[0] < 1 {
			value = (curve[1] - 1) / (curve[0] - 1)
		}
		return 1 + value*(t-1)
	}
	start, end, mid := 0.0, 1.0, 0.0
	for start < end {
		mid = (start + end) / 2
		estimate := cubicCalculate(curve[0], curve[2], mid)
		if math.Abs(t-estimate) < 0.00001 {
			return cubicCalculate(curve[1], curve[3], mid)
		}
		if estimate < t {
			start = mid
		} else {
			end = mid
		}
	}
	return cubicCalculate(curve[1], curve[3], mid)
}

func cubicCalculate(a, b, m float64) float64 {
	m1 := 1 - m
	return 3*a*m1*m1*m + 3*b*m1*m*m + m*m*m
}

// round2 rounds to two decimals the way Python's round(x, 2) does.
func round2(x float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(x, 'f', 2, 64), 64)
	return v
}

func roundJS(x float64) float64 {
	floor := math.Floor(x)
	if x-floor < 0.5 {
		return floor
	}
	return math.Ceil(x)
}

func xScale(value, low, high float64, rounding bool) float64 {
	result := value*(high-low)/255 + low
	if rounding {
		return math.Floor(result)
	}
	return round2(result)
}

func floatToHex(x float64) string {
	whole := int64(x)
	fraction := x - float64(whole)
	out := strconv.FormatInt(whole, 16)
	if fraction == 0 {
		return out
	}
	var b strings.Builder
	b.WriteString(out)
	b.WriteByte('.')
	for fraction > 0 {
		fraction *= 16
		digit := int(fraction)
		fraction -= float64(digit)
		if digit > 9 {
			b.WriteByte(byte(digit + 87))
		} else {
			b.WriteByte(byte('0' + digit))
		}
	}
	return b.String()
}
