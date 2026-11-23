# 予備実験の手順

計画 3.3 の予備実験を、ハーネスで実行する手順。
仮定は `harness-assumptions.md`（とくに A20）と `assumptions-goal2.md` にある。

## 準備（1 回だけ）

1. Docker Desktop のメモリの上限は、試運転と較正で確かめた約 7.9 GB のままにし（G44）、Docker Desktop を再起動する。`docker info --format '{{.MemTotal}}'` が凍結の記録の値（2026-11-23 の時点で 8319705088）と同じことを確かめる。
2. イメージを作る：`harness/env/build.sh`（エージェント）と `docker build -t tdd-expt-analysis:latest analysis/image`（解析）。
3. オラクルを用意する：`harness/oracle/setup.sh`
4. 単体テストと結合テストを通す：`cd harness && go test ./...`
5. 標本を前もって作る（組 1〜14、段階 1〜5、各段階 10 回分。組 11〜14 は欠測を補う組の分、G33）：
   `go run ./cmd/pregen -dir ../runs/samples -first-pair 1 -last-pair 14 -last-stage 5 -scorings 10 -phase pilot`
6. 予備実験 b（DR-104）を、凍結の前に `pilot-b-plan.md` 11 節の手順で動かし、8 節の規則で判定を得る。`cmd/pilotb` は、DR-108 の追記の 1（段階 11 で打ち切られた試行を最上位の同順位とし、中央値では無限大とする）に合わせて直してある（G57 への追記、`pilot-b-plan.md` 8.2 節）。b で差が見えなければ、`pilot-b-plan.md` 8.4 節の既定のとおり、題材を強くする案を 1 つだけ試し、それで差が出たら a と本実験の手順を決め直す。それでも差が見えなければ、今の題材のまま進み、限界として書く（DR-108 の追記「独立した監査の後の決定」の 4）。
   段階 42 の上限の 3 倍の安全網（計画 1.11 の手順 5）は、本実験に残す（DR-108 の追記の 2）。`cmd/caps` は 3 倍を掛けた上限を出すので、手順は変わらない。
7. 確認と凍結（R13）：`docs/freeze-procedure.md` を済ませる。標本の sha256 を記録するので、手順 5 の後に行う。凍結の後にイメージを作り直さない（G41）。
8. 凍結したコミットで動かす：`git checkout pilot-freeze`（`runs/` は git の外にあるので、標本はそのまま残る）。凍結の後にハーネスの故障を直したら、`docs/freeze.md` の最後に書かれたコミットで動かす。

## 盲検の規則（計画 3.1）

予備実験では、群ごとの結果（コスト、設計の指標、テストのしやすさ）を見ない。見てよいのは、`cmd/delta` の出力（群ごとの実施率 φ、Δ、判定。計画 3.1 が許す遵守の量）、両群をまとめた量、ハーネスの健全さに関わる量だけである。
これまでの破れ（`docs/blinding-log.md`）から、次を守る。
- 群は、ハーネスが起こすどのプロセスの引数と環境変数にも出ない（DR-109 の決定 2、G78）。組の 2 つの記録は乱数の名前（16 進の 12 桁）を持ち、名前と群の対応は試行ごとの `groups.tsv`（所有者だけが読める）にある。`runtrial` はそこから自分の群を読み、試行の後のツールのうち群を読むのは解析と判定（`cmd/dataset`、`cmd/delta`、`analysis/`）だけである。
- `groups.tsv` を開かない（`cat`、`less`、エディタ、`grep` で中身を出さない）。記録の名前と群の対応が分かるからである。
- それでも、試行が動いている間のプロセスの確認は、`pgrep -f "phase pilot" | wc -l` で件数だけを見る。引数を表示しない。
- 記録を確かめるときは、T と C の順を混ぜ、群のラベルが分からない形で表示する。試行ごとの値を並べない。
- 群ごとのファイル（`design.tsv`、`testability.jsonl`、`stage-end.tsv`、`stage-end-restore.txt`、`residual.tsv`、`summary.json`、`compliance.json`、`compliance-secondary.json`、`subject-tests.jsonl`、`overfit.tsv`、`overfit-matches.tsv`、`health.txt`、`<記録の名前>.out`（DR-109 より前の記録では `T.out` と `C.out`）、`groups.tsv`、群の列を持つ `runs/pilot/cost.tsv`）を開かない。`cost.tsv` は `cmd/caps` と `run_mde.R` に渡すだけにする。集計は、両群をまとめて出す道具（`cmd/observe`、`cmd/paircount`、`cmd/missing`、`framework-survey.mjs`）を使う。
- 試行のディレクトリ（`runs/pilot/pair*/attempt*/` とその下）を、時刻や大きさが出る形（`ls -l`、`ls -t`、`du`、`stat`、`find -ls` など）で列挙しない。T と C の更新時刻や大きさの違いから、試行の長さやコードの量が群ごとに分かるためである。件数を確かめるときは `ls -d ... | wc -l` のように数だけを出す。
- 記録の仕組みに言及した試行を読むこと（G25）は、予備実験の判定（`cmd/delta`）とパラメータの決定（上限、組の数、MDE）の後に回す。予備実験の間は、`cmd/observe` の件数だけを見る（`cmd/observe` は既定で件数だけを出す。試行の名前は、判定とパラメータの決定の後に `-list-mentions` で出す）。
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
記録は `runs/pilot/pair<N>/attempt<M>/<記録の名前>/` に残る。記録の名前は乱数で、群は `groups.tsv` だけが持つ（DR-109。それより前の記録は `{T,C}/`）。受け入れた組の記録の一覧は `scripts/accepted.sh` で出す。受け入れた組は `done.txt` に書かれる。

組が欠測になったら、次の番号の組を動かし、受け入れた組が 5 組になるまで補う（G33）。たとえば組 3 が欠測なら `scripts/pairs.sh pilot 6 6 ../runs/pilot <トークンのファイル> ../runs/samples`。

`pairs.sh` 自体が止まった場合（ホストの電源喪失など）は、同じコマンドをもう一度動かす。受け入れた組と欠測の組は飛ばし、依頼文の型は `types.txt` のものを使い、止まった組は残っている attempt の続きからやり直す（残った attempt はハーネス側の故障として数える）。

試行の間は、ホストで重い処理を動かさない（A20）。ホストで実装の作業をせず、同じアカウントの利用枠を別のセッションで使うのは最小限にする（A20、DR-108）。
7 日間の枠の使用率は、数時間おきに Claude Code の `/usage` で手で見て記録する。段階 42 の効果の測定では、記録に `rate_limit_event` が出ず、記録からの自動の見積もりが働かなかった（`stage42-measurement-plan.md` 13 節）。
Chrome と Slack も閉じておく（G45 への追記、利用者の決定）。どちらも合わせて数 GB を使い、Docker の仮想マシン（約 7.9 GB）と合わせると 16 GB のホストのメモリを超えうるためである。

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
`exceeded` の列は、区間で一度でも起きた G45 の条件（G45 への再追記）を示す。`vm-mem` はコンテナのメモリの合計が割り当ての 90% 以上、`pressure` は圧迫の段階が 2 以上、`oom` はコンテナの OOM のイベント、`vm-pid` は仮想マシンの PID の変化である。T と C は同じ仮想マシンで同時に動くので、メモリが 100% 近くになると一方の試行が他方に悪影響を与えうる。そういう組に印が付く。超えた組もやり直さず、受け入れた組として使う（G45 への追記、利用者の決定）。印の付いた組の数と超えた基準を記録し、利用者に伝える。報告では、印の付いた組を除いた感度分析を添え、結論を弱める材料にする。`gap_s` が大きい組も、監視が止まっていたとして伝える。
出力は群のラベルを含まない。

## 受け入れた組が 5 組（と 10 組）になった後の判定

試行が動いていないときに、次を動かす。

```sh
go run ./cmd/compliance -harness . ../runs/pilot     # 遵守（各記録の compliance.json）。ρ+ と ρ- の両方
go run ./cmd/delta ../runs/pilot                     # 最初の 5 組で φ と Δ（二通り）と判定。延長した後は -extended で最初の 10 組
go run ./cmd/observe ../runs/pilot                   # 計画 3.3 の観測（両群をまとめて）：文脈の長さ、自動要約、記録用の細工への言及、拒否された npm の取得、hook の時間、介入と利用上限、parse の時間、作業ディレクトリの最大
```

オラクルのホストの版が凍結の記録（`docs/freeze.md`）と同じかを、群のラベルなしで確かめる（G41）：`cat ../runs/pilot/pair*/attempt*/?/host-versions.json | sort -u`。違っていれば利用者に伝える。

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
go run ./cmd/testability -token-file <トークンのファイル> $recs              # F5（testability.jsonl）。1 回あたりの費用と時間、上限（20 ドル、8 時間）で止まったか（limit_hit）を測る
go run ./cmd/stageend -harness . -samples ../runs/samples-stageend ../runs/pilot   # 段階の終わりの不一致率と残っている欠陥の率（stage-end.tsv、residual.tsv。A16）
go run ./cmd/subjecttests -harness . $recs                                  # 被験者のテストのカバレッジと期待値の正しさ（subject-tests.jsonl。DR-106 の指標 2、G64）
go run ./cmd/overfit -harness . $recs                                       # 反例の決め打ちの検出（overfit.tsv、overfit-matches.tsv。DR-106 の指標 3、G64）
go run ./cmd/dataset ../runs/pilot > ../runs/pilot/cost.tsv                  # 解析用のデータ（内訳、差し戻し、段階の終わりの値の列を含む。G72）
go run ./cmd/missing ../runs/pilot                                         # 上の 3 つの欠測の数（両群と組をまとめて。G72）
go run ./cmd/dataset -unrecovered -pooled ../runs/pilot                     # 送り直しても回復しなかったターンの件数（エラーの種類ごと、両群をまとめて。DR-093、計画 2.6）
```

並べ替え検定とブートストラップの計算時間は `analysis/check_inference.R` で測る（G37）。
上の出力のうち、見てよいのは両群をまとめた量と、費用と時間だけである。`cmd/stageend`、`cmd/subjecttests`、`cmd/overfit` は、両群をまとめて欠測の多さ（`cmd/missing` の出力）と所要時間だけを確かめる（計画 2.6、G56、G64、G72）。計画 2.6 の副次的な結果（`analysis/run_secondary.R`）は群ごとの値を出すので、予備実験では動かさない。

## 上限（計画 1.11、G13、G22、G34）

```sh
go run ./cmd/caps -pilot ../runs/pilot -calibration ../runs/calibration > ../runs/caps.json
```

予備実験の段階 2〜4 の両群をまとめた中央値から上限を外挿し、段階 1 は段階 1 の中央値の 5 倍とする。
較正用の試行に当てはめて打ち切りの割合を予測し、20% を超えれば倍率を 2 倍ずつ上げる（倍率は最大 8。ふつうの段階で 5ĉ の 8 倍の 40 倍、節目で 80 倍。G13）。較正用の試行が差し戻し 100 回か稼働時間の上限で止まった段階は、この予測から外す（G34）。
標準エラー出力に倍率ごとの打ち切りの割合が出る（両群をまとめた値）。

## 本実験の組の数（計画 3.4、G26、G29、G35）

```sh
mkdir -p ../runs/main
go run ./cmd/paircount -calibration ../runs/calibration -caps ../runs/caps.json -pilot ../runs/pilot -start <本実験の開始日> \
  -resets <残っている 7 日間の枠のリセットの回数> [-window-scale <今の 7 日間の枠 ÷ 較正のときの枠。既定は 2>] \
  -write-stage-plan ../runs/main/stage-plan.txt
```

較正は Max プランで動かしたが、利用者は 2026-11-22 に Ultra プランに上げた（DR-108）。5 時間の枠はないものとして、W から利用上限の待ち時間を除く（DR-108 の追記の 5 の続き。前の見積もりに戻すには `-five-hour-window`）。`-window-scale` は、Ultra プランの 7 日間の枠を Max プランの枠で割った値で、既定は公式の料金ページから求めた 2 である（DR-108 の追記の 5、G69 への追記）。1 にすると組の数を少なめに見積もる。7 日間の枠のリセットは研究の期間に 1 回だけ使えるので、まだ使っていなければ `-resets 1`、使っていれば `-resets 0` とする（G69）。`-resets` は `pairs_with_reset` だけに効く。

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
cd .. && docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs:ro -e ANALYSIS_DIR=/analysis -w /analysis \
  tdd-expt-analysis:latest Rscript run_mde.R /runs/pilot/cost.tsv /runs/calibration/cost.tsv <|P|> && cd harness
```

群を 0 にしてばらつきを推定するので、群の効果は出ない。
`<|P|>` の後に `200 stage_plan=/runs/main/stage-plan.txt` を足し、`cmd/paircount` が選んだ段階の列の $n$ と節目で模擬する（全段階なら足さなくても同じ）。中心と節目は計画 3.4 の表の値になる（G75、G79）。シードは 1 に固定している（計画 7 章）。
`<|P|>` を 10 にしてもう一度動かし、両方の MDE を報告する。`cmd/paircount` の |P| は多めに出るからである（G40）。

## 本実験の開始

本実験の組の番号は 1001 から付ける（G35）。標本を作ってから始める。

```sh
go run ./cmd/pregen -dir ../runs/samples-main -first-pair 1001 -last-pair <1000 + |P|> -last-stage 43 -scorings 10 -phase main -stage-plan ../runs/main/stage-plan.txt
caffeinate -dims scripts/pairs.sh main 1001 <1000 + |P|> ../runs/main <トークンのファイル> ../runs/samples-main ../runs/caps.json
```

`pairs.sh` は、本実験では `../runs/main/stage-plan.txt` がなければ始めない。各試行に `-stage-plan` で渡し、試行の記録にも `stage-plan.txt` が残る（G79）。前に全段階で作った標本のうち、構文の段階の標本は段階を削っても同じなのでそのまま使われ、モードと削除の段階の標本だけが段階の列ごとに引き直される（`pregen` が上書きする）。

期限に達したら止め、受け入れた組だけを解析に入れる（G29）。

段階を削った場合の試行の後の計測と解析（G79）：
- 試行の後のツール（`cmd/stageend`、`cmd/compliance`、`cmd/testability`、`cmd/subjecttests`、`cmd/missing`、`cmd/dataset`）は、記録の `stage-plan.txt` を読む。引数は変わらない。テストのしやすさを各流派の最後の段階で測るときは、`-stages` に残った流派の最後の段階を元の番号で渡す（TypeScript を削れば `19,28,32`、さらに JSDuck を削れば `19,28`）。
- `cmd/dataset` は段階を走らせる順に振り直して書く（モードの段階は 33 か 29）。解析の記録の読み込み（`design.R`、`compliance.R`、`prior.R`）も記録の `stage-plan.txt` で振り直す。
- 上限の表は `go run ./cmd/caps -caps ../runs/caps.json -table -stage-plan ../runs/main/stage-plan.txt > ../runs/main/caps.tsv` で作る。
- 解析のスクリプトには `stage_plan=/runs/main/stage-plan.txt` を渡す（`run_primary.R`、`run_secondary.R`、`run_mde.R`、`run_design.R`、`run_compliance.R`、`run_prior.R`）。`n=` と `milestones=` は一緒に渡さない。

計画 4.2 の設計の文は、`run_primary.R` の後に、`run_secondary.R` に `primary=/runs/main/primary/primary.tsv` を渡して出す（`models=1` が要る）。条件ごとの判定は `design-conditions.tsv`、文は `design.txt` に出る。条件 3 の比は、打ち切られた試行を判定する向きに不利な側に倒した値で、2.6 節の `secondary-trials.tsv` の `final_tok` と `final_time` とは違いうる（DR-110、G72）。
