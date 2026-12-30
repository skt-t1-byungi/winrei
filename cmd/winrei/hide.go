package main

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/korean"
)

const hidden = "[hidden]"

// A program's output is untrusted. Escape sequences and other invisible
// characters could disguise it, or split a secret so that no rule matches.
var (
	escapes  = regexp.MustCompile(`\x1b\][^\x07\x1b\n]*(?:\x07|\x1b\\)|(?:\x1b\[|\x{9b})[0-?]*[ -/]*[@-~]|\x1b(?:[()*+][0-9A-Z]|[78=>])`)
	newlines = strings.NewReplacer("\r\r\n", "\n", "\r\n", "\n", "\r", "\n")

	line        = regexp.MustCompile(`[^\r\n]+`)
	beyondASCII = regexp.MustCompile(`[^\x00-\x7f]+`) // also bytes that are not UTF-8
)

// readable converts what built-in Windows commands wrote in the code page of
// the console. Other programs write UTF-8 to the same stream and even the same
// line, so judge each run of characters beyond ASCII alone. ASCII never changes,
// or a stray byte could swallow the first letter of a name such as password.
// Rare syllables whose second byte is a letter stay unreadable.
func readable(b []byte, page func() uint32) []byte {
	if utf8.Valid(b) || page() != 949 { // Korean
		return b
	}
	return line.ReplaceAllFunc(b, func(line []byte) []byte {
		if utf8.Valid(line) {
			return line
		}
		return beyondASCII.ReplaceAllFunc(line, func(run []byte) []byte {
			// Korean takes three bytes in UTF-8. Two are also a syllable of the
			// code page, which is more likely in such a line.
			if utf8.Valid(run) && len(run) > 2*utf8.RuneCount(run) {
				return run
			}
			n := 0 // Korean in UTF-8 directly before other bytes
			for _, size := utf8.DecodeRune(run); size > 2; _, size = utf8.DecodeRune(run[n:]) {
				n += size
			}
			end := n + (len(run)-n)&^1 // a last single byte starts such a rare syllable
			text, err := korean.EUCKR.NewDecoder().Bytes(run[n:end])
			if err != nil || bytes.ContainsRune(text, utf8.RuneError) {
				return run
			}
			return slices.Concat(run[:n], text, run[end:])
		})
	})
}

func printable(b []byte) string {
	text := newlines.Replace(escapes.ReplaceAllString(strings.ToValidUTF8(string(b), "�"), ""))
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' && r != '\n' || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
}

// What may stand between a name and its value, as in "password": or ['TOKEN'] =.
const closers = "[\"'`\\\\)\\]}]{0,4}[ \\t]*(?:(?:is|was|value)[ \\t]*)?"

const (
	secretNames = `(?:pass(?:word|wd|phrase|code)|pwd|secret|token|credential|cookie|authorization|` +
		`(?:api|access|private|secret|account|encryption|signing|shared|license)[-_ .]?key|비밀번호|패스워드|암호|토큰|인증키)`
	easternNames = `[\p{Han}\p{Hiragana}\p{Katakana}ー]*(?:パスワード|パスフレーズ|トークン|シークレット(?:キー)?|(?:api|アクセス|秘密|認証)[ \t]?キー|秘密鍵|暗証番号|認証情報|` +
		`密码|密碼|口令|令牌|权杖|權杖|密钥|密鑰|金鑰|私钥|私鑰|凭证|凭据)(?:は|是|为|為)?`
)

// rules are the patterns that depend on the names of secrets.
type rules struct {
	signs string // one of these is in every line with an assignment
	words []string

	assignment, option, mentioned, dotted, namedAbove *regexp.Regexp

	unassigned []*regexp.Regexp
}

// Japanese, Chinese and full-width signs come second, in a text without the
// secrets that the first rules found. So they can only hide more.
var (
	western = newRules(secretNames, ":=", `\S+`, []string{"pass", "pwd", "secret", "token", "key", "credential", "cookie", "auth", "sig", "비밀번호", "패스워드", "암호", "토큰", "인증키"},
		// After a colon, name.go:12 is a position. Only = accepts dots in the name.
		`(?i)(?:`+secretNames+`[\w-]*|[_-]pass|_auth|[?&]sig)`+closers+`:=?|`+
			`(?i)(?:`+secretNames+`[\w.-]*|[_-]pass|_auth|[?&]sig)`+closers+`(?:=>|={1,3})`)
	eastern = newRules(easternNames, ":=：＝", `\S*[!-~]\S*`, []string{"パス", "トークン", "シークレット", "キー", "秘密鍵", "暗証番号", "認証情報", "密码", "密碼", "口令", "令牌", "权杖", "權杖", "密钥", "密鑰", "金鑰", "私钥", "私鑰", "凭证", "凭据", "：", "＝"},
		`(?i)`+easternNames+`[\w-]*[」』”]?`+closers+`:=?|`+
			`(?i)`+easternNames+`[\w.-]*[」』”]?`+closers+`(?:：=?|=>|={1,3}|＝)|`+
			`(?i)(?:`+secretNames+`[\w-]*|[_-]pass|_auth)`+closers+`[：＝]`)
)

// Help in Chinese has no spaces, so a word next to a name can be a sentence.
func newRules(names, signs, word string, words []string, assignment string) *rules {
	return &rules{
		signs: signs, words: words, assignment: regexp.MustCompile(assignment),
		option: regexp.MustCompile(`(?i)(?:^|[\s"'\[(,])--?[\w-]*` + names + `[\w-]*(?:["']?[ \t]+|["'],[ \t]*)`),
		// Prose, as in "token X is invalid". Words such as "is missing" stay.
		mentioned: regexp.MustCompile(`(?i)` + names + `[\w-]*[ \t]+(?:(?:is|was)[ \t]+)?["'` + "`" + `]?([\w+/=.~!@#$%^&*-]{6,})`),
		dotted:    regexp.MustCompile(`(?i)` + names + `[\w-]*\.[\w.-]*["']?[ \t]*:[ \t]*`),
		// Kubernetes, Azure and others put name and value on lines of their own.
		namedAbove: regexp.MustCompile(`(?i)^[ \t-]*["']?name["']?[ \t]*[:=][ \t]*["']?[\w.: -]*` + names + `[\w.-]*["']?,?[ \t]*$`),
		// Values without = or : after the name. Every group is one of them.
		unassigned: []*regexp.Regexp{
			regexp.MustCompile(`^[ \t]*(?:[A-Z0-9]+_)*(?:PASS(?:WORD|WD|PHRASE)|PWD|SECRET|TOKEN|CREDENTIALS?|[A-Z0-9]+_(?:KEY|PASS))(?:_[A-Z0-9]+)*(?:[ \t]{2,}|\t)(\S.*?)[ \t]*$`), // a list of variables
			regexp.MustCompile(`(?i)^[ \t]*[\w.-]*` + names + `[\w.-]*(?:[ \t]{2,}|\t)(` + word + `)[ \t]*$`),                                                                        // a row of a table
			regexp.MustCompile(`(?i)^[ \t]*\|[^|]*` + names + `[^|]*\|[ \t]*([^| \t](?:[^|]*[^| \t])?)[ \t]*\|[ \t]*$`),                                                              // … in Markdown
			regexp.MustCompile(`(?i)^[ \t]*[\w.-]*` + names + `[\w-]*[ \t]+("[^"]+"|'[^']+')[ \t]*$`),                                                                                // Gradle
			regexp.MustCompile(`(?:\b(?:ENV|ARG)|(?i:\bsetx(?:\.exe)?))[ \t]+"?(?i:[\w-]*` + names + `[\w-]*)"?[ \t]+("[^"]+"|'[^']+'|\S+)`),
			regexp.MustCompile(`(?i)<[\w:.-]*` + names + `[\w.-]*(?:[ \t][^<>]*)?>([^<]+)</`),
			regexp.MustCompile(`(?i)<[^<>]*[ \t](?:key|name|id)=["'][\w.: -]*` + names + `[\w.-]*["'][^<>]*>([^<]+)</`),
			regexp.MustCompile(`(?i)<[^<>]*[ \t]value=["']([^"'<>]+)["'][^<>]*[ \t](?:key|name|id)=["'][\w.: -]*` + names),
		},
	}
}

var (
	// Where an unquoted value gives way to the next name.
	nextName  = regexp.MustCompile(`[;&,][ \t]*["']?[\w.-]+["']?[ \t]*[:=]`)
	scheme    = regexp.MustCompile(`(?i)^(?:bearer|basic|digest|negotiate|ntlm|token|apikey)[ \t]+`)
	harmless  = regexp.MustCompile(`(?i)^["']?(?:|null|nil|none|true|false|undefined|\*+|\[hidden\])["']?[,;)}\]]*$`)
	lineStart = regexp.MustCompile("(?i)^[\\s>|+$*\"'`-]*(?:(?:export|set|setx|declare -x)[ \\t]+)?[\"']?$")
	opener    = regexp.MustCompile(`^(?:[|>][-+0-9]*|[{\[(]+)$`)
	position  = regexp.MustCompile(`\.\w+[:(]\d`)

	bearer      = regexp.MustCompile(`(?i)\b(?:bearer[ \t]+([^\s"',;\[]+)|basic[ \t]+([a-z0-9+/]{4,}={1,2}))`)
	login       = regexp.MustCompile(`(?:^|\s)(?:-u|--user)[ =]?["']?[^\s:"'/]+:([^\s"']+)`)
	urlPassword = regexp.MustCompile("://([^\\s/:@\"'`<>]*):([^\\s\"'`<>]*)@")
	urlUser     = regexp.MustCompile("(?i)https?://([^\\s/:@\"'`<>\\[]+)@")
	urlPort     = regexp.MustCompile(`^\d{1,5}/`)
	known       = regexp.MustCompile(`\b(?:eyJ[\w-]+\.[\w.-]+|gh[a-z]_\w{16,}|github_pat_\w+|gl[a-z]+-[\w-]{20,}|sk-[\w-]{16,}|xox[a-z]-[\w-]+|(?:AKIA|ASIA)[A-Z0-9]{16})`)
	longRun     = regexp.MustCompile(`[[:alnum:]_/+=-]{36,}`)
	guid        = regexp.MustCompile(`(?i)^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

	// An installer tells the password it made: "password for root: X".
	told = regexp.MustCompile(`(?i)(?:\bpass(?:word|phrase|code)[ \t]+(?:[\w.-]+[ \t]+){0,3}?(?:for|of|to|is|was)\b|비밀번호[는가])[^:=]{0,80}[:=](?:[ \t]+(\S+))?[ \t]*$`)
	// What may follow the quote at the end of a value.
	closing = regexp.MustCompile(`^[,;)}\] \t]*$`)
	amount  = regexp.MustCompile(`(?i)^(?:[a-z]+\()?\d{1,6}(?:\.\d{1,6})?[a-zµ%]{1,3}$`) // 12ms or 4KB
	follows = regexp.MustCompile(`^[)}\] \t]*(?:$|#|[;&,][ \t{\[]*(?:$|["']?[\w.-]+["']?[ \t]*[:=]))`)
	piped   = regexp.MustCompile(`(?i)\becho(?:[ \t]+-\w+)*[ \t]+("[^"]+"|'[^']+'|[^\s|]+)[ \t]*\|[^|]*[ \t]login\b[^|]*--password-stdin`)
	pass    = regexp.MustCompile(`(?i)\bpass["']?[ \t]*[:=][ \t]*("[^"]+"|'[^']+')|:pass[ \t]*=[ \t]*(\S+)`)
	// Commands whose password has no such name. -p is one in only a few.
	flagged = regexp.MustCompile(`(?i:\b(?:docker|podman)(?:\.exe)?[ \t]+login\b|\bsigntool\b).*?[ \t][-/]p[ \t]+("[^"]+"|\S+)|(?i:\b(?:sqlcmd|bcp)\b).*?[ \t]-P[ \t]*("[^"]+"|\S+)|` +
		`(?i:\bConvertTo-SecureString(?:[ \t]+-String)?)[ \t]+("[^"]+"|'[^']+')`)

	valueBelow = regexp.MustCompile(`(?i)^[ \t]*["']?value["']?[ \t]*[:=][ \t]*(\S.*?),?[ \t]*$`)
)

// hide replaces the values of likely secrets and counts them. It leaves the
// rest of a line and the lines around it. When in doubt, it hides the value.
func hide(text string) (string, int) {
	text, keys := hideKeys(text)
	text, n := western.hide(text)
	if !slices.ContainsFunc(eastern.words, func(w string) bool { return strings.Contains(text, w) }) {
		return text, keys + n
	}
	more, found := eastern.hide(text)
	if found > 0 { // a value can hold others
		n = max(1, n+strings.Count(more, hidden)-strings.Count(text, hidden))
	}
	return more, keys + n
}

func (r *rules) hide(text string) (string, int) {
	n := 0
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for i, named := 0, 0; i < len(lines); i++ {
		if named > 0 {
			named--
			if m := valueBelow.FindStringSubmatchIndex(lines[i]); m != nil && !harmless.MatchString(lines[i][m[2]:m[3]]) {
				lines[i] = lines[i][:m[2]] + hidden + lines[i][m[3]:]
				n, named = n+1, 0
			}
		}
		if r.namedAbove.MatchString(lines[i]) {
			named = 2 // Azure has a setting in between
		}
		line, count, open := r.hideValues(lines[i])
		out, n = append(out, line), n+count
		if open == complete {
			continue
		}
		if quote := string(rune(open)); open > announced {
			// The first line with this quote ends the value, or it was never one.
			for j := i + 1; j < min(len(lines), i+20); j++ {
				if _, after, found := strings.Cut(lines[j], quote); found {
					if closing.MatchString(after) {
						out[len(out)-1] += after
						i = j
					}
					break
				}
			}
			continue
		}
		// The value starts on the next line with text.
		from := i + 1
		for from < len(lines) && strings.TrimSpace(lines[from]) == "" {
			from++
		}
		if from == len(lines) || open != nested && position.MatchString(lines[from]) ||
			open == announced && strings.ContainsAny(strings.TrimSpace(lines[from]), " \t") {
			continue
		}
		// What is nested below a name on its own belongs to the value.
		to := from
		for j := from; open == nested && j < len(lines); j++ {
			item := strings.HasPrefix(lines[j][indent(lines[j]):], "- ") && !strings.HasPrefix(line[indent(line):], "- ")
			if strings.TrimSpace(lines[j]) == "" {
				continue
			}
			if indent(lines[j]) < indent(line) || indent(lines[j]) == indent(line) && !item {
				break
			}
			to = j
		}
		value := lines[from]
		if to != from || strings.TrimSpace(value) != hidden {
			n++
		}
		out = append(out, lines[i+1:from]...)
		out = append(out, value[:indent(value)]+hidden)
		i = to
	}
	return strings.Join(out, "\n"), n
}

func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

// hideKeys turns each private key or certificate block into one marker. A
// block without an end stops with its last line of key data.
func hideKeys(text string) (string, int) {
	const begin, end, dashes = "-----BEGIN ", "-----END ", "-----"
	var out strings.Builder
	n := 0
	first := strings.Index(text, begin)
	if stop := strings.Index(text, end); stop >= 0 && (first < 0 || stop < first) {
		// The start of this block was cut off.
		sol := strings.LastIndexByte(text[:stop], '\n') + 1
		for atLeast := 1; sol > 0; atLeast = 40 { // only the last line is short
			from := strings.LastIndexByte(text[:sol-1], '\n') + 1
			if !keyData(text[from:sol-1], atLeast) {
				break
			}
			sol = from
		}
		out.WriteString(text[:sol] + hidden)
		text, n = text[stop+lineLen(text[stop:]):], 1
	}
	for {
		at := strings.Index(text, begin)
		if at < 0 {
			return out.String() + text, n
		}
		out.WriteString(text[:at] + hidden)
		text, n = text[at+len(begin):], n+1
		block := text
		if i := strings.Index(text, begin); i >= 0 {
			block = text[:i]
		}
		if stop := strings.Index(block, end); stop >= 0 {
			text = text[stop+len(end):]
			rest := lineLen(text)
			if i := strings.Index(text[:rest], dashes); i >= 0 {
				rest = i + len(dashes)
			}
			text = text[rest:]
			continue
		}
		size := lineLen(text)
		for atLeast := 40; size < len(text); {
			line := text[size+1:][:lineLen(text[size+1:])]
			if !keyData(line, atLeast) {
				break
			}
			size += 1 + len(line)
			if len(strings.TrimSpace(line)) < 40 {
				break
			}
			atLeast = 1 // the last line is short
		}
		text = text[size:]
	}
}

func lineLen(text string) int {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return i
	}
	return len(text)
}

func keyData(line string, atLeast int) bool {
	line = strings.Trim(line, " \t>|*\"',\\")
	return len(line) >= atLeast && len(line) <= 128 && strings.IndexFunc(line, func(r rune) bool {
		return r >= utf8.RuneSelf || !isAlnum(byte(r)) && r != '+' && r != '/' && r != '='
	}) < 0
}

// remainder tells whether the last value of a line starts below it, or gives
// the quote that is still open.
type remainder int

const (
	complete  remainder = iota
	nested              // the line only has a name, as in YAML, or opens a block
	next                // text that ends like an assignment
	announced           // text that announces a password, which is one word
)

type span struct{ from, to int }

func (r *rules) hideValues(line string) (string, int, remainder) {
	var spans []span
	open := complete
	// Most lines hold none of these. Looking for them is far cheaper than the
	// rules, and a log can have a hundred thousand lines.
	lower := strings.ToLower(line)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(lower, w) })
	}
	named := has(r.words...)
	if named && strings.ContainsAny(line, r.signs) {
		spans, open = r.assignments(line)
	}
	add := func(from, to int) {
		if from >= 0 && from < to && line[from:to] != hidden {
			spans = append(spans, span{from, to})
		}
	}
	if strings.Contains(line, "-") {
		for pos := 0; named && pos < len(line); {
			m := r.option.FindStringIndex(line[pos:])
			if m == nil {
				break
			}
			from := pos + m[1]
			to := valueEnd(line, from, 0, false)
			add(from, to)
			pos = max(from, to)
		}
		for _, m := range login.FindAllStringSubmatchIndex(line, -1) {
			add(m[2], m[3])
		}
	}
	groups := func(re *regexp.Regexp, wanted func(string) bool) {
		for _, m := range re.FindAllStringSubmatchIndex(line, -1) {
			for i := 2; i < len(m); i += 2 {
				if m[i] >= 0 && wanted(line[m[i]:m[i+1]]) {
					add(m[i], m[i+1])
				}
			}
		}
	}
	some := func(value string) bool { return !harmless.MatchString(value) }
	if named {
		for _, re := range r.unassigned {
			groups(re, some)
		}
		groups(r.mentioned, random)
		groups(pass, some)
		if strings.Contains(line, ":") {
			for _, s := range r.underDotted(line) {
				add(s.from, s.to)
			}
		}
		groups(told, some)
		if m := told.FindStringSubmatchIndex(line); m != nil && m[2] < 0 && open == complete {
			open = announced
		}
	}
	if has("login", "signtool", "sqlcmd", "bcp", "securestring") {
		groups(flagged, some)
		groups(piped, some)
	}
	if strings.Contains(line, "://") {
		for _, m := range urlPassword.FindAllStringSubmatchIndex(line, -1) {
			password := line[m[4]:m[5]]
			if password == "" || password == "x-oauth-basic" {
				add(m[2], m[3]) // GitHub and others take a token as the user
				continue
			}
			// The address ends at the first slash unless only a later @ exists.
			if host, _, slash := strings.Cut(password, "/"); slash {
				if at := strings.LastIndexByte(host, '@'); at >= 0 {
					password = password[:at]
				} else if urlPort.MatchString(password) {
					continue
				}
			}
			add(m[4], m[4]+len(password))
		}
		for _, m := range urlUser.FindAllStringSubmatchIndex(line, -1) {
			add(m[2], m[3])
		}
	}
	if has("bearer", "basic") {
		groups(bearer, func(string) bool { return true })
	}
	for _, m := range known.FindAllStringIndex(line, -1) {
		add(m[0], m[1])
	}
	for _, m := range longRun.FindAllStringIndex(line, -1) {
		if run := line[m[0]:m[1]]; !plain(run) && !guid.MatchString(run) {
			add(m[0], m[1])
		}
	}
	if len(spans) == 0 {
		return line, 0, open
	}
	slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
	var out strings.Builder
	n, end := 0, 0
	for _, s := range spans {
		if s.from >= end {
			out.WriteString(line[end:s.from] + hidden)
			n++
		}
		end = max(end, s.to)
	}
	return out.String() + line[end:], n, open
}

// assignments finds the values that a line gives to secret names. The search
// continues after each value, so a line costs linear time.
func (r *rules) assignments(line string) (spans []span, open remainder) {
	text := strings.TrimRight(line, " \t")
	for pos := 0; pos < len(text); {
		m := r.assignment.FindStringIndex(text[pos:])
		if m == nil {
			break
		}
		from, to := pos+m[0], pos+m[1]
		match := strings.ToLower(text[from:to])
		colon := strings.HasSuffix(match, ":") || strings.HasSuffix(match, "：")
		if colon && strings.HasPrefix(text[to:], ":") {
			pos = to + 1 // a scope such as Token::None
			continue
		}
		start := from
		for start > pos && (isAlnum(text[start-1]) || strings.IndexByte("._-", text[start-1]) >= 0) {
			start--
		}
		if strings.HasPrefix(strings.ToLower(text[start:to]), "publickeytoken") {
			pos = to // public by design, in every .NET assembly name
			continue
		}
		if colon && strings.HasSuffix(strings.ToLower(text[max(0, start-11):start]), "unexpected ") {
			pos = to // a parser quotes the source
			continue
		}
		alone := start <= 256 && lineStart.MatchString(text[:start])
		value := to + indent(text[to:])
		rest := text[value:]
		if block := opener.MatchString(rest); block || rest == "" || len(rest)%2 == 1 && strings.Trim(rest, "\"'`") == "" {
			if alone || block {
				return spans, nested
			}
			return spans, next
		}
		quoted := strings.ContainsAny(match, "\"'`")
		var quote byte // around name and value
		if start > 0 && !quoted && strings.IndexByte("\"'`", text[start-1]) >= 0 {
			quote = text[start-1]
		}
		var end int
		switch {
		case strings.Contains(match, "authorization") || strings.Contains(match, "cookie"):
			value += len(scheme.FindString(rest))
			// Both can hold names of their own.
			if end = len(text); quote != 0 || isQuote(text[value]) {
				end = valueEnd(text, value, quote, true)
			}
		case quoted && colon && !isQuote(rest[0]) && !isOpen(rest[0]): // JSON
			end = value + len(rest)
			if i := strings.IndexAny(rest, ",}]"); i >= 0 {
				end = value + i
			}
		default:
			end = valueEnd(text, value, quote, !quoted && (colon || alone))
		}
		if !harmless.MatchString(text[value:end]) {
			spans = append(spans, span{value, end})
			if q := text[value]; end == len(text) && isQuote(q) && q != '\\' && strings.Count(text[value:], string(rune(q))) == 1 {
				return spans, remainder(q)
			}
		}
		pos = max(end, to)
	}
	return spans, complete
}

// underDotted finds the values of names such as secrets.API. Such a name can
// also be a file or a test, as in token.go:12 or TokenTests.Parse: FAILED, so
// a value is in quotes or looks random, and only another name can follow it.
func (r *rules) underDotted(line string) (spans []span) {
	names := r.dotted.FindAllStringIndex(line, -1)
	for i, m := range names {
		from, end := m[1], len(line)
		if from == end || strings.IndexByte(":/", line[from]) >= 0 {
			continue // test_token.py::test_utf8 or token.js: /out/v2
		}
		quoted := line[from] == '"' || line[from] == '\''
		if quoted {
			n := strings.IndexByte(line[from+1:], line[from])
			if n < 0 {
				continue
			}
			end = from + 1 + n + 1
		} else {
			if i+1 < len(names) {
				end = names[i+1][0]
			}
			inside := strings.IndexAny(line[from:end], " \t)}]\"'")
			if inside < 0 && end < len(line) {
				continue // secrets.yaml:3:secrets.API: has only one value
			}
			if inside >= 0 {
				end = from + inside
			}
			if next := nextName.FindStringIndex(line[from:end]); next != nil {
				end = from + next[0]
			}
			end = from + len(strings.TrimRight(line[from:end], ",;"))
		}
		value := line[from:end]
		if follows.MatchString(line[end:]) && (quoted && !harmless.MatchString(value) || random(value) && !amount.MatchString(value)) {
			spans = append(spans, span{from, end})
		}
	}
	return spans
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= utf8.RuneSelf
}
func isQuote(b byte) bool { return b == '"' || b == '\'' || b == '`' || b == '\\' }
func isOpen(b byte) bool  { return b == '{' || b == '[' || b == '(' }

// valueEnd returns where the value that starts at from ends. The quote is one
// that encloses name and value. Spaces belong to a wide value.
func valueEnd(line string, from int, quote byte, wide bool) int {
	rest := line[from:]
	if quote != 0 {
		if i := strings.IndexByte(rest, quote); i >= 0 {
			return from + i
		}
		return len(line)
	}
	if rest == "" || isOpen(rest[0]) {
		return len(line)
	}
	slashes := len(rest) - len(strings.TrimLeft(rest, `\`))
	if slashes < len(rest) && strings.IndexByte("\"'`", rest[slashes]) >= 0 {
		mark, end := rest[:slashes+1], slashes+1
		for {
			i := strings.Index(rest[end:], mark)
			if i < 0 {
				return len(line)
			}
			end += i + len(mark)
			// \" stays inside "…". Inside \"…\" it needs more backslashes.
			before := 0
			for j := end - len(mark) - 1; j > slashes && rest[j] == '\\'; j-- {
				before++
			}
			if before%2 == 0 {
				break
			}
		}
		// A shell joins what follows without a space, as in "a"b.
		for end < len(rest) && (isAlnum(rest[end]) || isQuote(rest[end])) {
			end++
		}
		return from + end
	}
	end := len(rest)
	if !wide {
		if i := strings.IndexAny(rest, " \t"); i >= 0 {
			end = i
		}
	}
	if i := nextName.FindStringIndex(rest[:end]); i != nil {
		end = i[0]
	}
	return from + end
}

// random tells a value from a word of a sentence.
func random(value string) bool {
	letter := strings.IndexFunc(value, unicode.IsLetter) >= 0
	return letter && strings.ContainsAny(value, "0123456789") && !position.MatchString(value)
}

// plain tells a path or an identifier that consists of words from a run that
// may be random. Digits end a word, as in net10 or v2, and may be inside one
// name, as in UTF8. Of random runs with digits, fewer than 1 in 5,000 pass.
func plain(run string) bool {
	letters, upper, digits, same, inside, digit := 0, 0, 0, 0, 0, false
	var last byte // the previous letter of the same word
	for i := range len(run) {
		switch b := run[i]; {
		case b >= '0' && b <= '9':
			digits, last, digit = digits+1, 0, true
		case isAlnum(b):
			if digits > 0 {
				if inside++; inside > 1 {
					return false
				}
				digits = 0
			}
			if letters++; b <= 'Z' {
				upper++
			}
			if same++; last == 0 || (b <= 'Z') != (last <= 'Z') {
				same = 1
			}
			last = b
		default:
			digits, last = 0, 0
		}
		if digits > 4 || same > 20 {
			return false
		}
	}
	if letters == 0 {
		return !digit // a ruler such as ===== or -----
	}
	padding := len(run) - len(strings.TrimRight(run, "="))
	if strings.Contains(run, "+") || padding == 1 || padding == 2 || letters*2 < len(run) {
		return false
	}
	return upper*7 <= letters*2 || upper == letters && !digit
}

// The PC cuts long output anywhere. What is left of a secret there has no name
// and looks harmless, so drop the rest of that line, or of that word if the
// output is one long line.
const separators = " \t\"'`,;&"

func withoutCutStart(b []byte) []byte {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		i = bytes.IndexAny(b, separators)
	}
	if i < 0 {
		return nil
	}
	return b[i+1:]
}

func withoutCutEnd(b []byte) []byte {
	i := bytes.LastIndexByte(b, '\n')
	if i < 0 {
		i = bytes.LastIndexAny(b, separators)
	}
	return b[:i+1]
}

const excerptLimit = 2048

// excerpt keeps the end of a text, where a build or test names its failure.
// It starts with a whole line if the last one fits, and counts what is gone.
func excerpt(text string) (tail string, lines int, inside bool) {
	if len(text) <= excerptLimit {
		return text, 0, false
	}
	cut := len(text) - excerptLimit
	if text[cut-1] != '\n' {
		if i := strings.IndexByte(text[cut:len(text)-1], '\n'); i >= 0 {
			cut += i + 1
		} else {
			inside = true
			for !utf8.RuneStart(text[cut]) {
				cut++
			}
		}
	}
	return text[cut:], strings.Count(text[:cut], "\n"), inside
}
