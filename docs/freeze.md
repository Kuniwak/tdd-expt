# 固定と凍結の記録

## 予備実験 b の前の固定

- b の対象のコミット：`40fc5b7d02640905fa7871388182011076b6cd5e`
- 計画の sha256（`shasum -a 256 docs/formal-plan.md docs/pilot-b-plan.md`）：

```
91651dee480b7e8525fc8583578eef60f790a654031bcf63c3bd85d045363048  docs/formal-plan.md
dbf797f5ce42570852a93581b403c30947aa5ec5f38823c07b290b6a38f3751f  docs/pilot-b-plan.md
```

- ハーネスと解析のコードの sha256（`git ls-tree -r 40fc5b7d02640905fa7871388182011076b6cd5e harness analysis | shasum -a 256`）：`ba19e11f5e0293e1a33639b4829ce057afa4f1f7ed73c7a6b7c124c0a8b94002`
- オラクルのホストの版（`cd harness && go run ./cmd/hostversions`）：

```
host-versions: {"java":"openjdk version \"27.0.1.0.2\" 2026-10-21\nOpenJDK Runtime Environment Temurin-27.0.1.0.2+1 (build 27.0.1.0.2+1)\nOpenJDK 64-Bit Server VM Temurin-27.0.1.0.2+1 (build 27.0.1.0.2+1, mixed mode, sharing)","node":"v26.13.0","ruby":"ruby 4.0.9 (2026-10-23 revision 3e93b23afc) +PRISM [arm64-darwin27]"}
```

## 凍結の記録

- 凍結の対象のコミット：`89073df1ac3b865a1c94a4ed69234026c0f4bc65`
- `docs/formal-plan.md` の sha256：`91651dee480b7e8525fc8583578eef60f790a654031bcf63c3bd85d045363048`
- 生成器の版（`generator.Version`）：`2026-11-23.1`
- 前もって作った標本の一覧の sha256（`find runs/samples -type f | sort | xargs shasum -a 256 | shasum -a 256`）：`49484abdde597729b2fc99d75b5e182743b9b950fd921963a8a6f5d6492da9d1`
- イメージの ID：
  - `tdd-expt-agent:latest`：`sha256:3e6c82edbaf49e18325f7ef780fc2e1c34db942597152f31d62a98d0384b4830`
  - `tdd-expt-analysis:latest`：`sha256:70003c2f5d4da65fd93e18528d05f4a11b00379b364e25e967d675b44f4f1e60`
- Docker の仮想マシンのメモリ（`docker info --format '{{.MemTotal}}'`）：`8319705088`
- ホストの版：`cd harness && go run ./cmd/hostversions -check ../docs/freeze.md` は何も出さずに 0 で終わった。上の `host-versions: ` の行のまま、書き足さない（G137）。
- `pre-pilot-b` からの差分（`git diff --stat pre-pilot-b 89073df1ac3b865a1c94a4ed69234026c0f4bc65 -- harness analysis docs/formal-plan.md docs/pilot-b-plan.md`）：なし（G121）。
- `grep -rn -- '-group ' harness/scripts harness/cmd/runtrial/main.go`：何も出さない（DR-109 の決定 2）。
- `analysis/exclude.R` は凍結の対象のコミットに入っている（G45）。

## 本実験の前に決まった値

- 上限の倍率は 32 にした（DR-122）。`runs/caps.json` の `Scale` だけを変えた。
- `cmd/paircount` の出力：
  - `command`：`-calibration ../runs/calibration -caps ../runs/caps.json -pilot ../runs/pilot -resets 1 -write-stage-plan ../runs/main/stage-plan.txt`
  - `start`：`2026-11-25`
  - `deviations`：`[]`
  - `decision`：`run every stage with 11 pairs (plan 3.4)`
- `runs/main/stage-plan.txt` の 1 行目：`# cut: none (formal-plan.md 3.4)`
- 値のファイルの sha256（`shasum -a 256 ../runs/caps.json ../runs/main/mde.tsv ../runs/main/mde-10.tsv ../runs/main/stage-plan.txt ../runs/main/timing.txt`、G122）：

```
b466b94f9db270e05a17df43bbbef8f86086a16e2f0c4a6c713abcb3bbb6c529  ../runs/caps.json
b9cec2d8916175cdbff21bb3c2e0fa9d1ef5e822418b646cb698860c275e97f2  ../runs/main/mde.tsv
a36ad7c63416c45be0e9d0a8988249d0b209dedcecd538c354299a88497d79ca  ../runs/main/mde-10.tsv
c285433449670f0f318826b8d33cf045262b69a879d82ffe747e1c780c56addf  ../runs/main/stage-plan.txt
8cb7ddfd1b04cafa6c2f7182eae17a1a3222e65c133f00f4a368c03c900e1dc2  ../runs/main/timing.txt
```

- 本実験の標本の一覧の sha256（`find ../runs/samples-main -type f | sort | xargs shasum -a 256 | shasum -a 256`）：`26512b61cf9aeae92967d17c66035cad3876911cbd257503a745d43597fadbf5`

## 本実験の途中のハーネスの修正（DR-125）

- 直した後のコミット：`fadde0e0070b5dc637a14aab74c2c2f59f4ed8eb`
- ハーネスと解析のコードの sha256（`git ls-tree -r fadde0e0070b5dc637a14aab74c2c2f59f4ed8eb harness analysis | shasum -a 256`）：`d8782b5c6ecaf92d3583bce89a8b63e4d5bdbafb243e1da19bd3734f9eba430c`
- 組 1002 の attempt 1 と attempt 2 はハーネス側の故障。組 1002 は attempt 3 から、組 1003 以降は直した後のハーネスで動かす。

## Opus 5.5 の結果を開く前に決めた報告の位置づけ（DR-129）

- 2026-11-27、Opus 5.5 の結果（群ごとの値、主要な解析と副次的な解析の出力、設計の指標）を誰も開いていない時点で、設計の指標を設計の良さの代表性の探索的な調査として報告すると決めた（DR-129）。
- この決定を記録したコミットは、この節を足したコミットである（`git log -1 -- docs/dr/129-design-metrics-as-exploration-of-representativeness.md`）。origin に push した時刻が、結果を開く前であることの記録になる。

## 追加の実験：Sonnet 5.5 の本番の前に決まった値（G48、G153）

- 予備実験：組 301〜305（`runs/sonnet/pilot`）、5 組とも attempt 1 で受け入れ。
- 較正：組 321（`runs/sonnet/calibration`）、attempt 1 と 2 はハーネス側の故障（DR-130 の欠陥）、attempt 3 で受け入れ。
- 上限：`go run ./cmd/caps -pilot ../runs/sonnet/pilot -calibration ../runs/sonnet/calibration` の出力の `Scale` だけを 8 から 32 に書き換えた（G153、DR-122 と同じ手順）。`cmd/caps` の予測（段階 42 の 3 倍の前の上限）では倍率 8〜64 で較正の 2 試行の 50%〜100% が打ち切られ、倍率 128 で 0% になる。実際に当たる上限（段階 42 は 3 倍）では、倍率 32 で較正の 2 試行はどの段階でも上限に達しない（最大は段階 42 のトークンの 0.72 倍）。
- `runs/sonnet/caps.json` の sha256：`ca1585371e75dcfbd7e6d3fd3766575b821abe34993655f6d34980f80dcb1320`
- `runs/sonnet/main/stage-plan.txt` の sha256（本実験と同じ）：`c285433449670f0f318826b8d33cf045262b69a879d82ffe747e1c780c56addf`
- 標本の一覧の sha256（`find ../runs/samples-sonnet-main -type f | sort | xargs shasum -a 256 | shasum -a 256`）：`53ec7d123770f8c3da4624366d4a0f4acf2fee581ae74906ea922b39c5f2c6af`
- ハーネスのコミット：`5c46d4fd0f567aea5b1d166987f2f4238913df30`、ハーネスと解析のコードの sha256（`git ls-tree -r <コミット> harness analysis | shasum -a 256`）：`a9f4ac62573edb01b61203a57824756df2be24e970bb4cf11715e56a636d39bb`
- 本番：組 331〜341 の 11 組を目標とする（G153）。

## 7 日間の枠のリセット

- 2026-11-28 06:28 JST ごろ、利用者が研究の期間に 1 回だけ使えるリセットを使った（DR-108、G69）。Sonnet 5.5 の本番の 11 組が終わり、使用量がほぼ尽きた時点で、Haiku 5.5 の追加の実験のために使った。利用者が決めた（「Haiku がそれ以上に使用量を使うとは思えなかった」）。本実験の途中では枠は尽きず、リセットは使っていない。

## 追加の実験：Haiku 5.5 の本番の前に決まった値（G48、G153、DR-132）

- 予備実験：組 401〜405（`runs/haiku/pilot`）、5 組とも attempt 1 で受け入れ。
- 較正：組 421（`runs/haiku/calibration`）、attempt 1 で受け入れ。2 試行の呼び出し 976 回のうち 848 回がプロンプト 10 万トークン超で、健全性チェックの費用の照合が通った。
- 上限：`cmd/caps` の出力の `Scale` だけを 8 から 128 に書き換えた（DR-132）。実際に当たる上限で、倍率 32 では較正の 1 試行が段階 42 で上限の 2.02 倍、倍率 64 で 1.01 倍、倍率 128 でどの段階も上限に達しない。
- `runs/haiku/caps.json` の sha256：`5638ea9422ec1ff5d189c7fbe7a1b66379106da445d4d0b623f584106adb23ee`
- `runs/haiku/main/stage-plan.txt` の sha256（本実験と同じ）：`c285433449670f0f318826b8d33cf045262b69a879d82ffe747e1c780c56addf`
- 標本の一覧の sha256：`853d55d4434ef1347005ed7778487e42740d36f7a54da9a67c4583c1dc16e04c`
- ハーネスのコミット：`43e266e7d87da683d7278d00faa048f3cc67a2ec`、ハーネスと解析のコードの sha256：`a22c68593e019458decbc5436dc7f507633c2467b2a87cfa01c3db7ecf835191`
- 本番：組 431〜441 の 11 組を目標とする（G153）。

## 結果を開く前に足した測定の道具、解析のコード、登録（DR-126〜134）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。push した時刻が、結果を開く前であることの記録になる。

- 測定の道具：記録ごとのオラクル `0dfd256`（DR-126）。感度分析の品質、オラクルの再起動、別のファイルへの出力 `7e0d35e`、`2c4ab4c`（DR-128）。認識器の時間制限 `bc72d70`、`657047b`（DR-128 の追記）。
- 解析のコード：感度分析の $F_5$ `6da2436`（DR-128）。操作チェックと P9、P10、P14 `35df75b`、打ち切り直しと観測された段階への揃え `d4d4862`（DR-131、DR-133、DR-134）。$\lambda_\delta$ `b2baf4f`（DR-134）。
- 登録：DR-129 `a150225`、DR-131 `43e266e`、DR-133 `00bba51` と追記 `143fa4f`、`35df75b`、利用者の予想 `b4a2327`、DR-134 はこの節を足したコミット。

## 予備実験 c のために足した測定の道具（DR-135、G156、G157）

どのモデルの結果も開いていない時点、Sonnet 5.5 と Haiku 5.5 のテストのしやすさの測定の前に、次をコミットし、origin に push した。

- `cmd/testability`：固定のエージェントが書いたテストの木を、記録の `testability/<段階>/written/` に写す `3d4d3c5`（前の構造の変更 `e60d4e3`）。`testability.jsonl` の行を求める処理は変えていない。試運転の記録（`runs/shakedown/batch12` の 1 記録の写し、段階 3）で、行の項目が変更の前と同じであること、テストの木が残ることを確かめた。
- 1 件ずつのカバレッジ：`testability.PerTestCoverage` `2e69d7b`（前の構造の変更 `9661420`、後の構造の変更 `950b47a`）、`cmd/pertest` `f3c3864`。結果は記録の `pertest.jsonl` に出し、`testability.jsonl` は変えない。

## 型検査で測れなかった行を測り直す道具（DR-136）

どのモデルの結果も開いていない時点、Haiku 5.5 と Opus 5.5 の行を測り直す前に、次をコミットし、origin に push した。

- 測定の道具：計数を足したファイルと `parse` を包むファイルが、被験者の strict の `tsc` を通るようにした `dea1ec8`。計測のイメージ `tdd-expt-metrics:latest` を作り直した（前 `sha256:479e64128ae8`、後 `sha256:e3e055029fd8`。前のイメージは `tdd-expt-metrics:pre-dr136` として残す）。直す前から測れていた 3 つの固定の木（node:test、vitest、vitest の threads）の値は変わらないことを、同じテストで確かめた。
- `cmd/testability -remeasure-unobserved` `850cd5e`。予備実験 c の 15 記録で、観測されなかった 11 行がすべて観測され、ほかの行が変わらないことを確かめた。
- 追記（DR-136 の追記）：vitest 2 の報告器と、`parse` の型を保つ包むファイル `ea4e154`、測り直す行を呼び出しのない行に広げた `d17568b`。計測のイメージを作り直した（`sha256:874e6a833b24`）。直す前から測れていた 4 つの固定の木の値は変わらないことを、同じテストで確かめた。Haiku 5.5 の 13 行を測り直す前に登録した。
- 追記（G157、G158）：トランスクリプトからテストの木を作り直す `cmd/rebuild`（`27aeb3e`、`ad22652`、`ab413f8`、`a174e4d`）。予備実験 c の 45 段階で、作り直した木が残した木とバイト単位で一致することを確かめた。Opus 5.5 の記録に使う前に登録した。

## 予備実験 c の後のテストのしやすさの扱い（DR-138）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：テストのしやすさを主張から外し、3 つの候補の値を描写として報告する（DR-138）。$\gamma$、$\delta$、Holm の族は変わらない。
- 解析のコード：予備実験 c の区分ごとの中央値と順位相関 `analysis/pilot_c.py`（この節を足したコミット）。

## 追実験の方針（DR-139）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：追実験は題材を保ち、本実験の 2〜3 倍の組を別の実験として登録し、4 つの量のすべてについて本実験とメタ分析でまとめる（DR-139）。本実験の検定と書く文は変わらない。
- 登録（DR-139 の追記）：追実験は本実験の解析の後に続けて回し、モデルと Claude Code の版が同じなら固定効果のメタ分析でまとめる。同じモデルにできなければまとめずに別に報告する。

## 確証的な主張の改訂（DR-140）と、DR-124、DR-138 の追記

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：確証的な主張を $\gamma^{*m}, \delta^{*m}$ の符号の命題とし、設計の主張の条件を $D^+$ だけにする。旧条件 2 と 3、$E^m$ は探索的に必ず出す。Sonnet 5.5 と Haiku 5.5 はモデルごとの Holm の族で確証的にする（DR-140）。検定とモデルは変わらない。
- 登録：パッチの数の確認を省く（DR-124 の追記）。「描写」を「探索的」にそろえる（DR-138 の追記）。
- 解析のコードの変更は、この登録に合わせて別のコミットで行い、この節に追記してから使う。
- 解析のコード（DR-140）：4.1 節の文を符号の命題にし、`primary.tsv` に段階 2n への外挿 $E^m$ の列（`e_estimate`、`e_lo`、`e_hi`、`e_stage`）を足した（42062a1。`analysis/primary.R`、`model.R`、`inference.R`）。4.2 節の文を $D^+$ と $D^-$ だけで書き、条件 2 と 3 を探索的な値として添えるようにした（7f8a756。`analysis/secondary.R`）。検査はすべて通る。

## 一方の群の行がないデータでの推定（G159）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 解析のコード（G159）：一方の群の行がないデータ（組のブートストラップで、T 群の試行に行のない組だけを引いた回）では、`estimate()` が止まらずに γ、δ、標準誤差、共分散を欠測として返すようにした（7b26112。`analysis/inference.R`）。計画 2.1 の、推定できない回を欠測とする規則と同じ扱いである。ラベルを組ごとに入れ替えた予行で見つけた。`check_inference.R`、`check_primary.R`、`check_secondary.R`、`check_lambda.R` はすべて通る。

## コード化役へのプロンプトの渡し方（G160）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- ハーネスのコード（G160）：`session.Spec` に、メッセージを標準入力で渡す `MessageOnStdin` を足し（1872c9c）、`cmd/style code` のコード化役でそれを使うようにした（76c8047）。試行と F5 の固定のエージェントの渡し方は変わらない。`go test ./session ./cmd/style ./style` は通る。

## 被験者のテストの期待値の正しさで、オラクルが答えない入力（DR-141）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：オラクルが答えない入力を、期待値の正しさの分母と分子から除き、除いた数を報告する（DR-141）。
- ハーネスのコード（DR-141）：オラクルを起動し直す仕組みを `cmd/testability` から `oracle` パッケージに移し（0af9cd5、構造の変更）、`cmd/subjecttests` で、起動し直すオラクルと、オラクルの失敗だけを除く `testability.QualitySkippingOracle` を使い、`oracle_skipped` を書くようにした（28ab65a）。`go test ./oracle ./testability ./cmd/testability ./cmd/subjecttests` は通る。
- この変更の前に測り終えた記録（Opus 5.5 の 11、Sonnet 5.5 の 5、Haiku 5.5 の 22）は、オラクルの失敗がなかったので測り直さない。その行には `oracle_skipped` がなく、0 と読む。

## コード化役へのプロンプトの渡し方の追記（G160）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- ハーネスのコード（G160 の追記）：プロンプトをコード化役のコンテナにファイルとして写し、コンテナの中でそのファイルを `claude` の標準入力につなぐようにした（822b531）。`go test ./cmd/style` は通る。

## 反例への過剰適合のコード化の見直しの件数（DR-142）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：見直しをモデルごとに 10 件にし、`review.tsv` の並びの先頭からとる。先頭から飛ばさずに 10 件を超えて分類したモデルでは、分類した項目をすべて使う（DR-142）。コード化役の分類（`codes.tsv`）は、利用者の見直しが終わるまで開かない。

## 被験者のテストの期待値の正しさで、認識器が読めない入力（DR-143）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：認識器が 30 秒以内に読めない入力を、期待値の正しさの分母と分子から除き、除いた数を `recognize_skipped` として報告する（DR-143）。
- ハーネスのコード（DR-143）：`testability.QualitySkippingOracle` を、認識器に `RecognizeLimit` を付けて除いた数を分けて返す `testability.QualitySkippingEach` に置き換え、`cmd/subjecttests` で `recognize_skipped` を書くようにした（26078fa）。`go test ./testability ./cmd/subjecttests ./cmd/testability ./oracle` は通る。
- この変更の前に測り終えた記録（Opus 5.5 の 11、Sonnet 5.5 の 5、Haiku 5.5 の 22）は測り直さない。その行には `recognize_skipped` がなく、0 と読む。

## 被験者のテストの入力の認識の再利用（G161）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- ハーネスのコード（G161）：`testability.QualitySkippingEach` が、認識器の結果を入力ごとに覚える `testability.Recognitions` を受け取り、`cmd/subjecttests` が実行の間それを使い回すようにした（151f5a1）。`go test ./testability ./cmd/subjecttests` は通る。

## 被験者のテストの入力の認識の進み具合（G161 の追記）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- ハーネスのコード（G161 の追記）：`cmd/subjecttests` が、認識器にかけた入力の数、上限内に読めなかった数、覚えた結果を使った数を、すべての記録をまとめて 10 分ごとに標準エラーに書くようにした（d488c58）。記録の名前と群は書かない。測る値は変わらない。`go test ./testability ./cmd/subjecttests` は通る。

## 被験者のテストの期待値の正しさで、どのオラクルも拒否する入力（DR-144）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：どのオラクルも拒否する入力には認識器を使わず、要求を拒否とする（DR-144）。
- ハーネスのコード（DR-144）：`testability.QualitySkippingEach` が、オラクルに先に聞き、どのオラクルも拒否する入力では認識器を使わないようにした（eafce69）。F5 の `QualityIn` と `QualitySkipping` は変えていない。`go test ./testability ./cmd/subjecttests ./cmd/testability` は通る。

## 採点のサーバが作った .mjs を除く測り直し（DR-145）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：3 モデルのすべての記録で、`cmd/metrics` と `cmd/subjecttests` を測り直す（DR-145）。前の値は `design-before-dr145.tsv` と `subject-tests-before-dr145.jsonl` に残す。
- ハーネスのコード（DR-145）：`metrics.CopyWithoutTwins` を足し、`metrics.TestFiles` と `cmd/subjecttests` が `.mjs` の写しを除くようにした（cffc251）。`go test ./metrics ./cmd/subjecttests ./cmd/style ./cmd/metrics` は通る。

## 1 件あたりのカバレッジ（DR-146）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：`cmd/pertest` は本実験の記録では動かさない（DR-146）。

## 本実験の TDD 実施率（計画 2.5、4.4）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- ハーネスのコード：`cmd/delta -main` が、本実験の受け入れた組すべての $\phi_T$、$\phi_C$、$\Delta$ を出し、4.4 節の但し書きが要るかを書く（a2f2f4c）。計算は予備実験と同じ `compliance.ComputeGate` で、判定の行と `gate.json` は書かない。`go test ./cmd/delta` は通る。

## カバレッジが記録されなかった行の測り直し（G164）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：測り直し（DR-145）でカバレッジが記録されなかった行（Sonnet 5.5 の 2 行）を、同じ `cmd/subjecttests` で単独で 1 回測り直す（G164）。ハーネスのコードは変えない。

## 凍結の後のコードの変更の照合

どのモデルの結果も開いていない時点で、`pilot-freeze` から後の `harness` と `analysis` のコミットを、この文書、DR、仮定、変異テストの文書にあるコミットの番号と突き合わせた。番号が書かれていなかったものは次の 13 件で、ここに登録する。計画の本文（`formal-plan.md`）は `pilot-freeze` から変わっていない。

- 追加のモデルの準備（G153）：083d06c、0b59600、3d3c8a3、742777c、76129d4、78bf478、8acbeb7、9971153。probe の基準：68b2375（Sonnet 5.5）、dbcc875（Haiku 5.5）
- オラクルの起動し直し（DR-128、DR-141）：9d55fd5
- 長い実行の見張り（DR-127）：a3977a1
- 予備実験 c の解析（DR-138、本実験の解析には使わない）：a049225

## 行数と重複率の数え方の直し（G165）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 登録：3 モデルのすべての記録で `cmd/metrics` を測り直す（G165）。前の値は `design-before-g165.tsv` に残す。
- ハーネスのコード：`metrics/static.mjs` がトークンを構文木の葉から取る（このコミット）。`go test ./metrics` は通る。

## 仮定とコードの照合で見つけた食い違いの直し（G166〜G171）

どのモデルの結果も開いていない時点で、次をコミットし、origin に push した。

- 解析のコード（G166、G167、G168、G170）：`secondary.R`、`prior.R`、`compliance.R`、`explore.R` とそれを動かすスクリプト。
- ハーネスのコード（G169）：`cmd/caps` の `-scale`。`caps-h<h>.tsv` を作り直した。
- 登録：G171 を限界として報告する。
