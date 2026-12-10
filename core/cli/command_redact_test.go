package cli

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestRedactCommandMasksEachKnownForm(t *testing.T) {
	registerSecretShapes(t, "zqtk_", "zqpat_")
	tests := []struct {
		name string
		line string
		want string
	}{
		{name: "option with a separate value", line: "tool --api-key hunter2", want: "tool --api-key …"},
		{name: "secret option nested in the value of another option", line: "tool --args=--token=hunter2", want: "tool --args=--token=…"},
		{name: "secret assignment nested in another assignment", line: "FOO=GITHUB_TOKEN=hunter2 cmd", want: "FOO=GITHUB_TOKEN=… cmd"},
		{name: "secret assignment nested in an option value", line: "tool --env=GITHUB_TOKEN=hunter2", want: "tool --env=GITHUB_TOKEN=…"},
		{name: "assignment revealed by a masked known token", line: "zqtk_abcdefghijklmnopqr=GITHUB_TOKEN=hunter2", want: "…=GITHUB_TOKEN=…"},
		{name: "unclosed quote inside nested quotes joins the masked value", line: `a "b 'c \"d 'e --token x' f\" g" h`, want: `a "b 'c \"d 'e --token …" h`},
		{name: "known token inside a quoted credential url", line: `tool "https://u:p@h/x zqtk_abcdefghijklmnopqr"`, want: `tool "https://h/x%20%E2%80%A6"`},
		{name: "known token inside a single-quoted credential url", line: `tool 'https://u:p@h/x zqtk_abcdefghijklmnopqr'`, want: `tool 'https://h/x%20%E2%80%A6'`},
		{name: "assignment revealed once an unclosed quoted url is reduced", line: `'''https://u:p@h&TOKEN=v`, want: `'''https://h&TOKEN=…`},
		{name: "credential url nested in a query", line: "curl https://h/cb?next=https://u:hunter2@h/x", want: "curl https://h/cb?next=https://h/x"},
		{name: "quoted credential url nested in a query", line: `curl "https://h/cb?next=https://u:hunter2@h/x"`, want: `curl "https://h/cb?next=https://h/x"`},
		{name: "credential url after another query parameter", line: "curl https://h/a?x=1&b=https://u:hunter2@h", want: "curl https://h/a?x=1&b=https://h"},
		{name: "credential url glued after another url", line: "tool x://a;https://u:hunter2@h/r", want: "tool x://a;https://h/r"},
		{name: "credential url glued after a clone url", line: "git clone ssh://h/r;https://u:hunter2@h/r", want: "git clone ssh://h/r;https://h/r"},
		{name: "option with an inline value", line: "tool --api-key=hunter2", want: "tool --api-key=…"},
		{name: "option with a quoted value holding spaces", line: "tool --token 'a b c'", want: "tool --token …"},
		{name: "option with a double quoted value", line: `tool --secret "a b"`, want: "tool --secret …"},
		{name: "option whose name ends in a secret word", line: "tool --db-pass hunter2", want: "tool --db-pass …"},
		{name: "option named pass by itself", line: "tool --pass=hunter2", want: "tool --pass=…"},
		{name: "option named key by itself", line: "tool --key hunter2", want: "tool --key …"},
		{name: "option with an ssh key segment", line: "tool --ssh-key hunter2", want: "tool --ssh-key …"},
		{name: "option with a password", line: "tool --password hunter2", want: "tool --password …"},
		{name: "option with a credential", line: "tool --credential hunter2", want: "tool --credential …"},
		{name: "option with an auth segment", line: "tool --auth-token hunter2", want: "tool --auth-token …"},
		{name: "option followed by another option", line: "tool --token --password hunter2", want: "tool --token --password …"},
		{name: "env assignment with a token", line: "GITHUB_TOKEN=hunter2 gh pr list", want: "GITHUB_TOKEN=… gh pr list"},
		{name: "env assignment with a long name", line: "AWS_SECRET_ACCESS_KEY=hunter2 aws s3 ls", want: "AWS_SECRET_ACCESS_KEY=… aws s3 ls"},
		{name: "env assignment inside a quoted command", line: "bash -c 'GITHUB_TOKEN=hunter2 run'", want: "bash -c 'GITHUB_TOKEN=… run'"},
		{name: "bearer header in single quotes", line: "curl -H 'Authorization: Bearer hunter2' https://x.example", want: "curl -H 'Authorization: Bearer …' https://x.example"},
		{name: "basic header in double quotes", line: `curl -H "Authorization: Basic hunter2" https://x.example`, want: `curl -H "Authorization: Basic …" https://x.example`},
		{name: "bearer header unquoted", line: "curl -H Authorization:Bearer hunter2 https://x.example", want: "curl -H Authorization:Bearer … https://x.example"},
		{name: "auth token header in quotes", line: `curl -H "X-Auth-Token: abc" https://x.example`, want: `curl -H "X-Auth-Token: …" https://x.example`},
		{name: "cookie header with several pairs", line: "curl -H 'Cookie: session=abc; theme=dark' https://x.example", want: "curl -H 'Cookie: …' https://x.example"},
		{name: "header glued to its value", line: "curl -H X-Auth-Token:abc https://x.example", want: "curl -H X-Auth-Token:… https://x.example"},
		{name: "authorization header without a scheme", line: "curl -H 'Authorization: abc'", want: "curl -H 'Authorization: …'"},
		{name: "authorization header keeps its scheme and masks the rest", line: `curl -H "Authorization: Digest a=1, b=2"`, want: `curl -H "Authorization: Digest …"`},
		{name: "cookie option", line: "curl --cookie 'session=abc' https://x.example", want: "curl --cookie … https://x.example"},
		{name: "session cookie option", line: "tool --session-cookie abc", want: "tool --session-cookie …"},
		{name: "header spaced after its colon", line: "curl -H X-Auth-Token: abc https://x", want: "curl -H X-Auth-Token: … https://x"},
		{name: "cookie header spaced after its colon", line: "curl -H Cookie: session=abc https://x", want: "curl -H Cookie: … https://x"},
		{name: "spaced header inside a script", line: `sh -c "curl -H X-Auth-Token: abc x"`, want: `sh -c "curl -H X-Auth-Token: … x"`},
		{name: "header after an equals sign", line: "curl --header=X-Auth-Token:abc https://x", want: "curl --header=X-Auth-Token:… https://x"},
		{name: "cookie header after an equals sign", line: "curl --header=Cookie:session=abc https://x", want: "curl --header=Cookie:… https://x"},
		{name: "header attached to its flag", line: "curl -HX-Auth-Token:abc https://x", want: "curl -HX-Auth-Token:… https://x"},
		{name: "quoted header after a group of short flags", line: "curl -sH 'X-Auth-Token: abc' https://x", want: "curl -sH 'X-Auth-Token: …' https://x"},
		{name: "quoted header after a long option and an equals sign", line: `curl --header="Cookie: s=1; t=2" https://x`, want: `curl --header="Cookie: …" https://x`},
		{name: "unquoted header keeps its scheme", line: "curl -H X-Auth-Token: Bearer abc", want: "curl -H X-Auth-Token: Bearer …"},
		{name: "header name with underscores", line: `curl -H "X_Auth_Token: abc" https://x`, want: `curl -H "X_Auth_Token: …" https://x`},
		{name: "header name with dots", line: "curl -H 'X.Api.Key: abc' https://x", want: "curl -H 'X.Api.Key: …' https://x"},
		{name: "unquoted header name with underscores", line: "curl -H X_API_KEY:abc https://x", want: "curl -H X_API_KEY:… https://x"},
		{name: "curl short cookie option quoted", line: "curl -b 'session=abc' https://x", want: "curl -b … https://x"},
		{name: "curl short cookie option bare", line: "curl -b session=abc https://x", want: "curl -b … https://x"},
		{name: "curl short cookie option attached", line: "curl -sbsession=abc https://x", want: "curl -sb… https://x"},
		{name: "header in an ANSI-C quoted string", line: "curl -H $'X-Auth-Token: abc' https://x", want: "curl -H $'X-Auth-Token: …' https://x"},
		{name: "header value glued after its quoted name", line: `curl -H "X-Auth-Token: "abc https://x`, want: `curl -H "X-Auth-Token: "… https://x`},
		{name: "header value glued after a quoted colon", line: `curl -H "X-Auth-Token:"abc https://x`, want: `curl -H "X-Auth-Token:"… https://x`},
		{name: "header value in a second quoted piece", line: `curl -H "X-Auth-Token: "'abc' https://x`, want: `curl -H "X-Auth-Token: "'…' https://x`},
		{name: "header value with an escaped quote", line: `curl -H "X-Auth-Token: a\"b" https://x`, want: `curl -H "X-Auth-Token: …" https://x`},
		{name: "second header after a plain one", line: "curl -H Accept:x -H X-Auth-Token: abc", want: "curl -H Accept:x -H X-Auth-Token: …"},
		{name: "header value after an escaped space", line: `curl -H X-Auth-Token:\ abc https://x`, want: `curl -H X-Auth-Token:\ … https://x`},
		{name: "quoted short header option", line: `curl "-H" "X-Auth-Token: abc123" https://x`, want: `curl "-H" "X-Auth-Token: …" https://x`},
		{name: "quoted short cookie option", line: `curl "-b" 'session=abc' https://x`, want: `curl "-b" … https://x`},
		{name: "quoted short user option", line: `curl "-u" "u:p" https://x`, want: `curl "-u" "u:…" https://x`},
		{name: "quoted mysql password option", line: `mysql "-p" hunter2 db`, want: `mysql "-p" … db`},
		{name: "ANSI-C header with an escaped quote keeps the rest", line: `curl -H $'X-Auth-Token: hunter2\'x' https://x`, want: `curl -H $'X-Auth-Token: …' https://x`},
		{name: "ANSI-C user with an escaped quote keeps the rest", line: `curl -u $'u:hunter2\'x' https://x`, want: `curl -u $'u:…' https://x`},
		{name: "header option of another command on a curl line", line: `curl a; grep -H 'token: x' f`, want: `curl a; grep -H 'token: …' f`},
		{name: "windows curl", line: `curl.exe -H 'X-Auth-Token: abc' -u user:pass https://x`, want: `curl.exe -H 'X-Auth-Token: …' -u user:… https://x`},
		{name: "quoted curl", line: `"curl" -u user:pass https://x`, want: `"curl" -u user:… https://x`},
		{name: "escaped curl", line: `\curl -H 'X-Auth-Token: abc' https://x`, want: `\curl -H 'X-Auth-Token: …' https://x`},
		{name: "upper case curl", line: `CURL -H 'X-Auth-Token: abc' https://x`, want: `CURL -H 'X-Auth-Token: …' https://x`},
		{name: "quoted wget", line: `"wget" --header='X-Auth-Token: abc' https://x`, want: `"wget" --header='X-Auth-Token: …' https://x`},
		{name: "windows mysql", line: `mysql.exe -p hunter2 db`, want: `mysql.exe -p … db`},
		{name: "proxy header", line: `curl --proxy-header "X-Auth-Token: abc" https://x`, want: `curl --proxy-header "X-Auth-Token: …" https://x`},
		{name: "attached header holding u", line: `curl -HAuthorization:Bearer abc https://x`, want: `curl -HAuthorization:Bearer … https://x`},
		{name: "password option after the command word", line: `ssh -p 22 db; mysql -p hunter2 db`, want: `ssh -p 22 db; mysql -p … db`},
		{name: "append flag before user", line: `curl -au user:pass https://u`, want: `curl -au user:… https://u`},
		{name: "secret name ending in a public suffix", line: `tool --password-cookie-jar hunter2 --token-idempotency-key abc`, want: `tool --password-cookie-jar … --token-idempotency-key …`},
		{name: "mysql password variable", line: `MYSQL_PWD=hunter2 mysql -u root app`, want: `MYSQL_PWD=… mysql -u root app`},
		{name: "sshpass password variable", line: `SSHPASS=hunter2 sshpass -e ssh host`, want: `SSHPASS=… sshpass -e ssh host`},
		{name: "curl in backticks", line: "echo `curl -u a:secret1 x`", want: "echo `curl -u a:… x`"},
		{name: "mysql in backticks", line: "echo `mysql -p secret2 db`", want: "echo `mysql -p … db`"},
		{name: "sshpass in backticks", line: "echo `sshpass -p secret9 ssh h`", want: "echo `sshpass -p … ssh h`"},
		{name: "variable in backticks", line: "a=`GITHUB_TOKEN=secret14`", want: "a=`GITHUB_TOKEN=…`"},
		{name: "header in quoted backticks", line: "echo \"`curl -H 'X-Auth-Token: secret15' u`\"", want: "echo \"`curl -H 'X-Auth-Token: …' u`\""},
		{name: "spaced password from a substitution", line: `mysql -p $(echo -n hunter2) db`, want: `mysql -p … db`},
		{name: "attached password from a substitution", line: `sshpass -p$(echo -n hunter2) ssh h`, want: `sshpass -p… ssh h`},
		{name: "option value from a substitution", line: `tool --token $(echo -n hunter2) x`, want: `tool --token … x`},
		{name: "header value from a substitution", line: `curl -H X-Api-Key: $(echo -n hunter2) https://x`, want: `curl -H X-Api-Key: … https://x`},
		{name: "bearer token from a substitution", line: `curl -H "Authorization: Bearer $(cat tok)" https://x`, want: `curl -H "Authorization: Bearer …" https://x`},
		{name: "bare bearer token from a substitution", line: `echo Authorization: Bearer $(echo -n hunter2)`, want: `echo Authorization: Bearer …`},
		{name: "substitution nested one level", line: `mysql -p $(echo $(cat f) x) db`, want: `mysql -p … db`},
		{name: "quoted substitution holding quotes", line: `curl -H "X-Api-Key: $(echo "hunter2 x")" x`, want: `curl -H "X-Api-Key: …" x`},
		{name: "user password inside a substitution", line: `curl -u $(echo -n user:hunter2) https://x`, want: `curl -u … https://x`},
		{name: "user password inside a quoted substitution", line: `curl -u "$(echo user:pw)" https://x`, want: `curl -u … https://x`},
		{name: "user password holding a parenthesis", line: `curl -u 'a(b:c' x`, want: `curl -u 'a(b:…' x`},
		{name: "user password two substitutions deep", line: `curl -u "$(f "$(g u:p)")" x`, want: `curl -u … x`},
		{name: "substitution holding a quoted parenthesis", line: `curl -H "X-Api-Key: $(echo "a)" hunter2)" x`, want: `curl -H "X-Api-Key: …" x`},
		{name: "substitution holding a single-quoted parenthesis", line: `mysql -p $(echo 'a)' hunter2) db`, want: `mysql -p … db`},
		{name: "nested substitution holding a quoted parenthesis", line: `mysql -p $(echo $(echo ")") hunter2) db`, want: `mysql -p … db`},
		{name: "user password closing an outer substitution", line: `echo "$(curl -u u:hunter2)" x`, want: `echo "$(curl -u u:…)" x`},
		{name: "quoted substitution holding a single-quoted parenthesis", line: `curl -H "X-Api-Key: $(echo 'a)' hunter2)" x`, want: `curl -H "X-Api-Key: …" x`},
		{name: "quoted nested substitution holding a parenthesis", line: `curl -H "X-Api-Key: $(echo $(echo ")") hunter2)" x`, want: `curl -H "X-Api-Key: …" x`},
		{name: "user password opening a parenthesis", line: `curl -u 'u:a(b' x`, want: `curl -u 'u:…' x`},
		{name: "user password substitution holding a parenthesis", line: `curl -u "u:$(echo 'a)' hunter2)" x`, want: `curl -u "u:…" x`},
		{name: "escaped parenthesis in a substitution", line: `mysql -p $(echo \) hunter2) db`, want: `mysql -p … db`},
		{name: "escaped parenthesis in a nested substitution", line: `mysql -p $(echo $(echo \)) hunter2) db`, want: `mysql -p … db`},
		{name: "user name and password both substituted", line: `curl -u "$(printf 'hunter2:x')" https://x`, want: `curl -u … https://x`},
		{name: "user from a substitution before the password", line: `curl -u $(cat u):hunter2 https://x`, want: `curl -u $(cat u):… https://x`},
		{name: "bearer token mixing text and a substitution", line: `echo Authorization: Bearer x$(echo hunter2 x)`, want: `echo Authorization: Bearer …`},
		{name: "quoted bearer token mixing text and a substitution", line: `echo "Authorization: Bearer x$(echo "hunter2 x")"`, want: `echo "Authorization: Bearer …"`},
		{name: "bearer token with text after a substitution", line: `echo Authorization: Bearer x$(echo hunter2)y z`, want: `echo Authorization: Bearer … z`},
		{name: "api key mixing text and a substitution", line: `echo X-Api-Key: ab$(echo hunter2 x)`, want: `echo X-Api-Key: …`},
		{name: "user substitution holding the real password", line: `curl -u $(echo p:hunter2):x https://h`, want: `curl -u … https://h`},
		{name: "quoted user substitution holding the real password", line: `curl -u "$(echo p:hunter2)":x https://h`, want: `curl -u … https://h`},
		{name: "user substitution with text holding a colon", line: `curl -u $(echo a:hunter2)c:d https://h`, want: `curl -u … https://h`},
		{name: "user and password each substituted", line: `curl -u "$(echo user):$(echo pw)" x`, want: `curl -u "$(echo user):…" x`},
		{name: "user substitution running mysql with a password", line: `curl -u "$(mysql -p hunter2 -e 1):pw" https://h`, want: `curl -u "$(mysql -p … -e 1):…" https://h`},
		{name: "user substitution passing a token", line: `curl -u "$(tool --token hunter2 x):pw" https://h`, want: `curl -u "$(tool --token … x):…" https://h`},
		{name: "user substitution running sshpass", line: `curl -u "$(sshpass -p hunter2 x):pw" https://h`, want: `curl -u "$(sshpass -p … x):…" https://h`},
		{name: "escaped quote inside a mysql substitution", line: `mysql -p $(echo \"hunter2\") db`, want: `mysql -p … db`},
		{name: "escaped quotes after a word in a substitution", line: `mysql -p $(echo hunter2 \"x\") db`, want: `mysql -p … db`},
		{name: "escaped quotes in an api key substitution", line: `curl -H X-Api-Key:$(printf \"%s\" hunter2) https://x`, want: `curl -H X-Api-Key:… https://x`},
		{name: "lone escaped quote in a sshpass substitution", line: `sshpass -p $(awk -F\" '{print $2}' f) ssh h`, want: `sshpass -p … ssh h`},
		{name: "escaped dollar kept at the quote depth limit", line: `echo "'\"\$(\"x\")\"'"`, want: `echo "'\"\$(\"x\")\"'"`},
		{name: "escaped quote around a curl user keeps the rest", line: `curl -u \"a:b\" x`, want: `curl -u \"a:… x`},
		{name: "escaped quote around an api key header keeps the rest", line: `curl -H \"X-Api-Key: a\" x`, want: `curl -H \"X-Api-Key: … x`},
		{name: "escaped quote ending an api key keeps the rest", line: `curl -H X-Api-Key:a\" x`, want: `curl -H X-Api-Key:… x`},
		{name: "escaped quote ending a bearer token keeps the rest", line: `echo Authorization: Bearer a\" x`, want: `echo Authorization: Bearer … x`},
		{name: "ansi quoted curl user is closed after the mask", line: `curl -u $'a\':b' x`, want: `curl -u $'a\':…' x`},
		{name: "lone escaped quote does not hide a later password", line: `echo \" ; mysql -p hunter2 db`, want: `echo \" ; mysql -p … db`},
		{name: "closed ansi quoted curl user adds no quote", line: `curl -u $'a\'b':c x`, want: `curl -u $'a\'b':… x`},
		{name: "quoted mysql password substitution with a space", line: `mysql "-p$(echo a b)" db`, want: `mysql "-p…" db`},
		{name: "single quoted sshpass password with a space", line: `sshpass '-pa b' ssh h`, want: `sshpass '-p…' ssh h`},
		{name: "quoted mysql password keeps the following words", line: `mysql "-pSECRET" db`, want: `mysql "-p…" db`},
		{name: "quoted mysql password glued to more text", line: `mysql "-pSEC"RET db`, want: `mysql "-p…" db`},
		{name: "quoted mysql password with a space glued to more text", line: `mysql "-pa b"c db`, want: `mysql "-p…" db`},
		{name: "quoted mysql password before an operator", line: `mysql "-pSEC"RET;ls`, want: `mysql "-p…";ls`},
		{name: "quoted mysql password glued to a substitution", line: `mysql "-pSEC"R$(a b) db`, want: `mysql "-p…"`},
		{name: "quoted mysql password with an escaped quote glued to more text", line: `mysql "-pa\"b"c db`, want: `mysql "-p…" db`},
		{name: "quoted mysql password glued to text and a substitution", line: `mysql "-pa b"c$(x y) db`, want: `mysql "-p…"`},
		{name: "single quoted mysql password glued to more text", line: `mysql '-pSEC'RET db`, want: `mysql '-p…' db`},
		{name: "mysql password after an escaped quote", line: `mysql \"-pSECRET db`, want: `mysql \"-p… db`},
		{name: "unclosed quoted mysql option without a password", line: `mysql "-p`, want: `mysql "-p`},
		{name: "empty double quotes glued before a mysql password", line: `mysql ""-p12 SEK db`, want: `mysql ""-p… SEK db`},
		{name: "empty single quotes glued before a mysql password", line: `mysql ''-p12 db`, want: `mysql ''-p… db`},
		{name: "empty quotes glued before a sshpass password", line: `sshpass ""-p12 ssh h`, want: `sshpass ""-p… ssh h`},
		{name: "empty quotes glued before a curl user", line: `curl ""-u user:SEKRIT x`, want: `curl ""-u user:… x`},
		{name: "empty quotes glued before a token option", line: `tool ""--token SEKRIT x`, want: `tool ""--token … x`},
		{name: "empty quotes glued before an assignment", line: `export ""TOKEN=SEKRIT`, want: `export ""TOKEN=…`},
		{name: "empty quotes glued before a bearer token", line: `echo Authorization: Bearer ""SEKRIT x`, want: `echo Authorization: Bearer … x`},
		{name: "empty single quotes glued before an api key", line: `echo X-Api-Key: ''SEKRIT x`, want: `echo X-Api-Key: … x`},
		{name: "empty quotes inside a header option word keep the url", line: `curl -H""X-Api-Key:SEKRIT https://x`, want: `curl -H""X-Api-Key:… https://x`},
		{name: "quoted password option outside mysql stays", line: `echo "-pa b" ; mysql x`, want: `echo "-pa b" ; mysql x`},
		{name: "quoted password word inside another word stays", line: `mysql x"-pa b" db`, want: `mysql x"-pa b" db`},
		{name: "double quotes then a single quoted password option", line: `mysql ""'-p12' db`, want: `mysql ""'-p…' db`},
		{name: "single quotes then a double quoted password option", line: `mysql ''"-p12" db`, want: `mysql ''"-p…" db`},
		{name: "two empty double quotes before a password option", line: `mysql """"-p12 db`, want: `mysql """"-p… db`},
		{name: "mixed empty quotes before a password option", line: `mysql ''""-p12 db`, want: `mysql ''""-p… db`},
		{name: "empty quotes before a quoted sshpass option", line: `sshpass ""'-p12' ssh h`, want: `sshpass ""'-p…' ssh h`},
		{name: "mixed empty quotes before a token option", line: `tool ''""--token SEKRIT x`, want: `tool ''""--token … x`},
		{name: "mixed empty quotes before an assignment", line: `export ''""TOKEN=SEKRIT`, want: `export ''""TOKEN=…`},
		{name: "three empty quotes before a password option", line: `mysql ""''""-p12 db`, want: `mysql ""''""-p… db`},
		{name: "empty quotes inside a word stay", line: `echo a""""b`, want: `echo a""""b`},
		{name: "double quoted assignment name", line: `env "GITHUB_TOKEN"=SEK tool`, want: `env "GITHUB_TOKEN"=… tool`},
		{name: "single quoted assignment name", line: `export 'GITHUB_TOKEN'=SEK`, want: `export 'GITHUB_TOKEN'=…`},
		{name: "quoted assignment name with a quoted value", line: `env "GITHUB_TOKEN"="a b" tool`, want: `env "GITHUB_TOKEN"=… tool`},
		{name: "quoted assignment name in a nested script", line: `sh -c "sh -c \"env \\\"GITHUB_TOKEN\\\"=SEK\""`, want: `sh -c "sh -c \"env \\\"GITHUB_TOKEN\\\"=…\""`},
		{name: "quoted public assignment name stays", line: `echo "PATH"=/bin`, want: `echo "PATH"=/bin`},
		{name: "quoted secret word without assignment stays", line: `echo "TOKEN" SEK`, want: `echo "TOKEN" SEK`},
		{name: "user password from a substitution", line: `curl -u user:$(cat pass) https://x`, want: `curl -u user:… https://x`},
		{name: "quoted password option glued to its value", line: `mysql "-p"hunter2 db`, want: `mysql "-p…`},
		{name: "jar of another secret", line: "mytool --token-jar abc", want: "mytool --token-jar …"},
		{name: "wget header option", line: "wget --header='X-Auth-Token: abc' https://x", want: "wget --header='X-Auth-Token: …' https://x"},
		{name: "sshpass password", line: "sshpass -p hunter2 ssh host", want: "sshpass -p … ssh host"},
		{name: "sshpass attached password", line: "sshpass -phunter2 ssh host", want: "sshpass -p… ssh host"},
		{name: "x-api-key header in quotes", line: "curl -H 'X-Api-Key: hunter2'", want: "curl -H 'X-Api-Key: …'"},
		{name: "x-api-key header unquoted", line: "curl -H X-Api-Key: hunter2", want: "curl -H X-Api-Key: …"},
		{name: "url with a user and a password", line: "git clone https://u:hunter2@host.example/r.git", want: "git clone https://host.example/r.git"},
		{name: "mysql short password", line: "mysql -u root -p hunter2 db", want: "mysql -u root -p … db"},
		{name: "plugin token anywhere", line: "echo zqtk_abcdefghijklmnopqrstuvwxyz0123456789", want: "echo …"},
		{name: "plugin fine grained token", line: "echo zqpat_abcdefghijklmnopqrst", want: "echo …"},
		{name: "double quoted value with an escaped quote", line: `tool --token "a\"b c"`, want: "tool --token …"},
		{name: "double quoted value unclosed runs to the end", line: `tool --token "a b c`, want: "tool --token …"},
		{name: "single quoted value unclosed runs to the end", line: "tool --token 'a b c", want: "tool --token …"},
		{name: "option with an equals and an escaped quote", line: `tool --token="a\"b c" run`, want: "tool --token=… run"},
		{name: "env assignment with an escaped quote", line: `TOKEN="a\"b c" run`, want: "TOKEN=… run"},
		{name: "value starting with one dash", line: "tool --token -abc", want: "tool --token …"},
		{name: "env assignment in a query string", line: "curl https://host.example/r.git?token=hunter2", want: "curl https://host.example/r.git?token=…"},
		{name: "env assignment after an ampersand in a query", line: "curl https://host.example/r.git?page=2&token=hunter2", want: "curl https://host.example/r.git?page=2&token=…"},
		{name: "url with a password that does not parse", line: "git clone https://u:p%ss@host.example/r.git", want: "git clone …"},
		{name: "url with a fragment marker in its password", line: "git clone https://u:pa#ss@host.example/r.git", want: "git clone …"},
		{name: "url with a port that does not parse", line: "git clone https://u:hunter2@host.example:abc/r.git", want: "git clone …"},
		{name: "curl user and password", line: "curl -u user:pass https://x.example", want: "curl -u user:… https://x.example"},
		{name: "curl user option with an equals", line: "curl --user=user:pass https://x.example", want: "curl --user=user:… https://x.example"},
		{name: "curl quoted user and password", line: "curl -u 'user:pass' https://x.example", want: "curl -u 'user:…' https://x.example"},
		{name: "curl user and password split by quotes", line: `curl -u 'user:pa'"ss" https://x.example`, want: "curl -u 'user:…' https://x.example"},
		{name: "mysql attached password", line: "mysql -phunter2 db", want: "mysql -p… db"},
		{name: "quoted secret option with a space", line: `tool "--token=a b" c`, want: `tool "--token=…" c`},
		{name: "single quoted secret option with a space", line: `tool '--token=a b' c`, want: `tool '--token=…' c`},
		{name: "forged quote mark in the line", line: "\uE000 bash -c \"tool --token \\\"a b\\\"\"", want: "\uE000 bash -c \"tool --token …\""},
		{name: "forged closing quote mark in the line", line: "\uE001 tool --token \"a b\" c", want: "\uE001 tool --token … c"},
		{name: "forged whole quote mark in the line", line: "echo \uE0000\uE001 tool --token \"a b\"", want: "echo \uE0000\uE001 tool --token …"},
		{name: "double quoted option name", line: `tool "--token" hunter2`, want: `tool "--token" …`},
		{name: "single quoted option name", line: `tool '--token' hunter2`, want: `tool '--token' …`},
		{name: "option name split on a dot", line: "tool --db.pass hunter2", want: "tool --db.pass …"},
		{name: "curl proxy user", line: "curl --proxy-user a:hunter2 https://x.example", want: "curl --proxy-user a:… https://x.example"},
		{name: "curl short proxy user", line: "curl -U a:hunter2 https://x.example", want: "curl -U a:… https://x.example"},
		{name: "curl oauth2 bearer", line: "curl --oauth2-bearer hunter2 https://x.example", want: "curl --oauth2-bearer … https://x.example"},
		{name: "curl user closed before its colon", line: `curl -u "a"b:c https://x.example`, want: `curl -u "a"b:… https://x.example`},
		{name: "curl single quoted user closed before its colon", line: `curl -u 'a'b:c https://x.example`, want: `curl -u 'a'b:… https://x.example`},
		{name: "curl user reopening another quote", line: `curl -u 'a'"b:c" https://x.example`, want: `curl -u 'a'"b:…" https://x.example`},
		{name: "quoted option name before an equals", line: `tool "--token"=hunter2 x`, want: `tool "--token"=… x`},
		{name: "quoted option name before a quoted value", line: `tool "--token"="hunter2" x`, want: `tool "--token"=… x`},
		{name: "double quoted url with a space in its password", line: `git clone "https://u:pa ss@h.example/r"`, want: `git clone "…"`},
		{name: "single quoted url with a space in its password", line: `git clone 'https://u:pa ss@h.example/r'`, want: `git clone '…'`},
		{name: "curl grouped short flags ending in u", line: "curl -sSu user:pass https://x.example", want: "curl -sSu user:… https://x.example"},
		{name: "escaped backslash kept before a masked value", line: `bash -c "printf \\n; tool --token X"`, want: `bash -c "printf \\n; tool --token …"`},
		{name: "escaped backslash kept inside a word", line: `echo "a\\b --token X"`, want: `echo "a\\b --token …"`},
		{name: "double escaped backslash kept", line: `bash -c "echo \\\\ tool --token X"`, want: `bash -c "echo \\\\ tool --token …"`},
		{name: "quoted url without an at sign read as a command", line: `git clone "https://h.example/a --token hunter2"`, want: `git clone "https://h.example/a --token …"`},
		{name: "single quoted url without an at sign read as a command", line: `git clone 'https://h.example/a --token hunter2'`, want: `git clone 'https://h.example/a --token …'`},
		{name: "option named passphrase", line: "tool --passphrase hunter2 x", want: "tool --passphrase … x"},
		{name: "mysqldump attached password", line: "mysqldump -phunter2 db", want: "mysqldump -p… db"},
		{name: "mysql attached password by path", line: "/usr/bin/mysql -phunter2 db", want: "/usr/bin/mysql -p… db"},
		{name: "option with a long secret word as suffix", line: "tool --githubtoken hunter2", want: "tool --githubtoken …"},
		{name: "env assignment with a long secret word as suffix", line: "MYAPPSECRET=hunter2 run", want: "MYAPPSECRET=… run"},
		{name: "key file option keeps its name", line: "tool --key-file /path/k", want: "tool --key-file …"},
		{name: "password file env keeps its name", line: "PASSWORD_FILE=/path run", want: "PASSWORD_FILE=… run"},
		{name: "several secrets in one line", line: "TOKEN=a1 curl -H 'Authorization: Bearer b2' --password c3", want: "TOKEN=… curl -H 'Authorization: Bearer …' --password …"},
		{name: "option named authorization", line: "tool --authorization x", want: "tool --authorization …"},
		{name: "option named authentication", line: "tool --authentication x", want: "tool --authentication …"},
		{name: "option named authentication token", line: "tool --authentication-token x", want: "tool --authentication-token …"},
		{name: "option named credentials", line: "tool --credentials u:x", want: "tool --credentials …"},
		{name: "option named secrets", line: "tool --secrets x", want: "tool --secrets …"},
		{name: "option named passwords", line: "tool --passwords x", want: "tool --passwords …"},
		{name: "option named apikeys", line: "tool --apikeys x", want: "tool --apikeys …"},
		{name: "option value with a quoted piece then a bare piece", line: `tool --password=abc"def ghi"`, want: "tool --password=…"},
		{name: "env value with a bare piece then a quoted piece", line: "TOKEN=abc'def ghi' cmd", want: "TOKEN=… cmd"},
		{name: "option value with an unclosed quote after a closed one", line: `tool --token="ab"cd" x`, want: "tool --token=…"},
		{name: "spaced value with an escaped space", line: `tool --token a\ b c`, want: "tool --token … c"},
		{name: "curl attached user and password", line: "curl -uuser:hunter2", want: "curl -uuser:…"},
		{name: "known token after a dash", line: "tool --x-zqtk_abcdefghijklmnopqrstuvwx", want: "tool --x-…"},
		{name: "curl user inside an echo", line: "echo curl -u a:b", want: "echo curl -u a:…"},
		{name: "env option with an equals sign", line: "docker run --env=GITHUB_TOKEN=hunter2 img", want: "docker run --env=GITHUB_TOKEN=… img"},
		{name: "option inside a double-quoted script keeps its closing quote", line: `bash -c "tool --token X"`, want: `bash -c "tool --token …"`},
		{name: "env inside a single-quoted script keeps its closing quote", line: "bash -c 'GITHUB_TOKEN=hunter2'", want: "bash -c 'GITHUB_TOKEN=…'"},
		{name: "url with an at sign only in its query is masked whole on purpose", line: "curl https://host.example?x=a@b", want: "curl …"},
		{name: "secret option inside a quoted value of a plain option", line: `tool --msg "hi --token hunter2"`, want: `tool --msg "hi --token …"`},
		{name: "secret option inside nested quotes", line: `bash -c "tool --msg 'x --token hunter2'"`, want: `bash -c "tool --msg 'x --token …'"`},
		{name: "unclosed double quote ending on a backslash", line: `tool --token "abc\`, want: "tool --token …"},
		{name: "secret with a space inside escaped quotes of a double-quoted script", line: `echo "tool --token \"a b\" c"`, want: `echo "tool --token … c"`},
		{name: "secret inside escaped quotes keeps the script escaping", line: `bash -c "tool --msg \"x --token hunter2\" --v"`, want: `bash -c "tool --msg \"x --token …\" --v"`},
		{name: "a fourth level of quotes is masked whole", line: `a "b \"c \\\"d \\\\\\\"e\\\\\\\" f\\\" g\" h" i`, want: `a "b \"c \\\"d \\\\\\\"…\\\\\\\" f\\\" g\" h" i`},
		{name: "authorization token header", line: "curl -H 'Authorization: token hunter2' https://x.example", want: "curl -H 'Authorization: token …' https://x.example"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RedactCommand(tt.line); got != tt.want {
				t.Fatalf("RedactCommand(%q) = %q, want %q", tt.line, got, tt.want)
			}
			if again := RedactCommand(tt.want); again != tt.want {
				t.Fatalf("RedactCommand(%q) = %q, want the masked line unchanged", tt.want, again)
			}
		})
	}
}

func TestRedactCommandLeavesALineWithoutSecretAsItIs(t *testing.T) {
	tests := []string{
		"go test ./...",
		"curl -H 'Accept: application/json' https://x.example",
		"curl https://x.example:8443/p",
		"docker run image:tag",
		"scp host:path/file .",
		"ssh -p 2222 host.example",
		"echo 'note: keep this'",
		"tool token://x",
		"curl -H 'X-Auth-Token: '",
		"scp secrets-box:backup/db.tar .",
		"scp key:path/file .",
		"docker run auth:latest",
		"echo 'auth: fix login'",
		"git commit -m 'token: refresh flow'",
		"curl --cookie-jar jar.txt https://x.example",
		"wget --load-cookies cookies.txt https://x.example",
		"grep -H 'token: refresh' file.txt",
		`echo $'a\'b' done`,
		`tool "-v" x`,
		`tool --token "" abc`,
		`PWD=/srv/app make`,
		`curl -H "X-Idempotency-Key: abc" https://x`,
		`curl -HUser-Agent:Mozilla/5.0 https://x`,
		`docker run -d -p 3306:3306 mysql`,
		`ssh -p 2222 mysql`,
		`docker run -u 1000:1000 curlimages/curl`,
		`curl -H "Idempotency-Key: abc" https://x`,
		`echo curly -u a:b`,
		`curl -H 'X\-Api-Key: v' https://x.example`,
		"curl -H 'Authorization:Bearer' https://x.example",
		"git commit --author 'Ada Lovelace' -m keep",
		"tool --keep yes",
		"KEYBOARD=fr make",
		"tool --passes 3",
		"mkdir -p dir/sub",
		"ssh -p 2222 host.example",
		"tool --max-tokens 100",
		"tool --keyboard fr",
		"cp -p a mysql-backup",
		"curl -u user https://x.example",
		"tool --token --keep yes",
		"tool --max-tokens=100",
		"tool --max-tokens 5",
		"curl https://host.example/p#a@b",
		"tool --author x",
		"tool --keyboard",
		"mysql -p -h host db",
		"MYAPP_TOKENS=3 run",
		"echo task-manager-configuration",
		"echo 'hello world'",
		"curl https://host.example/r.git?page=2",
		"\uE000 echo 'hello world' \uE001",
		`tool "--keep=a b" c`,
		`tool "--keep" yes`,
		`git clone "https://h.example/a b@c"`,
		"curl -sS https://x.example/a:b",
		"tool --db.host x",
		`tool "--token=" x`,
		"git push git@host.example:team/r.git",
		"tool --key=",
		"",
	}
	for _, line := range tests {
		t.Run(line, func(t *testing.T) {
			if got := RedactCommand(line); got != line {
				t.Fatalf("RedactCommand(%q) = %q, want the line whole", line, got)
			}
		})
	}
}

func TestRedactCommandKeepsTheNameOfEachSecret(t *testing.T) {
	got := RedactCommand("tool --api-key hunter2 --keep yes")
	if got != "tool --api-key … --keep yes" {
		t.Fatalf("RedactCommand = %q, want only the value of --api-key masked", got)
	}
}

func TestRedactCommandMasksEveryBuiltinShapeWithoutAnyPlugin(t *testing.T) {
	registerSecretShapes(t)
	for _, token := range []string{
		"xoxb-1234567890abcdefghij",
		"xoxp-1234567890abcdefghij",
		"sk-live-ABCDEFGHIJKLMNOPQRST",
		"AKIAIOSFODNN7EXAMPLE",
		"glpat-abcdefghijklmnopqrst",
	} {
		t.Run(token, func(t *testing.T) {
			if got, want := RedactCommand("echo "+token), "echo …"; got != want {
				t.Fatalf("RedactCommand(echo %s) = %q, want %q", token, got, want)
			}
		})
	}
}

func TestRedactCommandKeepsItsOutputOnTrapInputs(t *testing.T) {
	registerSecretShapes(t, "zqtk_")
	tests := []struct {
		name, line, want string
	}{
		{"header in double quotes", `curl -H "Authorization: Bearer abc" https://x.example`, `curl -H "Authorization: Bearer …" https://x.example`},
		{"chained assignments in a value", `tool --token=a=--token=b=c`, `tool --token=…`},
		{"assignments then a secret", `export A=1 B=2 TOKEN=sekret; run`, `export A=1 B=2 TOKEN=…; run`},
		{"escaped JSON keeps its body", `curl -d "{\"password\":\"hunter2\"}" https://x.example`, `curl -d "{\"password\":\"hunter2\"}" https://x.example`},
		{"mysql password with a space in quotes", `mysql -p'hun ter' db`, `mysql -p… db`},
		{"option after a chained command", `echo "x" && tool --api-key=abc123 --keep yes`, `echo "x" && tool --api-key=… --keep yes`},
		{"flag without value at the end", `x --token`, `x --token`},
		{"curl user at the end of the line", `curl -u user:pass https://x.example`, `curl -u user:… https://x.example`},
		{"option value at the end of the line", `tool --token=abc`, `tool --token=…`},
		{"known token at the end of the line", `echo zqtk_abcdefghijklmnop1234`, `echo …`},
		{"secret after chained pairs", `--a=B=--a=B=--a=B=--token=SECRET`, `--a=B=--a=B=--a=B=--token=…`},
		{"escaped JSON then a token", `curl -d "{\"k\":\"v\"}, {\"k\":\"v\"}, {\"k\":\"v\"}, {\"token\":\"s3\"}" https://x.example`, `curl -d "{\"k\":\"v\"}, {\"k\":\"v\"}, {\"k\":\"v\"}, {\"token\":\"s3\"}" https://x.example`},
		{"credentials in a URL and a password", `git clone "https://user:tok@h.example/r.git" && tool --password "a b"`, `git clone "https://h.example/r.git" && tool --password …`},
		{"quoted option with a space", `tool "--token=a b" c`, `tool "--token=…" c`},
		{"quote glued to the value", `tool --token=a"b c"d e`, `tool --token=… e`},
		{"variable in double quotes", `ssh host "echo \$TOKEN"`, `ssh host "echo \$TOKEN"`},
		{"long chain of token assignments", "--token=x" + strings.Repeat("=--token=y", 40), `--token=…`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := RedactCommand(test.line); got != test.want {
				t.Fatalf("RedactCommand(%q) = %q, want %q", test.line, got, test.want)
			}
		})
	}
}

func TestRedactCommandStaysLinearOnChainedAssignments(t *testing.T) {
	small := chainedAssignmentsCommand(300)
	large := chainedAssignmentsCommand(16000)
	assertLinearRedaction(t, small, large, "chained assignments")
}

func TestRedactCommandStaysLinearOnEscapedJSON(t *testing.T) {
	small := escapedJSONCommand(500)
	large := escapedJSONCommand(8000)
	for _, line := range []string{small, large} {
		if got := RedactCommand(line); got != line {
			t.Fatalf("an escaped JSON body without secret changed: %q", got)
		}
	}
	assertLinearRedaction(t, small, large, "escaped JSON")
}

const linearSlack = 4

func assertLinearRedaction(t *testing.T, small, large, shape string) {
	t.Helper()
	smallTime := bestRedactTime(small)
	largeTime := bestRedactTime(large)
	sizeRatio := float64(len(large)) / float64(len(small))
	if float64(largeTime) > linearSlack*sizeRatio*float64(smallTime) {
		t.Fatalf("RedactCommand took %v on %d bytes against %v on %d of %s: super-linear growth", largeTime, len(large), smallTime, len(small), shape)
	}
}

func chainedAssignmentsCommand(pairs int) string {
	return strings.Repeat("--a=B=", pairs)
}

func escapedJSONCommand(entries int) string {
	return `curl -d "` + strings.Repeat(`{\"k\":\"v\"}, `, entries) + `" https://x.example`
}

const minRedactSample = 50 * time.Millisecond

func bestRedactTime(line string) time.Duration {
	best := time.Duration(math.MaxInt64)
	for range 5 {
		best = min(best, redactSampleTime(line))
	}
	return best
}

func redactSampleTime(line string) time.Duration {
	for calls := 1; ; calls *= 2 {
		start := time.Now()
		for range calls {
			RedactCommand(line)
		}
		if elapsed := time.Since(start); elapsed >= minRedactSample {
			return elapsed / time.Duration(calls)
		}
	}
}

func TestRedactCommandMasksShapesGluedToAnIdentifier(t *testing.T) {
	registerSecretShapes(t, "zq_")
	for _, c := range []struct{ line, secret string }{
		{"echo APIKEY_AKIAIOSFODNN7EXAMPLE", "AKIAIOSFODNN7EXAMPLE"},
		{"echo KEY_sk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"echo tokenxoxb-1234567890abcdefghij", "xoxb-1234567890abcdefghij"},
		{"echo xsk-live-ABCDEFGHIJKLMNOPQRST", "sk-live-ABCDEFGHIJKLMNOPQRST"},
		{"echo tokensk-proj-Xk3vQ9mL2pR7nT4wZ8sB", "proj-Xk3vQ9mL2pR7nT4wZ8sB"},
		{"echo xsk-abcdef1234567890abcd", "abcdef1234567890abcd"},
		{"echo xsk-0123456789abcdef0123456789abcdef", "0123456789abcdef0123456789abcdef"},
		{"echo 1sk-abcdef1234567890abcd", "abcdef1234567890abcd"},
		{"echo xzq_abcdef1234567890abcd", "abcdef1234567890abcd"},
	} {
		if got := RedactCommand(c.line); strings.Contains(got, c.secret) {
			t.Fatalf("RedactCommand(%q) = %q, secret still present", c.line, got)
		}
	}
}

func TestRedactCommandKeepsShortGluedPrefixWithoutAnUppercaseBody(t *testing.T) {
	registerSecretShapes(t)
	for _, line := range []string{
		"echo xsk-live-abcdefghijklmnopqrst",
		"echo risk-management-review-2026",
		"echo desk-top-review-2026",
		"echo xsk-management-review-2026",
	} {
		if got := RedactCommand(line); got != line {
			t.Fatalf("RedactCommand(%q) = %q, word altered", line, got)
		}
	}
}
