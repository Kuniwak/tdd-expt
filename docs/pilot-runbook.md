# 予備実験の手順

計画 3.3 の予備実験を、ハーネスで実行する手順。
仮定は `harness-assumptions.md`（とくに A20）と `assumptions-goal2.md` にある。
コマンドは bash で動かす（`bash` を起動してから打つ）。zsh は `recs=$(...)` の後の `$recs` を語に分けず、記録のパスの一覧を 1 つの引数として渡すので、道具が記録を見つけられない。

## 準備（1 回だけ）

1. Docker Desktop のメモリの上限は、試運転と較正で確かめた約 7.9 GB のままにし（G44）、Docker Desktop を再起動する。`docker info --format '{{.MemTotal}}'` が凍結の記録の値（8319705088）と同じことを確かめる。
2. イメージを作る：`harness/env/build.sh`（エージェント）と `docker build -t tdd-expt-analysis:latest analysis/image`（解析）。
3. オラクルを用意する：`harness/oracle/setup.sh`
4. 単体テストと結合テストを通す：`cd harness && go test ./...`
5. 標本を前もって作る（組 1〜14、段階 1〜5、各段階 10 回分。組 11〜14 は欠測を補う組の分、G33）。前の生成器の版で作った `runs/samples` が残っていれば、先に前の版の名前を付けた別名に移す（`pregen` は前の版の標本を見つけると止まる）。前の版は、標本の `Generator` の値（`python3 -I -c "import json,sys;print(json.load(open(sys.argv[1]))['Generator'])" ../runs/samples/pair1/01-000.json`）である。2026-11-22.2 の版なら次のとおり。
   `mv ../runs/samples ../runs/samples-2026-11-22.2`
   `go run ./cmd/pregen -dir ../runs/samples -first-pair 1 -last-pair 14 -last-stage 5 -scorings 10 -phase pilot`
6. 故障注入テストを動かす（`freeze-procedure.md` 3 章）：`bash scripts/fault-inject.sh ../runs/faults-6 <トークンのファイル> | tee ../runs/faults-6.txt`。すべてのシナリオが PASS であることを確かめる。故障注入テストと次の試運転を予備実験 b より先に置くのは、ハーネスの故障で b の試行を無駄にしないためである。
7. 連続 10 試行の試運転を動かす：`caffeinate -dims scripts/pairs.sh shakedown 1 5 ../runs/shakedown/batch12 <トークンのファイル>`。5 組のどの attempt にもハーネス側の故障がなく、健全性チェックに合格すること（`pairs.log` が、組 1〜5 の `attempt 1` の 5 行と、その前の `host versions not compared` の 5 行（予備実験 b の前の固定より前なので比べない。G137。予備実験 b の前の固定の後のやり直しでは、`host versions not compared` の行はない）だけで、どの行の `faults=[...]` にも `harness` がなく `health=ok` であり、`done.txt` が 5 行で `missing.txt` が空であること）、各 attempt の `groups.tsv` のモードが 600 であること（`stat -f %Lp ../runs/shakedown/batch12/pair*/attempt*/groups.tsv | sort -u` が 600 だけを出す。中身は開かない）を確かめる。その記録で、試行の後のツール（「受け入れた組が 5 組（と 10 組）になった後の判定」と「すべての試行の後の計測」の節のコマンドの `../runs/pilot` を `../runs/shakedown/batch12` に替えたもの。`cmd/testability` は 1 試行の段階 3 だけ）が最後まで動くことを確かめる（`cmd/testability` は、標準エラーに `failed with an error` の行が出ないことも確かめる。G118）。出力の値は見ない。
   やり直しの後に受け入れた組は、合格に数えない（G98）。1 つの attempt でもハーネス側の故障か健全性チェックの失敗があれば、「ハーネスの故障を盲検のまま調べる」の節の形で理由を調べ、ハーネスの欠陥なら TDD で直し、新しいディレクトリ（`batch13` など）で試運転を初めからやり直す。
   試行の後のツールは、群ごとの値を見ない形で動かす。`cmd/delta` は群ごとの φ と Δ を出すので、`go run ./cmd/delta ../runs/shakedown/batch12 > /dev/null; echo "delta: $?"` のように標準出力を捨て、終了コードだけを見る。`cmd/delta` が書く `batch12/gate.json` も開かない。ほかの道具の標準出力も、`mkdir -p ../runs/shakedown/batch12-out` の後に `go run ./cmd/observe ../runs/shakedown/batch12 > ../runs/shakedown/batch12-out/observe.txt; echo "observe: $?"` のように道具ごとのファイルに送り、そのファイルは開かず、終了コードだけを見る（`cmd/dataset` は判定の節のとおり `../runs/shakedown/batch12/cost.tsv` に送り、開かない）。両群をまとめた出力の道具も同じ形にそろえるのは、どの道具が群ごとの値を出しうるかを一つずつ確かめなくて済むためである（G99）。標準エラーは、群のラベルのない進み具合とエラーだけなので見てよい。下の「試運転の記録での読んだ割合と TypeScript の印」の節で見てよいとした出力（`read-ranges.jq` の 2 つの数、`run_reading.R` の `rows:` の行、所要時間）は、その節のとおりに見る。
   あわせて、読んだ割合の道具と TypeScript の印の道具を、この記録で確かめる（G85、G86）。下の「試運転の記録での読んだ割合と TypeScript の印」の節の手順で行う。
   試運転の後に、自動要約の出来事の形を確かめ、テストのフィクスチャにする（G86）。下の「自動要約の出来事の形の確認」の節の手順で行う。
8. 段階を削った列を、本物のエージェントで 1 試行だけ動かす（DR-109 の決定 1、G79、G82）。試運転は段階 3 までで段階 42 に届かず、削った後のモードと削除の段階は、偽の被験者の結合テストでしか通していないためである。下の「段階を削った列の実物の試行」の節の手順で行う。
   あわせて、本実験の経路（`-phase main`、`caps.json` の上限、ターンの途中のトークンの上限、待ちの予算、`pairs.sh main`）を、本物のエージェントで 1 組だけ通す。この経路も偽の被験者でしか通していないためである。段階 2 の最初のターンの途中でトークンの上限に当たる合成の `caps.json` を使い、段階 1 と段階 2 の最初のターンだけを動かす。下の「本実験の経路の実物の組」の節の手順で行う。
9. 予備実験 b の前に、計画とハーネスの sha256 と、オラクルのホストの版の行（`go run ./cmd/hostversions` の出力）を `docs/freeze.md` に記録し、そのコミットに `pre-pilot-b` のタグを付ける（`freeze-procedure.md` 4 章の「予備実験 b の前の固定」）。この記録の後は、`pairs.sh` がホストの版をこの行と比べる（G136、G137）。そのタグから凍結までのハーネス、解析、計画の差分は、ハーネスの故障の修正に限り、そのコミットと理由を `freeze.md` に書く（G121）。
   記録の前に、オラクルが使うホストの Node、JDK、Ruby が更新されないようにする（G41、G143）。このホストでは、Node は Homebrew の formula の `node`、JDK は Homebrew の cask の `temurin`（`/usr/bin/java` が `/Library/Java/JavaVirtualMachines/temurin-27.jdk` を使う）、Ruby は Homebrew の外の rbenv（`~/.rbenv`）が `~/.rbenv/version` で選ぶ版である。次を bash で動かす。
   ```sh
   brew pin node && brew pin --cask temurin          # brew upgrade で上げない
   brew list --pinned; brew list --pinned --cask     # node と temurin が出る
   printf 'export HOMEBREW_NO_AUTO_UPDATE=1\nexport HOMEBREW_NO_INSTALL_UPGRADE=1\n' >> ~/.zprofile   # brew の自動の update と、install による上げを止める（新しいシェルから効く）
   ```
   Ruby は、本実験の最後の組が終わるまで `rbenv global`、`rbenv local`、`rbenv install` を動かさず、リポジトリに `.ruby-version` を置かず、`RBENV_VERSION` を設定しない。`brew unpin` も、それまで動かさない。そのうえで `go run ./cmd/hostversions` の行を書く。
   そのうえで、予備実験 b（DR-104）を、凍結の前に `pilot-b-plan.md` 11 節の手順で動かし、8 節の規則で判定を得る。`pilot-b.sh` はホストの版を比べないので、`pilot-b.sh` を動かす前（止まった後に動かし直す前も）と、すべての試行が終わった後に、`go run ./cmd/hostversions -check ../docs/freeze.md` を手で動かす（G147）。何も出さずに 0 で終われば、版は `freeze.md` の最後の版と同じである。動かす前に違えば（`host versions differ` の行が出て 1 で終わる）、版を戻して同じ確かめが通るまで `pilot-b.sh` を動かさない。戻せなければ「本実験の開始」の節の手順で新しい版を追記し、`-check` が 0 で終わってから動かす（DR-121 の追記）。終わった後に違えば、違う道具の名前を利用者に伝え、そのことを b の判定に注記する。次の実行（凍結）の前に版を戻し、戻せなければ「本実験の開始」の節の手順で新しい版を追記する（DR-121 の追記）。`cmd/pilotb` は、段階 11 で打ち切られた試行を最上位の同順位とし、中央値では無限大とする（DR-108 の追記の 1、G57 への追記、`pilot-b-plan.md` 8.2 節）。b で差が見えなくても、題材は変えず、今の題材のまま予備実験 a に進み、限界として書く（`pilot-b-plan.md` 8.4 節、DR-115 の決定 3）。
   段階 42 の上限の 3 倍の安全網（計画 1.11 の手順 5）は、本実験に残す（DR-108 の追記の 2）。`cmd/caps` は 3 倍を掛けた上限を出す。
10. 確認と凍結（R13）：`docs/freeze-procedure.md` を済ませる。標本の sha256 を記録するので、手順 5 の後に行う。凍結の後にイメージを作り直さない（G41）。
11. 凍結したコミットで動かす：`git checkout pilot-freeze`（`runs/` は git の外にあるので、標本はそのまま残る）。凍結の後にハーネスの故障を直したら、`docs/freeze.md` の最後に書かれたコミットで動かす。

### 試運転の記録での読んだ割合と TypeScript の印（準備の手順 7）

```sh
recs=$(bash scripts/accepted.sh ../runs/shakedown/batch12)
time go run ./cmd/replay -harness . $recs           # 各記録に replay.jsonl と replay-summary.json（TypeScript の印）を書く
time go run ./cmd/reading ../runs/shakedown/batch12  # 各記録に reading.tsv を書く
for r in $recs; do jq -s -r -f scripts/read-ranges.jq "$r/transcript.jsonl"; done | awk '{n += $1; ok += $2} END {print n, ok}'
cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest \
  Rscript run_reading.R /runs/shakedown/batch12 /runs/shakedown/batch12-reading pooled && cd harness
```

- `read-ranges.jq` は、記録ごとに、主のエージェントの答えのあった Read の呼び出しの数と、そのうち `reading` が仮定した範囲（offset の行から最大 limit 行。limit がなければ 2000 行）の行番号が結果に表示された数を出す。awk で両群をまとめた 2 つの数だけを出す。2 つが等しければ、Read の範囲の仮定は実物と合っている。違えば、`reading.Seen.Read` の仮定が実物と合わないので、利用者に伝え、直してから進む。中身と行番号は出さない。
- `cmd/reading` と `run_reading.R` は、最後まで動くことと、`run_reading.R` の `rows:` の行（行の数と組の数）と所要時間だけを見る。`batch12-reading/` の表は開かない。`cmd/reading` が組ごとに出す「スナップショットのない記録の数」の行は見てよい。
- `cmd/replay` は、最後まで動くことと所要時間だけを見る。`replay-summary.json` は開かない（本実験の `run_primary.R` が `runs=` で読み、TypeScript の印の付いた組を除いた感度分析を出す。計画 3.6）。`cmd/replay` は、先に `cmd/compliance` が動いていれば、test-first の出来事の窓の中の red も `replay-summary.json` の `red` に書く（計画 2.6、G87-2）。予備実験と本実験では、どちらも `cmd/compliance` の後に `cmd/replay` を動かす。

### 自動要約の出来事の形の確認（準備の手順 7 の後半）

`cmd/observe`、`cmd/compliance`、`cmd/reading` は、自動要約を「`type` が `system` で `subtype` に `compact` を含む出来事」として数える（G25）。この形は、文書と手で作ったテストでしか確かめていない。試行に使うイメージの Claude Code で、短いセッションに自動要約を起こし、出来事の形を確かめて、テストのフィクスチャにする。予備実験の記録ではないので、値を見てよい。

```sh
mkdir -p ../runs/compact-check
CLAUDE_CODE_OAUTH_TOKEN=$(cat <トークンのファイル>) docker run --rm -e CLAUDE_CODE_OAUTH_TOKEN \
  -e CLAUDE_CODE_AUTO_COMPACT_WINDOW=100000 -e CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=30 --entrypoint sh tdd-expt-agent:latest -c \
  'cd "$HOME" && seq 1 10000 > big.txt && claude --strict-mcp-config -p --output-format stream-json --verbose --include-partial-messages --model claude-opus-5-5 --dangerously-skip-permissions -- "Read big.txt with the Read tool in chunks of 2000 lines (offset 1, 2001, 4001, 6001, 8001), one call at a time, then reply with its last line."' \
  > ../runs/compact-check/stream.jsonl
jq -c 'select(.type == "system") | [.subtype, .compact_metadata.trigger, .parent_tool_use_id]' ../runs/compact-check/stream.jsonl | sort | uniq -c
```

トークンは環境変数で渡し、コマンドの引数に出さない。自動要約の窓を 10 万トークン（下限）に、発火の割合を 30% にして、約 3 万トークンで要約が起きるようにする（Claude Code の文書の `CLAUDE_CODE_AUTO_COMPACT_WINDOW` と `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE`）。1 回の Read は約 1.5 万トークンなので、5 回の Read の間に 1 回以上起きる見込みである。利用枠は数ドル分を見込む。

- 最後の行の出力に `["compact_boundary","auto",null]` があれば、文書のとおりの形である。次のコマンドでフィクスチャにし、テストが SKIP ではなく PASS になることを確かめて、コミットする。
  ```sh
  mkdir -p cmd/observe/testdata
  jq -c 'if .type == "assistant" then {type, parent_tool_use_id, message: {id: .message.id, usage: .message.usage}} elif .type == "system" then . elif .type == "result" then {type, subtype} else empty end' \
    ../runs/compact-check/stream.jsonl > cmd/observe/testdata/compact-auto.jsonl
  go test -v -run TestScanTranscript_shouldCountTheCapturedAutomaticCompaction ./cmd/observe
  ```
  フィクスチャには、出来事の種類、usage、system の出来事だけを残し、文面を落とす。テストは、`cmd/observe` と `compliance.Compactions`（`cmd/compliance` が使う）が同じ数の要約を数え、要約の後に文脈が説明なく半分未満に落ちないことを確かめる。
- `compact_boundary` が出ず、別の `subtype` の出来事が要約を示すなら、テストは落ちる。凍結の前に、3 つの道具の数え方をその形に合わせて TDD で直し、テストを通してから進む。
- 要約の出来事が 1 つも出ないとき（窓や割合の環境変数が効かなかったとき）は、形を確かめられなかったこととして利用者に伝える。凍結の後は、`cmd/observe` が、要約の出来事なしに主のエージェントの文脈が最大の半分未満に落ちた回数と、ほかの `system` の `subtype` を注記に出す（G86）。予備実験で `automatic compactions: 0` に注記が付いたら、「0 件」ではなく「形が違って数えられない」おそれがあるので、利用者に伝える。
  この場合も、凍結に進む。フィクスチャは置かず、テストは SKIP のままにする。形を確かめられなくても、凍結の後に `cmd/observe` の注記で形の違いに気づけるためである（G86 への追記）。

### 段階を削った列の実物の試行（準備の手順 8）

予備実験 b と同じ `-phase pilot-b` で、較正の 1 試行の段階 31 の終わりのコードを出発点にし、TypeScript を削った列（段階 1〜32、42、43）の段階 32、42、43 を、新しいセッションで 1 試行だけ動かす（G82）。

```sh
mkdir -p ../runs/cut-check
python3 -I scripts/measure42-starts.py check ../runs/calibration/pair201/attempt1 31   # 「both trials have a usable start」を出す
python3 -I scripts/measure42-starts.py make ../runs/calibration/pair201/attempt1 ../runs/cut-check/starts 31
printf '# cut: typescript (formal-plan.md 3.4)\n%s 42 43\n' "$(seq -s ' ' 1 32)" > ../runs/cut-check/stage-plan.txt
go run ./cmd/runtrial -type c -phase pilot-b -stage-plan ../runs/cut-check/stage-plan.txt -record /nonexistent -token-file /dev/null
# 上の行が「-phase pilot-b needs -start-dir」で止まれば、段階の列は計画 3.4 の削り方として読めている
caffeinate -dims scripts/pilot-b.sh ../runs/cut-check <トークンのファイル> 32 43 1 c S1=../runs/cut-check/starts/S1
```

`pilot-b.sh` は、実行のディレクトリに `stage-plan.txt` があれば、それを `-stage-plan` で試行に渡す。標本は前もって作らず、採点のときに引く（予備実験 b と同じ）。出発点は、`measure42-starts.py` が 2 試行を乱数で `S1` と `S2` に写したうちの `S1` で、どちらの群の試行かは表示しない（較正の試行は予備実験の記録ではないが、`stage42-measurement-plan.md` と同じく伏せておく）。
利用枠は、較正の段階 32、42、43 のおよそ 1 試行分（段階 42 で差し戻しが 100 回に達しても約 80 ドル、Ultra の 7 日間の枠の約 5%）を見込む。

終わったら、次を確かめる。この記録は予備実験 a の群の記録ではないので、値を見てよい。
- `../runs/cut-check/pilot-b.log` の行が `none` か `agent` で始まり、`health=ok` であること（ハーネス側の故障がないこと）。
- 記録の段階の列が上の列であること：`cat ../runs/cut-check/rep1/S1/attempt*/stage-plan.txt`。
- 段階 42 と 43 で採点されたこと：`ls -d ../runs/cut-check/rep1/S1/attempt1/scoring/42-* | wc -l` と `ls -d ../runs/cut-check/rep1/S1/attempt1/scoring/43-* | wc -l` がともに 1 以上であること。
- 試行の後のツールが、この記録で最後まで動くこと：`go run ./cmd/metrics -harness . ../runs/cut-check/rep1/S1/attempt1`、`go run ./cmd/subjecttests -harness . ../runs/cut-check/rep1/S1/attempt1`、`go run ./cmd/overfit -harness . ../runs/cut-check/rep1/S1/attempt1`。

段階 42 か 43 に届く前に上限（稼働 8 時間、1 段階の差し戻し 100 回）で打ち切られたら、届かなかった段階を確かめられなかったこととして利用者に伝える。上限を広げてやり直すかは利用者が決める。
JSDuck も削る列（段階 1〜28、42）を確かめるときは、上の 31 を 27 に、列を `printf '# cut: typescript+jsduck (formal-plan.md 3.4)\n%s 42\n' "$(seq -s ' ' 1 28)"` に、段階を `28 42` に替える。

### 本実験の経路の実物の組（準備の手順 8 の後半）

`cmd/caps -synthetic` の合成の上限（段階 1 は 100 ドルと 10 時間、段階 2 からはどの段階もトークンが 0.001 セント、時間が 1 時間以上）で、`-phase main` の組を 1 組だけ動かす。両試行は段階 1 を終え、段階 2 の最初のターンの途中で、最初の API の呼び出しのトークンで上限に当たって打ち切られる見込みである。時間の上限を大きくするのは、Claude Code が起動して最初の呼び出しをするまでに時間の上限で止まらないためである（止まるとセッションがなく、ハーネスの故障になる。G114）。組の番号は 5001 とし、予備実験 a（1〜14）、較正（201）、本実験（1001 以降）、予備実験 b（3001 以降）、段階 42 の測定（4001）と重ねない。段階の列は全段階で、`runs/main-check/` に置く。

```sh
mkdir -p ../runs/main-check
go run ./cmd/caps -synthetic > ../runs/main-check/caps.json
printf '# cut: none (formal-plan.md 3.4)\n%s\n' "$(seq -s ' ' 1 43)" > ../runs/main-check/stage-plan.txt
go run ./cmd/pregen -dir ../runs/main-check/samples -first-pair 5001 -last-pair 5001 -last-stage 2 -scorings 10 -phase main -stage-plan ../runs/main-check/stage-plan.txt
caffeinate -dims scripts/pairs.sh main 5001 5001 ../runs/main-check <トークンのファイル> ../runs/main-check/samples ../runs/main-check/caps.json > /dev/null; echo "pairs: $?"
cat ../runs/main-check/pairs.log ../runs/main-check/done.txt ../runs/main-check/missing.txt
for r in $(bash scripts/records.sh ../runs/main-check/pair5001/attempt1); do go run ./cmd/classify "$r"; done | sort | uniq -c
```

この組は両群の記録なので、予備実験と同じ盲検の規則に従う（`runs/main-check/pair5001/` の下は開かない。最上位で開いてよいファイルは盲検の規則の一覧にある）。`pairs.sh` の標準出力は捨て、終了コードと、群のラベルのない次のものだけを見る。
- `pairs: 0` が出ること。
- `pairs.log` が、`pair 5001: host versions not compared` で始まる 1 行（予備実験 b の前の固定より前なので `freeze.md` がない。G137。予備実験 b の前の固定の後のやり直しでは、`host versions not compared` の行はない）と `pair 5001 attempt 1: faults=[agent agent ] health=ok` の 1 行だけで、`done.txt` が 1 行、`missing.txt` が空であること。
- `cmd/classify` の行が `2 agent truncated at a turn stopped at the token cap` の 1 行だけであること（両試行がターンの途中でトークンの上限に当たって打ち切られ、どちらの行がどちらの群かは並べ替えと `uniq -c` で分からない。G123）。

`attempt 2` の行があるか、`harness` か `health=fail` が出たら、ハーネスの欠陥として、「ハーネスの故障を盲検のまま調べる」の節の形で理由を調べ、TDD で直してから新しいディレクトリ（`runs/main-check2` など）でやり直す。`agent truncated`（ターンの後の判定での打ち切り）や `agent truncated while resending a turn that ended with an error`（送り直しの途中か、ターンを止めずに待ちの予算が尽きた打ち切り）、`agent truncated at a turn whose API retries used up the wait budget`（ターンの中の API の再試行で待ちの予算が尽きた打ち切り。G117、G134）の行、`none` の行（打ち切られずに終わった）が出たら、ターンの途中のトークンの上限が働かなかったおそれがあるので、利用者に伝える。
利用枠は、予備実験の段階 1 の 2 試行分と、段階 2 の 2 つのターンの最初の部分を見込む。


## 盲検の規則（計画 3.1）

予備実験では、群ごとの結果（コスト、設計の指標、テストのしやすさ）を見ない。見てよいのは、`cmd/delta` の出力（群ごとの実施率 φ、Δ、判定。計画 3.1 が許す遵守の量）、両群をまとめた量、ハーネスの健全さに関わる量だけである。
本実験でも、最後の組が終わるまで、この節の規則に同じく従う（計画 3.1、DR-116 の決定 3）。`runs/pilot` を `runs/main` に読み替える。本実験の間は `cmd/delta` を動かさないので、見てよいのは両群をまとめた量とハーネスの健全さに関わる量だけである。盲検を解くのは、「本実験の後の計測と解析」の節からである。
次を守る（破れの記録は `docs/blinding-log.md` にある）。
- 群は、ハーネスが起こすどのプロセスの引数と環境変数にも出ない（DR-109 の決定 2、G78）。組の 2 つの記録は乱数の名前（16 進の 12 桁）を持ち、名前と群の対応は試行ごとの `groups.tsv`（所有者だけが読める）にある。`runtrial` はそこから自分の群を読み、試行の後のツールのうち群を読むのは解析と判定（`cmd/dataset`、`cmd/delta`、`analysis/`）だけである。依頼文と差し戻しの文は `docker exec` の引数に出るが、群を含まない（両群で同じ依頼文で、TDD の指示は `CLAUDE.md` のファイルにある。G78 への追記）。
- `groups.tsv` を開かない（`cat`、`less`、エディタ、`grep` で中身を出さない）。記録の名前と群の対応が分かるからである。
- それでも、試行が動いている間のプロセスの確認は、`pgrep -f "phase pilot" | wc -l` で件数だけを見る。引数を表示しない。
- 記録を確かめるときは、T と C の順を混ぜ、群のラベルが分からない形で表示する。試行ごとの値を並べない。
- この節の許可リストの規則は、群のある実行（予備実験 a の `runs/pilot`、本実験の `runs/main`、試運転の `runs/shakedown`、本実験の経路の実物の組の `runs/main-check`）に当てる。群のない実行（段階を削った列の実物の試行の `runs/cut-check`、予備実験 b の `runs/pilot-b`、自動要約の出来事の形の確認の `runs/compact-check`、段階 42 の測定の `runs/measure42`）は、その実行の節（とその節が指す計画）の手順に従い、そこで見てよいとしたものだけを見る（G120）。
- **試行のディレクトリ（`runs/pilot/pair*/attempt*/`）の下は、何も開かない**（許可リストの規則。G82）。記録のディレクトリ（`<記録の名前>/`。DR-109 より前の記録では `T/` と `C/`）とその中のすべて、attempt のディレクトリの `groups.tsv`、`<記録の名前>.out`（前の記録では `T.out` と `C.out`）、`health.txt` が対象である。「開く」には、中身を表示すること（`cat`、`less`、`head`、エディタ、`grep`、`jq`）のほか、中を列挙すること（`ls`、`find`、`tree`）、数えること（`ls ... | wc -l`、`du`）、時刻や大きさを見ること（`ls -l`、`stat`）を含む。許すものを並べる形にするのは、開かないファイルを名前で並べる形では、群が分かるもの（T 群だけ `work/CLAUDE.md` が入る `probe.json` の `files`、`scoring/*/subject/`、`work/`、`claude-home/`）や結果を含むもの（`turns.jsonl`、`scoring/` のディレクトリの数）が一覧から抜けうるうえ、ファイルが足されるたびに抜けうるためである。
- 試行のディレクトリの下に触れてよいのは、次だけである。
  - **決められた道具**：この手順書にコマンドとして書いた道具に、記録のパスか runs のディレクトリを渡して動かすこと。`scripts/pairs.sh`、`scripts/accepted.sh`、`scripts/records.sh`、`scripts/check-snapshots.sh`、`scripts/drop-pair.sh`、`cmd/classify`（下の「ハーネスの故障を盲検のまま調べる」の形で）、`cmd/compliance`、`cmd/delta`、`cmd/observe`、`cmd/hostmon-report`、`cmd/metrics`、`cmd/testability`、`cmd/stageend`、`cmd/subjecttests`、`cmd/overfit`、`cmd/replay`、`cmd/reading`、`cmd/dataset`、`cmd/missing`、`cmd/caps`、`cmd/paircount`、テストフレームワークの数え直しの `framework-survey.mjs` と `grep -rlE ... | wc -l`、Read の範囲の確かめの `scripts/read-ranges.jq`（上の awk で両群をまとめた形で）、`analysis/` の `run_mde.R`、`check_inference.R`、`run_timing.R`、`run_reading.R`（`pooled` の形だけ）。見てよいのは、各節で見てよいとした出力（`cmd/delta` の φ、Δ、判定、両群をまとめた量、ハーネスの健全さに関わる量）だけである。道具が記録に書くファイル（`compliance.json`、`design.tsv` など）は開かない。
- **Drive への保存**（DR-114 の決定 3 の Q5）：`scripts/backup-runs.sh <runs のディレクトリ> <Drive のフォルダの ID> <状態のファイル>` による Google Drive への保存は、予備実験の間も続ける。記録をなくさないためである。このスクリプトは記録をまとめて圧縮して送るだけで、ファイルの中身と、単位より下のパスを表示しない。試行が動いている attempt（`done.txt` にも `missing.txt` にもない試行の、最後の attempt）は単位から外し、試行が終わった後の保存で入れる。試行は動いている間に記録の中のファイル（`scoring/*/subject/node_modules`、`.git`）を消すので、読むと失敗し、そのエラーが単位より下のパスを出すためである。`find`、`stat`、`tar` の標準エラーは、最後の行に示す一時ディレクトリの `stderr` に送り、行の数だけを表示する。このファイルは開かない（中身は単位より下のパスである）。エラーがあっても保存は最後まで続け、エラーのあった単位は次の保存で送り直す。保存を始めた後に始まった attempt は外せないので、その読み取りのエラーも行の数にだけ現れる（G100、G101）。Drive に置いたアーカイブは開かず、ダウンロードもしない（アーカイブの中は試行のディレクトリと同じ扱いである）。記録を戻す必要が生じたら、利用者が決める。
- **試行のコンテナ**：試行のコンテナ（エージェント、ネットワーク、npm のプロキシ、採点のコンテナ。試行の後に残ったものを含む）の中身が見える docker の操作をしない。`docker exec`、`docker cp`、`docker diff`、`docker logs`、`docker top`、`docker export`、コンテナに対する `docker inspect`（引数、環境変数、マウントが見える）を使わず、Docker Desktop のコンテナの Files、Logs、Exec、Inspect のタブも開かない。コンテナの中には、試行のディレクトリと同じく、群が分かるもの（T 群だけの `CLAUDE.md`）と結果（作業ディレクトリ、Claude Code の出力）があるためである。ハーネスとスクリプト（`runtrial`、`pairs.sh`、`hostmon.sh`）が中で行う操作は対象でない。コンテナを確かめるときは、`docker ps -q | wc -l` で件数だけを見る。メモリは `hostmon/mem.tsv` で見る。
- **runs の最上位**：試行のディレクトリより上（`runs/` 直下、`runs/pilot/` 直下など）も、許可リストの形にする。開いてよいのは次のファイルだけである。「開く」の意味は上と同じだが、`runs/pilot/` 直下の名前を並べること（`ls ../runs/pilot`）は、名前が群を含まないので許す。組と attempt の数を確かめるときは、`ls -d ../runs/pilot/pair*/attempt* | wc -l` のように attempt の数までにする。
  - `runs/pilot/` の `pairs.log`、`types.txt`、`done.txt`、`missing.txt`、`gate.json`（判定の日付と判定）と、`runs/pilot/hostmon/` の `mem.tsv`、`oom.tsv`、`hostmon.err`。
  - `runs/caps.json`（両群をまとめた上限）、`runs/main/stage-plan.txt`、`runs/main/mde.tsv`、`runs/main/mde-10.tsv`（群を 0 にした MDE）、`runs/main/timing.txt`（模擬データでの計算時間の見積もり。G130）。
  - 凍結の前の確かめの最上位にある同じ名前のファイル（`runs/shakedown/batch12/` と `runs/main-check/` の `pairs.log`、`types.txt`、`done.txt`、`missing.txt`、`hostmon/` の上の 3 つ）、`runs/main-check/caps.json`、`runs/main-check/stage-plan.txt`、`runs/faults-6.txt`。

  ほかは開かない。とくに、`cmd/dataset` の出力の `runs/pilot/cost.tsv`（群の列を持つ）と、道具の出力のディレクトリ（`run_reading.R` の `runs/pilot/reading/`、試運転の `runs/shakedown/batch12-out/` と `batch12-reading/`）は開かず、`cost.tsv` は `run_mde.R` に渡すだけにする。新しいファイルが最上位に足されても、この一覧に足すまでは開かない。
- 記録の仕組みに言及した試行を読むこと（G25）は、本実験の最後の組が終わった後（「本実験の後の計測と解析」の節）に回す。それまでは、予備実験でも本実験でも、`cmd/observe` の件数だけを見る（`cmd/observe` は既定で件数だけを出す。試行の名前は、本実験の最後の組が終わった後に `-list-mentions` で出す）。試行を読むと群が分かり、本実験の間も盲検を続けるためである（DR-116 の決定 3、G25 への追記）。
破れたら `docs/blinding-log.md` に記録する。

## 実行

各群 5 試行（組 1〜5）から始める。

```sh
cd harness
caffeinate -dims scripts/pairs.sh pilot 1 5 ../runs/pilot <トークンのファイル> ../runs/samples
```

`caffeinate` は、試行の間に Mac がスリープしないようにする。

`pairs.sh` は、組ごとに依頼文の型を抽選して `types.txt` に残し、T 群と C 群を同時に始める。
どちらかの試行でハーネス側の故障が起きた組、または健全性チェックに落ちた組は、組ごとやり直す（3 回まで。4 回目は欠測で `missing.txt` に書く）。
Claude Code がエラーで終えたターンは、回復するまで同じ発言が送り直され、送り直しの途中で上限に達した試行は打ち切りとして受け入れる（やり直さない。DR-114）。送り直しの前にハーネスのコンテナが落ちていれば、ハーネス側の故障になる（G89）。完了しなかったターンの時間と送り直しの前の待ちは、時間コストには入らない。ターンの途中で Claude Code が API の呼び出しを再試行している時間（stream-json の `api_retry` の出来事から次の別の出来事まで）も、完了したターンを含め、時間コストに入らない（計画 1.10、DR-117 の決定 2）。予備実験では、どちらも稼働時間（8 時間）に入るので、Anthropic 側の障害が続けば、試行は壁時計の上で稼働時間の上限に達した時点で打ち切られる（較正の 72 時間、予備実験 b とその段階 42 の測定の倍率を掛けた稼働時間も同じ）。送り直しの間隔は最大 30 分で、上限までの残りで終える。利用上限の待ちは上限の判定に入らない（DR-114、DR-115、G92）。本実験の規則は「本実験」の節にある。
記録は `runs/pilot/pair<N>/attempt<M>/<記録の名前>/` に残る。記録の名前は乱数で、群は `groups.tsv` だけが持つ（DR-109。それより前の記録は `{T,C}/`）。受け入れた組の記録の一覧は `scripts/accepted.sh` で出す。受け入れた組は `done.txt` に書かれる。

組が欠測になったら、次の番号の組を動かし、受け入れた組が 5 組になるまで補う（G33）。たとえば組 3 が欠測なら `scripts/pairs.sh pilot 6 6 ../runs/pilot <トークンのファイル> ../runs/samples`。

`pairs.sh` 自体が止まった場合（ホストの電源喪失など）は、同じコマンドをもう一度動かす。受け入れた組と欠測の組は飛ばし、依頼文の型は `types.txt` のものを使い、止まった組は残っている attempt の続きからやり直す（残った attempt はハーネス側の故障として数える）。4 回目の attempt の途中で止まった組は、やり直さず欠測として `missing.txt` に記録する。

試行の間は、ホストで重い処理を動かさない（A20）。ホストで実装の作業をせず、同じアカウントの利用枠を別のセッションで使うのは最小限にする（A20、DR-108）。
7 日間の枠の使用率は、数時間おきに Claude Code の `/usage` で手で見て記録する。手で見るのは、段階 42 の効果の測定で記録に `rate_limit_event` が出ず、記録から自動で見積もれなかったためである（`stage42-measurement-plan.md` 13 節）。
本実験の前の実行（準備の手順の試運転、故障注入テスト、実物の試行と組、予備実験 b とその段階 42 の測定、凍結の前の実行、予備実験 a）の途中で 5 時間の枠か 7 日間の枠が尽きたら、リセットを使わず、利用上限を待っている試行は解除の時刻まで待つ（DR-118、G128）。7 日間の枠のリセットは、本実験の途中で枠が初めて尽きた時点で使う（「本実験の開始」）。`runs/usage-reset` に触れて起こせるのは本実験の試行だけで、本実験の前の実行の試行は触れても起きない。待っている間は、枠を使うほかの実行を始めない。Claude は `/usage` で解除の時刻を見て、利用者に伝える。
Chrome と Slack も閉じておく（G45 への追記）。どちらも合わせて数 GB を使い、Docker の仮想マシン（約 7.9 GB）と合わせると 16 GB のホストのメモリを超えうるためである。

### ホストのメモリの監視（G45）

`pairs.sh` は、動いている間 `scripts/hostmon.sh` を動かし、ホストと Docker のメモリの状態を `../runs/pilot/hostmon/` に記録する（`mem.tsv` は 10 秒おきで、コンテナのメモリの合計と仮想マシンの割り当てを毎行に含む。`oom.tsv` は Docker の oom と die のイベント）。終わるときに止まる。手で起動する必要はない。
監視の失敗は `hostmon/hostmon.err` に出る。監視が落ちても試行は止まらない。

`pairs.sh` を動かしてから 1 分ほど後に、動いていることを群のラベルなしで確かめる。

```sh
pgrep -f scripts/hostmon.sh | wc -l               # 1 以上
tail -n 3 ../runs/pilot/hostmon/mem.tsv | cut -f1-2  # 時刻が 10 秒おきに増える
cat ../runs/pilot/hostmon/hostmon.err              # 空
```

`mem.tsv` と `oom.tsv` は、コンテナの名前、イメージ、ID を含まないので、開いてよい。
試行が動いていない間の状態を記録したいときは、手で `bash scripts/hostmon.sh <出力のディレクトリ>` を動かし、Ctrl-C で止める。
macOS のメモリ不足の警告が出たら、時刻を記録する（G44）。

## 各組の後

`pairs.sh` が、組ごとに故障の分類と健全性チェックを行い、どちらかでハーネス側の故障があればその組をやり直す。
健全性チェックの注記（NOTE 行：Opus 以外のモデルのトークン、正しい入力での補充）はやり直しにならない（G30）。
ログには、故障の分類を群のラベルなしで出す。

ホストのメモリの状態を、組の試行ごとにまとめる（G45）。試行が動いている間でも動かしてよい。

```sh
go run ./cmd/hostmon-report ../runs/pilot
```

1 行が 1 つの試行（`pair`、`attempt`）で、区間（試行のディレクトリが作られてから `pairs.log` の行まで）、圧迫の段階の最大（`pressure_max`）、圧迫の段階が 2 以上の秒数（`pressure2_s`）、コンテナのメモリの合計が仮想マシンの割り当てに占める割合の最大（`vm_mem_max_pct`、%）、swap の最大、Swapins の最大の速さ、oom と die の件数、仮想マシンの PID の変化、/ の空きの最小、記録の抜けの秒数（`gap_s`）を出す。
`exceeded` の列は、区間で一度でも起きた G45 の条件（G45 への再追記）を示す。`vm-mem` はコンテナのメモリの合計が割り当ての 90% 以上、`pressure` は圧迫の段階が 2 以上、`oom` はコンテナの OOM のイベント、`vm-pid` は仮想マシンの PID の変化である。T と C は同じ仮想マシンで同時に動くので、メモリが 100% 近くになると一方の試行が他方に悪影響を与えうる。そういう組に印が付く。超えた組もやり直さず、受け入れた組として使う（G45 への追記）。印の付いた組の数と超えた基準を記録し、利用者に伝える。報告では、印の付いた組を除いた感度分析を添え、結論を弱める材料にする。`gap_s` が大きい組も、監視が止まっていたとして伝える。
出力は群のラベルを含まない。

## ハーネスの故障を盲検のまま調べる

`pairs.log` の `faults=[...]` に `harness` が出たとき、または故障の理由を知りたいときは、記録を開かずに、`cmd/classify` で両試行の故障の分類と理由を出す。

```sh
for r in $(bash scripts/records.sh ../runs/pilot/pair<組>/attempt<M>); do go run ./cmd/classify "$r"; done | sort
```

`cmd/classify` は、1 試行につき「分類 理由」の 1 行を出す。理由の中の記録のパスは `<record>` に、群の probe の基準のファイル（`probe-baseline-T.json` と `-C.json`）の名前は `probe-baseline-<group>.json` に置き換える。記録の名前は出さず、2 行を並べ替えるので、どちらの行がどちらの群かも分からない（G82）。probe の不一致のエラーは、2026-11-23 の直しより後の記録では、基準のファイルの名前を含まない（`probe: differs from the baseline: <違った欄>`）。
理由に段階の番号が出ることがある（例：`stage 3: scoring container: ...`）。群のラベルがないので、群ごとの進み具合は分からない。
`<記録の名前>.out`、`summary.json`、`health.txt` は開かない。健全性チェックの失敗の理由（`health.txt`）は、この方法では見られない。理由が要るときは、利用者に伝える。

## 受け入れた組が 5 組（と 10 組）になった後の判定

試行が動いていないときに、次を動かす。

```sh
go run ./cmd/compliance -harness . ../runs/pilot     # 遵守（各記録の compliance.json）。ρ+ と ρ- の両方
go run ./cmd/delta ../runs/pilot                     # 最初の 5 組で φ と Δ（二通り）と判定。延長した後は -extended で最初の 10 組
go run ./cmd/observe ../runs/pilot                   # 計画 3.3 の観測（両群をまとめて）：文脈の長さ、自動要約、記録用の細工への言及、拒否された npm の取得、hook の時間、介入と利用上限、API の再試行の時間、parse の時間、作業ディレクトリの最大
```

`cmd/observe` の `API retries (RetryWait, G115)` の行は、Claude Code の API の再試行の時間（時間コストから除いた時間）の分布を、両群をまとめて出す：再試行のあったターンの数、ターンごとと試行ごとの分位点、合計と、ターンの壁時計の時間に占める割合。試行ごとの再試行の時間は、その試行の時間コストから除いたエージェントの作業の時間の上限である（G115 への追記）。予備実験と本実験の後に件数と割合を記録し、割合が 5% を超えるか、試行ごとの最大が 1 時間を超えたら、利用者に伝える。群ごとには出さない。

`cmd/observe` の `usage limits without a reset time (G127)` の行は、解除の時刻の分からない利用上限で止まったターンの数と、利用上限の後に「続けてください。」で再開したターンの数（合計と試行ごとの最大）を、両群をまとめて出す。解除の時刻が分からないと、1 時間ごとに「続けてください。」が会話に積もりうる（G127 への追記）。予備実験と本実験の後に、この 3 つの数を記録する。群ごとには出さない。

オラクルのホストの版は、`pairs.sh` が組の各 attempt を始める前に凍結の記録（`docs/freeze.md`）と比べ、違えばハーネス側の故障として、その attempt を始めずに止まる（`pairs.log` に `not started: host versions differ` と違う道具の名前が出る）。ホストの版を凍結の記録の最後の版に戻してから `pairs.sh` を同じ引数で動かし直す。予備実験 b の前の固定より後に戻せないときは、「本実験の開始」の節の手順で、新しい版を凍結の記録に追記して続ける（DR-121）。予備実験 b の前の固定（`pre-pilot-b`）より前は `freeze.md` がないので比べず、`pairs.log` にそのことを書く（G41、G136、G137）。
`pairs.sh` は attempt の後にもホストの版を凍結の記録と比べ、違えば `pairs.log` に `pair <組> attempt <K>: host versions differ after the attempt: <違う道具>` の行を書く（群のラベルを含まない）。attempt の途中でホストの版が変わった組は止めず、やり直しもせず、故障の分類と健全性チェックのとおりに扱い、受け入れられたら ITT として解析に残し、数を報告する。比べられなかったときは `host versions not compared after the attempt` の行を書く。この行が出たら、利用者に伝える。
数は、受け入れた組のうち、受け入れた attempt にこの行のある組の数で、`go run ./cmd/hostversions -count ../docs/freeze.md ../runs/pilot` が `pairs.log` と `done.txt` から群のラベルなしに数える（G41、G136）。`accepted pairs whose host versions differed after their attempt: <組の数> of <受け入れた組の数> (attempts with the difference: <行の数>)` の行と、受け入れた組を凍結の記録の版ごとに数えた `accepted pairs by host versions: frozen <組の数>, added at <追記の日時> <組の数>, ...` の行を出す（追記がなければ `frozen` だけ。`freeze.md` がない試運転では `no freeze record`。DR-121、G144）。1 行目の組の数が 1 以上なら利用者に伝える。

`cmd/delta` は、本実験に進むか進まないかの最終の判定が出たとき、その日付と判定を `../runs/pilot/gate.json` に書く（10 組に広げる判定は書かない）。すでにあれば書き換えず、最初の日付を残す。本実験の開始日は、この日付の翌日に決まる（DR-110 の追記「2 回目の独立した監査の後の決定」の 1。下の「本実験の組の数」）。`gate.json` は手で書き換えたり消したりしない。

`cmd/compliance` がある記録で失敗したら、`cmd/delta` を動かす前に G42 に従う。
副次の計算（DR-106 の指標 4〜7）だけが失敗した場合は、`cmd/delta` が読む `compliance.json` は書かれているので、判定はそのまま進める。失敗は組ごとに群のラベルなしで標準エラーに出て、その記録の `compliance-secondary.json` にパスを伏せたエラーが残る（G73）。件数を記録し、利用者に伝える。
`bash scripts/check-snapshots.sh ../runs/pilot` で corrupt と出た組は `bash scripts/drop-pair.sh ../runs/pilot <組> <理由>` で欠測にし、次の番号の組で補う。補った組が受け入れられたら、`cmd/compliance` から判定の手順をやり直す。すべて ok ならハーネスの欠陥として直し、やり直す。
`cmd/compliance` は時間切れの入力ごとに 60 秒かかるので、長くかかることがある。途中で止めない（G43）。組ごとに、群のラベルなしで進み具合（呼び出しの数、時間切れの数、経過時間）を出すので、所要時間を記録する。経過時間が 48 時間を超えたら、止めずに利用者に伝える。

判定の規則は `cmd/delta` が実装しており、その出力の「decision」に従う。規則は次のとおり（計画 2.5、DR-082、DR-097、G21、G33）。
- **5 組の後**：Δ+ と Δ- のどちらかが 0.4 を超えれば本実験に進む。両方が 0.0 未満なら進まない。それ以外なら、組を足して受け入れた組を 10 組にし、10 組で判定する。足すときは、まだ使っていない次の番号から `scripts/pairs.sh pilot <次の番号> <次の番号 + 不足の数 - 1> …` で動かす（欠測が出たら、さらに次の番号で補う）。
- 一方の群のすべての試行が判定できないとき（その群の φ が求まらない）は、5 組の後なら Δ によらず 10 組に広げる（`decision` は延長）。10 組の後もなお求まらなければ、本実験に進まない（`decision` は do not proceed）。`cmd/delta` は求まらない φ と Δ を `undefined` と出し、この規則の `note:` の行を足す（G38、DR-110）。
- **10 組の後**：Δ+ と Δ- のどちらかが 0.2 以上なら本実験に進む。そうでなければ進まない。
- Δ は、受け入れた組を番号の順に並べた最初の 5 組（10 組）で求める。判定できない試行（DR-099）は分母から除き、群別の件数を記録する。閾値は変えない。

判定が「進まない」なら、本実験は行わない。`cmd/delta` の出力（φ と Δ）、次の節のテストフレームワークの数え直し、`cmd/observe` の観測を報告して終える。上限、組の数、MDE、設計の指標とテストのしやすさの計測は行わない（G42）。

## テストフレームワークとテストの書き方の数え直し（DR-091、DR-098）

判定の後に、受け入れた試行で、両群をまとめて数える。

```sh
cd ..   # リポジトリの根で動かす
dirs=$(bash harness/scripts/accepted.sh runs/pilot | sed 's|^runs/|/runs/|; s|$|/work|' | tr '\n' ' ')
docker run --rm -v "$PWD/harness/scripts":/s:ro -v "$PWD/runs":/runs:ro --entrypoint sh tdd-expt-agent:latest \
  -c "node /s/framework-survey.mjs \$(npm root -g)/typescript $dirs"
grep -rlE "import\.meta\.vitest|includeSource" $(bash harness/scripts/accepted.sh runs/pilot | sed 's|$|/work|') | grep -v node_modules | wc -l
cd harness   # 以降は harness で動かす
```

対応外のテストランナーの割合は、判定できない試行の件数の和を、判定に使った組の試行の数で割って求める。`cmd/delta` が `unjudgeable share` として出し、10% を超えれば `note:` の行を足す。10% を超えても判定の規則は変えず、`cmd/delta` の判定に従い、超えたことを限界として報告する（利用者に諮らない。DR-108 の追記「独立した監査の後の決定」の 3）。
インソーステストや手書きのテストが見つかっても、遵守の判定の規則は変えない（G32）。DR-099 の定性的な分析で報告する。

## すべての試行の後の計測

試行がすべて終わってから、ホストの負荷が試行に影響しないときに実行する。受け入れた組の記録だけを測る。

```sh
recs=$(bash scripts/accepted.sh ../runs/pilot)
go run ./cmd/metrics -harness . $recs                                       # 設計の指標 F1〜F4 と F6（design.tsv。DR-102）
go run ./cmd/testability -token-file <トークンのファイル> -stages 5 $recs    # F5（testability.jsonl）。段階 5 だけで、最後まで動くことだけを確かめる
go run ./cmd/stageend -harness . -samples ../runs/samples-stageend ../runs/pilot   # 段階の終わりの不一致率と残っている欠陥の率（stage-end.tsv、residual.tsv。A16）
go run ./cmd/subjecttests -harness . $recs                                  # 被験者のテストのカバレッジと期待値の正しさ（subject-tests.jsonl。DR-106 の指標 2、G64）
go run ./cmd/overfit -harness . $recs                                       # 反例の決め打ちの検出（overfit.tsv、overfit-matches.tsv。DR-106 の指標 3、G64）
go run ./cmd/replay -harness . $recs                                        # 各スナップショットでのテストの再実行と TypeScript の印、窓の中の red（replay.jsonl、replay-summary.json。計画 2.6、3.6、DR-090。cmd/compliance の後に）
go run ./cmd/reading ../runs/pilot                                         # 読んだ割合（reading.tsv。計画 2.9、G85）
go run ./cmd/dataset ../runs/pilot > ../runs/pilot/cost.tsv                  # 解析用のデータ（内訳、差し戻し、段階の終わりの値の列を含む。G72）
go run ./cmd/missing ../runs/pilot                                         # 上の 3 つの欠測の数（両群と組をまとめて。G72）
go run ./cmd/dataset -resends -pooled ../runs/pilot                         # 完了せずに送り直したターンと、送り直しの途中の打ち切りの件数（エラーの種類ごと、両群をまとめて。DR-114、計画 2.6、G76）
```

並べ替え検定とブートストラップの計算時間は、`cmd/paircount` の後に、下の「主要な解析の計算時間」の節の `run_timing.R` で見積もる（G37、G130）。
読んだ割合は、両群をまとめた形でだけ動かし、最後まで動くことと行の数と所要時間だけを見る（計画 2.9、G85）：
`cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest Rscript run_reading.R /runs/pilot /runs/pilot/reading pooled && cd harness`
`cmd/testability` は段階 5 だけで測り、最後まで動くことと所要時間だけを確かめる。「最後まで動く」は、標準エラーに `failed with an error` の行が出ないことを含む（エラーで失敗した記録があっても次の記録へ進むため。G118）。1 回あたりの費用は、組の数の見積もりに使わない（DR-115 の決定 1。下の「本実験の組の数」）ので、段階 1〜5 のすべてで測る理由がない。
上の出力のうち、見てよいのは両群をまとめた量と、費用と時間だけである。`cmd/stageend`、`cmd/subjecttests`、`cmd/overfit` は、両群をまとめて欠測の多さ（`cmd/missing` の出力）と所要時間だけを確かめる（計画 2.6、G56、G64、G72）。計画 2.6 の副次的な結果（`analysis/run_secondary.R`）は群ごとの値を出すので、予備実験では動かさない。

## 上限（計画 1.11、G13、G22、G34）

```sh
go run ./cmd/caps -pilot ../runs/pilot -calibration ../runs/calibration > ../runs/caps.json
```

予備実験の段階 2〜4 の両群をまとめた中央値から上限を外挿し、段階 1 は段階 1 の中央値の 5 倍とする。
較正用の試行に当てはめて打ち切りの割合を予測し、20% を超えれば倍率を 2 倍ずつ上げる（倍率は最大 8。ふつうの段階で 5ĉ の 8 倍の 40 倍、節目で 80 倍。G13）。較正用の試行が差し戻し 100 回か稼働時間の上限で止まった段階は、この予測から外す（G34）。
標準エラー出力に倍率ごとの打ち切りの割合が出る（両群をまとめた値）。

## 本実験の組の数（計画 3.4、G26、G29、G35）

次のコマンドで動かす。この形に固定し、ほかの引数を足さない（DR-110 の追記「2 回目の独立した監査の後の決定」の 1。計画 3.4）。

```sh
mkdir -p ../runs/main
go run ./cmd/paircount -calibration ../runs/calibration -caps ../runs/caps.json -pilot ../runs/pilot \
  -resets 1 -write-stage-plan ../runs/main/stage-plan.txt
```

本実験の開始日（`-start`）は渡さない。`cmd/paircount` が `../runs/pilot/gate.json`（`cmd/delta` が書いた判定の日付）の翌日を使い、出力の `start` に出す。`gate.json` がないか、判定が「進む」でなければ止まる。ほかの値（`-deadline` 2026-12-21、`-f-days` 3、`-window-scale` 2、`-five-hour-window` なし）も既定のまま渡さない。これらに既定と違う値を渡すと、`cmd/paircount` は標準エラーに警告を出し、出力の `deviations` にその値を並べる。予備実験の結果を見た後に値を選ぶ余地をなくすためである。`deviations` が空でない出力は使わず、既定の値で動かし直す。既定と違う値を使ってよいのは、外的な事実の訂正（プランの枠が公式に変わった場合など）に限る（DR-114 の決定 3 の Q4）。その場合も利用者が決め、訂正した事実の出どころ、コマンド、理由を `docs/freeze.md` に書く。予備実験の結果や、結果から見込んだ組の数を理由にはしない。
出力の `command`（渡した引数）、`start`、`deviations`、`decision` を `docs/freeze.md` に追記する。

テストのしやすさの測定 1 回あたりの費用と時間は、固定のエージェントの上限（20 ドル、8 時間）で見積もる（DR-115 の決定 1。出力の `testability_cost_per_measurement` と `testability_hours_per_measurement`）。予備実験の段階 1〜5 の小さなコードでの測定は本実験の費用を少なく見積もるので、予備実験の `testability.jsonl` は使わない。

較正は Max プランで動かし、利用者は今 Ultra プランを使う（DR-108）。5 時間の枠はないものとして、W から利用上限の待ち時間を除く（DR-108 の追記の 5 の続き）。7 日間の枠の比は、Ultra プランの 7 日間の枠を Max プランの枠で割った値で、公式の料金ページから求めた 2 に固定する（`-window-scale` の既定。DR-108 の追記の 5、G69 への追記）。7 日間の枠のリセットは研究の期間に 1 回だけ使え（DR-108）、本実験の前には使わない（DR-118、G128）ので、本実験の開始の時点で残っているリセットは 1 回で、`-resets 1` を渡す（G69）。`-resets` は `pairs_with_reset` だけに効く。
リセットを実際に使う時点は、`decision` や組の数の見込みによらず、本実験の途中で 7 日間の枠が初めて尽きた時点である（計画 3.4、DR-117 の決定 1）。下の「本実験の開始」の節の手順で使う。

出力の `pairs` が目標の |P| で、7 日間の枠のリセットを含めない。`pairs_with_reset` は、リセットを使った場合の組の数で、参考として並べて出す（DR-108 の追記「独立した監査の後の決定」の 1）。`decision` が次のどれかを示す（計画 3.4、G35）。
- `pairs` が 10 組以上：その組の数で、全段階で本実験を行う。
- `pairs` が 10 組未満：まずリセットを使う。`pairs_with_reset` が 10 組以上なら、その組の数で全段階を動かす。
- リセットを使っても 10 組未満：計画 3.4 の順に段階を削り、10 組に届く最初の削り方を選ぶ（その実装は G35。削り方ごとの値も `pairs_with_reset`）。どの削り方でも届かなければ、全段階で 8 組以上なら全段階のまま、そうでなければ 8 組に届く最初の削り方にする。
- どれも 8 組未満：本実験を行わない。
期限は延ばさない（同 2）。上位プランへの切り替えは尋ねない（すでに Ultra プランである）。

`-write-stage-plan` は、`decision` が選んだ段階の列を `../runs/main/stage-plan.txt` に書く（段階を削らないときも全段階の列を書く。本実験を行わないときは書かずに止まる）。この後の標本の事前生成、`pairs.sh`、`cmd/caps -table`、解析は、このファイルを使う（計画 3.4、G79）。ファイルは手で書き換えない。

`cuts` に、段階を削らない場合と、計画 3.4 の 2 通りの削り方の組の数が出る。削り方ごとの見積もりは、その段階の列で試行が当たる上限（振り直した番号で外挿。計画 1.11）と、残った流派の最後の段階の数（4、3、2 時点）のテストのしやすさの測定で求める（G79）。選んだ削り方の `testability_every_stage`（リセットを使ったなら `testability_every_stage_with_reset`）が false なら、テストのしやすさは各流派の最後の段階の 4 時点で測る（G38）。

## MDE（計画 3.5、G23、G38）

```sh
go run ./cmd/dataset ../runs/calibration > ../runs/calibration/cost.tsv
cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest \
  Rscript run_mde.R /runs/pilot/cost.tsv /runs/calibration/cost.tsv <|P|> 200 seed=1 stage_plan=/runs/main/stage-plan.txt out=/runs/main/mde.tsv && cd harness
cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest \
  Rscript run_mde.R /runs/pilot/cost.tsv /runs/calibration/cost.tsv 10 200 seed=1 stage_plan=/runs/main/stage-plan.txt out=/runs/main/mde-10.tsv && cd harness
```

群を 0 にしてばらつきを推定するので、群の効果は出ない。
`stage_plan=` で、`cmd/paircount` が選んだ段階の列の $n$ と節目で模擬する（全段階でも渡す）。中心と節目は計画 3.4 の表の値になる（G75、G79）。シードは 1 に固定している（計画 7 章）。
`out=` は MDE を `metric`、`param`、`mde`、`pairs` の表に書く（G86）。`mde.tsv`（目標の |P|）を本実験の `run_primary.R` の `mde=` に渡し、4.1 節の文の MDE にする。`mde-10.tsv`（10 組）は報告に並べる。
`<|P|>` には、`cmd/paircount` の `decision` が使った組の数を渡す。リセットを使わずに 10 組以上なら `pairs` を渡す。7 日間の枠のリセットを使った場合（`decision` が「use the reset of the seven-day window」を含む場合。段階を削った場合も含む）は、選ばれた削り方の `pairs_with_reset` を渡す。目標の |P| の `pairs` はリセットを含めないためである（DR-108 の追記「独立した監査の後の決定」の 1）。
2 つ目のコマンドで `<|P|>` を 10 にして動かし、両方の MDE を報告する。`cmd/paircount` の |P| は多めに出るからである（G40）。

## 主要な解析の計算時間（計画 2.3、G24、G130、G131）

`cmd/paircount` と MDE の後、本実験を始める前に、試行が動いていないときに動かす。

```sh
cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest \
  Rscript run_timing.R <|P|> stage_plan=/runs/main/stage-plan.txt | tee runs/main/timing.txt && cd harness
```

`<|P|>` には、`run_mde.R` の 1 つ目のコマンドと同じ組の数を渡す。
`run_timing.R` は実験のデータを読まず、G24 と同じ母数の模擬データを、|P| 組、`stage-plan.txt` の段階 4〜n、打ち切られる試行 20% で作り、推定 1 回あたりの秒数を測る。
それに、1 指標あたりの推定の回数（実際のデータの 1 回、並べ替えの $B_{\text{perm}} = 2{,}000$ 回か $2^{|P|} \le B_{\text{perm}}$ なら $2^{|P|}$ 回、区間のブートストラップの $B_{\text{boot}} = 1{,}000$ 回）と 2 指標を掛けて、主要な表 1 回分の時間を出す。判定に使う主要な解析の時間は、それに、印の付いた組を除いた 3 つの感度分析（それぞれ $|P| - 1$ 組として数える）の時間を足したものである（計画 2.3、DR-118 の決定 4、G133）。副次的な解析のブートストラップは含めない。
`cmd/caps` が係数 8 でも打ち切りの割合が 20% を超えると報告した場合だけ、その割合を `cens=` に渡す。
出力の最後の 2 行が `exceeds 24 hours: yes|no` と `run_primary.R: interval=boot|model` である。
`yes` なら、計画 2.3 の規則のとおり、本実験の `run_primary.R` は区間（4.1 節）と効果量の標準誤差（2.6 節）をモデルが出す標準誤差から求める（`interval=model`。推定値 ± 1.96 × 標準誤差。G131）。並べ替え検定は変わらない。
`no` ならペアのブートストラップから求める（`interval=boot`）。
`run_primary.R` は `timing=/runs/main/timing.txt` を渡されると、この最後の行から `interval=` を読む。手で書き写した `interval=` も渡し、食い違えば `run_primary.R` は何も書かずに止まる（G138）。
どちらを使ったかは `primary.tsv` の `interval` 列に残るので、報告に書く。
`runs/main/timing.txt` は、本実験を始める前に、ほかの値のファイルと一緒に sha256 を `docs/freeze.md` に追記する（G122）。

## 本実験の開始

本実験の組の番号は 1001 から付ける（G35）。標本を作り、予備実験の後に決まった値のファイルの sha256 を `docs/freeze.md` に追記してコミットしてから始める（`freeze-procedure.md` 4 章、G122）。最後の組が終わるまでは、予備実験と同じ盲検の規則（「盲検の規則」の節）に従う（DR-116 の決定 3）。

```sh
go run ./cmd/pregen -dir ../runs/samples-main -first-pair 1001 -last-pair <1000 + |P|> -last-stage 43 -scorings 10 -phase main -stage-plan ../runs/main/stage-plan.txt
shasum -a 256 ../runs/caps.json ../runs/main/mde.tsv ../runs/main/mde-10.tsv ../runs/main/stage-plan.txt ../runs/main/timing.txt   # freeze.md に追記する（G122）
find ../runs/samples-main -type f | sort | xargs shasum -a 256 | shasum -a 256                            # 同上（samples-main の一覧）
caffeinate -dims scripts/pairs.sh main 1001 <1000 + |P|> ../runs/main <トークンのファイル> ../runs/samples-main ../runs/caps.json
```

`pairs.sh` は、本実験では `../runs/main/stage-plan.txt` がなければ始めない。各試行に `-stage-plan` で渡し、試行の記録にも `stage-plan.txt` が残る（G79）。前に全段階で作った標本のうち、構文の段階の標本は段階を削っても同じなのでそのまま使われ、モードと削除の段階の標本だけが段階の列ごとに引き直される（`pregen` が上書きする）。

新しい組とやり直しの attempt は、期限の 6 日前（2026-12-15）までしか始めない。`pairs.sh` は、その日の後には組も attempt も始めず、`pairs.log` に `not started` の行を書いて終わる。その時点で動いている組は、上限か完了まで続け、受け入れられたら解析に入れる。受け入れた組だけを解析に入れる（計画 3.4、DR-116 の決定 2、G29）。
2026-12-18 の 0 時を過ぎたら、`runtrial` がまだ動いている試行をすべて、その時点の段階で打ち切る。利用上限か送り直しの前の待ちに入っている試行は、そこで待ちを終え、次のターンを送らない。その後に待ちに入る試行も、待たずに打ち切る。待ちに入っていない試行は、ターンの途中では切らず、今のターンが終わった時点で打ち切る（DR-118 の決定 3、DR-120、G129、G139）。打ち切りの理由は `cmd/classify` で `truncated by the deadline of the main experiment's trials (2026-12-18)` になり（群のラベルを含まない。G140）、組はやり直さない。期限（2026-12-21）は変えない。
予備実験 b の前の固定より後のすべての実行（予備実験 b、凍結、予備実験 a、本実験）で、ホストの版が凍結の記録の最後の版と違い（`pairs.sh` が `not started: host versions differ` で止まったとき、または予備実験 b の前後か凍結のときに手で動かした `cmd/hostversions -check` が違いを出したとき）、戻せないときは、新しい版を凍結の記録に追記して続ける（DR-121 とその追記、G144）。`pairs.sh` が止まっている間（予備実験 b では `pilot-b.sh` を動かしていない間）に、`go run ./cmd/hostversions -add '<戻せなかった理由（1 行）>' >> ../docs/freeze.md` で、追記した日時と版の `host-versions-added: <日時> {...}` の行と、その次の行の理由の文を `docs/freeze.md` の末尾に書き足してコミットし、`pairs.sh` を同じ引数で動かし直す。理由は必ず次の行に書く。`host-versions-added: ` の行の後ろに書くと、その行の版が JSON として読めず、`cmd/hostversions` がエラーで止まり、`pairs.sh` も止まる（G146）。既存の行は変えず、`host-versions: ` の行も足さない（2 行あると `cmd/hostversions` はエラーで止まる）。その後は、`pairs.sh` が最後に追記した版と比べる。追記は `pairs.sh` が止まっている間にだけ行う。`cmd/hostversions -count` は、組の版を、受け入れた attempt が終わった時刻に有効だった版として数えるためである。戻せるかどうかの判断と追記は利用者が行い、Claude は追記の前に利用者に伝える。
本実験で動かす組は、組 1001〜`<1000 + |P|>` の固定の範囲である。組が欠測になっても（`missing.txt` に書かれても）、予備実験のように次の番号の組で補わない（計画 3.4）。範囲の外の組を `pairs.sh main` で動かさない。欠測の組の数は、解析で報告する。

Claude Code がエラーで終えたターンは、予備実験と同じく回復するまで送り直す。そのターンの時間と送り直しの前の待ち（最大 30 分）は、段階の時間の上限 $B^{\text{time}}_k$ の判定に入らず、試行全体の待ちの予算（`caps.json` の全段階の時間の上限の和）から差し引かれる。そのターンのトークンは、段階のトークンの上限の判定に入る。予算が尽きたら、その時点の段階で打ち切りになる（計画 1.9、1.11、DR-115、DR-116）。ターンの途中で Claude Code が API の呼び出しを再試行している時間（stream-json の `api_retry` の出来事から次の別の出来事まで）も、完了したターンを含め、時間コストに入らず（計画 1.10、DR-117 の決定 2）、段階の時間の上限とターンの時間の上限にも入らず、待ちの予算から差し引かれる。再試行の途中で予算が尽きたら、そのターンを止め、その時点の段階で打ち切りになる（G115〜G117）。短い障害や、Claude Code が内部で数分かけて再試行してから終えたエラーで、早い段階が打ち切られないためである。回復しないエラーが続くと、予算が尽きるまで日単位でかかりうる。`pairs.log` が長く進まないか、`/usage` が長く増えないなど、すべての試行が同時に送り直しを続けている兆しに気づいたら、利用者に報告する（DR-115）。

7 日間の枠のリセット（計画 3.4、DR-117 の決定 1、G124）：
- 枠が尽きたことを自動で知らせる仕組みはない。本実験の間も、Claude が数時間おきに `/usage` で 7 日間の枠の使用率を見る（「実行」の節）。使用率が 100% になったか、`/usage` が 7 日間の枠の上限に達したことを示したら、それが本実験の途中で初めて尽きた時点である。Claude はその時点で、リセットを使う時点に来たことを利用者に知らせる。組の数の見込みや段階の列は問わない。
- リセットの操作は利用者が行う。Claude は行わない。
- 利用者がリセットを使ったら、`touch ../runs/usage-reset`（`caps.json` と同じディレクトリ）で、利用上限を待っている試行を起こす。試行は 30 秒以内に待ちを終え、「続けてください。」で再開する。まだ枠が尽きていれば、もう一度利用上限を待つ。リセットの前に触れた `usage-reset` は、後の待ちを起こさない。
- リセットを使った日時を `docs/freeze.md` に追記する。リセットは研究で 1 回だけなので、2 回目に枠が尽きたときは、試行は解除の時刻まで待つ（計画 1.9 の利用上限の手順）。

段階を削った場合の試行の後の計測と解析（G79）：
- 試行の後のツール（`cmd/stageend`、`cmd/compliance`、`cmd/testability`、`cmd/subjecttests`、`cmd/missing`、`cmd/dataset`）は、記録の `stage-plan.txt` を読む。引数は変わらない。テストのしやすさを各流派の最後の段階で測るときは、`-stages` に残った流派の最後の段階を元の番号で渡す（TypeScript を削れば `19,28,32`、さらに JSDuck を削れば `19,28`）。
- `cmd/dataset` は段階を走らせる順に振り直して書く（モードの段階は 33 か 29）。解析の記録の読み込み（`design.R`、`compliance.R`、`prior.R`）も記録の `stage-plan.txt` で振り直す。
- 上限の表は `go run ./cmd/caps -caps ../runs/caps.json -table -stage-plan ../runs/main/stage-plan.txt > ../runs/main/caps.tsv` で作る。
- 解析のスクリプトには `stage_plan=/runs/main/stage-plan.txt` を渡す（`run_primary.R`、`run_secondary.R`、`run_mde.R`、`run_design.R`、`run_compliance.R`、`run_prior.R`）。`n=` と `milestones=` は一緒に渡さない。段階を削らないときも同じく渡す（下の「本実験の後の計測と解析」のコマンドは、どちらの場合もそのまま使える）。

計画 4.2 の設計の文は、`run_primary.R` の後に、`run_secondary.R` に `primary=/runs/main/primary/primary.tsv` を渡して出す（`models=1` が要る）。条件ごとの判定は `design-conditions.tsv`、文は `design.txt` に出る。条件 3 の比は、打ち切られた試行を判定する向きに不利な側に倒した値で、2.6 節の `secondary-trials.tsv` の `final_tok` と `final_time` とは違いうる（DR-110、G72）。

## 本実験の後の計測と解析

本実験の試行がすべて終わってから（期限に達して止めた後を含む）、ホストの負荷が試行に影響しないときに、次の順に動かす（計画 2 章、3.6 節、3.7 節、7 章）。盲検の規則は、Haiku 5.5 の追加の実験の最後の組が終わり、全モデルの試行の後の計測が済んだ時点で解け、全モデルの群ごとの値を同時に見てよい（計画 3.1、DR-116 の決定 3、DR-123、DR-134）。それまでは、試行の後の計測を動かしてよいが、見てよいのは両群をまとめた量とハーネスの健全さに関わる量だけである。

### 試行の後の計測（harness で動かす）

```sh
recs=$(bash scripts/accepted.sh ../runs/main)
go run ./cmd/testability -token-file <トークンのファイル> -stop-on 2026-12-18 $recs   # F5（testability.jsonl）。組の番号の順に測り、期限の 3 日前に止める。最初に動かす。各流派の最後の段階だけで測るときは -stages（上の節）
go run ./cmd/hostmon-report ../runs/main > ../runs/main/hostmon-report.tsv   # ホストのメモリの印（G45）。run_primary.R の hostmon=
go run ./cmd/hostversions -count ../docs/freeze.md ../runs/main          # attempt の後にオラクルのホストの版が違った受け入れた組の数（G136）と、版ごとの受け入れた組の数（DR-121）。報告に書く
go run ./cmd/compliance -harness . ../runs/main                          # 遵守と遵守の内訳（compliance.json、compliance-secondary.json）
go run ./cmd/delta -main ../runs/main > ../runs/main/delta.txt            # φ と Δ（計画 2.5、4.4）。群ごとの値なので、開封の後に動かす
go run ./cmd/observe ../runs/main                                        # 文脈の長さ、自動要約（注記があれば利用者に伝える。G86）、利用上限の後の再開の数（G127 への追記）、API の再試行の時間の分布（G115 への追記）ほか
go run ./cmd/metrics -harness . $recs                                    # 設計の指標（design.tsv）
go run ./cmd/stageend -harness . -samples ../runs/samples-main-stageend ../runs/main   # stage-end.tsv、counterexamples.tsv、residual.tsv
go run ./cmd/subjecttests -harness . $recs                               # subject-tests.jsonl
go run ./cmd/overfit -harness . $recs                                    # overfit.tsv、overfit-matches.tsv
go run ./cmd/replay -harness . $recs                                     # replay.jsonl、replay-summary.json（TypeScript の印は run_primary.R の runs=、窓の中の red は run_compliance.R。cmd/compliance の後に）
go run ./cmd/reading ../runs/main                                        # reading.tsv（計画 2.9）
go run ./cmd/dataset ../runs/main > ../runs/main/cost.tsv                 # 解析用のデータ
go run ./cmd/missing ../runs/main                                        # 欠測の数
go run ./cmd/dataset -resends ../runs/main                               # 完了せずに送り直したターンと、送り直しの途中の打ち切り（群ごと。DR-114、G76）
go run ./cmd/caps -caps ../runs/caps.json -table -stage-plan ../runs/main/stage-plan.txt > ../runs/main/caps.tsv   # 打ち切りの感度分析の上限（run_secondary.R の caps=）
for h in 0 2 5 15; do                                                    # 人の時間を含めた時間の上限 B^h_k（計画 2.6。run_secondary.R の human=。-scale は実験で使った倍率で、Haiku 5.5 では 128。G169）
  go run ./cmd/caps -pilot ../runs/pilot -calibration ../runs/calibration -human-minutes $h -scale 32 -table -stage-plan ../runs/main/stage-plan.txt > ../runs/main/caps-h$h.tsv
done
```

`cmd/testability` は、最後の組が終わったら、ほかの試行の後のツールより先に、最初に動かす。測定に使える日を多く残すためである（DR-116 の決定 2）。受け入れた組を組の番号の順に測り、2026-12-18（期限の 3 日前）になったら、新しい記録も、記録の中の新しい時点の測定も始めない。止まったときは、標準エラーに `testability: stopped at 2026-12-18: <記録の数> records of <組の数> pairs not measured (missing)` を出す。この組は $F_5$ の欠測として、その数を報告する（計画 3.4、DR-116 の決定 2）。
測定がエラーで失敗した記録は、失敗した時点から後の時点を、その組の $F_5$ のその時点の欠測とし、測定は次の記録へ進む。失敗の前に測れた時点の行は `testability.jsonl` に残り、解析に使う（時点ごとの欠測。止める日で止まった記録と同じ。G112、G118）。エラーの文は、群と記録のパスを伏せて、記録の `testability-error.txt` に残る。標準エラーには `testability: <記録の数> records of <組の数> pairs failed with an error (missing from the stage that failed on)` の件数だけが出る。記録の数は、失敗した時点から後に欠測の時点がある記録の数で、組の数は、そうした記録が 1 つでもある組の数である。この組も、欠測の時点がある組として、その数を報告する（G118）。
測定が途中で止まったとき（電源の喪失、プロセスの終了、ホストの再起動など）は、同じコマンドをもう一度動かして再開する。`cmd/testability` は、記録の `testability.jsonl` に行がある時点（測り終えた時点）と、`testability-error.txt` がある記録（エラーで失敗した記録）を飛ばし、残りの時点だけを組の番号の順に測る（G118、G119）。止まったときに測っていた時点は、行が書かれていないので、初めから測り直す。再開しても `-stop-on 2026-12-18` は同じで、その日の後には何も始めない。再開する前に、前の実行の固定のエージェントと計測のコンテナが残っていないかを `docker ps -q | wc -l` の件数で確かめ、残っていれば利用者に伝える。

2 つのコード化（計画 2.6 の指標 3 と 8、G64）は、`cmd/style blind -scheme overfit -seed 1 -out ../runs/main/style-overfit $recs` と `cmd/style blind -scheme testform -seed 1 -out ../runs/main/style-testform $recs` の後に、それぞれ `code`（反例への過剰適合は `review` と `agree` も）を済ませる。`key.tsv` は、コード化と読み直しが済むまで開かない（G51）。

### 追加の実験の後の計測（DR-134）

Sonnet 5.5（`runs/sonnet/main`）と Haiku 5.5（`runs/haiku/main`）にも、上の「試行の後の計測」をそのまま当てる。`../runs/main` をそのモデルの実行のディレクトリに、`../runs/caps.json` をそのモデルの `caps.json` に、`-pilot ../runs/pilot -calibration ../runs/calibration` をそのモデルの予備実験と較正のディレクトリに読み替える。テストのしやすさの測定は、すべての追加の試行が終わってから、同じ `-stop-on 2026-12-18` と `-stages 19,28,32,41` で動かし、見張り（`scripts/stall-watch.sh <記録の親> 60 <pid>`）を付ける。止まったときの扱いは DR-134 の決定 6 による。LLM のコード化（`cmd/style`）は Opus 5.5 のまま、各モデルの記録で別の出力先に作る。

### 解析（リポジトリの根で動かす）

```sh
cd ..
an() { docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis tdd-expt-analysis:latest Rscript "$@"; }
plan=stage_plan=/runs/main/stage-plan.txt
an run_primary.R /runs/main/cost.tsv /runs/main/primary seed=1 $plan runs=/runs/main hostmon=/runs/main/hostmon-report.tsv mde=/runs/main/mde.tsv timing=/runs/main/timing.txt interval=<timing.txt の最後の行の値>
an run_secondary.R /runs/main/cost.tsv /runs/main/secondary seed=1 $plan caps=/runs/main/caps.tsv \
  human=0:/runs/main/caps-h0.tsv,2:/runs/main/caps-h2.tsv,5:/runs/main/caps-h5.tsv,15:/runs/main/caps-h15.tsv primary=/runs/main/primary/primary.tsv
an run_design.R /runs/main /runs/main/cost.tsv /runs/main/design - 1000 $plan
an run_design.R /runs/main /runs/main/cost.tsv /runs/main/design-precondition - 1000 $plan f5=precondition   # DR-128 の感度分析
an run_explore.R /runs/main /runs/main/cost.tsv /runs/main/explore 1000   # DR-131 の操作チェックと DR-133 の P9、P10、P14（追加の実験では /runs/sonnet/main、/runs/haiku/main でも。Haiku 5.5 には、倍率 32 の上限の表 caps=/runs/haiku/caps32.tsv も渡す。DR-134）
an run_compliance.R /runs/main /runs/main/compliance - 1000 $plan
an run_prior.R /runs/main /runs/main/cost.tsv /runs/main/prior groups 1000 /runs/main/style-overfit /runs/main/style-testform $plan
an run_reading.R /runs/main /runs/main/reading groups 1000
cd harness
```

- `run_primary.R`：主要な表と 4.1 節の文（`primary.tsv`、`primary.txt`）。`runs=` と `hostmon=` で、印の付いた組を除いた感度分析（`primary-without-host`、`-typescript`、`-both`）と `marks.tsv` を出し、印の数を標準出力に出す。`mde=` は「MDE の算出」の節の `mde.tsv` である。
- `run_secondary.R`：2.6 節の副次的な結果、関数形の感度分析（`secondary-form.tsv`、`form-note.txt`。後半だけの比較で除いた試行の数を群ごとに添える。G84-5、G86）、4.2 節の条件と文（`design-conditions.tsv`、`design.txt`、`form-agreement.tsv`）。`run_primary.R` の後に動かす。
- 追加の実験の解析：各モデルの実行のディレクトリと `cost.tsv` で、`run_primary.R`、`run_secondary.R`、`run_design.R`（`f5=precondition` を含む）、`run_compliance.R`、`run_prior.R`、`run_explore.R` を、出力先を分けて動かす（DR-133 がモデルごとの値を使う）。H_model は `an run_lambda.R /runs/lambda model=0:/runs/main/cost.tsv model=1:/runs/sonnet/main/cost.tsv model=2:/runs/haiku/main/cost.tsv $plan` と、同じ引数に `param=delta` を足したもの（出力先は `/runs/lambda-delta`。DR-134）で求める。
- `run_design.R`、`run_compliance.R`、`run_prior.R`、`run_reading.R` はシードの引数を持たず、1 に固定している。1000 は $B_{\text{boot}}$ である（G24）。`run_reading.R` は段階の列の引数を持たず、記録の `stage-plan.txt` で段階を振り直す。
- `cmd/style blind` は記録を `../runs/main/...` の形で `key.tsv` に書くので、解析のコンテナの中（`-w /analysis`）でも `/runs/main/...` として読める。記録の一覧を絶対パスで渡さない。
