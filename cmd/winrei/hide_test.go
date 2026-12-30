package main

import (
	"strings"
	"testing"
	"time"
)

// Assembled here so that no scanner takes these samples for real secrets.
const (
	begin = "-----BEGIN " + "RSA PRIVATE KEY-----"
	end   = "-----END " + "RSA PRIVATE KEY-----"
	key64 = "MIIEowIBAAKCAQEAsyntheticsyntheticsyntheticsyntheticsyntheticAB12"
)

func TestHide(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		// What a build says about its own code stays readable.
		{"FAIL src/lexer/token_test.go:12: want 3 got 4", ""},
		{"cannot find module ./src/components/settings/advanced/panels/index", ""},
		{"Invalid token:\n  main.go:4 unexpected ;\nFAIL\nexit status 1", ""},
		{"error CS0103: The name 'cancellationToken' does not exist in the current context", ""},
		{"--- FAIL: TestReconnectAfterTheHostWasRestartedDuringTransfer (0.02s)", ""},
		{"C:\\work\\app\\tokens\\password_reset.cs(12,5): warning CS0168", ""},
		{"use of undeclared identifier Token::None", ""},
		{"System.Runtime, Version=8.0.0.0, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a", ""},
		{"password: ***", ""},
		{"SyntaxError: Unexpected token: }", ""},
		{"Unexpected token: name (total)", ""},
		{"auth.go:12:5: password check failed: got nil", ""},
		{"Enter the password for this PC:\nBuild finished in 3 s", ""},
		{"password: \"\nuse \"quotes\" here", "password: \"\n[hidden]"},
		{"token: \"abc\nuse \"quotes\" here", "token: [hidden]\nuse \"quotes\" here"},
		{"token == null", ""},
		{"http://localhost:5173/@vite/client", ""},
		{"https://host.example:8443/a@b", ""},
		{"================================================", ""},
		{"빌드 실패: 토큰을 찾을 수 없습니다", ""},
		{"    Passed! - Failed: 0, Passed: 12, Skipped: 0, Total: 12", ""},
		{"Tests  Pass: 12  Fail: 0", ""},
		{"error: the password is required", ""},
		{"DB_PASSWORD is not set", ""},
		{"Unexpected token '<' in JSON at position 0", ""},
		{"token expired at main.go:42", ""},
		{"<add key=\"Theme\" value=\"dark\" />", ""},
		{"| password | string | the password of the user |", ""},
		{"tokens      Manage access tokens", ""},
		{"docker run -p 8080:80 image", ""},
		{"CLSID {00000000-1111-2222-3333-4444abcd5555}: Class not registered", ""},
		{"Failed MyApp.Tests.ParserTests.DecodesUTF8TextWithoutLosingTheLastCharacter [12 ms]", ""},
		{"- name: HOME\n  value: /root", ""},
		{"token.go:12:5: undefined: x", ""},
		{"token.go:12", ""},
		{"TokenTests.Parse: FAILED", ""},
		{"TokenTests.Parse: 12ms", ""},
		{"dist/token.min.js: 4KB", ""},
		{"TokenTests.Parse: Passed(12ms)", ""},
		{"token.go: 'x", ""},
		{"FAILED tests/test_token.py::test_utf8", ""},
		{"tests/test_token.py::test_utf8", ""},
		{"dist/token.js: /out/v2/token.js", ""},
		{"tokens.go: a2[10] is out of range", ""},
		{"tokens.ts: 'x', 'y' are declared but never used", ""},
		{"tokens.ts: 'x' is declared but never used", ""},
		{"echo login | more", ""},

		{"A temporary password is generated for root@localhost: a1", "A temporary password is generated for root@localhost: [hidden]"},
		{"Password for user bob: a1", "Password for user bob: [hidden]"},
		{"Use the following password to proceed to installation:\n\na1\n\nnext", "Use the following password to proceed to installation:\n\n[hidden]\n\nnext"},
		{"password: \"a\nb\nc\",\nnext", "password: [hidden],\nnext"},
		{"DB_PASSWORD='a\nb'\nnext", "DB_PASSWORD=[hidden]\nnext"},
		{"secrets.API: abc123", "secrets.API: [hidden]"},
		{"secrets.API: abc123 # note", "secrets.API: [hidden] # note"},
		{"secrets.API: 12345678901234567890abc", "secrets.API: [hidden]"},
		{"{secrets.API: abc123, b: 1}", "{secrets.API: [hidden], b: 1}"},
		{"{secrets.API:abc123,b:1}", "{secrets.API:[hidden],b:1}"},
		{"{ 'secrets.API': 'abc' }", "{ 'secrets.API': [hidden] }"},
		{`[ { "secrets.API": "abc" }, { "b": 1 } ]`, `[ { "secrets.API": [hidden] }, { "b": 1 } ]`},
		{"secrets.yaml:3:secrets.API: abc123", "secrets.yaml:3:secrets.API: [hidden]"},
		{"secrets.API: aB3(xY9", "secrets.API: [hidden]"},
		{"secrets.API: aB3,xY9z", "secrets.API: [hidden]"},
		{"  Secrets.Db: 'a b',", "  Secrets.Db: [hidden],"},
		{`{"secrets.API": "abc", "b": 1}`, `{"secrets.API": [hidden], "b": 1}`},
		{"echo -n abc | docker login -u bob --password-stdin", "echo -n [hidden] | docker login -u bob --password-stdin"},
		{"C:\\app>echo abc123 | docker login -u bob --password-stdin", "C:\\app>echo [hidden] | docker login -u bob --password-stdin"},
		{"API_TOKEN=abc123 next", "API_TOKEN=[hidden]"}, // a line of its own may be a value with spaces
		{"run API_TOKEN=abc123 next", "run API_TOKEN=[hidden] next"},
		{`{"password": "a b", "port": 1}`, `{"password": [hidden], "port": 1}`},
		{`{"password":12345,"port":1}`, `{"password":[hidden],"port":1}`},
		{`{"password": "a\" b", "port": 1}`, `{"password": [hidden], "port": 1}`},
		{`"{\"token\": \"a b\", \"port\": 1}"`, `"{\"token\": [hidden], \"port\": 1}"`},
		{"{'token': 'a b', 'port': 1}", "{'token': [hidden], 'port': 1}"},
		{"password = 'a b' # note", "password = [hidden] # note"},
		{"password: a b c", "password: [hidden]"},
		{"the password is: a", "the password is: [hidden]"},
		{"export DB_PASSWORD='a b'", "export DB_PASSWORD=[hidden]"},
		{"$env:CLIENT_SECRET = \"a b\"", "$env:CLIENT_SECRET = [hidden]"},
		{"docker run -e DB_PASSWORD=a1 image", "docker run -e DB_PASSWORD=[hidden] image"},
		{`docker run -e "DB_PASSWORD=a b" image`, `docker run -e "DB_PASSWORD=[hidden]" image`},
		{"tool --password a1 --verbose", "tool --password [hidden] --verbose"},
		{"tool --db-password=a1 --verbose", "tool --db-password=[hidden] --verbose"},
		{"tool -Password 'a b' -Verbose", "tool -Password [hidden] -Verbose"},
		{"curl -u build:synthetic https://host.example", "curl -u build:[hidden] https://host.example"},
		{"Server=db;User Id=app;Password=a1;Encrypt=true", "Server=db;User Id=app;Password=[hidden];Encrypt=true"},
		{"<password>a1</password>", "<password>[hidden]</password>"},
		{"aws_secret_access_key = a1", "aws_secret_access_key = [hidden]"},
		{"//registry.example/:_authToken=a1", "//registry.example/:_authToken=[hidden]"},
		{"_auth=a1", "_auth=[hidden]"},
		{"x-api-key: a1", "x-api-key: [hidden]"},
		{"비밀번호: 가나다 라", "비밀번호: [hidden]"},
		{"새 토큰=a1 입니다", "새 토큰=[hidden] 입니다"},
		{"パスワード：a1", "パスワード：[hidden]"},
		{"初始密码：a1", "初始密码：[hidden]"},
		{"密码：DB_PASSWORD=\n  synthetic", "密码：[hidden]\n  [hidden]"},
		{"INFO Creating secret：\n- name: DB_PASSWORD\n  value: synthetic", "INFO Creating secret：\n[hidden]\n  value: [hidden]"},
		{"生成的令牌：\nTOKEN=\nsynthetic", "生成的令牌：\n[hidden]\n[hidden]"},
		{"INFO 密码=password: a1", "INFO 密码=[hidden] [hidden]"},
		{`{"パスワード": "a\"b", "port": 1}`, `{"パスワード": [hidden], "port": 1}`},
		{"パスワードは：a1", "パスワードは：[hidden]"},
		{"初始密码是: a1 b2", "初始密码是: [hidden]"},
		{"用户 app 密碼＝a1 完成", "用户 app 密碼＝[hidden] 完成"},
		{"密码: |\n  a b\n  c\nport: 1", "密码: |\n  [hidden]\nport: 1"},
		{"パスワード：\n  青空1234", "パスワード：\n  [hidden]"},
		{"Password：\n  a b", "Password：\n  [hidden]"},
		{`{"密码":1234,"port":443}`, `{"密码":[hidden],"port":443}`},
		{"Password：a1 b2", "Password：[hidden]"},
		{"密码无效，令牌已过期", "密码无效，令牌已过期"},
		{"キー: Enter", "キー: Enter"},
		{"src/密码.go:12:5: undefined: x", "src/密码.go:12:5: undefined: x"},
		{"パスワード.txt: not found", "パスワード.txt: not found"},
		{"重置密码    重置用户的密码", "重置密码    重置用户的密码"},
		{"error: 找不到憑證: C:\\app\\cert.cer", "error: 找不到憑證: C:\\app\\cert.cer"},
		{"数据库密码\ta1", "数据库密码\t[hidden]"},
		{"- name: 数据库密码\n  value: a1", "- name: 数据库密码\n  value: [hidden]"},
		{"오류 password=비밀 발생", "오류 password=[hidden] 발생"},
		{"Authorization: Bearer abc.def", "Authorization: Bearer [hidden]"},
		{"Authorization: Digest username=a, response=b", "Authorization: Digest [hidden]"},
		{`curl -H "Authorization: Basic YTpi" https://host.example`, `curl -H "Authorization: Basic [hidden]" https://host.example`},
		{"Set-Cookie: sid=a1; Path=/; HttpOnly", "Set-Cookie: [hidden]"},
		{"sent bearer abc.def ok", "sent bearer [hidden] ok"},
		{"get https://build:synthetic@host.example/v3", "get https://build:[hidden]@host.example/v3"},
		{"get https://build:a/b@host.example/v3", "get https://build:[hidden]@host.example/v3"},
		{"get https://synthetic@host.example/v3", "get https://[hidden]@host.example/v3"},
		{"id " + strings.Repeat("aB3x", 10), "id [hidden]"},
		{"key eyJhbGciOi.eyJzdWIi.c2ln end", "key [hidden] end"},

		// Lists, tables, build files and sentences have no = or : in between.
		{"Name             Value\n----             -----\nDB_PASSWORD      a b\nGITHUB_TOKEN     a1\nDB_PASS          a1\nPATH             C:\\x", "Name             Value\n----             -----\nDB_PASSWORD      [hidden]\nGITHUB_TOKEN     [hidden]\nDB_PASS          [hidden]\nPATH             C:\\x"},
		{"clientSecret  a1", "clientSecret  [hidden]"},
		{"| password | a b |", "| password | [hidden] |"},
		{"Step 3/9 : ENV DB_PASSWORD a1", "Step 3/9 : ENV DB_PASSWORD [hidden]"},
		{"> setx DB_PASSWORD \"a b\" /m", "> setx DB_PASSWORD [hidden] /m"},
		{"    storePassword 'a b'", "    storePassword [hidden]"},
		{`<password type="plain">a b</password>`, `<password type="plain">[hidden]</password>`},
		{`<entry key="db.password">a b</entry>`, `<entry key="db.password">[hidden]</entry>`},
		{`<add key="ClearTextPassword" value="a b" />`, `<add key="ClearTextPassword" value=[hidden] />`},
		{`<add value="a b" key="ClearTextPassword" />`, `<add value="[hidden]" key="ClearTextPassword" />`},
		{"Generated password is a1b2c3", "Generated password is [hidden]"},
		{"Login failed: token a1b2c3 is invalid", "Login failed: token [hidden] is invalid"},
		{"invalid api key 'a1b2c3'", "invalid api key '[hidden]'"},
		{"pass: 'a b'", "pass: [hidden]"},
		{"Smtp:Pass = a1", "Smtp:Pass = [hidden]"},
		{"$ docker login -u me -p a1 host.example", "$ docker login -u me -p [hidden] host.example"},
		{`signtool sign /f app.pfx /p "a b" app.exe`, `signtool sign /f app.pfx /p [hidden] app.exe`},
		{"sqlcmd -S db -U me -P a1 -Q x", "sqlcmd -S db -U me -P [hidden] -Q x"},
		{`ConvertTo-SecureString "a b" -AsPlainText`, `ConvertTo-SecureString [hidden] -AsPlainText`},
		{"get git+https://synthetic:x-oauth-basic@host.example/a", "get git+https://[hidden]:x-oauth-basic@host.example/a"},
		{"get https://synthetic:@host.example/a", "get https://[hidden]:@host.example/a"},
		{"- name: DB_PASSWORD\n  value: a b\n- name: HOME\n  value: /root", "- name: DB_PASSWORD\n  value: [hidden]\n- name: HOME\n  value: /root"},
		{"{\n  \"name\": \"DB_PASSWORD\",\n  \"slotSetting\": false,\n  \"value\": \"a b\"\n}", "{\n  \"name\": \"DB_PASSWORD\",\n  \"slotSetting\": false,\n  \"value\": [hidden]\n}"},

		// The value starts below its name.
		{"token:\n  abc\nport: 1", "token:\n  [hidden]\nport: 1"},
		{"token:\n\n  abc\nport: 1", "token:\n\n  [hidden]\nport: 1"},
		{"db:\n  password: |\n    a\n    b\n  port: 1", "db:\n  password: |\n    [hidden]\n  port: 1"},
		{"secrets:\n  - a\n  - b\nport: 1", "secrets:\n  [hidden]\nport: 1"},
		{"Enter the password:\r\nabc\r\nport: 1", "Enter the password:\n[hidden]\nport: 1"},

		{"a\n" + begin + "\n" + key64 + "\n" + key64 + "\n" + end + "\nb", "a\n[hidden]\nb"},
		{"a " + begin + `\n` + key64 + `\n` + end + " b", "a [hidden] b"},
		{begin + "\n" + key64 + "\nQUJD\nbuild failed", "[hidden]\nbuild failed"},
		{"a\n" + key64 + "\nQUJD\n" + end + "\nb", "a\n[hidden]\nb"},

		// Characters that split a secret or a name do not protect it.
		{"pass\x1b[31mword=a\x1b[0mbc", "password=[hidden]"},
		{"to\u200bken=abc", "token=[hidden]"},
		{"token=\x1b]8;;x\x07abc", "token=[hidden]"},
	} {
		want := tc.want
		if want == "" {
			want = tc.in
		}
		if got, _ := hide(printable([]byte(tc.in))); got != want {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, want)
		}
	}
}

func TestHideNames(t *testing.T) {
	for _, name := range []string{"password", "passwd", "PWD", "passphrase", "DB_PASS", "access_key", "PRIVATE_KEY", "private key", "apiKey", "x-api-key", "Authorization", "AWS_SECRET_ACCESS_KEY", "AccountKey", "SharedAccessKey", "credentials", "cookie", "GITHUB_TOKEN", "refreshToken", "패스워드", "암호", "인증키", "パスワード", "APIトークン", "密码", "密碼", "访问令牌", "API 金鑰", "シークレットキー", "服务器私钥"} {
		for _, form := range []string{"%=synthetic", "% = synthetic", "%: synthetic", "%:\n  synthetic", "%=\nsynthetic", "%: |\n  synthetic", "%：synthetic", "%：\n  synthetic", "% ＝ synthetic", `"%": "synthetic"`, `"%":"synthetic"`, `"%" : 'synthetic'`, "export %=synthetic", "-e %=synthetic", "로그 %=synthetic 끝"} {
			text := strings.ReplaceAll(form, "%", name)
			if got, n := hide(text); strings.Contains(got, "synthetic") || !strings.Contains(got, name) || n != 1 {
				t.Errorf("%q: %q, %d hidden", text, got, n)
			}
		}
	}
}

func TestHideCounts(t *testing.T) {
	for text, want := range map[string]int{
		"nothing": 0, "token=a": 1, "token=a\npassword=b": 2, "token=" + strings.Repeat("aB3x", 10): 1,
		"token:\n  a": 1, begin + "\n" + key64 + "\n" + end: 1, "secret:\n  password: a\n  token: b": 1,
		"Authorization：Bearer abc123": 1, "密码：a token=b": 1, "密码：a\ntoken=b": 2,
	} {
		if got, n := hide(text); n != want {
			t.Errorf("%q: %d, want %d (%q)", text, n, want, got)
		}
	}
}

// Compare two sizes, because the time alone depends on the machine and on the
// race detector.
func TestHideIsLinear(t *testing.T) {
	const size = 1 << 14
	took := func(text string) time.Duration {
		start := time.Now()
		hide(printable([]byte(text)))
		return time.Since(start)
	}
	for _, unit := range []string{"password: \"a\n", "password for a:\n", "password for a ", "a", "\"", "token", "token ", "token=", "token:\n", "password: \"", "://a:", "=:", " --token ", begin + "\n", end + "\n", "secret:\n  a\n", "- ", "aB3", "\\\"", "bearer ", "<token>", "<password a=", "| password ", "setx token ", "signtool ", "docker login ", " /p ", "name: token\n", "TOKEN  ", "token a1b2c3 ", `"token.a":1,"token.b":"red",`, "token.a:", "token.a:'", "token.a: b1 "} {
		text := strings.Repeat(unit, size/len(unit))
		var one, four time.Duration
		for range 5 { // another program can take the processor at any time
			if one, four = took(text), took(strings.Repeat(text, 4)); four <= 8*one+100*time.Millisecond {
				break
			}
		}
		if four > 8*one+100*time.Millisecond {
			t.Errorf("%q took %s, four times as much %s", unit, one, four)
		}
	}
}

// No assigned value may survive, whatever surrounds it.
func FuzzHide(f *testing.F) {
	for _, s := range []string{"", "a\n", "\x1b[31m", "\r", `{"a":"`, "- ", "한글 ", "'", "\\", "://x:", "-----BEGIN ", ": ", "`", "[", "--"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, before, after string) {
		const value = "zq7synthetic"
		if strings.Contains(before+after, "zq7") || strings.ContainsAny(before, "\x1b\u009b") {
			t.Skip() // an open escape sequence swallows the start of the name
		}
		for _, form := range []string{"token=" + value, "password: " + value, `"secret": "` + value + `"`, "\n" + begin + "\n" + value + key64 + "\n" + end} {
			got, n := hide(printable([]byte(before + form + after)))
			if strings.Contains(got, value) {
				t.Fatalf("%q shows %q", before+form+after, got)
			}
			if !strings.Contains(got, hidden) || n == 0 {
				t.Fatalf("%q lost its marker: %q", before+form+after, got)
			}
		}
	})
}
